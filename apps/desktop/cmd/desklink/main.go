// DeskLink 桌面应用入口
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package main

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/CharlesHYF/desk-link/apps/desktop"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/clipboard"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/localproxy"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/setup"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/update"
	"github.com/CharlesHYF/desk-link/packages/core/logging"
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

// desktopLogFileName 是桌面应用在用户日志目录下的日志文件名。
const desktopLogFileName = "desklink.log"

// initLogger 创建同时写用户日志目录轮转文件与 stderr 的日志器，目录解析或文件打开失败时降级为只写 stderr。
func initLogger() (*slog.Logger, io.Closer) {
	homeDir, homeErr := os.UserHomeDir()
	logDir, err := logging.DesktopLogDir(runtime.GOOS, homeDir, os.Getenv("LOCALAPPDATA"))

	if err != nil {
		logger := logging.NewLogger(nil, false)
		logger.Warn("解析日志目录失败，降级为只写 stderr", "error", errors.Join(homeErr, err))

		return logger, io.NopCloser(nil)
	}

	return logging.OpenLogger(logDir, desktopLogFileName, true)
}

func main() {
	logger, logCloser := initLogger()
	defer func() {
		_ = logCloser.Close()
	}()

	slog.SetDefault(logger)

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
	qualityStore, err := streaming.NewStore("", logger)
	if err != nil {
		logger.Error("创建画质设置存储失败", "error", err)
		os.Exit(1)
	}

	qualitySessions := streaming.NewSessionRegistry()
	relayMonitor := streaming.NewRelayMonitor(streaming.RelayOptions{
		Resolver: streaming.NewResolver(nil, nil),
		Sessions: qualitySessions,
		Emitter:  bridge,
		Logger:   logger,
	})
	streamingService := streaming.NewService(streaming.Options{
		Emitter:  bridge,
		Store:    qualityStore,
		Sessions: qualitySessions,
		Relay:    relayMonitor,
		Logger:   logger,
	})

	deskService := deskservice.NewDeskService(deskservice.Options{
		Emitter:         bridge,
		Browser:         bridge,
		Quality:         streamingService,
		Logger:          logger,
		ClipboardAccess: clipboardAccess,
		Dialogs:         bridge,
	})

	updateService, err := update.NewDefaultService(bridge, bridge.Quit)
	if err != nil {
		logger.Error("创建更新服务失败", "error", err)
		os.Exit(1)
	}

	assetHandler := application.AssetFileServerFS(assets)
	discoveryPath, err := localproxy.ResolveDiscoveryPath()

	if err != nil {
		logger.Warn("解析本机服务发现文件失败，连接码功能不可用", "error", err)
	} else {
		assetHandler = localproxy.NewHandler(discoveryPath, assetHandler)
	}

	app := application.New(application.Options{
		Name:        "DeskLink",
		Description: "低延迟远程桌面",
		Logger:      logger,
		Services: []application.Service{
			application.NewService(setup.NewService()),
			application.NewService(deskService),
			application.NewService(updateService),
			application.NewService(streamingService),
		},
		Assets: application.AssetOptions{
			Handler: assetHandler,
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
