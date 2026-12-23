// 记录端口转发每条 TCP 连接、每个 UDP 会话与每条路由流量汇总的诊断日志，只记录地址、耗时与流量统计
// 创建日期：2026-12-11
// 修改日期：2026-12-12

package ports

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// 连接与会话的结束原因，写入日志的 reason 字段。
const (
	closeReasonPeerEOF         = "peer_eof"
	closeReasonTargetEOF       = "target_eof"
	closeReasonDialFailed      = "dial_failed"
	closeReasonTimeout         = "timeout"
	closeReasonForwarderClosed = "forwarder_closed"
	closeReasonError           = "error"
	closeReasonIdleTimeout     = "idle_timeout"
)

// summaryReasonForwarderClosed 是转发器关闭时流量汇总的 reason 字段。
const summaryReasonForwarderClosed = "forwarder_closed"

// noFirstResponse 表示目标还没有返回任何字节，写入日志的 firstResponseMs 字段。
const noFirstResponse = -1

// tcpCopyBufferSize 是统计字节时单次复制的缓冲大小，与 io.Copy 的默认缓冲一致。
const tcpCopyBufferSize = 32 * 1024

// trafficDirection 是转发数据的方向。
type trafficDirection int

// 转发方向：监听侧对端发往目标，或目标发回监听侧对端。
const (
	directionFromPeer trafficDirection = iota
	directionFromTarget
)

// tcpTrace 统计一条 TCP 转发连接的耗时、字节数与结束原因，未设置 Logger 时为 nil，全部方法对 nil 无副作用。
type tcpTrace struct {
	logger      *slog.Logger
	route       Route
	traffic     *routeTraffic
	peerAddress string
	acceptedAt  time.Time
	dialedAt    time.Time

	bytesFromPeer      atomic.Int64
	bytesFromTarget    atomic.Int64
	firstResponseNanos atomic.Int64

	endMutex    sync.Mutex
	isEndSet    bool
	endReason   string
	endErr      error
	isEndLogged bool
}

// newTCPTrace 创建连接统计，logger 为 nil 时返回 nil。
func newTCPTrace(logger *slog.Logger, route Route, peerAddress net.Addr, traffic *routeTraffic) *tcpTrace {
	if logger == nil {
		return nil
	}

	trace := &tcpTrace{
		logger:      logger,
		route:       route,
		traffic:     traffic,
		peerAddress: formatAddress(peerAddress),
		acceptedAt:  time.Now(),
	}
	trace.firstResponseNanos.Store(noFirstResponse)

	return trace
}

// markDialed 记录拨号结束的时间，成功与失败都调用。
func (trace *tcpTrace) markDialed() {
	if trace == nil {
		return
	}

	trace.dialedAt = time.Now()
}

// logStart 记录连接建立：用途、监听侧对端地址、目标地址与拨号耗时。
func (trace *tcpTrace) logStart() {
	if trace == nil {
		return
	}

	trace.logger.Info("TCP 转发连接已建立",
		"purpose", trace.route.Purpose,
		"listen", trace.route.ListenAddress,
		"peer", trace.peerAddress,
		"target", trace.route.TargetAddress,
		"dialMs", trace.dialedAt.Sub(trace.acceptedAt).Milliseconds(),
	)
}

// copyCounting 把 source 的数据复制到 destination 并按方向累计字节，返回结束错误是否为写错误与该错误，读到 EOF 时错误为 nil。
func (trace *tcpTrace) copyCounting(direction trafficDirection, destination net.Conn, source net.Conn) (bool, error) {
	buffer := make([]byte, tcpCopyBufferSize)

	for {
		size, readErr := source.Read(buffer)

		if size > 0 {
			trace.addBytes(direction, size)

			if _, writeErr := destination.Write(buffer[:size]); writeErr != nil {
				return true, writeErr
			}
		}

		if errors.Is(readErr, io.EOF) {
			return false, nil
		}

		if readErr != nil {
			return false, readErr
		}
	}
}

// addBytes 按方向累计字节数，目标方向第一次有数据时记录首个响应字节的耗时。
func (trace *tcpTrace) addBytes(direction trafficDirection, size int) {
	trace.traffic.addTraffic(direction, size)

	if direction == directionFromPeer {
		trace.bytesFromPeer.Add(int64(size))

		return
	}

	trace.bytesFromTarget.Add(int64(size))
	trace.firstResponseNanos.CompareAndSwap(noFirstResponse, int64(time.Since(trace.dialedAt)))
}

// recordEnd 记录连接结束原因，只保留第一个结束方向的原因。
func (trace *tcpTrace) recordEnd(reason string, err error) {
	if trace == nil {
		return
	}

	trace.endMutex.Lock()
	defer trace.endMutex.Unlock()

	if trace.isEndSet {
		return
	}

	trace.isEndSet = true
	trace.endReason = reason
	trace.endErr = err
}

