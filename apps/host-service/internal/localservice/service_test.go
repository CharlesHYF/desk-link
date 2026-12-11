// LocalService 服务端实现的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-11

package localservice

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connectcode"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeNode 返回预设的节点状态并记录登录登出调用。
type fakeNode struct {
	status      tailnet.NodeStatus
	err         error
	events      chan tailnet.StateEvent
	loginCount  int
	logoutCount int
}

func (node *fakeNode) GetStatus(_ context.Context) (tailnet.NodeStatus, error) {
	return node.status, node.err
}

func (node *fakeNode) WatchState(_ context.Context) (<-chan tailnet.StateEvent, error) {
	if node.err != nil {
		return nil, node.err
	}

	return node.events, nil
}

func (node *fakeNode) Login(_ context.Context) error {
	node.loginCount++

	return node.err
}

func (node *fakeNode) Logout(_ context.Context) error {
	node.logoutCount++

	return node.err
}

// fakeLinks 返回固定的链路快照。
type fakeLinks struct {
	links []tailnet.PeerLink
}

func (source *fakeLinks) GetLinks() []tailnet.PeerLink {
	return source.links
}

// runningLinks 的快照取自节点运行前，GetRunningLinks 返回运行后重新读取的链路。
type runningLinks struct {
	stale   []tailnet.PeerLink
	running []tailnet.PeerLink
}

func (source *runningLinks) GetLinks() []tailnet.PeerLink {
	return source.stale
}

func (source *runningLinks) GetRunningLinks(_ context.Context) ([]tailnet.PeerLink, error) {
	return source.running, nil
}

// localEnv 是一个运行中的本地服务与它的依赖。
type localEnv struct {
	client   desklinkv1connect.LocalServiceClient
	node     *fakeNode
	provider *hostinfo.Provider
	sessions *session.Manager
}

func newLocalEnv(t *testing.T, links PeerLinkSource) *localEnv {
	t.Helper()

	env := &localEnv{
		node:     &fakeNode{events: make(chan tailnet.StateEvent, 4)},
		provider: hostinfo.NewProvider("work-mac"),
		sessions: session.NewManager(),
	}
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(New(env.node, env.provider, env.sessions, links)))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	env.client = desklinkv1connect.NewLocalServiceClient(http.DefaultClient, server.URL)

	return env
}

func requireConnectCode(t *testing.T, err error, code connect.Code) {
	t.Helper()

	require.Error(t, err)

	var connectErr *connect.Error

	require.True(t, errors.As(err, &connectErr))
	require.Equal(t, code, connectErr.Code())
}

func TestGetLocalStatusReportsNodeSwitchAndActiveSession(t *testing.T) {
	env := newLocalEnv(t, nil)
	env.node.status = tailnet.NodeStatus{
		State:            tailnet.LoginStateRunning,
		DeviceID:         "nodeself123",
		Hostname:         "work-mac",
		DNSName:          "work-mac.tail1.ts.net",
		TailscaleIPs:     []netip.Addr{netip.MustParseAddr("100.64.0.1")},
		AccountLoginName: "owner@example.com",
		TailnetName:      "example.com",
	}

	response, err := env.client.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	require.NoError(t, err)

	assert.Equal(t, desklinkv1.NodeState_NODE_STATE_RUNNING, response.Msg.GetNode().GetState())
	assert.Equal(t, "nodeself123", response.Msg.GetNode().GetDeviceId())
	assert.Equal(t, []string{"100.64.0.1"}, response.Msg.GetNode().GetTailscaleIps())
	assert.Equal(t, "owner@example.com", response.Msg.GetNode().GetAccountLoginName())
	assert.True(t, response.Msg.GetIsRemoteControlAllowed())
	assert.False(t, response.Msg.GetHasActiveSession())

	_, err = env.sessions.Open("client-1", "home-pc", "100.64.0.1")
	require.NoError(t, err)

	response, err = env.client.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	require.NoError(t, err)
	assert.True(t, response.Msg.GetHasActiveSession())
	assert.Equal(t, "home-pc", response.Msg.GetActiveClientName())
}

func TestEndActiveSessionDisconnectsCurrentSession(t *testing.T) {
	env := newLocalEnv(t, nil)
	opened, err := env.sessions.Open("client-1", "home-pc", "100.64.0.1")
	require.NoError(t, err)

	_, err = env.client.EndActiveSession(context.Background(), connect.NewRequest(&desklinkv1.EndActiveSessionRequest{}))
	require.NoError(t, err)

	_, isValid := env.sessions.ValidateToken(opened.Token)
	assert.False(t, isValid, "本机断开后会话令牌必须失效")

	_, hasActive := env.sessions.GetActive()
	assert.False(t, hasActive)

	_, err = env.sessions.Open("client-2", "other-pc", "100.64.0.2")
	assert.NoError(t, err, "本机断开后应允许新的会话")
}

