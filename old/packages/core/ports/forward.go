// 在监听端点与目标端点之间转发 TCP 连接和 UDP 数据报
// 创建日期：2026-12-04
// 修改日期：2026-12-13

package ports

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// 转发协议名，与 net 包的网络名一致。
const (
	NetworkTCP = "tcp"
	NetworkUDP = "udp"
)

// DefaultDialTimeout 是 TCP 转发连接目标地址的超时。
const DefaultDialTimeout = 5 * time.Second

// DefaultUDPIdleTimeout 是 UDP 会话无数据后被回收的时间，串流暂停时不会误回收。
const DefaultUDPIdleTimeout = 2 * time.Minute

// DefaultUDPSummaryInterval 是 UDP 会话流量汇总日志的默认间隔。
const DefaultUDPSummaryInterval = 30 * time.Second

// maxDatagramSize 是单个 UDP 数据报的读取缓冲大小。
const maxDatagramSize = 64 * 1024

// udpSocketBufferSize 是转发 UDP 套接字的收发缓冲，可容纳 80 Mbps 串流约 400 毫秒的突发视频包。
// Windows 默认接收缓冲只有 64 KiB，关键帧突发会在转发协程读取前溢出丢包。
const udpSocketBufferSize = 4 << 20

// fallbackUDPSocketBufferSize 是系统上限低于 udpSocketBufferSize 时改用的缓冲大小。
const fallbackUDPSocketBufferSize = 1 << 20

// ErrForwarderClosed 表示转发器已关闭。
var ErrForwarderClosed = errors.New("转发器已关闭")

// Transport 抽象一侧网络的监听与拨号，tsnet.Server 与 LocalTransport 都满足它。
type Transport interface {
	Listen(network string, address string) (net.Listener, error)
	ListenPacket(network string, address string) (net.PacketConn, error)
	Dial(ctx context.Context, network string, address string) (net.Conn, error)
}

// LocalTransport 是本机网络栈的 Transport 实现。
type LocalTransport struct{}

// Listen 在本机监听 TCP 地址。
func (LocalTransport) Listen(network string, address string) (net.Listener, error) {
	return net.Listen(network, address)
}

// ListenPacket 在本机监听 UDP 地址。
func (LocalTransport) ListenPacket(network string, address string) (net.PacketConn, error) {
	return net.ListenPacket(network, address)
}

// Dial 经本机网络栈连接目标地址。
func (LocalTransport) Dial(ctx context.Context, network string, address string) (net.Conn, error) {
	var dialer net.Dialer

	return dialer.DialContext(ctx, network, address)
}

// Route 描述一条转发：在 ListenAddress 接收的流量发往 TargetAddress。
type Route struct {
	Network       string
	ListenAddress string
	TargetAddress string
	// Purpose 是端口用途（https、http、rtsp、video、control、audio），只写入诊断日志。
	Purpose string
}

// ForwardOptions 是转发器的可调参数，零值取默认。
type ForwardOptions struct {
	DialTimeout    time.Duration
	UDPIdleTimeout time.Duration
	// UDPSummaryInterval 是 UDP 会话流量汇总日志的间隔，零值取 DefaultUDPSummaryInterval。
	UDPSummaryInterval time.Duration
	// Logger 记录每条 TCP 连接与每个 UDP 会话的诊断日志，为 nil 时不记录。
	Logger *slog.Logger
}

// Forwarder 持有一组正在运行的转发，Close 后全部停止。
type Forwarder struct {
	listenOn Transport
	dialTo   Transport
	options  ForwardOptions

	mutex       sync.Mutex
	isClosed    bool
	listeners   []net.Listener
	packetConns []net.PacketConn
	activeConns map[net.Conn]struct{}
	waitGroup   sync.WaitGroup
	closeSignal chan struct{}
	// traffic 按路由顺序累计流量，未设置 Logger 时为空，只在 StartForwarder 内追加。
	traffic []*routeTraffic
	// summaryMutex 串行化流量汇总，保证每次汇总的增量不重叠。
	summaryMutex sync.Mutex
}

// StartForwarder 在 listenOn 上监听全部路由并转发到 dialTo；任一路由监听失败时回滚已开的监听。
func StartForwarder(listenOn Transport, dialTo Transport, routes []Route, options ForwardOptions) (*Forwarder, error) {
	if options.DialTimeout <= 0 {
		options.DialTimeout = DefaultDialTimeout
	}

	if options.UDPIdleTimeout <= 0 {
		options.UDPIdleTimeout = DefaultUDPIdleTimeout
	}

	if options.UDPSummaryInterval <= 0 {
		options.UDPSummaryInterval = DefaultUDPSummaryInterval
	}

	forwarder := &Forwarder{
		listenOn:    listenOn,
		dialTo:      dialTo,
		options:     options,
		activeConns: make(map[net.Conn]struct{}),
		closeSignal: make(chan struct{}),
	}

	for _, route := range routes {
		err := forwarder.startRoute(route)

		if err != nil {
			_ = forwarder.Close()

			return nil, fmt.Errorf("启动转发失败 %s %s: %w", route.Network, route.ListenAddress, err)
		}
	}

	return forwarder, nil
}