// logEnd 记录连接结束：两个方向字节数、首个响应字节耗时、持续时长与结束原因，同一连接只记录一次。
func (trace *tcpTrace) logEnd() {
	if trace == nil {
		return
	}

	trace.endMutex.Lock()

	if trace.isEndLogged {
		trace.endMutex.Unlock()

		return
	}

	trace.isEndLogged = true
	reason := trace.endReason
	endErr := trace.endErr
	trace.endMutex.Unlock()

	firstResponseMs := int64(noFirstResponse)
	firstResponseNanos := trace.firstResponseNanos.Load()

	if firstResponseNanos != noFirstResponse {
		firstResponseMs = time.Duration(firstResponseNanos).Milliseconds()
	}

	attributes := []any{
		"purpose", trace.route.Purpose,
		"listen", trace.route.ListenAddress,
		"peer", trace.peerAddress,
		"target", trace.route.TargetAddress,
		"reason", reason,
		"dialMs", trace.dialedAt.Sub(trace.acceptedAt).Milliseconds(),
		"bytesFromPeer", trace.bytesFromPeer.Load(),
		"bytesFromTarget", trace.bytesFromTarget.Load(),
		"firstResponseMs", firstResponseMs,
		"durationMs", time.Since(trace.acceptedAt).Milliseconds(),
	}

	if endErr != nil {
		attributes = append(attributes, "error", endErr.Error())
	}

	if reason == closeReasonDialFailed || reason == closeReasonError {
		trace.logger.Warn("TCP 转发连接已结束", attributes...)

		return
	}

	trace.logger.Info("TCP 转发连接已结束", attributes...)
}

// udpTrace 统计一个 UDP 会话两个方向的包数与字节数，未设置 Logger 时为 nil，全部方法对 nil 无副作用。
type udpTrace struct {
	logger          *slog.Logger
	route           Route
	traffic         *routeTraffic
	peerAddress     string
	openedAt        time.Time
	dialDuration    time.Duration
	summaryInterval time.Duration

	packetsFromPeer   atomic.Int64
	bytesFromPeer     atomic.Int64
	packetsFromTarget atomic.Int64
	bytesFromTarget   atomic.Int64

	// stopSummary 在会话回收时关闭，summaryDone 在汇总协程退出后关闭，保证回收日志写在最后一条汇总之后。
	stopSummary chan struct{}
	summaryDone chan struct{}
}

// udpTrafficCounts 是某一时刻 UDP 会话两个方向的累计包数与字节数。
type udpTrafficCounts struct {
	packetsFromPeer   int64
	bytesFromPeer     int64
	packetsFromTarget int64
	bytesFromTarget   int64
}

// newUDPTrace 创建会话统计，logger 为 nil 时返回 nil。
func newUDPTrace(logger *slog.Logger, route Route, peerAddress net.Addr, dialDuration time.Duration, summaryInterval time.Duration, traffic *routeTraffic) *udpTrace {
	if logger == nil {
		return nil
	}

	return &udpTrace{
		logger:          logger,
		route:           route,
		traffic:         traffic,
		peerAddress:     formatAddress(peerAddress),
		openedAt:        time.Now(),
		dialDuration:    dialDuration,
		summaryInterval: summaryInterval,
		stopSummary:     make(chan struct{}),
		summaryDone:     make(chan struct{}),
	}
}

// logStart 在会话首包到达时记录用途、监听侧对端地址、目标地址与拨号耗时。
func (trace *udpTrace) logStart() {
	if trace == nil {
		return
	}

	trace.logger.Info("UDP 转发会话已建立",
		"purpose", trace.route.Purpose,
		"listen", trace.route.ListenAddress,
		"peer", trace.peerAddress,
		"target", trace.route.TargetAddress,
		"dialMs", trace.dialDuration.Milliseconds(),
	)
}

// addPacket 按方向累计一个数据报。
func (trace *udpTrace) addPacket(direction trafficDirection, size int) {
	if trace == nil {
		return
	}

	trace.traffic.addTraffic(direction, size)

	if direction == directionFromPeer {
		trace.packetsFromPeer.Add(1)
		trace.bytesFromPeer.Add(int64(size))

		return
	}

	trace.packetsFromTarget.Add(1)
	trace.bytesFromTarget.Add(int64(size))
}

// loadCounts 读取当前累计的包数与字节数。
func (trace *udpTrace) loadCounts() udpTrafficCounts {
	return udpTrafficCounts{
		packetsFromPeer:   trace.packetsFromPeer.Load(),
		bytesFromPeer:     trace.bytesFromPeer.Load(),
		packetsFromTarget: trace.packetsFromTarget.Load(),
		bytesFromTarget:   trace.bytesFromTarget.Load(),
	}
}

