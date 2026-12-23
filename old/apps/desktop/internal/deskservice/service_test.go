// DeskService 的测试替身与登录、退出、权限设置等方法的单元测试
// 创建日期：2026-12-06
// 修改日期：2026-12-12

package deskservice

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/connector"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// 编译期核验假连接服务完整实现 ConnectionServiceClient，接口新增方法时在此处报错。
var _ desklinkv1connect.ConnectionServiceClient = (*fakeConnection)(nil)

// testWait 是等待异步结果的上限，只在测试失败时才会耗尽。
const testWait = 2 * time.Second

// testPollInterval 是轮询异步结果的间隔。
const testPollInterval = 5 * time.Millisecond

// testDeviceID 是测试用的对端设备 ID。
const testDeviceID = "node-b"

// emittedEvent 是假推送器记录的一条事件。
type emittedEvent struct {
	name    string
	payload any
}

// fakeEmitter 记录全部推送的事件。
type fakeEmitter struct {
	mutex  sync.Mutex
	events []emittedEvent
}

func (fake *fakeEmitter) Emit(name string, payloads ...any) bool {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	var payload any

	if len(payloads) > 0 {
		payload = payloads[0]
	}

	fake.events = append(fake.events, emittedEvent{name: name, payload: payload})

	return false
}

// getEvents 返回全部事件的副本。
func (fake *fakeEmitter) getEvents() []emittedEvent {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]emittedEvent(nil), fake.events...)
}

// getNamed 返回指定名称的事件载荷，按推送顺序。
func (fake *fakeEmitter) getNamed(name string) []any {
	payloads := []any{}

	for _, event := range fake.getEvents() {
		if event.name == name {
			payloads = append(payloads, event.payload)
		}
	}

	return payloads
}

// getNames 返回全部事件名称，按推送顺序。
func (fake *fakeEmitter) getNames() []string {
	names := []string{}

	for _, event := range fake.getEvents() {
		names = append(names, event.name)
	}

	return names
}

// waitForCount 等待指定名称的事件至少出现 count 条。
func (fake *fakeEmitter) waitForCount(t *testing.T, name string, count int) {
	t.Helper()

	require.Eventually(t, func() bool {
		return len(fake.getNamed(name)) >= count
	}, testWait, testPollInterval, "等待事件 %s 出现 %d 条", name, count)
}

// fakeBrowser 记录打开过的地址。
type fakeBrowser struct {
	mutex sync.Mutex
	urls  []string
	err   error
}

func (fake *fakeBrowser) OpenURL(url string) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.urls = append(fake.urls, url)

	return fake.err
}

func (fake *fakeBrowser) getURLs() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]string(nil), fake.urls...)
}

// GetPeerHostInfo 返回空快照，桌面服务本阶段不经 ConnectionService 读取对端设备信息。
func (fake *fakeConnection) GetPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.GetPeerHostInfoRequest]) (*connect.Response[desklinkv1.GetPeerHostInfoResponse], error) {
	return connect.NewResponse(&desklinkv1.GetPeerHostInfoResponse{}), nil
}

// WatchPeerHostInfo 返回未实现错误，桌面服务本阶段不订阅对端设备信息。
func (fake *fakeConnection) WatchPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.WatchPeerHostInfoRequest]) (*connect.ServerStreamForClient[desklinkv1.WatchPeerHostInfoResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("测试替身未实现 WatchPeerHostInfo"))
}

// SwitchPeerDisplay 返回未实现错误，桌面服务本阶段不切换对端显示器。
func (fake *fakeConnection) SwitchPeerDisplay(ctx context.Context, request *connect.Request[desklinkv1.SwitchPeerDisplayRequest]) (*connect.Response[desklinkv1.SwitchPeerDisplayResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("测试替身未实现 SwitchPeerDisplay"))
}

// fakeStream 是可由测试推送消息的假节点状态流。
type fakeStream struct {
	ctx      context.Context
	messages chan *desklinkv1.WatchNodeStateResponse
	mutex    sync.Mutex
	current  *desklinkv1.WatchNodeStateResponse
	err      error
}

// newFakeStream 创建在 ctx 取消时结束的假流。
func newFakeStream(ctx context.Context) *fakeStream {
	return &fakeStream{
		ctx:      ctx,
		messages: make(chan *desklinkv1.WatchNodeStateResponse, 16),
	}
}

