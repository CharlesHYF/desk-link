// DeskLink Windows 安装器与卸载器入口
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CharlesHYF/desk-link/apps/desktop"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/app"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/payload"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// 命令行参数、窗口与日志的固定取值。
const (
	argUninstall = "--uninstall"
	argFromTemp  = "--from-temp"
	argSilent    = "--silent"

	installerPageURL   = "/#/installer"
	uninstallerPageURL = "/#/uninstaller"
	windowWidth        = 720
	windowHeight       = 520

	logDirName         = "DeskLink"
	setupLogPrefix     = "setup"
	uninstallLogPrefix = "uninstall"
	logTimeLayout      = "20060102-150405"

	exitCodeFailure = 1
	exitCodeUsage   = 2
)

// 安装器 WebView2 用户数据目录的命名与退出后删除的重试，WebView2 子进程在窗口关闭后约数秒内退出。
const (
	webViewDataDirPrefix       = "webview2-"
	webViewRemoveAttempts      = 10
	webViewRemoveRetryInterval = 500 * time.Millisecond
)

// launchMode 是安装器的运行模式。
type launchMode int

const (
	// launchModeInstall 是无参数时的安装模式。
	launchModeInstall launchMode = iota
	// launchModeUninstall 是 --uninstall 的卸载模式，可能由安装目录内的卸载程序启动。
	launchModeUninstall
	// launchModeUninstallFromTemp 是 --uninstall --from-temp 的临时副本卸载模式。
	launchModeUninstallFromTemp
	// launchModeSilentInstall 是 --silent 的静默覆盖安装模式，由自动更新启动。
	launchModeSilentInstall
)

// errUnknownArgument 表示命令行含有不认识的参数或不合法的参数组合。
var errUnknownArgument = errors.New("不支持的命令行参数")

// appBridge 把 Wails 应用的事件、目录选择与退出能力提供给安装服务，应用创建后再绑定。
type appBridge struct {
	application *application.App
}

// Emit 向前端推送事件。
func (bridge *appBridge) Emit(name string, data ...any) bool {
	return bridge.application.Event.Emit(name, data...)
}

// ChooseDir 打开目录选择对话框，用户取消时返回空字符串。
func (bridge *appBridge) ChooseDir() (string, error) {
	return bridge.application.Dialog.OpenFile().
		SetTitle("选择安装位置").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		PromptForSingleSelection()
}

// Quit 退出应用。
func (bridge *appBridge) Quit() {
	bridge.application.Quit()
}

func main() {
	os.Exit(run(os.Args[1:]))
}

// parseLaunchMode 解析命令行参数得到运行模式：安装、静默覆盖安装、卸载或临时副本卸载，其余报错。
// isUninstallerExe 为 true 表示从安装目录内的 uninstall.exe 启动，用户直接双击时没有参数，也按卸载处理。
func parseLaunchMode(args []string, isUninstallerExe bool) (launchMode, error) {
	isUninstall := false
	isFromTemp := false
	isSilent := false

	for _, arg := range args {
		switch arg {
		case argUninstall:
			isUninstall = true
		case argFromTemp:
			isFromTemp = true
		case argSilent:
			isSilent = true
		default:
			return launchModeInstall, fmt.Errorf("%w: %s", errUnknownArgument, arg)
		}
	}

	if isFromTemp && !isUninstall {
		return launchModeInstall, fmt.Errorf("%w: %s 必须与 %s 一起使用", errUnknownArgument, argFromTemp, argUninstall)
	}

	if isSilent && (isUninstall || isFromTemp || isUninstallerExe) {
		return launchModeInstall, fmt.Errorf("%w: %s 不能与卸载参数一起使用", errUnknownArgument, argSilent)
	}

	if isSilent {
		return launchModeSilentInstall, nil
	}

	if isFromTemp {
		return launchModeUninstallFromTemp, nil
	}

	if isUninstall || isUninstallerExe {
		return launchModeUninstall, nil
	}

	return launchModeInstall, nil
}

// buildLogFileName 返回诊断日志文件名，安装为 setup-<时间>.log，卸载为 uninstall-<时间>.log。
func buildLogFileName(mode launchMode, now time.Time) string {
	prefix := setupLogPrefix
	if mode == launchModeUninstall || mode == launchModeUninstallFromTemp {
		prefix = uninstallLogPrefix
	}

	return fmt.Sprintf("%s-%s.log", prefix, now.Format(logTimeLayout))
}