// summarizeUDPSession 每隔 summaryInterval 记录一次本区间两个方向的包数与字节数，会话回收后退出。
func (forwarder *Forwarder) summarizeUDPSession(trace *udpTrace) {
	defer forwarder.waitGroup.Done()
	defer close(trace.summaryDone)

	ticker := time.NewTicker(trace.summaryInterval)
	defer ticker.Stop()

	previous := udpTrafficCounts{}

	for {
		select {
		case <-trace.stopSummary:
			return
		case <-ticker.C:
		}

		current := trace.loadCounts()

		trace.logger.Info("UDP 转发会话流量汇总",
			"purpose", trace.route.Purpose,
			"peer", trace.peerAddress,
			"target", trace.route.TargetAddress,
			"intervalMs", trace.summaryInterval.Milliseconds(),
			"packetsFromPeer", current.packetsFromPeer-previous.packetsFromPeer,
			"bytesFromPeer", current.bytesFromPeer-previous.bytesFromPeer,
			"packetsFromTarget", current.packetsFromTarget-previous.packetsFromTarget,
			"bytesFromTarget", current.bytesFromTarget-previous.bytesFromTarget,
		)

		previous = current
	}
}

// finish 停止汇总协程并记录会话回收：累计包数与字节数、持续时长与回收原因。
func (trace *udpTrace) finish(reason string, err error) {
	if trace == nil {
		return
	}

	close(trace.stopSummary)
	<-trace.summaryDone

	total := trace.loadCounts()
	attributes := []any{
		"purpose", trace.route.Purpose,
		"peer", trace.peerAddress,
		"target", trace.route.TargetAddress,
		"reason", reason,
		"packetsFromPeer", total.packetsFromPeer,
		"bytesFromPeer", total.bytesFromPeer,
		"packetsFromTarget", total.packetsFromTarget,
		"bytesFromTarget", total.bytesFromTarget,
		"durationMs", time.Since(trace.openedAt).Milliseconds(),
	}

	if err != nil {
		attributes = append(attributes, "error", err.Error())
	}

	trace.logger.Info("UDP 转发会话已回收", attributes...)
}

// udpDialFailureLog 限制一条 UDP 路由拨号失败日志的频率，每个间隔最多一行并附带期间被省略的次数。
type udpDialFailureLog struct {
	logger          *slog.Logger
	route           Route
	interval        time.Duration
	lastLoggedAt    time.Time
	suppressedCount int
}

// record 记录一次拨号失败，距上一行不足 interval 时只计数。
func (failureLog *udpDialFailureLog) record(peerAddress net.Addr, err error) {
	if failureLog.logger == nil {
		return
	}

	if !failureLog.lastLoggedAt.IsZero() && time.Since(failureLog.lastLoggedAt) < failureLog.interval {
		failureLog.suppressedCount++

		return
	}

	failureLog.logger.Warn("UDP 转发拨号失败",
		"purpose", failureLog.route.Purpose,
		"listen", failureLog.route.ListenAddress,
		"peer", formatAddress(peerAddress),
		"target", failureLog.route.TargetAddress,
		"reason", closeReasonDialFailed,
		"suppressedCount", failureLog.suppressedCount,
		"error", err.Error(),
	)

	failureLog.lastLoggedAt = time.Now()
	failureLog.suppressedCount = 0
}

// routeTraffic 累计一条路由的连接数、流量与读写错误数，未设置 Logger 时为 nil，全部方法对 nil 无副作用。
type routeTraffic struct {
	route Route

	connections       atomic.Int64
	dialFailures      atomic.Int64
	packetsFromPeer   atomic.Int64
	bytesFromPeer     atomic.Int64
	packetsFromTarget atomic.Int64
	bytesFromTarget   atomic.Int64
	readErrors        atomic.Int64
	writeErrors       atomic.Int64

	// reported 是上一次汇总时的累计值，只在 Forwarder.summaryMutex 下读写。
	reported routeTrafficCounts
}

// routeTrafficCounts 是某一时刻一条路由的累计计数；TCP 的包数是读取次数，汇总时不输出。
type routeTrafficCounts struct {
	connections       int64
	dialFailures      int64
	packetsFromPeer   int64
	bytesFromPeer     int64
	packetsFromTarget int64
	bytesFromTarget   int64
	readErrors        int64
	writeErrors       int64
}

// newRouteTraffic 创建路由流量统计，logger 为 nil 时返回 nil。
func newRouteTraffic(logger *slog.Logger, route Route) *routeTraffic {
	if logger == nil {
		return nil
	}

	return &routeTraffic{route: route}
}

// addConnection 累计一条 TCP 连接或一个 UDP 会话。
func (traffic *routeTraffic) addConnection() {
	if traffic == nil {
		return
	}

	traffic.connections.Add(1)
}

