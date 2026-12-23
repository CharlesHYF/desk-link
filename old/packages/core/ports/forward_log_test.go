// 端口转发逐连接与逐会话诊断日志的单元测试
// 创建日期：2026-12-11
// 修改日期：2026-12-12

package ports

import (
	"context"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 转发日志的消息文本，测试按它查找记录。
const (
	tcpStartMessage    = "TCP 转发连接已建立"
	tcpEndMessage      = "TCP 转发连接已结束"
	udpStartMessage    = "UDP 转发会话已建立"
	udpSummaryMessage  = "UDP 转发会话流量汇总"
	udpRecycledMessage = "UDP 转发会话已回收"
)

// testLogWaitTimeout 是等待转发协程写出日志的上限。
const testLogWaitTimeout = 3 * time.Second

// capturedLog 是一条被测试捕获的日志记录。
type capturedLog struct {
	level      slog.Level
	message    string
	attributes map[string]any
}

// captureHandler 把日志记录保存在内存中供断言。
type captureHandler struct {
	mutex   sync.Mutex
	records []capturedLog
}

func (handler *captureHandler) Enabled(_ context.Context, _ slog.Level) bool {
	return true
}

func (handler *captureHandler) Handle(_ context.Context, record slog.Record) error {
	attributes := make(map[string]any)

	record.Attrs(func(attribute slog.Attr) bool {
		attributes[attribute.Key] = attribute.Value.Any()

		return true
	})

	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	handler.records = append(handler.records, capturedLog{
		level:      record.Level,
		message:    record.Message,
		attributes: attributes,
	})

	return nil
}

func (handler *captureHandler) WithAttrs(_ []slog.Attr) slog.Handler {
	return handler
}

func (handler *captureHandler) WithGroup(_ string) slog.Handler {
	return handler
}

// findLogs 返回消息等于 message 的全部记录。
func (handler *captureHandler) findLogs(message string) []capturedLog {
	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	matched := []capturedLog{}

	for _, record := range handler.records {
		if record.message == message {
			matched = append(matched, record)
		}
	}

	return matched
}

// countLogs 返回已捕获的记录总数。
func (handler *captureHandler) countLogs() int {
	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	return len(handler.records)
}

// waitForLog 等待消息等于 message 的第一条记录出现。
func (handler *captureHandler) waitForLog(t *testing.T, message string) capturedLog {
	t.Helper()

	require.Eventually(t, func() bool {
		return len(handler.findLogs(message)) > 0
	}, testLogWaitTimeout, 10*time.Millisecond, "等待日志 %s", message)

	return handler.findLogs(message)[0]
}

// newCaptureLogger 创建写入 captureHandler 的 Logger。
func newCaptureLogger() (*slog.Logger, *captureHandler) {
	handler := &captureHandler{}

	return slog.New(handler), handler
}

// startLoggedForwarder 用捕获日志的 Logger 启动单路由转发器，测试结束时关闭。
func startLoggedForwarder(t *testing.T, route Route, options ForwardOptions) (*Forwarder, *captureHandler) {
	t.Helper()

	logger, handler := newCaptureLogger()
	options.Logger = logger
	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{route}, options)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = forwarder.Close()
	})

	return forwarder, handler
}

// startTCPServer 在地址上启动 TCP 服务，每个连接交给 serve 处理并在返回后关闭。
func startTCPServer(t *testing.T, address string, serve func(connection net.Conn)) {
	t.Helper()

	listener, err := net.Listen(NetworkTCP, address)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = listener.Close()
	})

	go func() {
		for {
			connection, acceptErr := listener.Accept()

			if acceptErr != nil {
				return
			}

			go func() {
				defer func() {
					_ = connection.Close()
				}()

				serve(connection)
			}()
		}
	}()
}

