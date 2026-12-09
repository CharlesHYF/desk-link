// 主窗口的关闭到托盘、重新打开与退出行为，随设置变更立即生效
// 创建日期：2026-12-08
// 修改日期：2026-12-09

package presence

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/settings"
)

// MainWindowTitle 是 DeskLink 主窗口的默认标题。
const MainWindowTitle = "DeskLink"

const connectRequestWindowTitle = MainWindowTitle + " - 有人请求控制这台电脑"

// MainWindow 是主窗口的显示层，真实实现由 Wails 提供。
type MainWindow interface {
	// Show 显示并聚焦窗口，窗口被最小化时先还原。
	Show()
	// SetConnectRequestAttention 显示待确认请求，结束后清除窗口的请求提示。
	SetConnectRequestAttention(isPending bool)
	// Hide 隐藏窗口，应用继续常驻托盘。
	Hide()
	// SetCloseHandler 登记关闭请求处理函数，返回 true 表示取消本次关闭。
	SetCloseHandler(handler func() bool)
	// SetReopenHandler 登记用户再次打开应用时的处理函数，例如点击 Dock 图标。
	SetReopenHandler(handler func())
}

// WindowLifecycle 决定主窗口关闭时隐藏到托盘还是退出应用。
type WindowLifecycle struct {
	window             MainWindow
	quit               func()
	canClose           func() bool
	canShow            func() bool
	isCloseToTray      atomic.Bool
	isQuitting         atomic.Bool
	displayedRequestID string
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
// 仅退出协调完成后放行原生窗口关闭。
func (lifecycle *WindowLifecycle) HandleClosing() bool {
	if lifecycle.canClose != nil && lifecycle.canClose() {
		return false
	}

	if !lifecycle.canShowWindow() {
		return true
	}

	if lifecycle.isCloseToTray.Load() {
		lifecycle.window.Hide()

		return true
	}

	lifecycle.Quit()

	return true
}

// ShowMainWindow 在允许恢复时显示并聚焦主窗口。
func (lifecycle *WindowLifecycle) ShowMainWindow() bool {
	if !lifecycle.canShowWindow() {
		return false
	}

	lifecycle.window.Show()

	return true
}

func (lifecycle *WindowLifecycle) canShowWindow() bool {
	return !lifecycle.isQuitting.Load() && (lifecycle.canShow == nil || lifecycle.canShow())
}

// ApplyConnectRequest 在主线程更新窗口提示，退出时只允许清除提示。
func (lifecycle *WindowLifecycle) ApplyConnectRequest(request *deskservice.ConnectRequestResponse) {
	if request != nil && !lifecycle.canShowWindow() {
		return
	}

	requestID := ""

	if request != nil {
		requestID = request.RequestID
	}

	if requestID == lifecycle.displayedRequestID {
		return
	}

	lifecycle.displayedRequestID = requestID
	lifecycle.window.SetConnectRequestAttention(requestID != "")
}

// Quit 受理明确退出，原生窗口等待完成后再关闭。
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

// SetConnectRequestAttention 还原并显示主窗口，系统未授予焦点时提示用户切换窗口。
func (adapter *WailsMainWindow) SetConnectRequestAttention(isPending bool) {
	if adapter.app.Context().Err() != nil {
		return
	}

	if !isPending {
		adapter.window.Flash(false)
		adapter.window.SetTitle(MainWindowTitle)

		return
	}

	adapter.window.SetTitle(connectRequestWindowTitle)

	if adapter.window.IsFocused() {
		return
	}

	if adapter.window.IsMinimised() {
		adapter.window.UnMinimise()
	}

	adapter.window.Show()

	// 首次 Show 可能只创建以隐藏状态启动的窗口。
	if !adapter.window.IsVisible() {
		adapter.window.Show()
	}

	adapter.window.Focus()

	if !adapter.window.IsFocused() {
		adapter.window.Flash(true)
	}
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