// attach 把流绑定到建流时的 ctx，与真实流一样在 ctx 取消时结束。
func (stream *fakeStream) attach(ctx context.Context) {
	stream.mutex.Lock()
	stream.ctx = ctx
	stream.mutex.Unlock()
}

func (stream *fakeStream) Receive() bool {
	stream.mutex.Lock()
	streamCtx := stream.ctx
	stream.mutex.Unlock()

	select {
	case message, isOpen := <-stream.messages:
		if !isOpen {
			return false
		}

		stream.mutex.Lock()
		stream.current = message
		stream.mutex.Unlock()

		return true
	case <-streamCtx.Done():
		stream.mutex.Lock()
		stream.err = streamCtx.Err()
		stream.mutex.Unlock()

		return false
	}
}

func (stream *fakeStream) Msg() *desklinkv1.WatchNodeStateResponse {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	return stream.current
}

func (stream *fakeStream) Err() error {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	return stream.err
}

func (stream *fakeStream) Close() error {
	return nil
}

// push 向流推送一条消息。
func (stream *fakeStream) push(message *desklinkv1.WatchNodeStateResponse) {
	stream.messages <- message
}

// finish 以 err 结束流，err 为 nil 表示正常结束。
func (stream *fakeStream) finish(err error) {
	stream.mutex.Lock()
	stream.err = err
	stream.mutex.Unlock()

	close(stream.messages)
}

// fakeLocal 是可编排的假 LocalService 客户端，未设置的函数返回成功。
type fakeLocal struct {
	mutex           sync.Mutex
	statusFunc      func(ctx context.Context) (*desklinkv1.GetLocalStatusResponse, error)
	listFunc        func(ctx context.Context) (*desklinkv1.ListPeerLinksResponse, error)
	loginFunc       func(ctx context.Context) error
	logoutFunc      func(ctx context.Context) error
	allowedFunc     func(ctx context.Context, isAllowed bool) error
	endSessionFunc  func(ctx context.Context) error
	watchFunc       func(ctx context.Context, callCount int) (NodeStateStream, error)
	statusCalls     int
	listCalls       int
	loginCalls      int
	logoutCalls     int
	endSessionCalls int
	watchCalls      int
	allowedValues   []bool
	privacyFunc     func(ctx context.Context, isEnabled bool) error
	privacyValues   []bool
}

func (fake *fakeLocal) GetLocalStatus(ctx context.Context, request *connect.Request[desklinkv1.GetLocalStatusRequest]) (*connect.Response[desklinkv1.GetLocalStatusResponse], error) {
	fake.mutex.Lock()
	fake.statusCalls++
	fake.mutex.Unlock()

	if fake.statusFunc == nil {
		return connect.NewResponse(&desklinkv1.GetLocalStatusResponse{}), nil
	}

	message, err := fake.statusFunc(ctx)

	if err != nil {
		return nil, err
	}

	return connect.NewResponse(message), nil
}

func (fake *fakeLocal) WatchNodeState(ctx context.Context, request *connect.Request[desklinkv1.WatchNodeStateRequest]) (NodeStateStream, error) {
	fake.mutex.Lock()
	fake.watchCalls++
	callCount := fake.watchCalls
	fake.mutex.Unlock()

	if fake.watchFunc == nil {
		return newFakeStream(ctx), nil
	}

	stream, err := fake.watchFunc(ctx, callCount)

	if fakeStreamValue, isFake := stream.(*fakeStream); isFake {
		fakeStreamValue.attach(ctx)
	}

	return stream, err
}

func (fake *fakeLocal) Login(ctx context.Context, request *connect.Request[desklinkv1.LoginRequest]) (*connect.Response[desklinkv1.LoginResponse], error) {
	fake.mutex.Lock()
	fake.loginCalls++
	fake.mutex.Unlock()

	if fake.loginFunc != nil {
		if err := fake.loginFunc(ctx); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.LoginResponse{}), nil
}

func (fake *fakeLocal) Logout(ctx context.Context, request *connect.Request[desklinkv1.LogoutRequest]) (*connect.Response[desklinkv1.LogoutResponse], error) {
	fake.mutex.Lock()
	fake.logoutCalls++
	fake.mutex.Unlock()

	if fake.logoutFunc != nil {
		if err := fake.logoutFunc(ctx); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.LogoutResponse{}), nil
}