// Close 关闭全部监听与活动连接并等待转发协程退出，设置了 Logger 时记录一次流量汇总，重复调用无副作用。
func (forwarder *Forwarder) Close() error {
	forwarder.mutex.Lock()

	if forwarder.isClosed {
		forwarder.mutex.Unlock()

		return nil
	}

	forwarder.isClosed = true
	close(forwarder.closeSignal)

	for _, listener := range forwarder.listeners {
		_ = listener.Close()
	}

	for _, packetConn := range forwarder.packetConns {
		_ = packetConn.Close()
	}

	for connection := range forwarder.activeConns {
		_ = connection.Close()
	}

	forwarder.mutex.Unlock()
	forwarder.waitGroup.Wait()
	forwarder.LogTrafficSummary(summaryReasonForwarderClosed)

	return nil
}

// startRoute 按协议开启一条路由的监听与转发协程。
func (forwarder *Forwarder) startRoute(route Route) error {
	traffic := newRouteTraffic(forwarder.options.Logger, route)

	if traffic != nil {
		forwarder.traffic = append(forwarder.traffic, traffic)
	}

	switch route.Network {
	case NetworkTCP:
		listener, err := forwarder.listenOn.Listen(NetworkTCP, route.ListenAddress)

		if err != nil {
			return err
		}

		if !forwarder.addListener(listener) {
			return ErrForwarderClosed
		}

		forwarder.waitGroup.Add(1)

		go forwarder.acceptTCP(listener, route, traffic)

		return nil
	case NetworkUDP:
		packetConn, err := forwarder.listenOn.ListenPacket(NetworkUDP, route.ListenAddress)

		if err != nil {
			return err
		}

		configureUDPBuffers(packetConn)

		if !forwarder.addPacketConn(packetConn) {
			return ErrForwarderClosed
		}

		forwarder.waitGroup.Add(1)

		go forwarder.serveUDP(packetConn, route, traffic)

		return nil
	default:
		return fmt.Errorf("不支持的转发协议 %q", route.Network)
	}
}

// addListener 登记 TCP 监听，转发器已关闭时关闭监听并返回 false。
func (forwarder *Forwarder) addListener(listener net.Listener) bool {
	forwarder.mutex.Lock()
	defer forwarder.mutex.Unlock()

	if forwarder.isClosed {
		_ = listener.Close()

		return false
	}

	forwarder.listeners = append(forwarder.listeners, listener)

	return true
}

// addPacketConn 登记 UDP 监听，转发器已关闭时关闭监听并返回 false。
func (forwarder *Forwarder) addPacketConn(packetConn net.PacketConn) bool {
	forwarder.mutex.Lock()
	defer forwarder.mutex.Unlock()

	if forwarder.isClosed {
		_ = packetConn.Close()

		return false
	}

	forwarder.packetConns = append(forwarder.packetConns, packetConn)

	return true
}

// trackConn 登记活动连接以便 Close 时关闭，转发器已关闭时关闭连接并返回 false。
func (forwarder *Forwarder) trackConn(connection net.Conn) bool {
	forwarder.mutex.Lock()
	defer forwarder.mutex.Unlock()

	if forwarder.isClosed {
		_ = connection.Close()

		return false
	}

	forwarder.activeConns[connection] = struct{}{}

	return true
}

// untrackConn 移除活动连接登记并关闭连接。
func (forwarder *Forwarder) untrackConn(connection net.Conn) {
	forwarder.mutex.Lock()
	delete(forwarder.activeConns, connection)
	forwarder.mutex.Unlock()

	_ = connection.Close()
}

// acceptTCP 接收连接并为每个连接启动转发协程，监听关闭后退出。
func (forwarder *Forwarder) acceptTCP(listener net.Listener, route Route, traffic *routeTraffic) {
	defer forwarder.waitGroup.Done()

	for {
		clientConn, err := listener.Accept()

		if err != nil {
			return
		}

		forwarder.waitGroup.Add(1)

		go forwarder.relayTCP(clientConn, route, traffic)
	}
}