// assertNoPayloadInLogs 校验全部日志字段都不含载荷文本。
func assertNoPayloadInLogs(t *testing.T, handler *captureHandler, payload string) {
	t.Helper()

	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	for _, record := range handler.records {
		assert.NotContains(t, record.message, payload)

		for key, value := range record.attributes {
			text, isText := value.(string)

			if isText {
				assert.NotContains(t, text, payload, "字段 %s 含载荷", key)
			}
		}
	}
}

func TestForwardTCPLogsRoundTrip(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.TCP[1])
	listenAddress := joinLoopback(portSet.TCP[0])
	stopEcho := startTCPEchoServer(t, targetAddress)
	defer stopEcho()

	_, handler := startLoggedForwarder(t, Route{
		Network:       NetworkTCP,
		ListenAddress: listenAddress,
		TargetAddress: targetAddress,
		Purpose:       PurposeHTTPS,
	}, ForwardOptions{})

	client := dialTCPClient(t, listenAddress)
	assert.Equal(t, "applist", exchangeStream(t, client, "applist"))
	require.NoError(t, client.Close())

	start := handler.waitForLog(t, tcpStartMessage)
	end := handler.waitForLog(t, tcpEndMessage)

	assert.Equal(t, slog.LevelInfo, start.level)
	assert.Equal(t, PurposeHTTPS, start.attributes["purpose"])
	assert.Equal(t, client.LocalAddr().String(), start.attributes["peer"])
	assert.Equal(t, targetAddress, start.attributes["target"])
	assert.GreaterOrEqual(t, start.attributes["dialMs"], int64(0))

	assert.Equal(t, closeReasonPeerEOF, end.attributes["reason"])
	assert.Equal(t, int64(len("applist")), end.attributes["bytesFromPeer"])
	assert.Equal(t, int64(len("applist")), end.attributes["bytesFromTarget"])
	assert.GreaterOrEqual(t, end.attributes["firstResponseMs"], int64(0))
	assert.GreaterOrEqual(t, end.attributes["durationMs"], int64(0))
	assert.NotContains(t, end.attributes, "error")
	assertNoPayloadInLogs(t, handler, "applist")
}

func TestForwardTCPLogsDialFailure(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	listenAddress := joinLoopback(portSet.TCP[0])
	unusedTarget := joinLoopback(portSet.TCP[1])

	_, handler := startLoggedForwarder(t, Route{
		Network:       NetworkTCP,
		ListenAddress: listenAddress,
		TargetAddress: unusedTarget,
		Purpose:       PurposeHTTP,
	}, ForwardOptions{})

	client := dialTCPClient(t, listenAddress)
	require.NoError(t, client.SetDeadline(time.Now().Add(testIOTimeout)))
	_, err := client.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)

	end := handler.waitForLog(t, tcpEndMessage)

	assert.Equal(t, slog.LevelWarn, end.level)
	assert.Equal(t, closeReasonDialFailed, end.attributes["reason"])
	assert.Equal(t, PurposeHTTP, end.attributes["purpose"])
	assert.Equal(t, unusedTarget, end.attributes["target"])
	assert.NotEmpty(t, end.attributes["error"])
	assert.Equal(t, int64(noFirstResponse), end.attributes["firstResponseMs"])
	assert.Empty(t, handler.findLogs(tcpStartMessage), "拨号失败不记录建立")
}

func TestForwardTCPLogsTargetClosedFirst(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.TCP[1])
	listenAddress := joinLoopback(portSet.TCP[0])
	startTCPServer(t, targetAddress, func(connection net.Conn) {
		_, _ = connection.Write([]byte("hi"))
	})

	_, handler := startLoggedForwarder(t, Route{
		Network:       NetworkTCP,
		ListenAddress: listenAddress,
		TargetAddress: targetAddress,
		Purpose:       PurposeRTSP,
	}, ForwardOptions{})

	client := dialTCPClient(t, listenAddress)
	require.NoError(t, client.SetDeadline(time.Now().Add(testIOTimeout)))
	reply, err := io.ReadAll(client)
	require.NoError(t, err)
	assert.Equal(t, "hi", string(reply))
	require.NoError(t, client.Close())

	end := handler.waitForLog(t, tcpEndMessage)

	assert.Equal(t, closeReasonTargetEOF, end.attributes["reason"])
	assert.Equal(t, int64(0), end.attributes["bytesFromPeer"])
	assert.Equal(t, int64(len("hi")), end.attributes["bytesFromTarget"])
	assert.GreaterOrEqual(t, end.attributes["firstResponseMs"], int64(0))
}