func (fake *fakeLocal) SetRemoteControlAllowed(ctx context.Context, request *connect.Request[desklinkv1.SetRemoteControlAllowedRequest]) (*connect.Response[desklinkv1.SetRemoteControlAllowedResponse], error) {
	fake.mutex.Lock()
	fake.allowedValues = append(fake.allowedValues, request.Msg.GetIsAllowed())
	fake.mutex.Unlock()

	if fake.allowedFunc != nil {
		if err := fake.allowedFunc(ctx, request.Msg.GetIsAllowed()); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.SetRemoteControlAllowedResponse{}), nil
}

func (fake *fakeLocal) SetPrivacyModeEnabled(ctx context.Context, request *connect.Request[desklinkv1.SetPrivacyModeEnabledRequest]) (*connect.Response[desklinkv1.SetPrivacyModeEnabledResponse], error) {
	fake.mutex.Lock()
	fake.privacyValues = append(fake.privacyValues, request.Msg.GetIsEnabled())
	fake.mutex.Unlock()

	if fake.privacyFunc != nil {
		if err := fake.privacyFunc(ctx, request.Msg.GetIsEnabled()); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.SetPrivacyModeEnabledResponse{}), nil
}

func (fake *fakeLocal) EndActiveSession(ctx context.Context, request *connect.Request[desklinkv1.EndActiveSessionRequest]) (*connect.Response[desklinkv1.EndActiveSessionResponse], error) {
	fake.mutex.Lock()
	fake.endSessionCalls++
	fake.mutex.Unlock()

	if fake.endSessionFunc != nil {
		if err := fake.endSessionFunc(ctx); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.EndActiveSessionResponse{}), nil
}

func (fake *fakeLocal) ListPeerLinks(ctx context.Context, request *connect.Request[desklinkv1.ListPeerLinksRequest]) (*connect.Response[desklinkv1.ListPeerLinksResponse], error) {
	fake.mutex.Lock()
	fake.listCalls++
	fake.mutex.Unlock()

	if fake.listFunc == nil {
		return connect.NewResponse(&desklinkv1.ListPeerLinksResponse{}), nil
	}

	message, err := fake.listFunc(ctx)

	if err != nil {
		return nil, err
	}

	return connect.NewResponse(message), nil
}

func (fake *fakeLocal) getWatchCalls() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.watchCalls
}

// fixture 汇集一个 DeskService 及其全部假依赖。
type fixture struct {
	service        *DeskService
	emitter        *fakeEmitter
	browser        *fakeBrowser
	local          *fakeLocal
	connection     *fakeConnection
	runner         *fakeRunner
	transfer       *fakeTransfer
	dialogs        *fakeDialogs
	homeDir        string
	mutex          sync.Mutex
	discoveryReads int
	discoveryError error
	sleepDelays    []time.Duration
	runnerError    error
}

// newFixture 创建使用假依赖的 DeskService，GOOS 为 darwin，重连等待立即返回。
func newFixture(t *testing.T) *fixture {
	t.Helper()

	return newFixtureWithOptions(t, nil)
}

// newFixtureWithOptions 在默认假依赖之上允许测试调整 Options，例如注入剪贴板。
func newFixtureWithOptions(t *testing.T, adjust func(options *Options)) *fixture {
	t.Helper()

	fix := &fixture{
		emitter:    &fakeEmitter{},
		browser:    &fakeBrowser{},
		local:      &fakeLocal{},
		connection: &fakeConnection{},
		runner:     &fakeRunner{},
		transfer:   &fakeTransfer{},
		dialogs:    &fakeDialogs{},
		homeDir:    t.TempDir(),
	}

	options := Options{
		Emitter: fix.emitter,
		Browser: fix.browser,
		ReadDiscovery: func() (localapi.Discovery, error) {
			fix.mutex.Lock()
			defer fix.mutex.Unlock()

			fix.discoveryReads++

			if fix.discoveryError != nil {
				return localapi.Discovery{}, fix.discoveryError
			}

			return localapi.Discovery{Address: "127.0.0.1:1", Token: "token"}, nil
		},
		NewClients: func(discovery localapi.Discovery) Clients {
			return Clients{Local: fix.local, Connection: fix.connection, Transfer: fix.transfer}
		},
		NewRunner: func() (connector.MoonlightRunner, error) {
			fix.mutex.Lock()
			defer fix.mutex.Unlock()

			if fix.runnerError != nil {
				return nil, fix.runnerError
			}

			return fix.runner, nil
		},
		Sleep: func(ctx context.Context, delay time.Duration) bool {
			fix.mutex.Lock()
			fix.sleepDelays = append(fix.sleepDelays, delay)
			fix.mutex.Unlock()

			time.Sleep(time.Millisecond)

			return ctx.Err() == nil
		},
		GOOS:           "darwin",
		Dialogs:        fix.dialogs,
		ResolveHomeDir: func() (string, error) { return fix.homeDir, nil },
		ResolveDownloadsDir: func() (string, error) {
			return filepath.Join(fix.homeDir, "Downloads"), nil
		},
	}

	if adjust != nil {
		adjust(&options)
	}

	fix.service = NewDeskService(options)

	t.Cleanup(func() {
		_ = fix.service.ServiceShutdown()
	})

	return fix
}