// buildPageURL 返回窗口加载的前端页面地址。
func buildPageURL(mode launchMode) string {
	if mode == launchModeInstall {
		return installerPageURL
	}

	return uninstallerPageURL
}

// shouldElevate 判断是否需要先以管理员身份重新启动，非 Windows 平台不提权，便于在开发机上查看界面。
func shouldElevate(goos string, isElevated bool) bool {
	return goos == "windows" && !isElevated
}

// openLogger 在临时目录创建诊断日志，创建失败时只写标准错误且日志路径为空。
func openLogger(mode launchMode, now time.Time) (*slog.Logger, string, func()) {
	logDir := filepath.Join(os.TempDir(), logDirName)
	logPath := filepath.Join(logDir, buildLogFileName(mode, now))

	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return slog.New(slog.NewTextHandler(os.Stderr, nil)), "", func() {}
	}

	logFile, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return slog.New(slog.NewTextHandler(os.Stderr, nil)), "", func() {}
	}

	logger := slog.New(slog.NewTextHandler(io.MultiWriter(logFile, os.Stderr), nil))

	return logger, logPath, func() { _ = logFile.Close() }
}

// run 按命令行参数执行安装或卸载，返回进程退出码。
func run(args []string) int {
	launchPath, _ := os.Executable()

	mode, err := parseLaunchMode(args, layout.IsUninstallerExe(launchPath))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return exitCodeUsage
	}

	logger, logPath, closeLog := openLogger(mode, time.Now())
	defer closeLog()

	selfExePath, err := os.Executable()
	if err != nil {
		logger.Error("获取自身路径失败", "error", err)

		return exitCodeFailure
	}

	if shouldElevate(runtime.GOOS, winsys.IsElevated()) {
		return relaunchElevated(logger, selfExePath, args)
	}

	system, systemErr := winsys.NewSystem()
	if systemErr != nil {
		logger.Warn("创建 Windows 系统操作失败", "error", systemErr)
	}

	if mode == launchModeUninstall && systemErr == nil && relaunchFromTemp(logger, system, selfExePath) {
		return 0
	}

	if mode == launchModeSilentInstall {
		return runSilentUpgrade(logger, system, systemErr, selfExePath, logPath)
	}

	exitCode := runWindow(logger, mode, system, systemErr, selfExePath, logPath)

	if mode == launchModeUninstallFromTemp && systemErr == nil {
		if err := system.Files.ScheduleDeleteOnReboot(selfExePath); err != nil {
			logger.Warn("登记临时卸载程序重启后删除失败", "path", selfExePath, "error", err)
		}
	}

	return exitCode
}

// relaunchElevated 以管理员身份重新启动自身，用户拒绝授权时记录日志并返回退出码 1。
func relaunchElevated(logger *slog.Logger, selfExePath string, args []string) int {
	err := winsys.RelaunchElevated(selfExePath, args)
	if err == nil {
		return 0
	}

	if errors.Is(err, winsys.ErrAccessDenied) {
		logger.Error("用户拒绝了管理员授权，安装器退出", "error", err)
	} else {
		logger.Error("以管理员身份重新启动失败", "error", err)
	}

	return exitCodeFailure
}

// relaunchFromTemp 在卸载程序位于安装目录内时复制自身到临时目录并启动副本，返回是否已交给副本。
func relaunchFromTemp(logger *slog.Logger, system winsys.System, selfExePath string) bool {
	installDir, isFound := app.ResolveSelfInstallDir(system.Registry, selfExePath)
	if !isFound || !app.IsInsideInstallDir(selfExePath, installDir) {
		return false
	}

	tempCopyPath, err := app.CopySelfToTemp(selfExePath, os.TempDir(), os.Getpid())
	if err != nil {
		logger.Error("复制卸载程序到临时目录失败，改为直接运行", "error", err)

		return false
	}

	if err := exec.Command(tempCopyPath, argUninstall, argFromTemp).Start(); err != nil {
		logger.Error("启动临时卸载程序失败，改为直接运行", "path", tempCopyPath, "error", err)

		return false
	}

	logger.Info("已启动临时卸载程序", "path", tempCopyPath)

	return true
}

// discardEmitter 丢弃全部前端事件，静默模式没有窗口。
type discardEmitter struct{}

// Emit 不做任何事并报告已处理。
func (discardEmitter) Emit(string, ...any) bool {
	return true
}