// relayTCP 连接目标并双向复制数据，任一方向结束后半关闭对端写入；设置了 Logger 时记录连接建立与结束。
func (forwarder *Forwarder) relayTCP(clientConn net.Conn, route Route, traffic *routeTraffic) {
	defer forwarder.waitGroup.Done()

	if !forwarder.trackConn(clientConn) {
		return
	}

	defer forwarder.untrackConn(clientConn)

	traffic.addConnection()
	trace := newTCPTrace(forwarder.options.Logger, route, clientConn.RemoteAddr(), traffic)
	dialContext, cancel := context.WithTimeout(context.Background(), forwarder.options.DialTimeout)
	defer cancel()

	targetConn, err := forwarder.dialTo.Dial(dialContext, NetworkTCP, route.TargetAddress)
	trace.markDialed()

	if err != nil {
		traffic.addDialFailure()
		trace.recordEnd(closeReasonDialFailed, err)
		trace.logEnd()

		return
	}

	if !forwarder.trackConn(targetConn) {
		trace.recordEnd(closeReasonForwarderClosed, nil)
		trace.logEnd()

		return
	}

	defer forwarder.untrackConn(targetConn)

	trace.logStart()

	var copyGroup sync.WaitGroup

	copyGroup.Add(2)

	go forwarder.copyAndHalfClose(&copyGroup, trace, traffic, directionFromPeer, targetConn, clientConn)
	go forwarder.copyAndHalfClose(&copyGroup, trace, traffic, directionFromTarget, clientConn, targetConn)

	copyGroup.Wait()
	trace.logEnd()
}

// copyAndHalfClose 把 source 的数据复制到 destination，结束后通知 destination 不再有数据；trace 非 nil 时统计字节、读写错误并记录结束原因。
func (forwarder *Forwarder) copyAndHalfClose(copyGroup *sync.WaitGroup, trace *tcpTrace, traffic *routeTraffic, direction trafficDirection, destination net.Conn, source net.Conn) {
	defer copyGroup.Done()

	if trace == nil {
		_, _ = io.Copy(destination, source)
	} else {
		isWriteError, err := trace.copyCounting(direction, destination, source)
		forwarder.countIOError(traffic, err, isWriteError)
		trace.recordEnd(forwarder.classifyCopyEnd(direction, err), err)
	}

	halfCloser, isHalfCloser := destination.(interface{ CloseWrite() error })

	if isHalfCloser {
		_ = halfCloser.CloseWrite()

		return
	}

	_ = destination.Close()
}

// classifyCopyEnd 按复制方向与错误判断连接结束原因，转发器已关闭时一律记为转发器关闭。
func (forwarder *Forwarder) classifyCopyEnd(direction trafficDirection, err error) string {
	if forwarder.isClosing() {
		return closeReasonForwarderClosed
	}

	if err == nil && direction == directionFromPeer {
		return closeReasonPeerEOF
	}

	if err == nil {
		return closeReasonTargetEOF
	}

	if isIdleTimeout(err) {
		return closeReasonTimeout
	}

	return closeReasonError
}

// countIOError 累计一次读或写错误，转发器关闭引起的错误与读超时不计入。
func (forwarder *Forwarder) countIOError(traffic *routeTraffic, err error, isWriteError bool) {
	if err == nil || forwarder.isClosing() || isIdleTimeout(err) {
		return
	}

	if isWriteError {
		traffic.addWriteError()

		return
	}

	traffic.addReadError()
}

// isClosing 判断 Close 是否已经开始。
func (forwarder *Forwarder) isClosing() bool {
	select {
	case <-forwarder.closeSignal:
		return true
	default:
		return false
	}
}

// udpSession 是一个客户端地址对应的上游连接，trace 在未设置 Logger 时为 nil。
type udpSession struct {
	upstream     net.Conn
	lastActiveAt atomic.Int64
	trace        *udpTrace
	traffic      *routeTraffic
}

// serveUDP 读取客户端数据报并按客户端地址分发到各自的上游连接。
// sessions 由本协程与回程协程共同读写，经 sessionMutex 同步。
func (forwarder *Forwarder) serveUDP(packetConn net.PacketConn, route Route, traffic *routeTraffic) {
	defer forwarder.waitGroup.Done()

	var sessionMutex sync.Mutex

	dialFailures := udpDialFailureLog{
		logger:   forwarder.options.Logger,
		route:    route,
		interval: forwarder.options.UDPSummaryInterval,
	}

	sessions := make(map[string]*udpSession)
	buffer := make([]byte, maxDatagramSize)

	for {
		size, clientAddr, err := packetConn.ReadFrom(buffer)

		if err != nil {
			forwarder.countIOError(traffic, err, false)

			return
		}

		clientKey := clientAddr.String()

		sessionMutex.Lock()
		session := sessions[clientKey]
		sessionMutex.Unlock()

		if session == nil {
			openedSession, err := forwarder.openUDPSession(route, clientAddr, traffic)

			if err != nil {
				traffic.addDialFailure()
				dialFailures.record(clientAddr, err)

				continue
			}

			if openedSession == nil {
				continue
			}

			session = openedSession

			sessionMutex.Lock()
			sessions[clientKey] = session
			sessionMutex.Unlock()

			removeSession := func() {
				sessionMutex.Lock()
				defer sessionMutex.Unlock()

				if sessions[clientKey] == session {
					delete(sessions, clientKey)
				}
			}

			forwarder.waitGroup.Add(1)

			go forwarder.relayUDPReplies(packetConn, clientAddr, session, removeSession)

			if session.trace != nil {
				forwarder.waitGroup.Add(1)

				go forwarder.summarizeUDPSession(session.trace)
			}
		}

		session.lastActiveAt.Store(time.Now().UnixNano())
		session.trace.addPacket(directionFromPeer, size)
		_, writeErr := session.upstream.Write(buffer[:size])
		forwarder.countIOError(traffic, writeErr, true)
	}
}

