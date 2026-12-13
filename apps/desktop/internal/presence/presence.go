// 把本机被控会话状态分发给提示条窗口与托盘图标，并装配关闭到托盘与登录项
// 创建日期：2026-12-08
// 修改日期：2026-12-12

// Package presence 负责被控端在场反馈：正在被控提示条、托盘菜单栏、关闭到托盘与登录项。
package presence

import (
	"context"
	"errors"
	"log/slog"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/settings"
)

// ActiveSessionSource 登记本机被控会话状态监听方，由 DeskService 实现。
type ActiveSessionSource interface {
	AddActiveSessionListener(listener func(deskservice.ActiveSessionState))
}

// ConnectRequestSource 提供当前待确认请求并通知状态变化。
type ConnectRequestSource interface {
	AddConnectRequestListener(listener func())
	GetConnectRequests() deskservice.ConnectRequestsResponse
}

// SessionEnder 结束当前正在控制本机的会话，由 DeskService 实现。
type SessionEnder interface {
	EndActiveSession(ctx context.Context) error
}

// SettingsSource 读取桌面设置并订阅保存事件，由 settings.Store 实现。
type SettingsSource interface {
	Get() settings.Settings
	OnChange(listener func(settings.Settings))
}

// ErrOptionsIncomplete 表示创建 Presence 时缺少必需的依赖。
var ErrOptionsIncomplete = errors.New("presence 依赖不完整")

// Options 是 Presence 的依赖，启用 ConnectRequests 时必须提供异步窗口调度函数。
type Options struct {
	Sessions             ActiveSessionSource
	ConnectRequests      ConnectRequestSource
	Ender                SessionEnder
	Settings             SettingsSource
	BannerFactory        BannerWindowFactory
	TrayView             TrayView
	MainWindow           MainWindow
	ScheduleWindowUpdate func(func())
	Quit                 func()
	CanClose             func() bool
	CanShow              func() bool
	Open                 func()
	LoginItem            LoginItemRegistrar
	ExecutablePath       string
	Version              string
	Logger               *slog.Logger
}

// Presence 把会话状态同时分发给提示条与托盘，并持有主窗口的关闭行为。
type Presence struct {
	options Options
	logger  *slog.Logger
	banner  *Banner
	tray    *Tray
	window  *WindowLifecycle
}

// NewPresence 校验依赖并创建 Presence，不会修改任何窗口、托盘或登录项，需调用 Start 生效。
func NewPresence(options Options) (*Presence, error) {
	if options.Sessions == nil || options.Ender == nil || options.Settings == nil ||
		options.BannerFactory == nil || options.TrayView == nil || options.MainWindow == nil || options.Quit == nil {
		return nil, ErrOptionsIncomplete
	}

	if options.ConnectRequests != nil && options.ScheduleWindowUpdate == nil {
		return nil, ErrOptionsIncomplete
	}

	logger := options.Logger

	if logger == nil {
		logger = slog.Default()
	}

	idleIcon, activeIcon := LoadTrayIcons()
	window := NewWindowLifecycle(options.MainWindow, options.Quit, options.Settings.Get())
	window.canClose = options.CanClose
	window.canShow = options.CanShow

	return &Presence{
		options: options,
		logger:  logger,
		banner:  NewBanner(options.BannerFactory, logger),
		tray:    NewTray(options.TrayView, options.Ender, idleIcon, activeIcon, logger),
		window:  window,
	}, nil
}

// Start 安装托盘菜单、主窗口关闭处理，订阅设置与会话变化，并按开机自启开关同步登录项。
// 需在 StartSessionWatch 之前调用，保证第一条会话状态不会漏掉。
func (presence *Presence) Start() {
	presence.options.MainWindow.SetCloseHandler(presence.window.HandleClosing)
	presence.options.MainWindow.SetReopenHandler(presence.openMainWindow)
	presence.options.Settings.OnChange(presence.applySettings)

	presence.tray.Install(TrayHandlers{
		OpenMainWindow: presence.openMainWindow,
		Quit:           presence.window.Quit,
	})
	presence.options.Sessions.AddActiveSessionListener(presence.handleSession)

	if presence.options.ConnectRequests != nil {
		presence.options.ConnectRequests.AddConnectRequestListener(presence.scheduleConnectRequestWindow)
	}

	presence.syncLoginItem(presence.options.Settings.Get())
}

// applySettings 让保存后的设置立即作用于关闭行为与登录项。
func (presence *Presence) applySettings(current settings.Settings) {
	presence.window.ApplySettings(current)
	presence.syncLoginItem(current)
}

// syncLoginItem 按开机自启开关注册或移除登录项。
func (presence *Presence) syncLoginItem(current settings.Settings) {
	SyncLoginItem(presence.options.LoginItem, current.IsLaunchAtLogin, presence.options.ExecutablePath, presence.options.Version, presence.logger)
}

// OpenMainWindow 处理用户再次启动应用的打开操作，行为与托盘的"打开 DeskLink"一致，需在主线程调用。
func (presence *Presence) OpenMainWindow() {
	presence.openMainWindow()
}

// openMainWindow 处理托盘或 Dock 发出的明确打开操作。
func (presence *Presence) openMainWindow() {
	if !presence.window.ShowMainWindow() {
		return
	}

	if presence.options.Open != nil {
		presence.options.Open()
	}
}

// handleSession 把一次会话状态变化同时交给提示条与托盘。
func (presence *Presence) handleSession(state deskservice.ActiveSessionState) {
	presence.banner.Apply(state)
	presence.tray.Apply(state)
}

// scheduleConnectRequestWindow 将窗口操作交给主线程，执行时读取仍有效的请求。
func (presence *Presence) scheduleConnectRequestWindow() {
	presence.options.ScheduleWindowUpdate(func() {
		state := presence.options.ConnectRequests.GetConnectRequests()
		presence.window.ApplyConnectRequest(state.Pending)
	})
}
