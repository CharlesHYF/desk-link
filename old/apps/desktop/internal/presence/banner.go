// 会话进行中显示在屏幕顶部的正在被控提示条窗口及其创建与关闭控制
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package presence

import (
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
)

// BannerURL 是提示条窗口加载的页面地址。
const BannerURL = "/#/control-banner"

// bannerWidth 与 bannerHeight 是提示条窗口的大小，bannerTopMargin 是首次出现时离屏幕工作区顶部的距离。
const (
	bannerWidth     = 360
	bannerHeight    = 44
	bannerTopMargin = 8
)

// bannerWindowName 是提示条窗口的名称。
const bannerWindowName = "control-banner"

// ScreenArea 是主显示器的工作区，坐标与窗口位置同一坐标系。
type ScreenArea struct {
	X      int
	Y      int
	Width  int
	Height int
}

// BannerWindowSpec 描述要创建的提示条窗口。
type BannerWindowSpec struct {
	URL               string
	Width             int
	Height            int
	X                 int
	Y                 int
	IsAlwaysOnTop     bool
	IsFrameless       bool
	IsHiddenOnTaskbar bool
}

// BannerWindow 是一个已创建的提示条窗口。
type BannerWindow interface {
	// GetPosition 获取窗口当前左上角坐标。
	GetPosition() (int, int)
	// Close 关闭窗口，关闭前会经过 SetCloseGuard 登记的判断。
	Close()
	// SetCloseGuard 登记关闭判断，返回 true 表示拒绝本次关闭。
	SetCloseGuard(guard func() bool)
}

// BannerWindowFactory 获取主显示器工作区并创建提示条窗口。
type BannerWindowFactory interface {
	GetPrimaryWorkArea() ScreenArea
	CreateBannerWindow(spec BannerWindowSpec) BannerWindow
}

// bannerHandle 是当前提示条窗口与它的关闭许可，会话结束前窗口拒绝一切关闭请求。
type bannerHandle struct {
	window       BannerWindow
	sessionID    string
	isCloseAllow atomic.Bool
}

// Banner 按会话状态创建与关闭提示条窗口，同一会话只有一个窗口，拖动后的位置在本次进程内保留。
type Banner struct {
	factory          BannerWindowFactory
	logger           *slog.Logger
	mutex            sync.Mutex
	current          *bannerHandle
	hasSavedPosition bool
	savedX           int
	savedY           int
}

// NewBanner 创建提示条控制器。
func NewBanner(factory BannerWindowFactory, logger *slog.Logger) *Banner {
	return &Banner{factory: factory, logger: logger}
}

// Apply 会话开始时创建窗口，会话结束时关闭窗口，同一会话重复开始事件不重复创建。
func (banner *Banner) Apply(state deskservice.ActiveSessionState) {
	banner.mutex.Lock()
	defer banner.mutex.Unlock()

	if !state.HasActiveSession {
		banner.closeCurrent()

		return
	}

	if banner.current != nil && banner.current.sessionID == state.SessionID {
		return
	}

	banner.closeCurrent()
	banner.openWindow(state.SessionID)
}

// openWindow 在保存的位置或主显示器顶部居中创建窗口，并登记拒绝关闭的判断。
func (banner *Banner) openWindow(sessionID string) {
	positionX, positionY := banner.resolvePosition()
	window := banner.factory.CreateBannerWindow(BannerWindowSpec{
		URL:               BannerURL,
		Width:             bannerWidth,
		Height:            bannerHeight,
		X:                 positionX,
		Y:                 positionY,
		IsAlwaysOnTop:     true,
		IsFrameless:       true,
		IsHiddenOnTaskbar: true,
	})

	handle := &bannerHandle{window: window, sessionID: sessionID}

	window.SetCloseGuard(func() bool {
		return !handle.isCloseAllow.Load()
	})

	banner.current = handle
	banner.logger.Info("已显示正在被控提示条", "session_id", sessionID)
}

// resolvePosition 返回窗口左上角坐标，本次进程内拖动过则沿用上次位置。
func (banner *Banner) resolvePosition() (int, int) {
	if banner.hasSavedPosition {
		return banner.savedX, banner.savedY
	}

	area := banner.factory.GetPrimaryWorkArea()

	if area.Width <= bannerWidth {
		return area.X, area.Y + bannerTopMargin
	}

	return area.X + (area.Width-bannerWidth)/2, area.Y + bannerTopMargin
}

// closeCurrent 记录窗口当前位置后关闭窗口，没有窗口时不做任何事，调用方需持有 mutex。
func (banner *Banner) closeCurrent() {
	handle := banner.current

	if handle == nil {
		return
	}

	banner.savedX, banner.savedY = handle.window.GetPosition()
	banner.hasSavedPosition = true
	banner.current = nil

	handle.isCloseAllow.Store(true)
	handle.window.Close()
	banner.logger.Info("已关闭正在被控提示条", "session_id", handle.sessionID)
}

// WailsBannerFactory 用 Wails 创建提示条窗口。
type WailsBannerFactory struct {
	app *application.App
}

// NewWailsBannerFactory 创建基于 Wails 应用的提示条窗口工厂。
func NewWailsBannerFactory(app *application.App) *WailsBannerFactory {
	return &WailsBannerFactory{app: app}
}

// GetPrimaryWorkArea 获取主显示器工作区，取不到时返回零值。
func (factory *WailsBannerFactory) GetPrimaryWorkArea() ScreenArea {
	screen := factory.app.Screen.GetPrimary()

	if screen == nil {
		return ScreenArea{}
	}

	return ScreenArea{
		X:      screen.WorkArea.X,
		Y:      screen.WorkArea.Y,
		Width:  screen.WorkArea.Width,
		Height: screen.WorkArea.Height,
	}
}

// CreateBannerWindow 按规格创建无边框、置顶、不出现在任务栏且不可缩放的窗口。
func (factory *WailsBannerFactory) CreateBannerWindow(spec BannerWindowSpec) BannerWindow {
	window := factory.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            bannerWindowName,
		Title:           "DeskLink",
		URL:             spec.URL,
		Width:           spec.Width,
		Height:          spec.Height,
		InitialPosition: application.WindowXY,
		X:               spec.X,
		Y:               spec.Y,
		AlwaysOnTop:     spec.IsAlwaysOnTop,
		Frameless:       spec.IsFrameless,
		DisableResize:   true,
		Windows: application.WindowsWindow{
			HiddenOnTaskbar: spec.IsHiddenOnTaskbar,
		},
	})

	return &wailsBannerWindow{window: window}
}

// wailsBannerWindow 把 Wails 窗口适配为 BannerWindow。
type wailsBannerWindow struct {
	window *application.WebviewWindow
}

// GetPosition 获取窗口当前左上角坐标。
func (adapter *wailsBannerWindow) GetPosition() (int, int) {
	return adapter.window.Position()
}

// Close 关闭窗口。
func (adapter *wailsBannerWindow) Close() {
	adapter.window.Close()
}

// SetCloseGuard 在窗口关闭事件上登记判断，返回 true 时取消关闭。
func (adapter *wailsBannerWindow) SetCloseGuard(guard func() bool) {
	adapter.window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if guard() {
			event.Cancel()
		}
	})
}