func TestEndActiveSessionReportsNotFoundWithoutSession(t *testing.T) {
	env := newLocalEnv(t, nil)

	_, err := env.client.EndActiveSession(context.Background(), connect.NewRequest(&desklinkv1.EndActiveSessionRequest{}))

	requireConnectCode(t, err, connect.CodeNotFound)
}

func TestNodeErrorsMapToConnectCodes(t *testing.T) {
	env := newLocalEnv(t, nil)

	env.node.err = tailnet.ErrNotStarted
	_, err := env.client.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	requireConnectCode(t, err, connect.CodeUnavailable)

	env.node.err = errors.New("控制服务器不可达")
	_, err = env.client.Login(context.Background(), connect.NewRequest(&desklinkv1.LoginRequest{}))
	requireConnectCode(t, err, connect.CodeInternal)

	_, err = env.client.Logout(context.Background(), connect.NewRequest(&desklinkv1.LogoutRequest{}))
	requireConnectCode(t, err, connect.CodeInternal)
}

func TestLoginAndLogoutCallNode(t *testing.T) {
	env := newLocalEnv(t, nil)

	_, err := env.client.Login(context.Background(), connect.NewRequest(&desklinkv1.LoginRequest{}))
	require.NoError(t, err)

	_, err = env.client.Logout(context.Background(), connect.NewRequest(&desklinkv1.LogoutRequest{}))
	require.NoError(t, err)

	assert.Equal(t, 1, env.node.loginCount)
	assert.Equal(t, 1, env.node.logoutCount)
}

func TestSetRemoteControlAllowedUpdatesSwitch(t *testing.T) {
	env := newLocalEnv(t, nil)

	_, err := env.client.SetRemoteControlAllowed(context.Background(), connect.NewRequest(&desklinkv1.SetRemoteControlAllowedRequest{IsAllowed: false}))
	require.NoError(t, err)

	assert.False(t, env.provider.IsRemoteControlAllowed())
}

// failingSwitch 保存开关时总是失败。
type failingSwitch struct{}

func (failingSwitch) IsRemoteControlAllowed() bool {
	return true
}

func (failingSwitch) SetRemoteControlAllowed(_ bool) error {
	return errors.New("磁盘已满")
}

func TestSetRemoteControlAllowedReportsSaveFailure(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(New(&fakeNode{}, failingSwitch{}, session.NewManager(), nil)))

	server := httptest.NewServer(mux)
	defer server.Close()

	client := desklinkv1connect.NewLocalServiceClient(http.DefaultClient, server.URL)

	_, err := client.SetRemoteControlAllowed(context.Background(), connect.NewRequest(&desklinkv1.SetRemoteControlAllowedRequest{IsAllowed: false}))

	requireConnectCode(t, err, connect.CodeInternal)
}

func TestWatchNodeStateForwardsEvents(t *testing.T) {
	env := newLocalEnv(t, nil)
	env.node.events <- tailnet.StateEvent{State: tailnet.LoginStateNeedsLogin, AuthURL: "https://login.example.com/a"}
	env.node.events <- tailnet.StateEvent{IsLoginFinished: true, State: tailnet.LoginStateRunning}
	close(env.node.events)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	stream, err := env.client.WatchNodeState(ctx, connect.NewRequest(&desklinkv1.WatchNodeStateRequest{}))
	require.NoError(t, err)

	require.True(t, stream.Receive())
	assert.Equal(t, desklinkv1.NodeState_NODE_STATE_NEEDS_LOGIN, stream.Msg().GetState())
	assert.Equal(t, "https://login.example.com/a", stream.Msg().GetAuthUrl())

	require.True(t, stream.Receive())
	assert.True(t, stream.Msg().GetIsLoginFinished())

	assert.False(t, stream.Receive())
	assert.NoError(t, stream.Err())
}

func TestWatchNodeStateReportsNodeError(t *testing.T) {
	env := newLocalEnv(t, nil)
	env.node.err = tailnet.ErrNotStarted

	stream, err := env.client.WatchNodeState(context.Background(), connect.NewRequest(&desklinkv1.WatchNodeStateRequest{}))
	require.NoError(t, err)

	assert.False(t, stream.Receive())
	requireConnectCode(t, stream.Err(), connect.CodeUnavailable)
}

