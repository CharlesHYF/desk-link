// DeskLink 桌面应用入口
// 创建日期：2026-12-04
// 修改日期：2026-12-10

package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/CharlesHYF/desk-link/apps/desktop"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/clipboard"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/localproxy"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/presence"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/settings"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/setup"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/update"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/logging"
	"github.com/CharlesHYF/desk-link/packages/core/updater"
	"github.com/CharlesHYF/desk-link/packages/core/version"
)

// errAppNotReady 表示 Wails 应用尚未创建，系统对话框不可用。
var errAppNotReady = errors.New("应用尚未启动，无法打开系统对话框")

// appBridge 在 Wails 应用创建后，为 DeskService 与更新服务提供事件推送、浏览器打开与退出能力。
type appBridge struct {
	application *application.App
	quit        *nativeQuitGate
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

// QuitForMaintenance 放行应用更新所需的原生退出。
func (bridge *appBridge) QuitForMaintenance() {
	bridge.quit.allowNative.Store(true)
	application.InvokeAsync(bridge.application.Quit)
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

// presenceDependencies 是创建 Presence 所需的已创建对象。
type presenceDependencies struct {
	sessions   *deskservice.DeskService
	settings   *settings.Store
	mainWindow *application.WebviewWindow
	quit       func()
	canClose   func() bool
	canShow    func() bool
	open       func()
	logger     *slog.Logger
}

// startPresence 创建并启动提示条、托盘、关闭到托盘与登录项，失败只记录日志并返回 nil，应用仍可使用。
func startPresence(app *application.App, dependencies presenceDependencies) *presence.Presence {
	executablePath, err := os.Executable()

	if err != nil {
		dependencies.logger.Warn("获取当前可执行文件路径失败，登录项不会注册", "error", err)
	}

	loginItem, err := presence.NewLoginItemRegistrar()

	if err != nil {
		dependencies.logger.Warn("创建登录项注册器失败，登录项不会注册", "error", err)
	}

	presenceService, err := presence.NewPresence(presence.Options{
		Sessions:             dependencies.sessions,
		ConnectRequests:      dependencies.sessions,
		Ender:                dependencies.sessions,
		Settings:             dependencies.settings,
		BannerFactory:        presence.NewWailsBannerFactory(app),
		TrayView:             presence.NewWailsTrayView(app),
		MainWindow:           presence.NewWailsMainWindow(app, dependencies.mainWindow),
		ScheduleWindowUpdate: application.InvokeAsync,
		Quit:                 dependencies.quit,
		CanClose:             dependencies.canClose,
		CanShow:              dependencies.canShow,
		Open:                 dependencies.open,
		LoginItem:            loginItem,
		ExecutablePath:       executablePath,
		Version:              version.Get(),
		Logger:               dependencies.logger,
	})

	if err != nil {
		dependencies.logger.Error("创建被控提示与托盘失败", "error", err)

		return nil
	}

	presenceService.Start()

	return presenceService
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

	quitGate := &nativeQuitGate{}
	bridge := &appBridge{quit: quitGate}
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
	deskservice.ConfigureDiagnostics(deskService, deskservice.DiagnosticsOptions{SaveDialog: bridge})

	settingsStore, err := settings.NewStore(settings.StoreOptions{Logger: logger})
	if err != nil {
		logger.Error("创建桌面设置存储失败", "error", err)
		os.Exit(1)
	}

	settingsService := settings.NewSettingsService(settingsStore, bridge)

	updateService, err := update.NewDefaultService(bridge, bridge.QuitForMaintenance)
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

	runtimeClient := presence.NewRuntimeClient(presence.RuntimeClientOptions{
		Repository: localapi.RuntimeRepository{
			Directory:          filepath.Dir(discoveryPath),
			RequireSystemOwner: true,
		},
		Activate:                  localapi.ActivateRuntime,
		QueryService:              localapi.QueryRuntimeService,
		ProcessStart:              localapi.RuntimeProcessStart,
		VerifyUninstalled:         verifyRuntimeUninstalled,
		CanActivateRunningService: runtime.GOOS == "darwin",
	})

	var stopSessionWatch func()
	var quitCoordinator *presence.QuitCoordinator
	quitCoordinator = presence.NewQuitCoordinator(presence.QuitOptions{
		OnBegin: runtimeClient.StopRestoring,
		CloseDesktop: func(ctx context.Context) error {
			return prepareDesktopQuit(ctx, deskService, streamingService, updateService, stopSessionWatch, runtimeClient.HasVerifiedStop())
		},
		StopCore: runtimeClient.Stop,
		OnFailed: func(err error) {
			logger.Warn("明确退出未完成", "error", err)
			application.InvokeAsync(func() {
				if quitCoordinator.HasFailed() {
					showQuitFailure(bridge.application, quitCoordinator.RequestQuit, err)
				}
			})
		},
		OnStopped: func() {
			application.InvokeAsync(bridge.application.Quit)
		},
	})
	quitGate.coordinator = quitCoordinator

	setupService := setup.NewService()
	setupService.ReadRuntimeRecoveryMessage = runtimeClient.RuntimeRecoveryMessage

	// openForSecondInstance 在主窗口与托盘创建后赋值，只在主线程读取
	var openForSecondInstance func()

	app := application.New(application.Options{
		Name:        "DeskLink",
		Description: "低延迟远程桌面",
		Logger:      logger,
		Services: []application.Service{
			application.NewService(setupService),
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
		Windows: application.WindowsOptions{
			WndProcInterceptor: quitGate.interceptWindowsMessage,
		},
		ShouldQuit: quitGate.shouldQuit,
		SingleInstance: buildSingleInstanceOptions(os.Args[1:], application.InvokeAsync, func() {
			if openForSecondInstance != nil {
				openForSecondInstance()
			}
		}),
	})

	bridge.application = app
	configureNativeQuit(app, quitGate, logger)

	launchArguments := os.Args[1:]
	isBackgroundStart := presence.ParseBackgroundArg(launchArguments)
	isMaintenanceRelaunch := slices.Contains(launchArguments, updater.MaintenanceRelaunchArgument)
	restore := func() {
		if !quitCoordinator.CanRestore() {
			return
		}

		runtimeClient.Restore(func(err error) {
			if !quitCoordinator.CanRestore() {
				return
			}

			app.Event.Emit("setup:runtime-recovery-changed")
			if err == nil {
				return
			}

			logger.Warn("恢复后台服务失败", "error", err)
			if errors.Is(err, presence.ErrRuntimeStopNeedsRetry) {
				application.InvokeAsync(func() {
					if quitCoordinator.CanRestore() {
						showQuitFailure(app, quitCoordinator.RequestQuit, err)
					}
				})
			}
		})
	}

	mainWindow := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          presence.MainWindowTitle,
		Width:          1200,
		Height:         780,
		MinWidth:       960,
		MinHeight:      640,
		URL:            "/",
		Hidden:         !presence.ShouldShowMainWindow(isBackgroundStart, settingsStore.Get()),
		EnableFileDrop: true,
	})

	mainWindow.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		deskService.HandleFilesDropped(event.Context().DroppedFiles())
	})

	presenceService := startPresence(app, presenceDependencies{
		sessions:   deskService,
		settings:   settingsStore,
		mainWindow: mainWindow,
		quit:       quitCoordinator.RequestQuit,
		canClose:   quitGate.isNativeAllowed,
		canShow:    quitCoordinator.CanRestore,
		open:       restore,
		logger:     logger,
	})

	openForSecondInstance = func() {
		if presenceService != nil {
			presenceService.OpenMainWindow()

			return
		}

		mainWindow.Show()
		mainWindow.Focus()
	}

	stopSessionWatch = deskservice.StartSessionWatch(deskService)
	app.OnShutdown(func() { go stopSessionWatch() })

	if !isBackgroundStart && !isMaintenanceRelaunch {
		go restore()
	}

	if err := app.Run(); err != nil {
		logger.Error("DeskLink 桌面应用异常退出", "error", err)
		os.Exit(1)
	}
}