func TestForwardTCPLogsPeerClosedFirst(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.TCP[1])
	listenAddress := joinLoopback(portSet.TCP[0])
	startTCPServer(t, targetAddress, func(connection net.Conn) {
		_, _ = io.Copy(io.Discard, connection)
	})

	_, handler := startLoggedForwarder(t, Route{
		Network:       NetworkTCP,
		ListenAddress: listenAddress,
		TargetAddress: targetAddress,
		Purpose:       PurposeHTTPS,
	}, ForwardOptions{})

	client := dialTCPClient(t, listenAddress)
	handler.waitForLog(t, tcpStartMessage)
	require.NoError(t, client.Close())

	end := handler.waitForLog(t, tcpEndMessage)

	assert.Equal(t, closeReasonPeerEOF, end.attributes["reason"])
	assert.Equal(t, int64(0), end.attributes["bytesFromPeer"])
	assert.Equal(t, int64(0), end.attributes["bytesFromTarget"])
	assert.Equal(t, int64(noFirstResponse), end.attributes["firstResponseMs"], "目标没有返回字节")
}

func TestForwardTCPLogsForwarderClosed(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.TCP[1])
	listenAddress := joinLoopback(portSet.TCP[0])
	stopEcho := startTCPEchoServer(t, targetAddress)
	defer stopEcho()

	forwarder, handler := startLoggedForwarder(t, Route{
		Network:       NetworkTCP,
		ListenAddress: listenAddress,
		TargetAddress: targetAddress,
		Purpose:       PurposeHTTPS,
	}, ForwardOptions{})

	client := dialTCPClient(t, listenAddress)
	assert.Equal(t, "x", exchangeStream(t, client, "x"))

	require.NoError(t, forwarder.Close())

	end := handler.waitForLog(t, tcpEndMessage)

	assert.Equal(t, closeReasonForwarderClosed, end.attributes["reason"])
	assert.Equal(t, int64(1), end.attributes["bytesFromPeer"])
	assert.Equal(t, int64(1), end.attributes["bytesFromTarget"])
}

func TestForwardUDPLogsSummaryAndRecycle(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.UDP[1])
	listenAddress := joinLoopback(portSet.UDP[0])
	stopEcho := startUDPEchoServer(t, targetAddress, nil)
	defer stopEcho()

	_, handler := startLoggedForwarder(t, Route{
		Network:       NetworkUDP,
		ListenAddress: listenAddress,
		TargetAddress: targetAddress,
		Purpose:       PurposeVideo,
	}, ForwardOptions{
		UDPIdleTimeout:     400 * time.Millisecond,
		UDPSummaryInterval: 50 * time.Millisecond,
	})

	client := dialUDPClient(t, listenAddress)

	for range 3 {
		assert.Equal(t, "frame", exchangeDatagram(t, client, "frame"))
	}

	start := handler.waitForLog(t, udpStartMessage)
	recycled := handler.waitForLog(t, udpRecycledMessage)

	assert.Len(t, handler.findLogs(udpStartMessage), 1, "首包只记录一行")
	assert.Equal(t, PurposeVideo, start.attributes["purpose"])
	assert.Equal(t, client.LocalAddr().String(), start.attributes["peer"])
	assert.Equal(t, targetAddress, start.attributes["target"])

	summaries := handler.findLogs(udpSummaryMessage)
	require.NotEmpty(t, summaries)

	var summedPacketsFromPeer int64

	var summedPacketsFromTarget int64

	for _, summary := range summaries {
		summedPacketsFromPeer += summary.attributes["packetsFromPeer"].(int64)
		summedPacketsFromTarget += summary.attributes["packetsFromTarget"].(int64)
	}

	assert.Equal(t, int64(3), summedPacketsFromPeer)
	assert.Equal(t, int64(3), summedPacketsFromTarget)

	assert.Equal(t, closeReasonIdleTimeout, recycled.attributes["reason"])
	assert.Equal(t, int64(3), recycled.attributes["packetsFromPeer"])
	assert.Equal(t, int64(3*len("frame")), recycled.attributes["bytesFromPeer"])
	assert.Equal(t, int64(3), recycled.attributes["packetsFromTarget"])
	assert.Equal(t, int64(3*len("frame")), recycled.attributes["bytesFromTarget"])
	assertNoPayloadInLogs(t, handler, "frame")

	summaryCount := len(handler.findLogs(udpSummaryMessage))
	time.Sleep(150 * time.Millisecond)
	assert.Len(t, handler.findLogs(udpSummaryMessage), summaryCount, "回收后不再汇总")
}

