// Dial 与 ListenPacket 方法的单元测试
// 创建日期：2026-12-05
// 修改日期：2026-12-05

package tailnet

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
)

// 编译期断言 *Node 满足 ports.Transport，签名变化时编译失败。
var _ ports.Transport = (*Node)(nil)

// 编译期断言真实 tsnet 后端实现拨号与监听 UDP 的可选接口。
var (
	_ dialBackend         = (*tsnetBackend)(nil)
	_ listenPacketBackend = (*tsnetBackend)(nil)
)

// transportBackend 在假后端基础上支持拨号与监听 UDP，网络操作落在本机回环地址并记录收到的参数。
type transportBackend struct {
	*fakeBackend

	dialErr         error
	listenPacketErr error
	dialNetwork     string
	dialAddress     string
	packetAddress   string
}

func (backend *transportBackend) Dial(_ context.Context, network, address string) (net.Conn, error) {
	backend.dialNetwork = network
	backend.dialAddress = address

	if backend.dialErr != nil {
		return nil, backend.dialErr
	}

	client, server := net.Pipe()

	_ = server.Close()

	return client, nil
}

func (backend *transportBackend) ListenPacket(network, address string) (net.PacketConn, error) {
	backend.packetAddress = address

	if backend.listenPacketErr != nil {
		return nil, backend.listenPacketErr
	}

	return net.ListenPacket(network, "127.0.0.1:0")
}

// newTransportNode 用传输后端创建节点，isStarted 为 true 时同时启动。
func newTransportNode(t *testing.T, backend *transportBackend, isStarted bool) *Node {
	t.Helper()

	node, err := NewNode(Config{Hostname: "work-mac", StateDir: t.TempDir()}, backend)
	require.NoError(t, err)

	if isStarted {
		require.NoError(t, node.Start(context.Background()))
	}

	return node
}

func TestDialAndListenPacketRequireStartedNode(t *testing.T) {
	node := newTransportNode(t, &transportBackend{fakeBackend: newFakeBackend()}, false)

	_, dialErr := node.Dial(context.Background(), "tcp", "100.64.0.2:47989")
	_, listenErr := node.ListenPacket("udp", ":47998")

	assert.ErrorIs(t, dialErr, ErrNotStarted)
	assert.ErrorIs(t, listenErr, ErrNotStarted)
}

func TestDialRejectsBackendWithoutDialSupport(t *testing.T) {
	node := newStartedNode(t, newFakeBackend())

	_, err := node.Dial(context.Background(), "tcp", "100.64.0.2:47989")

	assert.ErrorIs(t, err, ErrDialUnsupported)
}

func TestListenPacketRejectsBackendWithoutSupport(t *testing.T) {
	node := newStartedNode(t, newFakeBackend())

	_, err := node.ListenPacket("udp", ":47998")

	assert.ErrorIs(t, err, ErrListenUnsupported)
}

func TestDialPassesArgumentsToBackend(t *testing.T) {
	backend := &transportBackend{fakeBackend: newFakeBackend()}
	node := newTransportNode(t, backend, true)

	conn, err := node.Dial(context.Background(), "tcp", "100.64.0.2:47989")

	require.NoError(t, err)
	assert.NoError(t, conn.Close())
	assert.Equal(t, "tcp", backend.dialNetwork)
	assert.Equal(t, "100.64.0.2:47989", backend.dialAddress)
}

func TestDialWrapsBackendError(t *testing.T) {
	backend := &transportBackend{fakeBackend: newFakeBackend(), dialErr: errors.New("对端不可达")}
	node := newTransportNode(t, backend, true)

	_, err := node.Dial(context.Background(), "tcp", "100.64.0.2:47989")

	assert.ErrorIs(t, err, backend.dialErr)
}

func TestListenPacketReturnsBackendPacketConn(t *testing.T) {
	backend := &transportBackend{fakeBackend: newFakeBackend()}
	node := newTransportNode(t, backend, true)

	packetConn, err := node.ListenPacket("udp", ":47998")

	require.NoError(t, err)
	assert.NoError(t, packetConn.Close())
	assert.Equal(t, ":47998", backend.packetAddress)
}

func TestListenPacketWrapsBackendError(t *testing.T) {
	backend := &transportBackend{fakeBackend: newFakeBackend(), listenPacketErr: errors.New("端口被占用")}
	node := newTransportNode(t, backend, true)

	_, err := node.ListenPacket("udp", ":47998")

	assert.ErrorIs(t, err, backend.listenPacketErr)
}
