// 组装桌面应用主窗口的创建参数
// 创建日期：2026-12-11
// 修改日期：2026-12-11

package main

import (
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/presence"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// 主窗口固定尺寸，界面按这一尺寸排版，不允许调整大小以免布局被挤压。
const (
	mainWindowWidth  = 1200
	mainWindowHeight = 780
)

// buildMainWindowOptions 组装固定尺寸、禁止最大化与全屏的主窗口参数。
func buildMainWindowOptions(isHidden bool) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:                 presence.MainWindowTitle,
		Width:                 mainWindowWidth,
		Height:                mainWindowHeight,
		MinWidth:              mainWindowWidth,
		MinHeight:             mainWindowHeight,
		MaxWidth:              mainWindowWidth,
		MaxHeight:             mainWindowHeight,
		DisableResize:         true,
		MaximiseButtonState:   application.ButtonDisabled,
		FullscreenButtonState: application.ButtonDisabled,
		URL:                   "/",
		Hidden:                isHidden,
		EnableFileDrop:        true,
	}
}
