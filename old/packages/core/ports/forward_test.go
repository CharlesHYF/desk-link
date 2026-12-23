// 转发引擎的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package ports

import (
	"bytes"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testIOTimeout 是测试读写的截止时间，避免失败时挂起。
const testIOTimeout = 5 * time.Second

func TestForwardTCPEchoesPayload(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.TCP[1])
	listenAddress := joinLoopback(portSet.TCP[0])
	stopEcho := startTCPEchoServer(t, targetAddress)
	defer stopEcho()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkTCP, ListenAddress: listenAddress, TargetAddress: targetAddress},
	}, ForwardOptions{})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	connection, err := net.Dial(NetworkTCP, listenAddress)
	require.NoError(t, err)
	defer func() {
		_ = connection.Close()
	}()
	require.NoError(t, connection.SetDeadline(time.Now().Add(testIOTimeout)))

	payload := bytes.Repeat([]byte("desklink"), 128*1024)
	writeDone := make(chan error, 1)

	go func() {
		_, writeErr := connection.Write(payload)
		writeDone <- writeErr
	}()

	received := make([]byte, len(payload))
	_, err = io.ReadFull(connection, received)
	require.NoError(t, err)
	require.NoError(t, <-writeDone)
	assert.True(t, bytes.Equal(payload, received))
}

func TestForwardTCPHandlesConcurrentConnections(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.TCP[1])
	listenAddress := joinLoopback(portSet.TCP[0])
	stopEcho := startTCPEchoServer(t, targetAddress)
	defer stopEcho()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkTCP, ListenAddress: listenAddress, TargetAddress: targetAddress},
	}, ForwardOptions{})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	const connectionCount = 20

	var waitGroup sync.WaitGroup

	failures := make(chan string, connectionCount)

	for index := range connectionCount {
		waitGroup.Add(1)

		go func() {
			defer waitGroup.Done()

			connection, dialErr := net.Dial(NetworkTCP, listenAddress)

			if dialErr != nil {
				failures <- dialErr.Error()

				return
			}

			defer func() {
				_ = connection.Close()
			}()
			_ = connection.SetDeadline(time.Now().Add(testIOTimeout))

			message := bytes.Repeat([]byte{byte('a' + index)}, 1024)
			_, _ = connection.Write(message)
			reply := make([]byte, len(message))
			_, readErr := io.ReadFull(connection, reply)

			if readErr != nil || !bytes.Equal(message, reply) {
				failures <- "回显内容不一致"
			}
		}()
	}

	waitGroup.Wait()
	close(failures)

	for failure := range failures {
		assert.Fail(t, failure)
	}
}

func TestForwardTCPPropagatesHalfClose(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.TCP[1])
	listenAddress := joinLoopback(portSet.TCP[0])

	listener, err := net.Listen(NetworkTCP, targetAddress)
	require.NoError(t, err)
	defer func() {
		_ = listener.Close()
	}()

	// 目标服务读到 EOF 后才回复，验证客户端半关闭能传到目标
	go func() {
		connection, acceptErr := listener.Accept()

		if acceptErr != nil {
			return
		}

		defer func() {
			_ = connection.Close()
		}()

		received, _ := io.ReadAll(connection)
		_, _ = connection.Write(append([]byte("got:"), received...))
	}()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkTCP, ListenAddress: listenAddress, TargetAddress: targetAddress},
	}, ForwardOptions{})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	connection, err := net.Dial(NetworkTCP, listenAddress)
	require.NoError(t, err)
	defer func() {
		_ = connection.Close()
	}()
	require.NoError(t, connection.SetDeadline(time.Now().Add(testIOTimeout)))

	_, err = connection.Write([]byte("ping"))
	require.NoError(t, err)
	require.NoError(t, connection.(*net.TCPConn).CloseWrite())

	reply, err := io.ReadAll(connection)
	require.NoError(t, err)
	assert.Equal(t, "got:ping", string(reply))
}

func TestForwardTCPClosesClientWhenTargetUnreachable(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	listenAddress := joinLoopback(portSet.TCP[0])
	unusedTarget := joinLoopback(portSet.TCP[1])

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkTCP, ListenAddress: listenAddress, TargetAddress: unusedTarget},
	}, ForwardOptions{})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	connection, err := net.Dial(NetworkTCP, listenAddress)
	require.NoError(t, err)
	defer func() {
		_ = connection.Close()
	}()
	require.NoError(t, connection.SetDeadline(time.Now().Add(testIOTimeout)))

	_, err = connection.Read(make([]byte, 1))
	assert.ErrorIs(t, err, io.EOF)
}