// addDialFailure 累计一次拨号目标失败。
func (traffic *routeTraffic) addDialFailure() {
	if traffic == nil {
		return
	}

	traffic.dialFailures.Add(1)
}

// addTraffic 按方向累计一次读取的包数与字节数。
func (traffic *routeTraffic) addTraffic(direction trafficDirection, size int) {
	if traffic == nil {
		return
	}

	if direction == directionFromPeer {
		traffic.packetsFromPeer.Add(1)
		traffic.bytesFromPeer.Add(int64(size))

		return
	}

	traffic.packetsFromTarget.Add(1)
	traffic.bytesFromTarget.Add(int64(size))
}

// addReadError 累计一次读错误。
func (traffic *routeTraffic) addReadError() {
	if traffic == nil {
		return
	}

	traffic.readErrors.Add(1)
}

// addWriteError 累计一次写错误。
func (traffic *routeTraffic) addWriteError() {
	if traffic == nil {
		return
	}

	traffic.writeErrors.Add(1)
}

// loadCounts 读取当前累计值。
func (traffic *routeTraffic) loadCounts() routeTrafficCounts {
	return routeTrafficCounts{
		connections:       traffic.connections.Load(),
		dialFailures:      traffic.dialFailures.Load(),
		packetsFromPeer:   traffic.packetsFromPeer.Load(),
		bytesFromPeer:     traffic.bytesFromPeer.Load(),
		packetsFromTarget: traffic.packetsFromTarget.Load(),
		bytesFromTarget:   traffic.bytesFromTarget.Load(),
		readErrors:        traffic.readErrors.Load(),
		writeErrors:       traffic.writeErrors.Load(),
	}
}

// subtract 返回 current 相对 previous 的增量。
func (current routeTrafficCounts) subtract(previous routeTrafficCounts) routeTrafficCounts {
	return routeTrafficCounts{
		connections:       current.connections - previous.connections,
		dialFailures:      current.dialFailures - previous.dialFailures,
		packetsFromPeer:   current.packetsFromPeer - previous.packetsFromPeer,
		bytesFromPeer:     current.bytesFromPeer - previous.bytesFromPeer,
		packetsFromTarget: current.packetsFromTarget - previous.packetsFromTarget,
		bytesFromTarget:   current.bytesFromTarget - previous.bytesFromTarget,
		readErrors:        current.readErrors - previous.readErrors,
		writeErrors:       current.writeErrors - previous.writeErrors,
	}
}

// buildGroup 把一条路由的增量组装为以用途命名的日志分组，UDP 才输出包数。
func (traffic *routeTraffic) buildGroup(delta routeTrafficCounts) slog.Attr {
	groupName := traffic.route.Purpose

	if groupName == "" {
		groupName = traffic.route.ListenAddress
	}

	attributes := []any{
		"connections", delta.connections,
		"dialFailures", delta.dialFailures,
	}

	if traffic.route.Network == NetworkUDP {
		attributes = append(attributes, "packetsFromPeer", delta.packetsFromPeer)
	}

	attributes = append(attributes, "bytesFromPeer", delta.bytesFromPeer)

	if traffic.route.Network == NetworkUDP {
		attributes = append(attributes, "packetsFromTarget", delta.packetsFromTarget)
	}

	attributes = append(attributes,
		"bytesFromTarget", delta.bytesFromTarget,
		"readErrors", delta.readErrors,
		"writeErrors", delta.writeErrors,
	)

	return slog.Group(groupName, attributes...)
}

// LogTrafficSummary 记录自上次汇总以来每条路由的连接数、流量与读写错误数，一个转发器一行，未设置 Logger 时不记录。
// 被控端在每次会话结束时调用，控制端随回环转发关闭由 Close 调用，有拨号失败或读写错误时记 WARN。
func (forwarder *Forwarder) LogTrafficSummary(reason string) {
	logger := forwarder.options.Logger

	if logger == nil || len(forwarder.traffic) == 0 {
		return
	}

	forwarder.summaryMutex.Lock()
	defer forwarder.summaryMutex.Unlock()

	attributes := []any{"reason", reason}
	hasFailure := false

	for _, traffic := range forwarder.traffic {
		current := traffic.loadCounts()
		delta := current.subtract(traffic.reported)
		traffic.reported = current
		attributes = append(attributes, traffic.buildGroup(delta))

		if delta.dialFailures > 0 || delta.readErrors > 0 || delta.writeErrors > 0 {
			hasFailure = true
		}
	}

	if hasFailure {
		logger.Warn("记录转发流量汇总", attributes...)

		return
	}

	logger.Info("记录转发流量汇总", attributes...)
}

// formatAddress 返回地址文本，地址为空时返回空串。
func formatAddress(address net.Addr) string {
	if address == nil {
		return ""
	}

	return address.String()
}