// getDelays 返回已记录的重连等待时长。
func (fix *fixture) getDelays() []time.Duration {
	fix.mutex.Lock()
	defer fix.mutex.Unlock()

	return append([]time.Duration(nil), fix.sleepDelays...)
}

func TestStartLoginOpensFirstAuthURLOnce(t *testing.T) {
	fix := newFixture(t)
	stream := newFakeStream(context.Background())
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		return stream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_NEEDS_LOGIN})
	fix.emitter.waitForCount(t, EventNodeState, 1)
	assert.Empty(t, fix.browser.getURLs(), "StartLogin 之前的消息不打开浏览器")

	require.NoError(t, fix.service.StartLogin(context.Background()))

	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_NEEDS_LOGIN})
	fix.emitter.waitForCount(t, EventNodeState, 2)
	assert.Empty(t, fix.browser.getURLs(), "空 authUrl 不打开浏览器")

	stream.push(&desklinkv1.WatchNodeStateResponse{AuthUrl: "https://login.example/a"})
	stream.push(&desklinkv1.WatchNodeStateResponse{AuthUrl: "https://login.example/b"})
	fix.emitter.waitForCount(t, EventNodeState, 4)

	assert.Equal(t, []string{"https://login.example/a"}, fix.browser.getURLs())
	assert.Equal(t, 1, fix.local.loginCalls)
}

func TestOpenLoginPageReopensLatestURL(t *testing.T) {
	fix := newFixture(t)
	stream := newFakeStream(context.Background())
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		return stream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	stream.push(&desklinkv1.WatchNodeStateResponse{AuthUrl: "https://login.example/a"})
	stream.push(&desklinkv1.WatchNodeStateResponse{AuthUrl: "https://login.example/b"})
	fix.emitter.waitForCount(t, EventNodeState, 2)

	require.NoError(t, fix.service.OpenLoginPage())

	assert.Equal(t, []string{"https://login.example/b"}, fix.browser.getURLs())
}

func TestOpenLoginPageWithoutURLReturnsError(t *testing.T) {
	fix := newFixture(t)

	err := fix.service.OpenLoginPage()

	require.Error(t, err)
	assert.Equal(t, "还没有登录链接，请先点击登录 Tailscale", err.Error())
	assert.Empty(t, fix.browser.getURLs())
}

func TestOpenLoginPageReturnsBrowserError(t *testing.T) {
	fix := newFixture(t)
	fix.browser.err = errors.New("没有默认浏览器")
	stream := newFakeStream(context.Background())
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		return stream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	stream.push(&desklinkv1.WatchNodeStateResponse{AuthUrl: "https://login.example/a"})
	fix.emitter.waitForCount(t, EventNodeState, 1)

	assert.EqualError(t, fix.service.OpenLoginPage(), "没有默认浏览器")
}

func TestOpenLoginPageWithoutBrowserReturnsError(t *testing.T) {
	service := NewDeskService(Options{})
	service.lastAuthURL = "https://login.example/a"

	assert.Error(t, service.OpenLoginPage())
}