// openUDPSession 连接上游并创建会话，拨号失败返回错误，转发器已关闭时返回 nil 会话，两种情况都丢弃该数据报。
func (forwarder *Forwarder) openUDPSession(route Route, clientAddr net.Addr, traffic *routeTraffic) (*udpSession, error) {
	dialContext, cancel := context.WithTimeout(context.Background(), forwarder.options.DialTimeout)
	defer cancel()

	dialStartedAt := time.Now()
	upstream, err := forwarder.dialTo.Dial(dialContext, NetworkUDP, route.TargetAddress)

	if err != nil {
		return nil, err
	}

	configureUDPBuffers(upstream)

	if !forwarder.trackConn(upstream) {
		return nil, nil
	}

	traffic.addConnection()
	session := &udpSession{
		upstream: upstream,
		trace:    newUDPTrace(forwarder.options.Logger, route, clientAddr, time.Since(dialStartedAt), forwarder.options.UDPSummaryInterval, traffic),
		traffic:  traffic,
	}
	session.lastActiveAt.Store(time.Now().UnixNano())
	session.trace.logStart()

	return session, nil
}

// relayUDPReplies 把上游回包写回客户端，连续空闲超过阈值后回收会话。
func (forwarder *Forwarder) relayUDPReplies(packetConn net.PacketConn, clientAddr net.Addr, session *udpSession, removeSession func()) {
	defer forwarder.waitGroup.Done()
	defer forwarder.untrackConn(session.upstream)
	defer removeSession()

	buffer := make([]byte, maxDatagramSize)

	for {
		_ = session.upstream.SetReadDeadline(time.Now().Add(forwarder.options.UDPIdleTimeout))

		size, err := session.upstream.Read(buffer)

		if err == nil {
			session.lastActiveAt.Store(time.Now().UnixNano())
			// 读到回包即计数，写回之后再计数时客户端可能先收到数据而汇总还没包含这一包
			session.trace.addPacket(directionFromTarget, size)
			_, writeErr := packetConn.WriteTo(buffer[:size], clientAddr)
			forwarder.countIOError(session.traffic, writeErr, true)

			continue
		}

		if isIdleTimeout(err) {
			idleDuration := time.Since(time.Unix(0, session.lastActiveAt.Load()))

			if idleDuration < forwarder.options.UDPIdleTimeout {
				continue
			}

			session.trace.finish(closeReasonIdleTimeout, nil)

			return
		}

		if forwarder.isClosing() {
			session.trace.finish(closeReasonForwarderClosed, nil)

			return
		}

		session.traffic.addReadError()
		session.trace.finish(closeReasonError, err)

		return
	}
}

// isIdleTimeout 判断读取错误是否由读超时引起。
func isIdleTimeout(err error) bool {
	var netErr net.Error

	return errors.As(err, &netErr) && netErr.Timeout()
}

// udpBufferSetter 是可以调整收发缓冲的 UDP 套接字，本机 *net.UDPConn 满足它，tsnet 的 UDP 连接不满足。
type udpBufferSetter interface {
	SetReadBuffer(bytes int) error
	SetWriteBuffer(bytes int) error
}

// configureUDPBuffers 把套接字收发缓冲调到 udpSocketBufferSize，超过系统上限时降到 fallbackUDPSocketBufferSize，失败不影响转发。
func configureUDPBuffers(connection any) {
	setter, isSetter := connection.(udpBufferSetter)

	if !isSetter {
		return
	}

	if err := setter.SetReadBuffer(udpSocketBufferSize); err != nil {
		_ = setter.SetReadBuffer(fallbackUDPSocketBufferSize)
	}

	if err := setter.SetWriteBuffer(udpSocketBufferSize); err != nil {
		_ = setter.SetWriteBuffer(fallbackUDPSocketBufferSize)
	}
}
