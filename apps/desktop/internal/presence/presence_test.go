// Presence 装配与会话分发的测试
// 创建日期：2026-12-08
// 修改日期：2026-12-12

package presence

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/settings"
)

// fakeSessionSource 保存登记的监听方，测试通过 emit 模拟会话状态变化。
type fakeSessionSource struct {
	listeners []func(deskservice.ActiveSessionState)
}

func (source *fakeSessionSource) AddActiveSessionListener(listener func(deskservice.ActiveSessionState)) {
	source.listeners = append(source.listeners, listener)
}

func (source *fakeSessionSource) emit(state deskservice.ActiveSessionState) {
	for _, listener := range source.listeners {
		listener(state)
	}
}

type fakeConnectRequestSource struct {
	state    deskservice.ConnectRequestsResponse
	listener func()
}

func (source *fakeConnectRequestSource) AddConnectRequestListener(listener func()) {
	source.listener = listener
}

func (source *fakeConnectRequestSource) GetConnectRequests() deskservice.ConnectRequestsResponse {
	return source.state
}

// fakeSettingsSource 保存当前设置与变更监听方。
type fakeSettingsSource struct {
	current   settings.Settings
	listeners []func(settings.Settings)
}

func (source *fakeSettingsSource) Get() settings.Settings {
	return source.current
}

func (source *fakeSettingsSource) OnChange(listener func(settings.Settings)) {
	source.listeners = append(source.listeners, listener)
}

func (source *fakeSettingsSource) save(next settings.Settings) {
	source.current = next

	for _, listener := range source.listeners {
		listener(next)
	}
}

// presenceFixture 汇总一次 Presence 测试用到的全部假依赖。
type presenceFixture struct {
	sessions  *fakeSessionSource
	ender     *fakeEnder
	settings  *fakeSettingsSource
	banner    *fakeBannerFactory
	tray      *fakeTrayView
	window    *fakeMainWindow
	loginItem *recordingRegistrar
	quitCount int
}

func newPresenceFixture(t *testing.T, version string) (*Presence, *presenceFixture) {
	t.Helper()

	fixture := &presenceFixture{
		sessions:  &fakeSessionSource{},
		ender:     &fakeEnder{},
		settings:  &fakeSettingsSource{current: settings.Settings{IsCloseToTray: true}},
		banner:    &fakeBannerFactory{area: ScreenArea{Width: 1920, Height: 1080}},
		tray:      &fakeTrayView{},
		window:    &fakeMainWindow{},
		loginItem: &recordingRegistrar{},
	}

	presence, err := NewPresence(Options{
		Sessions:       fixture.sessions,
		Ender:          fixture.ender,
		Settings:       fixture.settings,
		BannerFactory:  fixture.banner,
		TrayView:       fixture.tray,
		MainWindow:     fixture.window,
		Quit:           func() { fixture.quitCount++ },
		LoginItem:      fixture.loginItem,
		ExecutablePath: testExecutablePath,
		Version:        version,
		Logger:         newDiscardLogger(),
	})
	require.NoError(t, err)

	return presence, fixture
}

func TestNewPresenceRejectsIncompleteOptions(t *testing.T) {
	_, err := NewPresence(Options{})

	assert.ErrorIs(t, err, ErrOptionsIncomplete)
}

func TestStartInstallsTrayAndRemovesLoginItemByDefault(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "1.0.0")

	presence.Start()

	assert.Equal(t, 1, fixture.tray.installCount)
	idleIcon, _ := LoadTrayIcons()
	assert.Equal(t, idleIcon, fixture.tray.icon)
	assert.NotNil(t, fixture.window.closeHandler)
	assert.NotNil(t, fixture.window.reopenHandler)
	assert.Empty(t, fixture.loginItem.paths, "开机自启默认关闭，不注册登录项")
	assert.Equal(t, 1, fixture.loginItem.unregisterCount)
	assert.Len(t, fixture.sessions.listeners, 1)
}

func TestStartRegistersLoginItemWhenLaunchAtLoginEnabled(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "1.0.0")
	fixture.settings.current.IsLaunchAtLogin = true

	presence.Start()

	assert.Equal(t, []string{testExecutablePath}, fixture.loginItem.paths)
	assert.Zero(t, fixture.loginItem.unregisterCount)
}

func TestStartSkipsLoginItemForDevBuild(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "0.0.0-dev")

	presence.Start()

	assert.Empty(t, fixture.loginItem.paths)
	assert.Zero(t, fixture.loginItem.unregisterCount)
}

func TestSessionStartAndEndDriveBannerAndTray(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "1.0.0")
	presence.Start()

	fixture.sessions.emit(deskservice.ActiveSessionState{HasActiveSession: true, ClientName: "Alice", SessionID: "s1"})

	require.Len(t, fixture.banner.windows, 1)
	assert.False(t, fixture.banner.windows[0].isClosed)
	assert.True(t, fixture.tray.isEndSessionAvail)

	fixture.sessions.emit(deskservice.ActiveSessionState{})

	assert.True(t, fixture.banner.windows[0].isClosed)
	assert.False(t, fixture.tray.isEndSessionAvail)
}