func TestListPeerLinksConvertsLinks(t *testing.T) {
	links := &fakeLinks{links: []tailnet.PeerLink{
		{
			DeviceID: "nodehome456",
			Name:     "home-pc",
			DNSName:  "home-pc.tail1.ts.net",
			LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindRelay, RegionName: "香港"},
			Latency:  86 * time.Millisecond,
		},
		{
			Name:     "office-pc",
			LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindUnknown},
		},
	}}
	env := newLocalEnv(t, links)

	response, err := env.client.ListPeerLinks(context.Background(), connect.NewRequest(&desklinkv1.ListPeerLinksRequest{}))
	require.NoError(t, err)

	require.Len(t, response.Msg.GetPeerLinks(), 2)
	assert.Equal(t, "nodehome456", response.Msg.GetPeerLinks()[0].GetDeviceId())
	assert.Empty(t, response.Msg.GetPeerLinks()[1].GetDeviceId())
	assert.Equal(t, desklinkv1.LinkKind_LINK_KIND_RELAY, response.Msg.GetPeerLinks()[0].GetKind())
	assert.Equal(t, "香港", response.Msg.GetPeerLinks()[0].GetRegionName())
	assert.EqualValues(t, 86, response.Msg.GetPeerLinks()[0].GetLatencyMs())
	assert.Equal(t, desklinkv1.LinkKind_LINK_KIND_UNSPECIFIED, response.Msg.GetPeerLinks()[1].GetKind())
}

func TestListPeerLinksUsesLinksReadAfterNodeRunning(t *testing.T) {
	links := &runningLinks{
		stale: []tailnet.PeerLink{},
		running: []tailnet.PeerLink{
			{
				DeviceID: "nodehome456",
				Name:     "home-pc",
			},
		},
	}
	env := newLocalEnv(t, links)

	response, err := env.client.ListPeerLinks(context.Background(), connect.NewRequest(&desklinkv1.ListPeerLinksRequest{}))

	require.NoError(t, err)
	require.Len(t, response.Msg.GetPeerLinks(), 1, "节点刚进入运行状态时不能返回运行前的空快照")
	assert.Equal(t, "home-pc", response.Msg.GetPeerLinks()[0].GetName())
}

func TestListPeerLinksIsEmptyWithoutMonitor(t *testing.T) {
	env := newLocalEnv(t, nil)

	response, err := env.client.ListPeerLinks(context.Background(), connect.NewRequest(&desklinkv1.ListPeerLinksRequest{}))

	require.NoError(t, err)
	assert.Empty(t, response.Msg.GetPeerLinks())
}

func TestConvertLoginStateCoversAllStates(t *testing.T) {
	assert.Equal(t, desklinkv1.NodeState_NODE_STATE_STARTING, convertLoginState(tailnet.LoginStateStarting))
	assert.Equal(t, desklinkv1.NodeState_NODE_STATE_NEEDS_MACHINE_AUTH, convertLoginState(tailnet.LoginStateNeedsMachineAuth))
	assert.Equal(t, desklinkv1.NodeState_NODE_STATE_STOPPED, convertLoginState(tailnet.LoginStateStopped))
	assert.Equal(t, desklinkv1.NodeState_NODE_STATE_UNSPECIFIED, convertLoginState(tailnet.LoginStateUnknown))
}

func TestConvertLinkKindCoversAllKinds(t *testing.T) {
	assert.Equal(t, desklinkv1.LinkKind_LINK_KIND_DIRECT, convertLinkKind(tailnet.LinkKindDirect))
	assert.Equal(t, desklinkv1.LinkKind_LINK_KIND_PEER_RELAY, convertLinkKind(tailnet.LinkKindPeerRelay))
	assert.Equal(t, desklinkv1.LinkKind_LINK_KIND_OFFLINE, convertLinkKind(tailnet.LinkKindOffline))
}

// newLocalEnvWithCodes 创建接入了真实连接码管理器的本地服务环境。
func newLocalEnvWithCodes(t *testing.T) (*localEnv, *connectcode.Manager) {
	t.Helper()

	codes, err := connectcode.NewManager(connectcode.Options{})
	require.NoError(t, err)

	env := &localEnv{
		node:     &fakeNode{events: make(chan tailnet.StateEvent, 4)},
		provider: hostinfo.NewProvider("work-mac"),
		sessions: session.NewManager(),
	}
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(New(env.node, env.provider, env.sessions, nil).WithConnectCodes(codes)))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	env.client = desklinkv1connect.NewLocalServiceClient(http.DefaultClient, server.URL)

	return env, codes
}

