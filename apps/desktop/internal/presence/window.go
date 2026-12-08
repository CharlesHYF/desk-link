// 主窗口的关闭到托盘、重新打开与退出行为，随设置变更立即生效
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package presence

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/settings"
)

// MainWindow 是主窗口的显示层，真实实现由 Wails 提供。
type MainWindow interface {
	// Show 显示并聚焦窗口，窗口被最小化时先还原。
	Show()
	// Hide 隐藏窗口，应用继续常驻托盘。
	Hide()
	// SetCloseHandler 登记关闭请求处理函数，返回 true 表示取消本次关闭。
	SetCloseHandler(handler func() bool)
	// SetReopenHandler 登记用户再次打开应用时的处理函数，例如点击 Dock 图标。
	SetReopenHandler(handler func())
}

// WindowLifecycle 决定主窗口关闭时隐藏到托盘还是退出应用。
type WindowLifecycle struct {
	window        MainWindow
	quit          func()
	isCloseToTray atomic.Bool
	isQuitting    atomic.Bool
}

// NewWindowLifecycle 创建主窗口生命周期控制器，初始关闭行为取自 current。
func NewWindowLifecycle(window MainWindow, quit func(), current settings.Settings) *WindowLifecycle {
	lifecycle := &WindowLifecycle{
		window: window,
		quit:   quit,
	}
	lifecycle.ApplySettings(current)

	return lifecycle
}

// ApplySettings 更新关闭到托盘开关，下一次关闭请求立即按新值处理。
func (lifecycle *WindowLifecycle) ApplySettings(current settings.Settings) {
	lifecycle.isCloseToTray.Store(current.IsCloseToTray)
}

// HandleClosing 处理主窗口的关闭请求，返回 true 表示取消关闭。
// 开启关闭到托盘时只隐藏窗口，关闭时退出应用，已经在退出过程中则放行。
func (lifecycle *WindowLifecycle) HandleClosing() bool {
	if lifecycle.isQuitting.Load() {
		return false
	}

	if lifecycle.isCloseToTray.Load() {
		lifecycle.window.Hide()

		return true
	}

	lifecycle.Quit()

	return false
}

// ShowMainWindow 显示并聚焦主窗口。
func (lifecycle *WindowLifecycle) ShowMainWindow() {
	lifecycle.window.Show()
}

// Quit 标记正在退出后退出应用，之后的窗口关闭请求不再被拦截。
func (lifecycle *WindowLifecycle) Quit() {
	lifecycle.isQuitting.Store(true)
	lifecycle.quit()
}

// ShouldShowMainWindow 判断启动时是否显示主窗口，只有后台启动且未开启登录后打开窗口时才不显示。
func ShouldShowMainWindow(isBackgroundStart bool, current settings.Settings) bool {
	if !isBackgroundStart {
		return true
	}

	return current.IsOpenWindowAtLogin
}

// WailsMainWindow 把 Wails 主窗口适配为 MainWindow。
type WailsMainWindow struct {
	app    *application.App
	window *application.WebviewWindow
}

// NewWailsMainWindow 创建主窗口适配器。
func NewWailsMainWindow(app *application.App, window *application.WebviewWindow) *WailsMainWindow {
	return &WailsMainWindow{app: app, window: window}
}

// Show 还原、显示并聚焦窗口。
func (adapter *WailsMainWindow) Show() {
	adapter.window.UnMinimise()
	adapter.window.Show()
	adapter.window.Focus()
}

// Hide 隐藏窗口。
func (adapter *WailsMainWindow) Hide() {
	adapter.window.Hide()
}

// SetCloseHandler 在窗口关闭事件上登记处理函数，返回 true 时取消关闭。
func (adapter *WailsMainWindow) SetCloseHandler(handler func() bool) {
	adapter.window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if handler() {
			event.Cancel()
		}
	})
}

// SetReopenHandler 在 macOS 点击 Dock 图标时调用处理函数，其他系统没有该事件。
func (adapter *WailsMainWindow) SetReopenHandler(handler func()) {
	adapter.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		handler()
	})
}