func TestSettingsChangeAfterStartAppliesToWindowClose(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "1.0.0")
	presence.Start()

	assert.True(t, fixture.window.closeHandler())
	assert.Equal(t, 1, fixture.window.hideCount)

	fixture.settings.save(settings.Settings{IsCloseToTray: false})

	assert.True(t, fixture.window.closeHandler())
	assert.Equal(t, 1, fixture.quitCount)
}

func TestReopenAndTrayOpenShowMainWindow(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "1.0.0")
	presence.Start()

	fixture.window.reopenHandler()
	fixture.tray.handlers.OpenMainWindow()

	assert.Equal(t, 2, fixture.window.showCount)
}

func TestTrayQuitQuitsEvenWhenCloseToTrayEnabled(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "1.0.0")
	isReadyToClose := false
	presence.window.canClose = func() bool { return isReadyToClose }
	presence.Start()

	fixture.tray.handlers.Quit()

	assert.Equal(t, 1, fixture.quitCount)
	assert.True(t, fixture.window.closeHandler())
	isReadyToClose = true
	assert.False(t, fixture.window.closeHandler())
}

func TestConnectRequestSchedulesWindowAttentionAndClearsOnResolution(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "1.0.0")
	source := &fakeConnectRequestSource{}
	windowUpdates := make(chan func(), 1)
	presence.options.ConnectRequests = source
	presence.options.ScheduleWindowUpdate = func(update func()) { windowUpdates <- update }
	presence.Start()

	require.True(t, fixture.window.closeHandler())
	require.Equal(t, 1, fixture.window.hideCount)
	source.state.Pending = &deskservice.ConnectRequestResponse{RequestID: "request-a"}
	source.listener()
	require.Empty(t, fixture.window.requestAttention)
	(<-windowUpdates)()

	source.listener()
	(<-windowUpdates)()
	require.Equal(t, []bool{true}, fixture.window.requestAttention)

	source.state.Pending = nil
	source.listener()
	(<-windowUpdates)()
	require.Equal(t, []bool{true, false}, fixture.window.requestAttention)
}

func TestConnectRequestQueuedWhileQuitDoesNotShowWindow(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "1.0.0")
	source := &fakeConnectRequestSource{}
	windowUpdates := make(chan func(), 1)
	presence.options.ConnectRequests = source
	presence.options.ScheduleWindowUpdate = func(update func()) { windowUpdates <- update }
	presence.Start()

	source.state.Pending = &deskservice.ConnectRequestResponse{RequestID: "request-a"}
	source.listener()
	fixture.tray.handlers.Quit()
	(<-windowUpdates)()

	require.Equal(t, 1, fixture.quitCount)
	require.Empty(t, fixture.window.requestAttention)
}

func TestNativeQuitBlocksQueuedRequestAndWindowReopen(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "1.0.0")
	source := &fakeConnectRequestSource{}
	windowUpdates := make(chan func(), 1)
	canRestore := true
	openCount := 0
	presence.window.canShow = func() bool { return canRestore }
	presence.options.Open = func() { openCount++ }
	presence.options.ConnectRequests = source
	presence.options.ScheduleWindowUpdate = func(update func()) { windowUpdates <- update }
	presence.Start()

	source.state.Pending = &deskservice.ConnectRequestResponse{RequestID: "visible-request"}
	source.listener()
	(<-windowUpdates)()
	require.Equal(t, []bool{true}, fixture.window.requestAttention)

	source.state.Pending = &deskservice.ConnectRequestResponse{RequestID: "queued-request"}
	source.listener()
	canRestore = false
	(<-windowUpdates)()
	fixture.window.reopenHandler()
	fixture.tray.handlers.OpenMainWindow()
	require.True(t, fixture.window.closeHandler())
	require.Equal(t, []bool{true}, fixture.window.requestAttention)
	require.Zero(t, fixture.window.showCount)
	require.Zero(t, fixture.window.hideCount)
	require.Zero(t, openCount)

	source.state.Pending = nil
	source.listener()
	(<-windowUpdates)()
	require.Equal(t, []bool{true, false}, fixture.window.requestAttention)
}

func TestConnectRequestResolvedBeforeQueuedUpdateDoesNotShowWindow(t *testing.T) {
	presence, fixture := newPresenceFixture(t, "1.0.0")
	source := &fakeConnectRequestSource{}
	windowUpdates := make(chan func(), 1)
	presence.options.ConnectRequests = source
	presence.options.ScheduleWindowUpdate = func(update func()) { windowUpdates <- update }
	presence.Start()

	source.state.Pending = &deskservice.ConnectRequestResponse{RequestID: "request-a"}
	source.listener()
	source.state.Pending = nil
	(<-windowUpdates)()

	require.Empty(t, fixture.window.requestAttention)
}
