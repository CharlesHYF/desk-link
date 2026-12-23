// 托盘图标切换与断开远程控制菜单的测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package presence

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
)

// fakeTrayView 记录托盘当前图标、提示与断开菜单可用性。
type fakeTrayView struct {
	handlers          TrayHandlers
	installCount      int
	icon              []byte
	tooltip           string
	isEndSessionAvail bool
}

func (view *fakeTrayView) Install(handlers TrayHandlers) {
	view.installCount++
	view.handlers = handlers
}

func (view *fakeTrayView) SetIcon(icon []byte) {
	view.icon = icon
}

func (view *fakeTrayView) SetTooltip(tooltip string) {
	view.tooltip = tooltip
}

func (view *fakeTrayView) SetEndSessionEnabled(isEnabled bool) {
	view.isEndSessionAvail = isEnabled
}

// fakeEnder 记录 EndActiveSession 的调用次数并返回预置错误。
type fakeEnder struct {
	callCount int
	err       error
}

func (ender *fakeEnder) EndActiveSession(context.Context) error {
	ender.callCount++

	return ender.err
}

var (
	testIdleIcon   = []byte("idle")
	testActiveIcon = []byte("active")
)

func newTestTray() (*Tray, *fakeTrayView, *fakeEnder) {
	view := &fakeTrayView{}
	ender := &fakeEnder{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tray := NewTray(view, ender, testIdleIcon, testActiveIcon, logger)

	return tray, view, ender
}

func TestTrayInstallShowsIdleIconWithEndSessionDisabled(t *testing.T) {
	tray, view, _ := newTestTray()

	tray.Install(TrayHandlers{})

	assert.Equal(t, 1, view.installCount)
	assert.Equal(t, testIdleIcon, view.icon)
	assert.False(t, view.isEndSessionAvail)
	assert.NotNil(t, view.handlers.EndSession)
}

func TestTraySwitchesIconWithSessionState(t *testing.T) {
	tray, view, _ := newTestTray()
	tray.Install(TrayHandlers{})

	tray.Apply(deskservice.ActiveSessionState{HasActiveSession: true, ClientName: "Alice", SessionID: "s1"})

	assert.Equal(t, testActiveIcon, view.icon)
	assert.True(t, view.isEndSessionAvail)
	assert.Contains(t, view.tooltip, "Alice")

	tray.Apply(deskservice.ActiveSessionState{})

	assert.Equal(t, testIdleIcon, view.icon)
	assert.False(t, view.isEndSessionAvail)
	assert.Equal(t, "DeskLink", view.tooltip)
}

func TestTrayTooltipWithoutClientNameShowsAppName(t *testing.T) {
	tray, view, _ := newTestTray()

	tray.Apply(deskservice.ActiveSessionState{HasActiveSession: true, SessionID: "s1"})

	assert.Equal(t, "DeskLink", view.tooltip)
}

func TestTrayEndSessionCallsEnderOnceWhenSessionActive(t *testing.T) {
	tray, _, ender := newTestTray()
	tray.Apply(deskservice.ActiveSessionState{HasActiveSession: true, SessionID: "s1"})

	tray.EndSession()

	assert.Equal(t, 1, ender.callCount)
}

func TestTrayEndSessionDoesNothingWithoutSession(t *testing.T) {
	tray, _, ender := newTestTray()

	tray.EndSession()

	assert.Zero(t, ender.callCount)
}

func TestTrayEndSessionDoesNothingAfterSessionEnded(t *testing.T) {
	tray, _, ender := newTestTray()
	tray.Apply(deskservice.ActiveSessionState{HasActiveSession: true, SessionID: "s1"})
	tray.Apply(deskservice.ActiveSessionState{})

	tray.EndSession()

	assert.Zero(t, ender.callCount)
}

func TestTrayEndSessionFailureDoesNotPanic(t *testing.T) {
	tray, _, ender := newTestTray()
	ender.err = errors.New("本机服务不可用")
	tray.Apply(deskservice.ActiveSessionState{HasActiveSession: true, SessionID: "s1"})

	require.NotPanics(t, tray.EndSession)
	assert.Equal(t, 1, ender.callCount)
}

func TestLoadTrayIconsReturnsDistinctPNGImages(t *testing.T) {
	idleIcon, activeIcon := LoadTrayIcons()

	pngSignature := []byte{0x89, 'P', 'N', 'G'}
	assert.Equal(t, pngSignature, idleIcon[:4])
	assert.Equal(t, pngSignature, activeIcon[:4])
	assert.NotEqual(t, idleIcon, activeIcon)
}
