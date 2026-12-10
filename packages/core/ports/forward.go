// 在监听端点与目标端点之间转发 TCP 连接和 UDP 数据报
// 创建日期：2026-12-04
// 修改日期：2026-12-10

package ports

import (
	"context"
	"errors"
	"fmt"
	"io"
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
}

// ForwardOptions 是转发器的可调参数，零值取默认。
type ForwardOptions struct {
	DialTimeout    time.Duration
	UDPIdleTimeout time.Duration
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
}

// StartForwarder 在 listenOn 上监听全部路由并转发到 dialTo；任一路由监听失败时回滚已开的监听。
func StartForwarder(listenOn Transport, dialTo Transport, routes []Route, options ForwardOptions) (*Forwarder, error) {
	if options.DialTimeout <= 0 {
		options.DialTimeout = DefaultDialTimeout
	}

	if options.UDPIdleTimeout <= 0 {
		options.UDPIdleTimeout = DefaultUDPIdleTimeout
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

// Close 关闭全部监听与活动连接并等待转发协程退出，重复调用无副作用。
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

	return nil
}

// startRoute 按协议开启一条路由的监听与转发协程。
func (forwarder *Forwarder) startRoute(route Route) error {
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

		go forwarder.acceptTCP(listener, route.TargetAddress)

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

		go forwarder.serveUDP(packetConn, route.TargetAddress)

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
func (forwarder *Forwarder) acceptTCP(listener net.Listener, targetAddress string) {
	defer forwarder.waitGroup.Done()

	for {
		clientConn, err := listener.Accept()

		if err != nil {
			return
		}

		forwarder.waitGroup.Add(1)

		go forwarder.relayTCP(clientConn, targetAddress)
	}
}

// relayTCP 连接目标并双向复制数据，任一方向结束后半关闭对端写入。
func (forwarder *Forwarder) relayTCP(clientConn net.Conn, targetAddress string) {
	defer forwarder.waitGroup.Done()

	if !forwarder.trackConn(clientConn) {
		return
	}

	defer forwarder.untrackConn(clientConn)

	dialContext, cancel := context.WithTimeout(context.Background(), forwarder.options.DialTimeout)
	defer cancel()

	targetConn, err := forwarder.dialTo.Dial(dialContext, NetworkTCP, targetAddress)

	if err != nil {
		return
	}

	if !forwarder.trackConn(targetConn) {
		return
	}

	defer forwarder.untrackConn(targetConn)

	var copyGroup sync.WaitGroup

	copyGroup.Add(2)

	go copyAndHalfClose(&copyGroup, targetConn, clientConn)
	go copyAndHalfClose(&copyGroup, clientConn, targetConn)

	copyGroup.Wait()
}

// copyAndHalfClose 把 source 的数据复制到 destination，结束后通知 destination 不再有数据。
func copyAndHalfClose(copyGroup *sync.WaitGroup, destination net.Conn, source net.Conn) {
	defer copyGroup.Done()

	_, _ = io.Copy(destination, source)

	halfCloser, isHalfCloser := destination.(interface{ CloseWrite() error })

	if isHalfCloser {
		_ = halfCloser.CloseWrite()

		return
	}

	_ = destination.Close()
}

// udpSession 是一个客户端地址对应的上游连接。
type udpSession struct {
	upstream     net.Conn
	lastActiveAt atomic.Int64
}

// serveUDP 读取客户端数据报并按客户端地址分发到各自的上游连接。
// sessions 由本协程与回程协程共同读写，经 sessionMutex 同步。
func (forwarder *Forwarder) serveUDP(packetConn net.PacketConn, targetAddress string) {
	defer forwarder.waitGroup.Done()

	var sessionMutex sync.Mutex

	sessions := make(map[string]*udpSession)
	buffer := make([]byte, maxDatagramSize)

	for {
		size, clientAddr, err := packetConn.ReadFrom(buffer)

		if err != nil {
			return
		}

		clientKey := clientAddr.String()

		sessionMutex.Lock()
		session := sessions[clientKey]
		sessionMutex.Unlock()

		if session == nil {
			session = forwarder.openUDPSession(targetAddress)

			if session == nil {
				continue
			}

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
		}

		session.lastActiveAt.Store(time.Now().UnixNano())
		_, _ = session.upstream.Write(buffer[:size])
	}
}

// openUDPSession 连接上游并创建会话，失败时返回 nil 丢弃该数据报。
func (forwarder *Forwarder) openUDPSession(targetAddress string) *udpSession {
	dialContext, cancel := context.WithTimeout(context.Background(), forwarder.options.DialTimeout)
	defer cancel()

	upstream, err := forwarder.dialTo.Dial(dialContext, NetworkUDP, targetAddress)

	if err != nil {
		return nil
	}

	configureUDPBuffers(upstream)

	if !forwarder.trackConn(upstream) {
		return nil
	}

	session := &udpSession{upstream: upstream}
	session.lastActiveAt.Store(time.Now().UnixNano())

	return session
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
			_, _ = packetConn.WriteTo(buffer[:size], clientAddr)

			continue
		}

		if isIdleTimeout(err) {
			idleDuration := time.Since(time.Unix(0, session.lastActiveAt.Load()))

			if idleDuration < forwarder.options.UDPIdleTimeout {
				continue
			}
		}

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
