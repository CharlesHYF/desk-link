// 转发测试共用的假网络与回显服务
// 创建日期：2026-12-04
// 修改日期：2026-12-05

package ports

import (
	"context"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// testFirstBase 是测试选取空闲端口组的起点，低于全部系统动态端口段并避开候选端口范围。
const testFirstBase = 20000

// fakeTailnet 是测试用 Transport：忽略主机部分，把所有监听与拨号落到 127.0.0.1 同端口，并记录地址。
type fakeTailnet struct {
	mutex           sync.Mutex
	listenAddresses []string
	dialAddresses   []string
}

func (fake *fakeTailnet) Listen(network string, address string) (net.Listener, error) {
	fake.recordListen(address)

	return net.Listen(network, loopbackAddress(address))
}

func (fake *fakeTailnet) ListenPacket(network string, address string) (net.PacketConn, error) {
	fake.recordListen(address)

	return net.ListenPacket(network, loopbackAddress(address))
}

func (fake *fakeTailnet) Dial(ctx context.Context, network string, address string) (net.Conn, error) {
	fake.mutex.Lock()
	fake.dialAddresses = append(fake.dialAddresses, address)
	fake.mutex.Unlock()

	var dialer net.Dialer

	return dialer.DialContext(ctx, network, loopbackAddress(address))
}

func (fake *fakeTailnet) recordListen(address string) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.listenAddresses = append(fake.listenAddresses, address)
}

func (fake *fakeTailnet) listened() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]string(nil), fake.listenAddresses...)
}

func (fake *fakeTailnet) dialed() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]string(nil), fake.dialAddresses...)
}

// loopbackAddress 把 host:port 改写为 127.0.0.1:port。
func loopbackAddress(address string) string {
	_, port, err := net.SplitHostPort(address)

	if err != nil {
		return address
	}

	return net.JoinHostPort(LoopbackHost, port)
}

// findFreePortSet 从 start 起每次加 100 找一组全部端口（含管理网页端口）空闲的端口组。
func findFreePortSet(t *testing.T, start int) PortSet {
	t.Helper()

	for base := start; base <= MaxBase-100; base += 100 {
		portSet, err := DerivePortSet(base)
		require.NoError(t, err)

		if IsForwardPortSetFree(portSet) && isLoopbackTCPPortFree(portSet.TCP[2]) {
			return portSet
		}
	}

	require.FailNow(t, "找不到空闲端口组")

	return PortSet{}
}

// startTCPEchoServer 在地址上启动回显服务，返回关闭函数。
func startTCPEchoServer(t *testing.T, address string) func() {
	t.Helper()

	listener, err := net.Listen(NetworkTCP, address)
	require.NoError(t, err)

	go func() {
		for {
			connection, err := listener.Accept()

			if err != nil {
				return
			}

			go func() {
				defer func() {
					_ = connection.Close()
				}()

				_, _ = io.Copy(connection, connection)
			}()
		}
	}()

	return func() {
		_ = listener.Close()
	}
}

// startUDPEchoServer 在地址上启动回显服务，每个数据报原样返回，并通过 sources 报告来源地址。
func startUDPEchoServer(t *testing.T, address string, sources chan<- string) func() {
	t.Helper()

	packetConn, err := net.ListenPacket(NetworkUDP, address)
	require.NoError(t, err)

	go func() {
		buffer := make([]byte, maxDatagramSize)

		for {
			size, source, err := packetConn.ReadFrom(buffer)

			if err != nil {
				return
			}

			if sources != nil {
				sources <- source.String()
			}

			_, _ = packetConn.WriteTo(buffer[:size], source)
		}
	}()

	return func() {
		_ = packetConn.Close()
	}
}

// joinLoopback 返回 127.0.0.1:port。
func joinLoopback(port int) string {
	return net.JoinHostPort(LoopbackHost, strconv.Itoa(port))
}

// dialTCPClient 创建连到转发地址的 TCP 客户端，测试结束时关闭。
func dialTCPClient(t *testing.T, address string) net.Conn {
	t.Helper()

	connection, err := net.Dial(NetworkTCP, address)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = connection.Close()
	})

	return connection
}

// exchangeStream 写入消息并读回同样长度的回复。
func exchangeStream(t *testing.T, connection net.Conn, message string) string {
	t.Helper()

	require.NoError(t, connection.SetDeadline(time.Now().Add(testIOTimeout)))
	_, err := connection.Write([]byte(message))
	require.NoError(t, err)

	reply := make([]byte, len(message))
	_, err = io.ReadFull(connection, reply)
	require.NoError(t, err)

	return string(reply)
}
