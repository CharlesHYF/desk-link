// Node 生命周期、登录登出、状态读取与事件订阅的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package tailnet

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

func newTestNode(t *testing.T, backend *fakeBackend) *Node {
	t.Helper()

	node, err := NewNode(Config{Hostname: "work-mac", StateDir: t.TempDir()}, backend)
	require.NoError(t, err)

	return node
}

func newStartedNode(t *testing.T, backend *fakeBackend) *Node {
	t.Helper()

	node := newTestNode(t, backend)
	require.NoError(t, node.Start(context.Background()))

	return node
}

func TestNewNodeValidatesConfig(t *testing.T) {
	cases := []struct {
		name    string
		config  Config
		backend Backend
	}{
		{name: "设备名为空", config: Config{StateDir: "/tmp/state"}, backend: newFakeBackend()},
		{name: "设备名只有空白", config: Config{Hostname: "  ", StateDir: "/tmp/state"}, backend: newFakeBackend()},
		{name: "状态目录为空", config: Config{Hostname: "work-mac"}, backend: newFakeBackend()},
		{name: "后端为空", config: Config{Hostname: "work-mac", StateDir: "/tmp/state"}, backend: nil},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			node, err := NewNode(testCase.config, testCase.backend)

			assert.Nil(t, node)
			assert.ErrorIs(t, err, ErrInvalidConfig)
		})
	}
}

func TestStartAndStopLifecycle(t *testing.T) {
	backend := newFakeBackend()
	node := newTestNode(t, backend)

	require.NoError(t, node.Start(context.Background()))
	assert.Equal(t, 1, backend.startCount)
	assert.ErrorIs(t, node.Start(context.Background()), ErrAlreadyStarted)
	assert.Equal(t, 1, backend.startCount)

	require.NoError(t, node.Stop())
	require.NoError(t, node.Stop())
	assert.Equal(t, 1, backend.closeCount)
}

func TestStartFailureKeepsNodeStopped(t *testing.T) {
	backend := newFakeBackend()
	backend.startErr = errors.New("状态目录不可写")
	node := newTestNode(t, backend)

	err := node.Start(context.Background())

	require.ErrorIs(t, err, backend.startErr)
	assert.ErrorIs(t, node.Login(context.Background()), ErrNotStarted)
	require.NoError(t, node.Stop())
	assert.Equal(t, 0, backend.closeCount)
}

func TestStopReturnsCloseError(t *testing.T) {
	backend := newFakeBackend()
	backend.closeErr = errors.New("关闭失败")
	node := newStartedNode(t, backend)

	assert.ErrorIs(t, node.Stop(), backend.closeErr)
	assert.ErrorIs(t, node.Stop(), backend.closeErr)
	assert.Equal(t, 1, backend.closeCount)

}

func TestOperationsRequireStartedNode(t *testing.T) {
	node := newTestNode(t, newFakeBackend())
	ctx := context.Background()

	assert.ErrorIs(t, node.Login(ctx), ErrNotStarted)
	assert.ErrorIs(t, node.Logout(ctx), ErrNotStarted)

	_, watchErr := node.WatchState(ctx)
	assert.ErrorIs(t, watchErr, ErrNotStarted)

	_, statusErr := node.GetStatus(ctx)
	assert.ErrorIs(t, statusErr, ErrNotStarted)

	_, verifyErr := node.VerifySameAccount(ctx, "100.64.0.2:1234")
	assert.ErrorIs(t, verifyErr, ErrNotStarted)

	_, refreshErr := NewLinkMonitor(node, time.Second).Refresh(ctx)
	assert.ErrorIs(t, refreshErr, ErrNotStarted)

	_, findErr := node.FindPeer(ctx, "nPeer1CNTRL")
	assert.ErrorIs(t, findErr, ErrNotStarted)
}

func TestLoginAndLogoutDelegateToBackend(t *testing.T) {
	backend := newFakeBackend()
	node := newStartedNode(t, backend)
	ctx := context.Background()

	require.NoError(t, node.Login(ctx))
	require.NoError(t, node.Logout(ctx))

	assert.Equal(t, 1, backend.loginCount)
	assert.Equal(t, 1, backend.logoutCount)
}

func TestLoginAndLogoutWrapBackendErrors(t *testing.T) {
	backend := newFakeBackend()
	backend.loginErr = errors.New("控制服务器不可达")
	backend.logoutErr = errors.New("退出被拒绝")
	node := newStartedNode(t, backend)

	assert.ErrorIs(t, node.Login(context.Background()), backend.loginErr)
	assert.ErrorIs(t, node.Logout(context.Background()), backend.logoutErr)
}