func TestForwarderCloseStopsListeningAndDropsConnections(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.TCP[1])
	tcpAddress := joinLoopback(portSet.TCP[0])
	udpAddress := joinLoopback(portSet.UDP[0])
	stopEcho := startTCPEchoServer(t, targetAddress)
	defer stopEcho()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkTCP, ListenAddress: tcpAddress, TargetAddress: targetAddress},
		{Network: NetworkUDP, ListenAddress: udpAddress, TargetAddress: targetAddress},
	}, ForwardOptions{})
	require.NoError(t, err)

	connection, err := net.Dial(NetworkTCP, tcpAddress)
	require.NoError(t, err)
	defer func() {
		_ = connection.Close()
	}()
	require.NoError(t, connection.SetDeadline(time.Now().Add(testIOTimeout)))

	_, err = connection.Write([]byte("x"))
	require.NoError(t, err)
	_, err = io.ReadFull(connection, make([]byte, 1))
	require.NoError(t, err)

	require.NoError(t, forwarder.Close())
	require.NoError(t, forwarder.Close())

	_, err = connection.Read(make([]byte, 1))
	assert.Error(t, err)
	assert.True(t, isLoopbackTCPPortFree(portSet.TCP[0]))
	assert.True(t, isLoopbackUDPPortFree(portSet.UDP[0]))
}

func TestStartForwarderRollsBackWhenRouteFails(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	firstAddress := joinLoopback(portSet.TCP[0])
	busyAddress := joinLoopback(portSet.TCP[1])

	busyListener, err := net.Listen(NetworkTCP, busyAddress)
	require.NoError(t, err)
	defer func() {
		_ = busyListener.Close()
	}()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkTCP, ListenAddress: firstAddress, TargetAddress: busyAddress},
		{Network: NetworkTCP, ListenAddress: busyAddress, TargetAddress: firstAddress},
	}, ForwardOptions{})

	require.Error(t, err)
	assert.Nil(t, forwarder)
	assert.True(t, isLoopbackTCPPortFree(portSet.TCP[0]))
}

func TestStartForwarderRejectsUnknownNetwork(t *testing.T) {
	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: "sctp", ListenAddress: "127.0.0.1:0", TargetAddress: "127.0.0.1:1"},
	}, ForwardOptions{})

	require.Error(t, err)
	assert.Nil(t, forwarder)
}

func TestForwardUDPKeepsSessionPerClient(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.UDP[1])
	listenAddress := joinLoopback(portSet.UDP[0])
	sources := make(chan string, 16)
	stopEcho := startUDPEchoServer(t, targetAddress, sources)
	defer stopEcho()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkUDP, ListenAddress: listenAddress, TargetAddress: targetAddress},
	}, ForwardOptions{})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	firstClient := dialUDPClient(t, listenAddress)
	secondClient := dialUDPClient(t, listenAddress)

	assert.Equal(t, "from-first-1", exchangeDatagram(t, firstClient, "from-first-1"))
	assert.Equal(t, "from-second", exchangeDatagram(t, secondClient, "from-second"))
	assert.Equal(t, "from-first-2", exchangeDatagram(t, firstClient, "from-first-2"))

	firstSource := <-sources
	secondSource := <-sources
	thirdSource := <-sources

	assert.NotEqual(t, firstSource, secondSource)
	assert.Equal(t, firstSource, thirdSource)
}

func TestForwardUDPRecyclesIdleSession(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.UDP[1])
	listenAddress := joinLoopback(portSet.UDP[0])
	sources := make(chan string, 16)
	stopEcho := startUDPEchoServer(t, targetAddress, sources)
	defer stopEcho()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkUDP, ListenAddress: listenAddress, TargetAddress: targetAddress},
	}, ForwardOptions{UDPIdleTimeout: 100 * time.Millisecond})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	client := dialUDPClient(t, listenAddress)

	assert.Equal(t, "one", exchangeDatagram(t, client, "one"))
	firstSource := <-sources

	time.Sleep(400 * time.Millisecond)

	assert.Equal(t, "two", exchangeDatagram(t, client, "two"))
	secondSource := <-sources

	assert.NotEqual(t, firstSource, secondSource)
}

func TestForwardUDPKeepsActiveSessionBeyondIdleTimeout(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.UDP[1])
	listenAddress := joinLoopback(portSet.UDP[0])
	sources := make(chan string, 32)
	stopEcho := startUDPEchoServer(t, targetAddress, sources)
	defer stopEcho()

	forwarder, err := StartForwarder(LocalTransport{}, LocalTransport{}, []Route{
		{Network: NetworkUDP, ListenAddress: listenAddress, TargetAddress: targetAddress},
	}, ForwardOptions{UDPIdleTimeout: 200 * time.Millisecond})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	client := dialUDPClient(t, listenAddress)
	firstSource := ""

	for range 8 {
		assert.Equal(t, "tick", exchangeDatagram(t, client, "tick"))

		source := <-sources

		if firstSource == "" {
			firstSource = source
		}

		assert.Equal(t, firstSource, source)
		time.Sleep(60 * time.Millisecond)
	}
}

// dialUDPClient 创建连到转发地址的 UDP 客户端，测试结束时关闭。
func dialUDPClient(t *testing.T, address string) net.Conn {
	t.Helper()

	connection, err := net.Dial(NetworkUDP, address)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = connection.Close()
	})

	return connection
}

// exchangeDatagram 发送一个数据报并返回收到的回复内容。
func exchangeDatagram(t *testing.T, connection net.Conn, message string) string {
	t.Helper()

	require.NoError(t, connection.SetDeadline(time.Now().Add(testIOTimeout)))
	_, err := connection.Write([]byte(message))
	require.NoError(t, err)

	buffer := make([]byte, maxDatagramSize)
	size, err := connection.Read(buffer)
	require.NoError(t, err)

	return string(buffer[:size])
}
