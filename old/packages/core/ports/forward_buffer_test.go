// 验证 UDP 转发调大本机套接字收发缓冲
// 创建日期：2026-12-10
// 修改日期：2026-12-10

package ports

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// bufferRecord 记录套接字收到的缓冲设置。
type bufferRecord struct {
	mutex       sync.Mutex
	readSizes   []int
	writeSizes  []int
	maxAccepted int
}

// recordingUDPConn 是记录缓冲设置的本机 UDP 连接，超过 maxAccepted 的设置返回错误，模拟系统上限。
type recordingUDPConn struct {
	*net.UDPConn
	record *bufferRecord
}

func (conn *recordingUDPConn) SetReadBuffer(bytes int) error {
	conn.record.mutex.Lock()
	conn.record.readSizes = append(conn.record.readSizes, bytes)
	conn.record.mutex.Unlock()

	if conn.record.maxAccepted > 0 && bytes > conn.record.maxAccepted {
		return errors.New("超过系统上限")
	}

	return conn.UDPConn.SetReadBuffer(bytes)
}

func (conn *recordingUDPConn) SetWriteBuffer(bytes int) error {
	conn.record.mutex.Lock()
	conn.record.writeSizes = append(conn.record.writeSizes, bytes)
	conn.record.mutex.Unlock()

	if conn.record.maxAccepted > 0 && bytes > conn.record.maxAccepted {
		return errors.New("超过系统上限")
	}

	return conn.UDPConn.SetWriteBuffer(bytes)
}

// recordingTransport 是拨号返回 recordingUDPConn 的本机 Transport。
type recordingTransport struct {
	LocalTransport
	record *bufferRecord
}

func (transport recordingTransport) Dial(ctx context.Context, network string, address string) (net.Conn, error) {
	conn, err := transport.LocalTransport.Dial(ctx, network, address)

	if err != nil {
		return nil, err
	}

	udpConn, isUDP := conn.(*net.UDPConn)

	if !isUDP {
		return conn, nil
	}

	return &recordingUDPConn{UDPConn: udpConn, record: transport.record}, nil
}

func TestForwardUDPEnlargesUpstreamSocketBuffers(t *testing.T) {
	portSet := findFreePortSet(t, testFirstBase)
	targetAddress := joinLoopback(portSet.UDP[1])
	listenAddress := joinLoopback(portSet.UDP[0])
	sources := make(chan string, 16)
	stopEcho := startUDPEchoServer(t, targetAddress, sources)
	defer stopEcho()

	record := &bufferRecord{}
	forwarder, err := StartForwarder(LocalTransport{}, recordingTransport{record: record}, []Route{
		{Network: NetworkUDP, ListenAddress: listenAddress, TargetAddress: targetAddress},
	}, ForwardOptions{})
	require.NoError(t, err)
	defer func() {
		_ = forwarder.Close()
	}()

	client := dialUDPClient(t, listenAddress)

	assert.Equal(t, "frame", exchangeDatagram(t, client, "frame"))

	record.mutex.Lock()
	defer record.mutex.Unlock()

	require.NotEmpty(t, record.readSizes, "Sunshine 发来的视频突发先进入上游套接字，必须调大接收缓冲")
	assert.Equal(t, udpSocketBufferSize, record.readSizes[0])
	require.NotEmpty(t, record.writeSizes)
	assert.Equal(t, udpSocketBufferSize, record.writeSizes[0])
}

func TestConfigureUDPBuffersFallsBackWhenAboveSystemLimit(t *testing.T) {
	udpConn, err := net.ListenUDP(NetworkUDP, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	defer func() {
		_ = udpConn.Close()
	}()

	record := &bufferRecord{maxAccepted: fallbackUDPSocketBufferSize}

	configureUDPBuffers(&recordingUDPConn{UDPConn: udpConn, record: record})

	assert.Equal(t, []int{udpSocketBufferSize, fallbackUDPSocketBufferSize}, record.readSizes)
	assert.Equal(t, []int{udpSocketBufferSize, fallbackUDPSocketBufferSize}, record.writeSizes)
}

func TestConfigureUDPBuffersIgnoresConnWithoutBufferControl(t *testing.T) {
	assert.NotPanics(t, func() {
		configureUDPBuffers(struct{}{})
	})
}