func TestStartLoginFailureDoesNotArmBrowser(t *testing.T) {
	fix := newFixture(t)
	fix.local.loginFunc = func(ctx context.Context) error {
		return connect.NewError(connect.CodeInternal, errors.New("登录失败"))
	}
	stream := newFakeStream(context.Background())
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		return stream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))
	require.Error(t, fix.service.StartLogin(context.Background()))

	stream.push(&desklinkv1.WatchNodeStateResponse{AuthUrl: "https://login.example/a"})
	fix.emitter.waitForCount(t, EventNodeState, 1)

	assert.Empty(t, fix.browser.getURLs())
}

func TestStartLoginWithoutServiceReturnsUnavailable(t *testing.T) {
	fix := newFixture(t)
	fix.discoveryError = errors.New("文件不存在")

	assert.Equal(t, ErrServiceUnavailable, fix.service.StartLogin(context.Background()))
}

func TestLogoutClearsLatestURL(t *testing.T) {
	fix := newFixture(t)
	fix.service.lastAuthURL = "https://login.example/a"

	require.NoError(t, fix.service.Logout(context.Background()))

	assert.Equal(t, 1, fix.local.logoutCalls)
	assert.Error(t, fix.service.OpenLoginPage())
}

func TestLogoutFailureKeepsLatestURL(t *testing.T) {
	fix := newFixture(t)
	fix.service.lastAuthURL = "https://login.example/a"
	fix.local.logoutFunc = func(ctx context.Context) error {
		return connect.NewError(connect.CodeInternal, errors.New("退出失败"))
	}

	require.Error(t, fix.service.Logout(context.Background()))

	assert.NoError(t, fix.service.OpenLoginPage())
}

func TestSetRemoteControlAllowedForwardsValue(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.SetRemoteControlAllowed(context.Background(), true))
	require.NoError(t, fix.service.SetRemoteControlAllowed(context.Background(), false))

	assert.Equal(t, []bool{true, false}, fix.local.allowedValues)
}

func TestSetRemoteControlAllowedReturnsError(t *testing.T) {
	fix := newFixture(t)
	fix.local.allowedFunc = func(ctx context.Context, isAllowed bool) error {
		return connect.NewError(connect.CodeInternal, errors.New("保存失败"))
	}

	assert.Error(t, fix.service.SetRemoteControlAllowed(context.Background(), true))
}

func TestSetPrivacyModeEnabledForwardsValue(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.SetPrivacyModeEnabled(context.Background(), true))
	require.NoError(t, fix.service.SetPrivacyModeEnabled(context.Background(), false))

	assert.Equal(t, []bool{true, false}, fix.local.privacyValues)
}

func TestSetPrivacyModeEnabledReturnsError(t *testing.T) {
	fix := newFixture(t)
	fix.local.privacyFunc = func(ctx context.Context, isEnabled bool) error {
		return connect.NewError(connect.CodeInternal, errors.New("保存失败"))
	}

	assert.Error(t, fix.service.SetPrivacyModeEnabled(context.Background(), true))
}

func TestGetLocalStatusReportsPrivacyMode(t *testing.T) {
	fix := newFixture(t)
	fix.local.statusFunc = func(ctx context.Context) (*desklinkv1.GetLocalStatusResponse, error) {
		return &desklinkv1.GetLocalStatusResponse{Node: &desklinkv1.NodeStatus{}, IsPrivacyModeEnabled: true}, nil
	}

	status, err := fix.service.GetLocalStatus(context.Background())
	require.NoError(t, err)

	assert.True(t, status.IsPrivacyModeEnabled)
}

func TestEndActiveSessionCallsLocalService(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.EndActiveSession(context.Background()))

	assert.Equal(t, 1, fix.local.endSessionCalls)
}

func TestEndActiveSessionTreatsNotFoundAsSuccess(t *testing.T) {
	fix := newFixture(t)
	fix.local.endSessionFunc = func(ctx context.Context) error {
		return connect.NewError(connect.CodeNotFound, errors.New("没有活动会话"))
	}

	assert.NoError(t, fix.service.EndActiveSession(context.Background()))
	assert.Equal(t, 1, fix.local.endSessionCalls)
}

func TestEndActiveSessionReturnsOtherErrorsUnchanged(t *testing.T) {
	fix := newFixture(t)
	backendErr := connect.NewError(connect.CodeInternal, errors.New("结束串流失败"))
	fix.local.endSessionFunc = func(ctx context.Context) error {
		return backendErr
	}

	err := fix.service.EndActiveSession(context.Background())

	require.Error(t, err)
	assert.Same(t, backendErr, err)
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
}
