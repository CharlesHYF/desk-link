// DeskLink 桌面应用入口
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CharlesHYF/desk-link/apps/desktop"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/localproxy"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/presence"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/settings"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/setup"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/update"
	"github.com/CharlesHYF/desk-link/packages/core/logfile"
	"github.com/CharlesHYF/desk-link/packages/core/version"
)

// logFileBaseName 是桌面端日志文件名前缀，文件名为 desklink-YYYY-MM-DD.log。
const logFileBaseName = "desklink"

// errAppNotReady 表示 Wails 应用尚未创建，系统对话框不可用。
var errAppNotReady = errors.New("应用尚未启动，无法打开系统对话框")

// teeLogWriter 把日志同时写入多个目标，任一目标失败时继续写其他目标，返回第一个错误。
type teeLogWriter struct {
	targets []io.Writer
}

func (writer teeLogWriter) Write(content []byte) (int, error) {
	var firstErr error

	for _, target := range writer.targets {
		if _, err := target.Write(content); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return len(content), firstErr
}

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

// Quit 退出应用。
func (bridge *appBridge) Quit() {
	bridge.application.Quit()
}

// ChooseSaveFile 打开系统保存对话框，用户取消返回空串。
func (bridge *appBridge) ChooseSaveFile(options deskservice.SaveFileOptions) (string, error) {
	if bridge.application == nil {
		return "", errAppNotReady
	}

	dialog := bridge.application.Dialog.SaveFile().
		SetMessage(options.Title).
		SetFilename(options.DefaultFileName).
		AddFilter("ZIP 压缩包", "*.zip").
		CanCreateDirectories(true)

	if options.DefaultDirectory != "" {
		dialog.SetDirectory(options.DefaultDirectory)
	}

	return dialog.PromptForSingleSelection()
}

// ChooseDirectory 打开系统目录选择框，用户取消返回空串，默认目录不存在时由系统决定起始位置。
func (bridge *appBridge) ChooseDirectory(title string, defaultDirectory string) (string, error) {
	if bridge.application == nil {
		return "", errAppNotReady
	}

	dialog := bridge.application.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(false).
		CanChooseDirectories(true).
		CanCreateDirectories(true)

	if info, err := os.Stat(defaultDirectory); err == nil && info.IsDir() {
		dialog.SetDirectory(defaultDirectory)
	}

	return dialog.PromptForSingleSelection()
}

// openLogOutput 返回桌面端日志输出：同时写 stderr 与桌面日志目录下的日志文件，日志文件打不开时只写 stderr 并输出原因。
// 返回的函数用于退出前关闭日志文件。
func openLogOutput() (io.Writer, func()) {
	logDir, err := deskservice.ResolveDesktopLogDir()

	if err != nil {
		fmt.Fprintf(os.Stderr, "解析桌面端日志目录失败，日志只写入 stderr: %s\n", err)

		return os.Stderr, func() {}
	}

	fileWriter, err := logfile.NewDailyWriter(logDir, logFileBaseName)

	if err != nil {
		fmt.Fprintf(os.Stderr, "打开桌面端日志文件失败，日志只写入 stderr: %s\n", err)

		return os.Stderr, func() {}
	}

	closeFile := func() {
		if closeErr := fileWriter.Close(); closeErr != nil {
			fmt.Fprintf(os.Stderr, "关闭桌面端日志文件失败: %s\n", closeErr)
		}
	}

	return teeLogWriter{targets: []io.Writer{os.Stderr, fileWriter}}, closeFile
}

// presenceDependencies 是创建 Presence 所需的已创建对象。
type presenceDependencies struct {
	sessions   *deskservice.DeskService
	settings   *settings.Store
	mainWindow *application.WebviewWindow
	quit       func()
	logger     *slog.Logger
}

// startPresence 创建并启动提示条、托盘、关闭到托盘与登录项，失败只记录日志，应用仍可使用。
func startPresence(app *application.App, dependencies presenceDependencies) {
	executablePath, err := os.Executable()

	if err != nil {
		dependencies.logger.Warn("获取当前可执行文件路径失败，登录项不会注册", "error", err)
	}

	loginItem, err := presence.NewLoginItemRegistrar()

	if err != nil {
		dependencies.logger.Warn("创建登录项注册器失败，登录项不会注册", "error", err)
	}

	presenceService, err := presence.NewPresence(presence.Options{
		Sessions:       dependencies.sessions,
		Ender:          dependencies.sessions,
		Settings:       dependencies.settings,
		BannerFactory:  presence.NewWailsBannerFactory(app),
		TrayView:       presence.NewWailsTrayView(app),
		MainWindow:     presence.NewWailsMainWindow(app, dependencies.mainWindow),
		Quit:           dependencies.quit,
		LoginItem:      loginItem,
		ExecutablePath: executablePath,
		Version:        version.Get(),
		Logger:         dependencies.logger,
	})

	if err != nil {
		dependencies.logger.Error("创建被控提示与托盘失败", "error", err)

		return
	}

	presenceService.Start()
}

func main() {
	logOutput, closeLog := openLogOutput()
	defer closeLog()

	logger := slog.New(slog.NewTextHandler(logOutput, nil))
	assets, err := desktop.FrontendAssets()

	if err != nil {
		logger.Error("读取前端页面失败", "error", err)
		os.Exit(1)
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
		Emitter: bridge,
		Browser: bridge,
		Quality: streamingService,
		Logger:  logger,
	})
	deskservice.ConfigureDiagnostics(deskService, deskservice.DiagnosticsOptions{SaveDialog: bridge})

	settingsStore, err := settings.NewStore(settings.StoreOptions{Logger: logger})
	if err != nil {
		logger.Error("创建桌面设置存储失败", "error", err)
		os.Exit(1)
	}

	settingsService := settings.NewSettingsService(settingsStore, bridge)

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
			application.NewService(settingsService),
		},
		Assets: application.AssetOptions{
			Handler: assetHandler,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	bridge.application = app

	isBackgroundStart := presence.ParseBackgroundArg(os.Args[1:])

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "DeskLink",
		Width:     1200,
		Height:    780,
		MinWidth:  960,
		MinHeight: 640,
		URL:       "/",
		Hidden:    !presence.ShouldShowMainWindow(isBackgroundStart, settingsStore.Get()),
	})

	startPresence(app, presenceDependencies{
		sessions:   deskService,
		settings:   settingsStore,
		mainWindow: mainWindow,
		quit:       bridge.Quit,
		logger:     logger,
	})

	stopSessionWatch := deskservice.StartSessionWatch(deskService)
	app.OnShutdown(stopSessionWatch)

	if err := app.Run(); err != nil {
		logger.Error("DeskLink 桌面应用异常退出", "error", err)
		os.Exit(1)
	}
}