func TestEndActiveSessionRefreshesTemporaryCodeAndNotifiesStateChange(t *testing.T) {
	env, codes := newLocalEnvWithCodes(t)
	codeBefore := codes.GetInfo().TemporaryCode

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	events := codes.WatchRequests(ctx)

	_, err := env.sessions.Open("client-1", "home-pc", "100.64.0.1")
	require.NoError(t, err)

	_, err = env.client.EndActiveSession(context.Background(), connect.NewRequest(&desklinkv1.EndActiveSessionRequest{}))
	require.NoError(t, err)

	assert.NotEqual(t, codeBefore, codes.GetInfo().TemporaryCode, "本机断开后临时码必须刷新")

	select {
	case event := <-events:
		assert.True(t, event.IsStateChanged)
	case <-time.After(time.Second):
		t.Fatal("本机断开后没有收到 is_state_changed 通知")
	}
}

func TestEndActiveSessionWithoutSessionKeepsTemporaryCode(t *testing.T) {
	env, codes := newLocalEnvWithCodes(t)
	codeBefore := codes.GetInfo().TemporaryCode

	_, err := env.client.EndActiveSession(context.Background(), connect.NewRequest(&desklinkv1.EndActiveSessionRequest{}))

	requireConnectCode(t, err, connect.CodeNotFound)
	assert.Equal(t, codeBefore, codes.GetInfo().TemporaryCode)
}

func TestEndActiveSessionPassesHostLocalEndedReason(t *testing.T) {
	env := newLocalEnv(t, nil)
	reasons := make(chan session.EndReason, 1)
	env.sessions.SetEndHandler(func(ended session.Session) {
		reasons <- ended.EndReason
	})

	_, err := env.sessions.Open("client-1", "home-pc", "100.64.0.1")
	require.NoError(t, err)

	_, err = env.client.EndActiveSession(context.Background(), connect.NewRequest(&desklinkv1.EndActiveSessionRequest{}))
	require.NoError(t, err)

	assert.Equal(t, session.EndReasonHostLocalEnded, <-reasons)
}

func TestWatchActiveSessionPushesCurrentStateThenStartAndEnd(t *testing.T) {
	env := newLocalEnv(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stream, err := env.client.WatchActiveSession(ctx, connect.NewRequest(&desklinkv1.WatchActiveSessionRequest{}))
	require.NoError(t, err)

	require.True(t, stream.Receive())
	assert.False(t, stream.Msg().GetHasActiveSession(), "首条消息是当前状态：没有会话")

	opened, err := env.sessions.Open("client-1", "home-pc", "100.64.0.1")
	require.NoError(t, err)

	require.True(t, stream.Receive())
	assert.True(t, stream.Msg().GetHasActiveSession())
	assert.Equal(t, "home-pc", stream.Msg().GetClientName())
	assert.Equal(t, opened.ID, stream.Msg().GetSessionId())

	require.NoError(t, env.sessions.End(opened.ID))

	require.True(t, stream.Receive())
	assert.False(t, stream.Msg().GetHasActiveSession())
	assert.Empty(t, stream.Msg().GetSessionId())
}

func TestWatchActiveSessionFirstMessageReflectsExistingSession(t *testing.T) {
	env := newLocalEnv(t, nil)
	opened, err := env.sessions.Open("client-1", "home-pc", "100.64.0.1")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stream, err := env.client.WatchActiveSession(ctx, connect.NewRequest(&desklinkv1.WatchActiveSessionRequest{}))
	require.NoError(t, err)

	require.True(t, stream.Receive())
	assert.True(t, stream.Msg().GetHasActiveSession())
	assert.Equal(t, opened.ID, stream.Msg().GetSessionId())
}

func TestWatchActiveSessionPushesReplacedSession(t *testing.T) {
	env := newLocalEnv(t, nil)
	first, err := env.sessions.Open("client-1", "home-pc", "100.64.0.1")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stream, err := env.client.WatchActiveSession(ctx, connect.NewRequest(&desklinkv1.WatchActiveSessionRequest{}))
	require.NoError(t, err)
	require.True(t, stream.Receive())

	second, err := env.sessions.Open("client-1", "home-pc", "100.64.0.1")
	require.NoError(t, err)
	require.NotEqual(t, first.ID, second.ID)

	require.True(t, stream.Receive())
	assert.True(t, stream.Msg().GetHasActiveSession())
	assert.Equal(t, second.ID, stream.Msg().GetSessionId())
}
