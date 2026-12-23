// 提示条窗口创建、关闭、位置保留与拒绝关闭的测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package presence

import (
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
)

// fakeBannerWindow 记录关闭次数，Close 时模拟 Wails 先走关闭判断，被拒绝则不关闭。
type fakeBannerWindow struct {
	spec      BannerWindowSpec
	positionX int
	positionY int
	guard     func() bool
	closeCall int
	isClosed  bool
}

func (window *fakeBannerWindow) GetPosition() (int, int) {
	return window.positionX, window.positionY
}

func (window *fakeBannerWindow) Close() {
	window.closeCall++

	if window.guard != nil && window.guard() {
		return
	}

	window.isClosed = true
}

func (window *fakeBannerWindow) SetCloseGuard(guard func() bool) {
	window.guard = guard
}

// requestClose 模拟用户或系统请求关闭窗口，返回是否真的关闭。
func (window *fakeBannerWindow) requestClose() bool {
	if window.guard != nil && window.guard() {
		return false
	}

	window.isClosed = true

	return true
}

// fakeBannerFactory 记录创建的窗口并返回预置的主显示器工作区。
type fakeBannerFactory struct {
	area    ScreenArea
	windows []*fakeBannerWindow
}

func (factory *fakeBannerFactory) GetPrimaryWorkArea() ScreenArea {
	return factory.area
}

func (factory *fakeBannerFactory) CreateBannerWindow(spec BannerWindowSpec) BannerWindow {
	window := &fakeBannerWindow{spec: spec, positionX: spec.X, positionY: spec.Y}
	factory.windows = append(factory.windows, window)

	return window
}

func newTestBanner() (*Banner, *fakeBannerFactory) {
	factory := &fakeBannerFactory{area: ScreenArea{X: 0, Y: 25, Width: 1920, Height: 1055}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return NewBanner(factory, logger), factory
}

func activeState(sessionID string) deskservice.ActiveSessionState {
	return deskservice.ActiveSessionState{HasActiveSession: true, ClientName: "Alice 的 MacBook", SessionID: sessionID}
}

func TestBannerCreatesWindowOnceWithRequiredSpec(t *testing.T) {
	banner, factory := newTestBanner()

	banner.Apply(activeState("session-1"))

	require.Len(t, factory.windows, 1)
	spec := factory.windows[0].spec
	assert.Equal(t, "/#/control-banner", spec.URL)
	assert.Equal(t, 360, spec.Width)
	assert.Equal(t, 44, spec.Height)
	assert.True(t, spec.IsAlwaysOnTop)
	assert.True(t, spec.IsFrameless)
	assert.True(t, spec.IsHiddenOnTaskbar)
}

func TestBannerFirstPositionIsTopCenterOfPrimaryScreen(t *testing.T) {
	banner, factory := newTestBanner()

	banner.Apply(activeState("session-1"))

	require.Len(t, factory.windows, 1)
	assert.Equal(t, (1920-360)/2, factory.windows[0].spec.X)
	assert.Equal(t, 25+8, factory.windows[0].spec.Y)
}

func TestBannerDuplicateStartEventDoesNotCreateAnotherWindow(t *testing.T) {
	banner, factory := newTestBanner()

	banner.Apply(activeState("session-1"))
	banner.Apply(activeState("session-1"))

	assert.Len(t, factory.windows, 1)
	assert.False(t, factory.windows[0].isClosed)
}

func TestBannerClosesWindowWhenSessionEnds(t *testing.T) {
	banner, factory := newTestBanner()

	banner.Apply(activeState("session-1"))
	banner.Apply(deskservice.ActiveSessionState{})

	require.Len(t, factory.windows, 1)
	assert.True(t, factory.windows[0].isClosed)
}

func TestBannerRejectsCloseRequestWhileSessionActive(t *testing.T) {
	banner, factory := newTestBanner()

	banner.Apply(activeState("session-1"))

	require.Len(t, factory.windows, 1)
	assert.False(t, factory.windows[0].requestClose())
	assert.False(t, factory.windows[0].isClosed)
}

func TestBannerEndWithoutWindowDoesNothing(t *testing.T) {
	banner, factory := newTestBanner()

	banner.Apply(deskservice.ActiveSessionState{})

	assert.Empty(t, factory.windows)
}

func TestBannerKeepsDraggedPositionForNextSession(t *testing.T) {
	banner, factory := newTestBanner()

	banner.Apply(activeState("session-1"))
	factory.windows[0].positionX = 100
	factory.windows[0].positionY = 200
	banner.Apply(deskservice.ActiveSessionState{})
	banner.Apply(activeState("session-2"))

	require.Len(t, factory.windows, 2)
	assert.Equal(t, 100, factory.windows[1].spec.X)
	assert.Equal(t, 200, factory.windows[1].spec.Y)
}

func TestBannerReplacesWindowWhenSessionChangesWithoutEndEvent(t *testing.T) {
	banner, factory := newTestBanner()

	banner.Apply(activeState("session-1"))
	factory.windows[0].positionX = 300
	factory.windows[0].positionY = 40
	banner.Apply(activeState("session-2"))

	require.Len(t, factory.windows, 2)
	assert.True(t, factory.windows[0].isClosed)
	assert.False(t, factory.windows[1].isClosed)
	assert.Equal(t, 300, factory.windows[1].spec.X)
	assert.Equal(t, 40, factory.windows[1].spec.Y)
}

func TestBannerFallsBackToOriginWhenScreenUnknown(t *testing.T) {
	banner, factory := newTestBanner()
	factory.area = ScreenArea{}

	banner.Apply(activeState("session-1"))

	require.Len(t, factory.windows, 1)
	assert.Equal(t, 0, factory.windows[0].spec.X)
	assert.Equal(t, 8, factory.windows[0].spec.Y)
}
