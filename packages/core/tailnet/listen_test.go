// Listen 方法的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// listeningBackend 在假后端基础上支持监听，监听落在本机回环地址。
type listeningBackend struct {
	*fakeBackend
}

func (backend *listeningBackend) Listen(network, address string) (net.Listener, error) {
	return net.Listen(network, "127.0.0.1:0")
}

func TestListenRequiresStartedNode(t *testing.T) {
	node, err := NewNode(Config{Hostname: "work-mac", StateDir: "/tmp/state"}, &listeningBackend{fakeBackend: &fakeBackend{}})
	require.NoError(t, err)

	_, err = node.Listen("tcp", ":47980")

	assert.ErrorIs(t, err, ErrNotStarted)
}

func TestListenRejectsBackendWithoutListenSupport(t *testing.T) {
	node, err := NewNode(Config{Hostname: "work-mac", StateDir: "/tmp/state"}, &fakeBackend{})
	require.NoError(t, err)
	require.NoError(t, node.Start(context.Background()))

	_, err = node.Listen("tcp", ":47980")

	assert.ErrorIs(t, err, ErrListenUnsupported)
}

func TestListenReturnsBackendListener(t *testing.T) {
	node, err := NewNode(Config{Hostname: "work-mac", StateDir: "/tmp/state"}, &listeningBackend{fakeBackend: &fakeBackend{}})
	require.NoError(t, err)
	require.NoError(t, node.Start(context.Background()))

	listener, err := node.Listen("tcp", ":47980")

	require.NoError(t, err)
	assert.NoError(t, listener.Close())
}
