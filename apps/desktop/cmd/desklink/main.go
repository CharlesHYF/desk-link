// DeskLink 桌面应用入口
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package main

import (
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/CharlesHYF/desk-link/apps/desktop"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/clipboard"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/setup"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/update"
)

// appBridge 在 Wails 应用创建后，为 DeskService 与更新服务提供事件推送、浏览器打开与退出能力。
type appBridge struct {
	application *application.App
}

// Emit 向界面推送事件。
func (bridge *appBridge) Emit(name string, data ...any) bool {
	return bridge.application.Event.Emit(name, data...)
}

// OpenURL 用系统默认方式打开地址。
func (bridge *appBridge) OpenURL(url string) error {
	return bridge.application.Browser.OpenURL(url)
}

// PickSendPaths 弹出系统对话框选择待发送的多个文件或文件夹，用户取消时返回空切片。
func (bridge *appBridge) PickSendPaths(isDirectory bool) ([]string, error) {
	dialog := bridge.application.Dialog.OpenFile().
		CanChooseFiles(!isDirectory).
		CanChooseDirectories(isDirectory).
		SetTitle("选择要发送的内容")

	return dialog.PromptForMultipleSelection()
}

// PickDirectory 弹出系统对话框选择一个文件夹，用户取消时返回空字符串。
func (bridge *appBridge) PickDirectory(title string) (string, error) {
	dialog := bridge.application.Dialog.OpenFile().
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(true).
		SetTitle(title)

	return dialog.PromptForSingleSelection()
}

// Quit 退出应用。
func (bridge *appBridge) Quit() {
	bridge.application.Quit()
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	assets, err := desktop.FrontendAssets()

	if err != nil {
		logger.Error("读取前端页面失败", "error", err)
		os.Exit(1)
	}

	clipboardAccess, err := clipboard.NewSystemAccess()

	if err != nil {
		logger.Warn("当前系统不支持剪贴板同步", "error", err)
	}

	bridge := &appBridge{}
	deskService := deskservice.NewDeskService(deskservice.Options{
		Emitter:         bridge,
		Browser:         bridge,
		Logger:          logger,
		ClipboardAccess: clipboardAccess,
		Dialogs:         bridge,
	})

	updateService, err := update.NewDefaultService(bridge, bridge.Quit)
	if err != nil {
		logger.Error("创建更新服务失败", "error", err)
		os.Exit(1)
	}

	app := application.New(application.Options{
		Name:        "DeskLink",
		Description: "低延迟远程桌面",
		Logger:      logger,
		Services: []application.Service{
			application.NewService(setup.NewService()),
			application.NewService(deskService),
			application.NewService(updateService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	bridge.application = app

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "DeskLink",
		Width:          1200,
		Height:         780,
		MinWidth:       960,
		MinHeight:      640,
		URL:            "/",
		EnableFileDrop: true,
	})

	mainWindow.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		deskService.HandleFilesDropped(event.Context().DroppedFiles())
	})

	if err := app.Run(); err != nil {
		logger.Error("DeskLink 桌面应用异常退出", "error", err)
		os.Exit(1)
	}
}
