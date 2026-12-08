// Windows 托盘与 macOS 菜单栏图标，随会话状态换色并提供打开、断开与退出菜单
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package presence

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
)

// 托盘菜单项文案与提示文字。
const (
	trayMenuOpenLabel    = "打开 DeskLink"
	trayMenuEndLabel     = "断开远程控制"
	trayMenuQuitLabel    = "退出 DeskLink"
	trayTooltip          = "DeskLink"
	trayTooltipActiveFmt = "DeskLink -- %s 正在控制本机"
)

// endSessionTimeout 是托盘点击断开后等待本机服务结束会话的最长时间。
const endSessionTimeout = 5 * time.Second

// TrayHandlers 是托盘菜单项被点击时的处理函数，由 Presence 提供，真实托盘在主线程调用。
type TrayHandlers struct {
	OpenMainWindow func()
	EndSession     func()
	Quit           func()
}

// TrayView 是托盘图标与菜单的显示层，真实实现由 Wails 提供。
type TrayView interface {
	// Install 创建托盘图标与三项菜单，只在启动时调用一次。
	Install(handlers TrayHandlers)
	// SetIcon 切换托盘图标。
	SetIcon(icon []byte)
	// SetTooltip 更新托盘悬停提示。
	SetTooltip(tooltip string)
	// SetEndSessionEnabled 设置"断开远程控制"是否可用。
	SetEndSessionEnabled(isEnabled bool)
}

// Tray 按会话状态切换图标与菜单可用性，并处理"断开远程控制"。
type Tray struct {
	view       TrayView
	ender      SessionEnder
	idleIcon   []byte
	activeIcon []byte
	logger     *slog.Logger
	mutex      sync.Mutex
	hasSession bool
}

// NewTray 创建托盘控制器，idleIcon 与 activeIcon 分别是空闲与有会话时的图标。
func NewTray(view TrayView, ender SessionEnder, idleIcon []byte, activeIcon []byte, logger *slog.Logger) *Tray {
	return &Tray{
		view:       view,
		ender:      ender,
		idleIcon:   idleIcon,
		activeIcon: activeIcon,
		logger:     logger,
	}
}

// Install 创建托盘并把空闲状态显示出来，断开菜单在后台调用结束会话。
func (tray *Tray) Install(handlers TrayHandlers) {
	handlers.EndSession = tray.RequestEndSession

	tray.view.Install(handlers)
	tray.view.SetIcon(tray.idleIcon)
	tray.view.SetEndSessionEnabled(false)
}

// Apply 会话开始时切到有会话图标并启用断开菜单，结束时切回空闲图标并禁用断开菜单。
func (tray *Tray) Apply(state deskservice.ActiveSessionState) {
	tray.mutex.Lock()
	tray.hasSession = state.HasActiveSession
	tray.mutex.Unlock()

	if !state.HasActiveSession {
		tray.view.SetIcon(tray.idleIcon)
		tray.view.SetTooltip(trayTooltip)
		tray.view.SetEndSessionEnabled(false)

		return
	}

	tray.view.SetIcon(tray.activeIcon)
	tray.view.SetTooltip(buildActiveTooltip(state.ClientName))
	tray.view.SetEndSessionEnabled(true)
}

// buildActiveTooltip 组装有会话时的悬停提示，控制端名称为空时只显示应用名。
func buildActiveTooltip(clientName string) string {
	if clientName == "" {
		return trayTooltip
	}

	return fmt.Sprintf(trayTooltipActiveFmt, clientName)
}

// RequestEndSession 在后台结束当前会话，避免阻塞托盘菜单所在的主线程。
func (tray *Tray) RequestEndSession() {
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				tray.logger.Error("托盘断开远程控制发生 panic", "panic", recovered)
			}
		}()

		tray.EndSession()
	}()
}

// EndSession 调用一次 EndActiveSession，当前没有会话时不调用，失败只记录日志。
func (tray *Tray) EndSession() {
	tray.mutex.Lock()
	hasSession := tray.hasSession
	tray.mutex.Unlock()

	if !hasSession {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), endSessionTimeout)
	defer cancel()

	if err := tray.ender.EndActiveSession(ctx); err != nil {
		tray.logger.Error("托盘断开远程控制失败", "error", err)
	}
}

// WailsTrayView 用 Wails 系统托盘显示图标与菜单。
type WailsTrayView struct {
	app            *application.App
	tray           *application.SystemTray
	endSessionItem *application.MenuItem
	menu           *application.Menu
}

// NewWailsTrayView 创建基于 Wails 应用的托盘显示层，Install 之前不会出现图标。
func NewWailsTrayView(app *application.App) *WailsTrayView {
	return &WailsTrayView{app: app}
}

// Install 创建系统托盘与菜单。
func (view *WailsTrayView) Install(handlers TrayHandlers) {
	view.menu = application.NewMenu()
	view.menu.Add(trayMenuOpenLabel).OnClick(func(*application.Context) {
		handlers.OpenMainWindow()
	})
	view.endSessionItem = view.menu.Add(trayMenuEndLabel).SetEnabled(false)
	view.endSessionItem.OnClick(func(*application.Context) {
		handlers.EndSession()
	})
	view.menu.AddSeparator()
	view.menu.Add(trayMenuQuitLabel).OnClick(func(*application.Context) {
		handlers.Quit()
	})

	view.tray = view.app.SystemTray.New()
	view.tray.SetMenu(view.menu)
	view.tray.SetTooltip(trayTooltip)
}

// SetIcon 切换托盘图标。
func (view *WailsTrayView) SetIcon(icon []byte) {
	view.tray.SetIcon(icon)
}

// SetTooltip 更新托盘悬停提示。
func (view *WailsTrayView) SetTooltip(tooltip string) {
	view.tray.SetTooltip(tooltip)
}

// SetEndSessionEnabled 设置"断开远程控制"是否可用并刷新菜单。
func (view *WailsTrayView) SetEndSessionEnabled(isEnabled bool) {
	view.endSessionItem.SetEnabled(isEnabled)
	view.menu.Update()
}