func TestForwardUDPLogsForwarderClosed(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.UDP[1])
	listenAddress := joinLoopback(portSet.UDP[0])
	stopEcho := startUDPEchoServer(t, targetAddress, nil)
	defer stopEcho()

	forwarder, handler := startLoggedForwarder(t, Route{
		Network:       NetworkUDP,
		ListenAddress: listenAddress,
		TargetAddress: targetAddress,
		Purpose:       PurposeAudio,
	}, ForwardOptions{})

	client := dialUDPClient(t, listenAddress)
	assert.Equal(t, "pcm", exchangeDatagram(t, client, "pcm"))

	require.NoError(t, forwarder.Close())

	recycled := handler.waitForLog(t, udpRecycledMessage)

	assert.Equal(t, closeReasonForwarderClosed, recycled.attributes["reason"])
	assert.Equal(t, PurposeAudio, recycled.attributes["purpose"])
}

func TestForwardWithoutLoggerWritesNoLogs(t *testing.T) {
	defaultLogger, handler := newCaptureLogger()
	previousDefault := slog.Default()
	slog.SetDefault(defaultLogger)
	t.Cleanup(func() {
		slog.SetDefault(previousDefault)
	})

	portSet := findFreePortSet(t, testFirstBase)
	tcpTarget := joinLoopback(portSet.TCP[1])
	tcpListen := joinLoopback(portSet.TCP[0])
	unusedTarget := joinLoopback(portSet.TCP[2])
	udpTarget := joinLoopback(portSet.UDP[1])
	udpListen := joinLoopback(portSet.UDP[0])
	unreachableListen := joinLoopback(portSet.TCP[3])
	stopTCPEcho := startTCPEchoServer(t, tcpTarget)
	defer stopTCPEcho()
	stopUDPEcho := startUDPEchoServer(t, udpTarget, nil)
	defer stopUDPEcho()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkTCP, ListenAddress: tcpListen, TargetAddress: tcpTarget, Purpose: PurposeHTTPS},
		{Network: NetworkTCP, ListenAddress: unreachableListen, TargetAddress: unusedTarget, Purpose: PurposeHTTP},
		{Network: NetworkUDP, ListenAddress: udpListen, TargetAddress: udpTarget, Purpose: PurposeVideo},
	}, ForwardOptions{UDPSummaryInterval: 20 * time.Millisecond})
	require.NoError(t, err)

	tcpClient := dialTCPClient(t, tcpListen)
	assert.Equal(t, "ping", exchangeStream(t, tcpClient, "ping"))

	unreachableClient := dialTCPClient(t, unreachableListen)
	require.NoError(t, unreachableClient.SetDeadline(time.Now().Add(testIOTimeout)))
	_, err = unreachableClient.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)

	udpClient := dialUDPClient(t, udpListen)
	assert.Equal(t, "pong", exchangeDatagram(t, udpClient, "pong"))
	time.Sleep(80 * time.Millisecond)

	require.NoError(t, forwarder.Close())

	assert.Zero(t, handler.countLogs(), "未设置 Logger 时不写任何日志，也不写默认 Logger")
}

