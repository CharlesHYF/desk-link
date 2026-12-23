// 主窗口关闭到托盘、退出与后台启动显示判断的测试
// 创建日期：2026-12-08
// 修改日期：2026-12-12

package presence

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/settings"
)

// fakeMainWindow 记录显示与隐藏次数并保存登记的处理函数。
type fakeMainWindow struct {
	showCount        int
	hideCount        int
	closeHandler     func() bool
	reopenHandler    func()
	requestAttention []bool
}

func (window *fakeMainWindow) Show() {
	window.showCount++
}

func (window *fakeMainWindow) SetConnectRequestAttention(isPending bool) {
	window.requestAttention = append(window.requestAttention, isPending)
}

func (window *fakeMainWindow) Hide() {
	window.hideCount++
}

func (window *fakeMainWindow) SetCloseHandler(handler func() bool) {
	window.closeHandler = handler
}

func (window *fakeMainWindow) SetReopenHandler(handler func()) {
	window.reopenHandler = handler
}

func newTestLifecycle(isCloseToTray bool) (*WindowLifecycle, *fakeMainWindow, *int) {
	window := &fakeMainWindow{}
	quitCount := 0
	lifecycle := NewWindowLifecycle(window, func() { quitCount++ }, settings.Settings{IsCloseToTray: isCloseToTray})

	return lifecycle, window, &quitCount
}

func TestCloseToTrayHidesWindowWithoutQuitting(t *testing.T) {
	lifecycle, window, quitCount := newTestLifecycle(true)

	isCancelled := lifecycle.HandleClosing()

	assert.True(t, isCancelled)
	assert.Equal(t, 1, window.hideCount)
	assert.Zero(t, *quitCount)
}

func TestCloseWithoutCloseToTrayRequestsQuit(t *testing.T) {
	lifecycle, window, quitCount := newTestLifecycle(false)

	isCancelled := lifecycle.HandleClosing()

	assert.True(t, isCancelled)
	assert.Zero(t, window.hideCount)
	assert.Equal(t, 1, *quitCount)
}

func TestWindowCloseIsCancelledWhileQuitIsRequested(t *testing.T) {
	lifecycle, window, quitCount := newTestLifecycle(false)
	isReadyToClose := false
	lifecycle.canClose = func() bool { return isReadyToClose }

	assert.True(t, lifecycle.HandleClosing(), "窗口须等待退出协调完成")
	assert.True(t, lifecycle.HandleClosing())
	assert.Equal(t, 1, *quitCount)
	assert.Zero(t, window.hideCount)

	isReadyToClose = true
	assert.False(t, lifecycle.HandleClosing())
	assert.Equal(t, 1, *quitCount)
}

func TestSettingsChangeTakesEffectOnNextClose(t *testing.T) {
	lifecycle, window, quitCount := newTestLifecycle(true)

	lifecycle.ApplySettings(settings.Settings{IsCloseToTray: false})

	assert.True(t, lifecycle.HandleClosing())
	assert.Equal(t, 1, *quitCount)
	assert.Zero(t, window.hideCount)
}

func TestSettingsChangeBackToCloseToTrayHidesAgain(t *testing.T) {
	lifecycle, window, quitCount := newTestLifecycle(false)

	lifecycle.ApplySettings(settings.Settings{IsCloseToTray: true})

	assert.True(t, lifecycle.HandleClosing())
	assert.Equal(t, 1, window.hideCount)
	assert.Zero(t, *quitCount)
}

func TestQuitFromTrayIsNotInterceptedByCloseToTray(t *testing.T) {
	lifecycle, window, quitCount := newTestLifecycle(true)
	isReadyToClose := false
	lifecycle.canClose = func() bool { return isReadyToClose }

	lifecycle.Quit()

	assert.Equal(t, 1, *quitCount)
	assert.True(t, lifecycle.HandleClosing())
	isReadyToClose = true
	assert.False(t, lifecycle.HandleClosing())
	assert.Zero(t, window.hideCount)
	assert.Equal(t, 1, *quitCount)
}

func TestShowMainWindowShowsWindow(t *testing.T) {
	lifecycle, window, _ := newTestLifecycle(true)

	lifecycle.ShowMainWindow()

	assert.Equal(t, 1, window.showCount)
}

func TestShouldShowMainWindow(t *testing.T) {
	assert.True(t, ShouldShowMainWindow(false), "正常启动显示主窗口")
	assert.False(t, ShouldShowMainWindow(true), "登录项后台启动只常驻托盘")
}