func TestGetStatusWhenNeedsLogin(t *testing.T) {
	backend := newFakeBackend()
	backend.status = &ipnstate.Status{
		BackendState: "NeedsLogin",
		AuthURL:      "https://login.tailscale.com/a/abc",
	}
	node := newStartedNode(t, backend)

	status, err := node.GetStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, LoginStateNeedsLogin, status.State)
	assert.Equal(t, "https://login.tailscale.com/a/abc", status.AuthURL)
	assert.Empty(t, status.DeviceID)
	assert.Empty(t, status.AccountLoginName)
	assert.Empty(t, status.Hostname)
}

func TestGetStatusWhenRunning(t *testing.T) {
	backend := newFakeBackend()
	backend.status = &ipnstate.Status{
		BackendState: "Running",
		TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.1")},
		CurrentTailnet: &ipnstate.TailnetStatus{
			Name: "alice@example.com",
		},
		Self: &ipnstate.PeerStatus{
			ID:       "nSelf123CNTRL",
			HostName: "work-mac",
			DNSName:  "work-mac.tail1234.ts.net.",
			UserID:   7,
		},
		User: map[tailcfg.UserID]tailcfg.UserProfile{
			7: {ID: 7, LoginName: "alice@example.com"},
		},
	}
	node := newStartedNode(t, backend)

	status, err := node.GetStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, LoginStateRunning, status.State)
	assert.Equal(t, "nSelf123CNTRL", status.DeviceID)
	assert.Equal(t, "work-mac", status.Hostname)
	assert.Equal(t, "work-mac.tail1234.ts.net", status.DNSName)
	assert.Equal(t, "alice@example.com", status.AccountLoginName)
	assert.Equal(t, "alice@example.com", status.TailnetName)
	assert.Equal(t, []netip.Addr{netip.MustParseAddr("100.64.0.1")}, status.TailscaleIPs)
}

func TestGetStatusReturnsBackendError(t *testing.T) {
	backend := newFakeBackend()
	backend.statusErr = errors.New("LocalAPI 不可用")
	node := newStartedNode(t, backend)

	_, err := node.GetStatus(context.Background())

	assert.ErrorIs(t, err, backend.statusErr)
}

func TestWatchStateForwardsEventsInOrder(t *testing.T) {
	backend := newFakeBackend()
	node := newStartedNode(t, backend)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	events, err := node.WatchState(ctx)
	require.NoError(t, err)

	backend.stream.events <- StateEvent{State: LoginStateNeedsLogin}
	backend.stream.events <- StateEvent{AuthURL: "https://login.tailscale.com/a/abc"}
	backend.stream.events <- StateEvent{IsLoginFinished: true}
	backend.stream.events <- StateEvent{State: LoginStateRunning}

	assert.Equal(t, StateEvent{State: LoginStateNeedsLogin}, receiveEvent(t, events))
	assert.Equal(t, StateEvent{AuthURL: "https://login.tailscale.com/a/abc"}, receiveEvent(t, events))
	assert.Equal(t, StateEvent{IsLoginFinished: true}, receiveEvent(t, events))
	assert.Equal(t, StateEvent{State: LoginStateRunning}, receiveEvent(t, events))
}

func TestWatchStateClosesChannelWhenStreamEnds(t *testing.T) {
	backend := newFakeBackend()
	node := newStartedNode(t, backend)

	events, err := node.WatchState(context.Background())
	require.NoError(t, err)

	close(backend.stream.events)

	select {
	case _, isOpen := <-events:
		assert.False(t, isOpen)
	case <-time.After(2 * time.Second):
		t.Fatal("事件流结束后输出 channel 没有关闭")
	}
}

func TestWatchStateClosesChannelWhenContextCanceled(t *testing.T) {
	backend := newFakeBackend()
	node := newStartedNode(t, backend)
	ctx, cancel := context.WithCancel(context.Background())

	events, err := node.WatchState(ctx)
	require.NoError(t, err)

	backend.stream.events <- StateEvent{State: LoginStateRunning}
	require.Equal(t, StateEvent{State: LoginStateRunning}, receiveEvent(t, events))

	cancel()
	require.NoError(t, backend.stream.Close())

	select {
	case _, isOpen := <-events:
		assert.False(t, isOpen)
	case <-time.After(2 * time.Second):
		t.Fatal("取消 ctx 后输出 channel 没有关闭")
	}
}

func receiveEvent(t *testing.T, events <-chan StateEvent) StateEvent {
	t.Helper()

	select {
	case event, isOpen := <-events:
		require.True(t, isOpen, "事件 channel 意外关闭")

		return event
	case <-time.After(2 * time.Second):
		t.Fatal("2 秒内没有收到状态事件")
	}

	return StateEvent{}
}