func TestUDPDialFailureLogLimitsFrequency(t *testing.T) {
	logger, handler := newCaptureLogger()
	failureLog := udpDialFailureLog{
		logger:   logger,
		route:    Route{Network: NetworkUDP, ListenAddress: "[::1]:41998", TargetAddress: "100.64.0.2:47998", Purpose: PurposeVideo},
		interval: time.Hour,
	}
	peerAddress := &net.UDPAddr{IP: net.IPv6loopback, Port: 50000}
	dialErr := &net.OpError{Op: "dial", Net: NetworkUDP, Err: io.ErrUnexpectedEOF}

	for range 5 {
		failureLog.record(peerAddress, dialErr)
	}

	failures := handler.findLogs("UDP 转发拨号失败")
	require.Len(t, failures, 1, "同一间隔内只记录一行")
	assert.Equal(t, slog.LevelWarn, failures[0].level)
	assert.Equal(t, closeReasonDialFailed, failures[0].attributes["reason"])
	assert.Equal(t, 4, failureLog.suppressedCount)
	assert.True(t, strings.Contains(failures[0].attributes["error"].(string), "unexpected EOF"))
}

// trafficSummaryMessage 是转发流量汇总日志的消息文本。
const trafficSummaryMessage = "记录转发流量汇总"

// getGroupValue 读取日志分组 group 中字段 key 的值，分组或字段不存在时返回 nil。
func getGroupValue(record capturedLog, group string, key string) any {
	groupAttributes, isGroup := record.attributes[group].([]slog.Attr)

	if !isGroup {
		return nil
	}

	for _, attribute := range groupAttributes {
		if attribute.Key == key {
			return attribute.Value.Any()
		}
	}

	return nil
}

func TestForwarderLogsTrafficSummaryOnClose(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	tcpTarget := joinLoopback(portSet.TCP[1])
	tcpListen := joinLoopback(portSet.TCP[0])
	udpTarget := joinLoopback(portSet.UDP[1])
	udpListen := joinLoopback(portSet.UDP[0])
	stopTCPEcho := startTCPEchoServer(t, tcpTarget)
	defer stopTCPEcho()
	stopUDPEcho := startUDPEchoServer(t, udpTarget, nil)
	defer stopUDPEcho()

	logger, handler := newCaptureLogger()
	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkTCP, ListenAddress: tcpListen, TargetAddress: tcpTarget, Purpose: PurposeHTTPS},
		{Network: NetworkUDP, ListenAddress: udpListen, TargetAddress: udpTarget, Purpose: PurposeVideo},
	}, ForwardOptions{Logger: logger})
	require.NoError(t, err)

	tcpClient := dialTCPClient(t, tcpListen)
	assert.Equal(t, "applist", exchangeStream(t, tcpClient, "applist"))
	require.NoError(t, tcpClient.Close())
	handler.waitForLog(t, tcpEndMessage)

	udpClient := dialUDPClient(t, udpListen)

	for range 3 {
		assert.Equal(t, "frame", exchangeDatagram(t, udpClient, "frame"))
	}

	require.NoError(t, forwarder.Close())

	summaries := handler.findLogs(trafficSummaryMessage)

	require.Len(t, summaries, 1, "关闭时只汇总一行")
	assert.Equal(t, slog.LevelInfo, summaries[0].level)
	assert.Equal(t, summaryReasonForwarderClosed, summaries[0].attributes["reason"])
	assert.Equal(t, int64(1), getGroupValue(summaries[0], PurposeHTTPS, "connections"))
	assert.Equal(t, int64(len("applist")), getGroupValue(summaries[0], PurposeHTTPS, "bytesFromPeer"))
	assert.Equal(t, int64(len("applist")), getGroupValue(summaries[0], PurposeHTTPS, "bytesFromTarget"))
	assert.Nil(t, getGroupValue(summaries[0], PurposeHTTPS, "packetsFromPeer"), "TCP 不输出包数")
	assert.Equal(t, int64(1), getGroupValue(summaries[0], PurposeVideo, "connections"))
	assert.Equal(t, int64(3), getGroupValue(summaries[0], PurposeVideo, "packetsFromPeer"))
	assert.Equal(t, int64(3), getGroupValue(summaries[0], PurposeVideo, "packetsFromTarget"))
	assert.Equal(t, int64(3*len("frame")), getGroupValue(summaries[0], PurposeVideo, "bytesFromTarget"))
	assert.Equal(t, int64(0), getGroupValue(summaries[0], PurposeVideo, "readErrors"), "关闭引起的错误不计入")
	assert.Equal(t, int64(0), getGroupValue(summaries[0], PurposeVideo, "writeErrors"))
}