// runSilentUpgrade 无窗口覆盖安装，结束后无论成败都启动桌面应用：成功是新版本，失败时已回滚为旧版本。
func runSilentUpgrade(logger *slog.Logger, system winsys.System, systemErr error, selfExePath string, logPath string) int {
	bundle, err := payload.Embedded()
	if err != nil {
		logger.Error("打开内嵌组件包失败", "error", err)

		return exitCodeFailure
	}
	defer func() { _ = bundle.Close() }()

	service := app.NewInstallerService(app.Options{
		System:        system,
		SystemError:   systemErr,
		Payload:       app.NewBundlePayload(bundle),
		Emitter:       discardEmitter{},
		LaunchProcess: winsys.LaunchUnelevated,
		SelfExePath:   selfExePath,
		LogPath:       logPath,
		Logger:        logger,
	})
	defer func() { _ = service.ServiceShutdown() }()

	finished := service.UpgradeSilently()

	if err := service.LaunchDesktop(); err != nil {
		logger.Warn("启动桌面应用失败", "error", err)
	}

	if !finished.IsSuccess {
		logger.Error("静默更新失败，保留旧版本", "reason", finished.Reason, "step", finished.FailedStepID)

		return exitCodeFailure
	}

	logger.Info("静默更新完成")

	return 0
}

// buildWebViewDataDir 返回本次安装器进程的 WebView2 用户数据目录，放在临时目录且按进程号区分，不使用 Wails 默认的 %APPDATA%\<exe 名>。
func buildWebViewDataDir(tempDir string, pid int) string {
	return filepath.Join(tempDir, logDirName, fmt.Sprintf("%s%d", webViewDataDirPrefix, pid))
}

// removeWebViewDataDir 删除本次安装器的 WebView2 用户数据目录，被占用时等待后重试，次数用完返回最后一次错误。
func removeWebViewDataDir(path string, removeAll func(string) error, attempts int, wait func()) error {
	var lastErr error

	for attempt := 1; attempt <= attempts; attempt++ {
		lastErr = removeAll(path)
		if lastErr == nil {
			return nil
		}

		if attempt < attempts {
			wait()
		}
	}

	return lastErr
}

// cleanWebViewDataDir 在窗口关闭后删除本次的 WebView2 用户数据目录，失败只记录日志。
func cleanWebViewDataDir(logger *slog.Logger, path string) {
	err := removeWebViewDataDir(path, os.RemoveAll, webViewRemoveAttempts, func() { time.Sleep(webViewRemoveRetryInterval) })
	if err != nil {
		logger.Warn("删除安装器界面缓存失败", "dir", path, "error", err)
	}
}

// runWindow 创建 Wails 应用与安装窗口并运行到窗口关闭，返回退出码。
func runWindow(logger *slog.Logger, mode launchMode, system winsys.System, systemErr error, selfExePath string, logPath string) int {
	assets, err := desktop.FrontendAssets()
	if err != nil {
		logger.Error("读取前端页面失败", "error", err)

		return exitCodeFailure
	}

	bridge := &appBridge{}
	serviceOptions := app.Options{
		System:        system,
		SystemError:   systemErr,
		Emitter:       bridge,
		ChooseDir:     bridge.ChooseDir,
		LaunchProcess: winsys.LaunchUnelevated,
		QuitApp:       bridge.Quit,
		SelfExePath:   selfExePath,
		LogPath:       logPath,
		Logger:        logger,
	}

	if mode == launchModeInstall {
		bundle, bundleErr := payload.Embedded()
		if bundleErr != nil {
			logger.Error("打开内嵌组件包失败", "error", bundleErr)
			serviceOptions.PayloadError = bundleErr
		} else {
			defer func() { _ = bundle.Close() }()

			serviceOptions.Payload = app.NewBundlePayload(bundle)
		}
	}

	service := app.NewInstallerService(serviceOptions)
	webViewDataDir := buildWebViewDataDir(os.TempDir(), os.Getpid())
	defer cleanWebViewDataDir(logger, webViewDataDir)

	wailsApp := application.New(application.Options{
		Name:        "DeskLink 安装程序",
		Description: "安装与卸载 DeskLink",
		Logger:      logger,
		Services: []application.Service{
			application.NewService(service),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: webViewDataDir,
		},
	})
	bridge.application = wailsApp

	title := "DeskLink 安装程序"
	if mode != launchModeInstall {
		title = "卸载 DeskLink"
	}

	wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:         title,
		Width:         windowWidth,
		Height:        windowHeight,
		DisableResize: true,
		URL:           buildPageURL(mode),
	})

	if err := wailsApp.Run(); err != nil {
		logger.Error("安装器异常退出", "error", err)

		return exitCodeFailure
	}

	return 0
}