func TestForwarderTrafficSummaryReportsDeltaSinceLastSummary(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.UDP[1])
	listenAddress := joinLoopback(portSet.UDP[0])
	stopEcho := startUDPEchoServer(t, targetAddress, nil)
	defer stopEcho()

	forwarder, handler := startLoggedForwarder(t, Route{
		Network:       NetworkUDP,
		ListenAddress: listenAddress,
		TargetAddress: targetAddress,
		Purpose:       PurposeAudio,
	}, ForwardOptions{})

	client := dialUDPClient(t, listenAddress)

	for range 2 {
		assert.Equal(t, "pcm", exchangeDatagram(t, client, "pcm"))
	}

	forwarder.LogTrafficSummary("session_end")
	assert.Equal(t, "pcm", exchangeDatagram(t, client, "pcm"))
	require.NoError(t, forwarder.Close())

	summaries := handler.findLogs(trafficSummaryMessage)

	require.Len(t, summaries, 2)
	assert.Equal(t, "session_end", summaries[0].attributes["reason"])
	assert.Equal(t, int64(2), getGroupValue(summaries[0], PurposeAudio, "packetsFromTarget"))
	assert.Equal(t, int64(1), getGroupValue(summaries[0], PurposeAudio, "connections"))
	assert.Equal(t, int64(1), getGroupValue(summaries[1], PurposeAudio, "packetsFromTarget"), "第二次只含上次汇总之后的增量")
	assert.Equal(t, int64(0), getGroupValue(summaries[1], PurposeAudio, "connections"))
}

func TestForwarderTrafficSummaryWarnsOnDialFailure(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	listenAddress := joinLoopback(portSet.TCP[0])

	forwarder, handler := startLoggedForwarder(t, Route{
		Network:       NetworkTCP,
		ListenAddress: listenAddress,
		TargetAddress: joinLoopback(portSet.TCP[1]),
		Purpose:       PurposeRTSP,
	}, ForwardOptions{})

	client := dialTCPClient(t, listenAddress)
	require.NoError(t, client.SetDeadline(time.Now().Add(testIOTimeout)))
	_, err := client.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
	handler.waitForLog(t, tcpEndMessage)

	require.NoError(t, forwarder.Close())

	summaries := handler.findLogs(trafficSummaryMessage)

	require.Len(t, summaries, 1)
	assert.Equal(t, slog.LevelWarn, summaries[0].level)
	assert.Equal(t, int64(1), getGroupValue(summaries[0], PurposeRTSP, "dialFailures"))
	assert.Equal(t, int64(1), getGroupValue(summaries[0], PurposeRTSP, "connections"))
}
