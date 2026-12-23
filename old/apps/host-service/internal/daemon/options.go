// 解析 desk-link 服务的数据目录、设备名等默认运行配置
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/appwatch"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/cleanup"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connectcode"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/filerecv"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

// sunshineExecutableResolveTimeout 是读取 Sunshine.app 的 Info.plist 解析可执行文件名的超时。
const sunshineExecutableResolveTimeout = 5 * time.Second

// DataDirEnv 是覆盖服务数据目录的环境变量，开发时用来避开系统目录的写权限。
const DataDirEnv = "DESKLINK_DATA_DIR"

// HostnameEnv 是覆盖 tailnet 设备名的环境变量，为空时使用电脑名。
const HostnameEnv = "DESKLINK_HOSTNAME"

// DisableAppWatchEnv 是关闭应用包删除监视的环境变量，设置为 1 时不监视。
const DisableAppWatchEnv = "DESKLINK_DISABLE_APPWATCH"

// SunshineBinaryEnv 是指定 Sunshine 可执行文件绝对路径的环境变量，开发覆盖，设置后以子进程启动。
const SunshineBinaryEnv = "DESKLINK_SUNSHINE_BIN"

// windowsSunshineServiceName 是安装器注册的 Windows Sunshine 服务名，与安装器的 ServiceSunshineName 保持一致。
const windowsSunshineServiceName = "desk-link-sunshine"

// windowsSunshineDirName 是 Windows 安装目录下的 Sunshine 子目录名。
const windowsSunshineDirName = "sunshine"

// windowsSunshineBinaryName 是 Windows 安装目录下 Sunshine 的可执行文件名。
const windowsSunshineBinaryName = "sunshine.exe"

const windowsSunshineServiceBinary = "sunshinesvc.exe"

// windowsSunshineConfigDirName 是 Sunshine 目录下无参数启动时读取配置的子目录名。
const windowsSunshineConfigDirName = "config"

// windowsSunshineConfigFileName 是 Sunshine 无参数启动时读取的配置文件名。
const windowsSunshineConfigFileName = "sunshine.conf"

// bundledCoreExecutableName 是应用包 Contents/Resources 下 desk-link 服务程序的文件名。
const bundledCoreExecutableName = "desk-link"

// macOSLocalAPIGroup 是 macOS 上发现文件的属组，管理员用户运行的桌面应用凭它读取令牌。
const macOSLocalAPIGroup = "admin"

// macOSLocalAPIFileMode 是 macOS 上发现文件的权限，所有者读写、属组只读。
const macOSLocalAPIFileMode = 0o640

// tailnetDirName 是数据目录下保存 tsnet 状态的子目录名。
const tailnetDirName = "tailnet"

// sunshineDirName 是数据目录下保存 Sunshine 独立配置的子目录名。
const sunshineDirName = "sunshine"

// connectionStateFileName 是数据目录下保存控制端设备记录的文件名。
const connectionStateFileName = "connections.json"

// sunshineLaunch 是 Sunshine 的定位结果，ServiceControl 为 nil 表示以子进程启动。
type sunshineLaunch struct {
	// BinaryPath 是 Sunshine 可执行文件路径，为空表示不启用 Sunshine。
	BinaryPath string
	// ServiceName 是服务模式下的系统服务名，子进程模式为空。
	ServiceName string
	// ServiceControl 是服务模式下的服务控制，子进程模式为 nil。
	ServiceControl sunshine.ServiceControl
	// ConfigFile 是服务模式下 sunshine.conf 的路径，为空表示沿用数据目录下的默认位置。
	ConfigFile        string
	RuntimeUser       *macdeploy.ConsoleUser
	SignatureIdentity string
	IsInstalledMacOS  bool
}

// DefaultOptions 按当前系统解析默认运行配置。
func DefaultOptions() (Options, error) {
	dataDir, err := getDataDir()

	if err != nil {
		return Options{}, fmt.Errorf("解析数据目录失败: %w", err)
	}

	hostname := os.Getenv(HostnameEnv)

	if hostname == "" {
		hostname, err = os.Hostname()

		if err != nil {
			return Options{}, fmt.Errorf("读取电脑名失败: %w", err)
		}
	}

	appWatch, err := createDefaultAppWatch()
	if err != nil {
		return Options{}, fmt.Errorf("创建应用包监视失败: %w", err)
	}

	launch, err := resolveDefaultSunshineLaunch()
	if err != nil {
		return Options{}, fmt.Errorf("定位 Sunshine 失败: %w", err)
	}

	return buildDefaultOptions(dataDir, hostname, appWatch, launch), nil
}

// buildDefaultOptions 按数据目录、电脑名、应用包监视与 Sunshine 定位结果组装默认运行配置。
func buildDefaultOptions(dataDir string, hostname string, appWatch AppWatcher, launch sunshineLaunch) Options {
	configDir := filepath.Join(dataDir, sunshineDirName)
	capture, _ := launch.ServiceControl.(sunshineCaptureSession)
	if launch.RuntimeUser != nil {
		configDir = filepath.Dir(launch.ConfigFile)
	}

	return Options{
		LocalAPIAccess: getLocalAPIAccess(),
		TailnetConfig: tailnet.Config{
			Hostname: hostname,
			StateDir: filepath.Join(dataDir, tailnetDirName),
		},
		RemoteAPIAddress:       fmt.Sprintf(":%d", ports.RemoteAPIPort),
		LANRemoteAPIAddress:    fmt.Sprintf(":%d", ports.RemoteAPIPort),
		LANCertificatePath:     filepath.Join(dataDir, LANCertificateFileName),
		IsLANForwardingEnabled: true,
		LocalAPIDiscoveryPath:  filepath.Join(dataDir, localapi.DiscoveryFileName),
		RemoteSettingsPath:     filepath.Join(dataDir, hostinfo.SettingsFileName),
		SunshineBinaryPath:     launch.BinaryPath,
		SunshineServiceControl: launch.ServiceControl,
		SunshineConfigDir:      configDir,
		SunshineConfigFile:     launch.ConfigFile,
		SunshineRuntimeUser:    launch.RuntimeUser,
		SunshineSignature:      launch.SignatureIdentity,
		SunshineCapture:        capture,
		IsInstalledMacOS:       launch.IsInstalledMacOS,
		ConnectionStatePath:    filepath.Join(dataDir, connectionStateFileName),
		RevocablePairingsPath:  filepath.Join(dataDir, RevocablePairingsFileName),
		AppWatch:               appWatch,
		DisplayLister:          hostinfo.SelectDisplayLister(),

		ConnectCodeSettingsPath: filepath.Join(dataDir, connectcode.SettingsFileName),
		DeviceCodePath:          filepath.Join(dataDir, connectcode.DeviceCodeFileName),
		LANDiscoveryAddress:     fmt.Sprintf(":%d", ports.RemoteAPIPort),
	}
}

// resolveDefaultSunshineLaunch 按当前系统、环境变量与程序路径定位 Sunshine。
func resolveDefaultSunshineLaunch() (sunshineLaunch, error) {
	layout, err := macdeploy.NewLayout("")
	if err != nil {
		return sunshineLaunch{}, fmt.Errorf("创建部署布局失败: %w", err)
	}

	executablePath, err := os.Executable()
	if err != nil {
		return sunshineLaunch{}, fmt.Errorf("获取当前程序路径失败: %w", err)
	}

	logger := slog.Default()

	resolveExecutable := func(appBundle string) (string, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), sunshineExecutableResolveTimeout)
		defer cancel()

		executableName, resolveErr := macdeploy.ResolveSunshineExecutable(ctx, macdeploy.ExecRunner{}, appBundle)
		if resolveErr != nil {
			logger.Warn("解析 Sunshine 可执行文件失败", "appBundle", appBundle, "error", resolveErr)

			return "", false
		}

		return filepath.Join(appBundle, "Contents", "MacOS", executableName), true
	}

	return resolveSunshineLaunch(runtime.GOOS, executablePath, os.Getenv, isRegularFile, resolveExecutable, layout, logger)
}

// resolveSunshineLaunch 按优先级定位 Sunshine：环境变量、macOS 已部署、macOS 应用包内、Windows 安装目录，都没有时不启用并记录告警。
// resolveExecutable 按 Sunshine.app 路径解析可执行文件的完整路径，与部署共用同一套解析规则。
func resolveSunshineLaunch(goos string, executablePath string, getenv func(name string) string, isFileExists func(path string) bool, resolveExecutable func(appBundle string) (string, bool), layout macdeploy.Layout, logger *slog.Logger) (sunshineLaunch, error) {
	overridePath := getenv(SunshineBinaryEnv)

	if overridePath != "" && (goos != "darwin" || executablePath != layout.HelperBinary()) {
		return sunshineLaunch{BinaryPath: overridePath}, nil
	}

	if executablePath == "" {
		return sunshineLaunch{}, errors.New("当前程序路径为空")
	}

	checkedPaths := []string{}

	switch goos {
	case "darwin":
		if executablePath == layout.HelperBinary() {
			deployedBinary, isDeployedResolved := resolveExecutable(layout.SunshineAppBundle())
			if isDeployedResolved {
				return resolveDeployedSunshineLaunch(layout, deployedBinary, logger), nil
			}

			logger.Warn("没有找到已部署的 Sunshine，被控端不可用", "checkedPaths", layout.SunshineBinary())

			return sunshineLaunch{IsInstalledMacOS: true}, nil
		}

		bundledApp, isInsideBundle := getBundledSunshineApp(executablePath)

		if isInsideBundle {
			bundledBinary, isBundledResolved := resolveExecutable(bundledApp)
			if isBundledResolved {
				return sunshineLaunch{BinaryPath: bundledBinary}, nil
			}

			checkedPaths = append(checkedPaths, bundledApp)
		}
	case "windows":
		installedBinary := filepath.Join(filepath.Dir(executablePath), windowsSunshineDirName, windowsSunshineBinaryName)

		if isFileExists(installedBinary) {
			return sunshineLaunch{
				BinaryPath:     installedBinary,
				ServiceName:    windowsSunshineServiceName,
				ServiceControl: newInstalledWindowsSunshineControl(executablePath),
				ConfigFile:     filepath.Join(filepath.Dir(installedBinary), windowsSunshineConfigDirName, windowsSunshineConfigFileName),
			}, nil
		}

		checkedPaths = append(checkedPaths, installedBinary)
	}

	logger.Warn("没有找到内置 Sunshine，不启用被控端串流与自动配对", "system", goos, "executable", executablePath, "checkedPaths", strings.Join(checkedPaths, ", "))

	return sunshineLaunch{}, nil
}

func newInstalledWindowsSunshineControl(executablePath string) sunshine.ServiceControl {
	wrapper := filepath.Join(filepath.Dir(executablePath), windowsSunshineDirName, "tools", windowsSunshineServiceBinary)

	return sunshine.NewWindowsServiceControl(windowsSunshineServiceName, wrapper)
}

// resolveDeployedSunshineLaunch 检查部署身份，旧 system 作业不再承接采集。
func resolveDeployedSunshineLaunch(layout macdeploy.Layout, binary string, logger *slog.Logger) sunshineLaunch {
	record, err := macdeploy.ReadTrustedInstallRecord(layout)
	if err != nil || record.IsSunshineSkipped || record.SunshineUser == nil || !record.SunshineUser.IsValid() {
		logger.Warn("尚未部署 Sunshine 用户会话，被控端不可用")

		return sunshineLaunch{IsInstalledMacOS: true}
	}

	signature, err := macdeploy.GetSunshineSignatureIdentity(binary)
	if err != nil || signature != record.SunshineSignature {
		logger.Warn("Sunshine 程序与安装签名身份不一致，被控端不可用", "error", err)

		return sunshineLaunch{IsInstalledMacOS: true}
	}

	layout = layout.WithSunshineExecutable(filepath.Base(binary))

	return sunshineLaunch{
		BinaryPath:        binary,
		ServiceName:       macdeploy.SunshineLabel,
		ServiceControl:    macdeploy.NewSunshineSessionControl(layout, *record.SunshineUser, nil),
		ConfigFile:        layout.SunshineConfigFile(),
		RuntimeUser:       record.SunshineUser,
		SignatureIdentity: signature,
		IsInstalledMacOS:  true,
	}
}

// getBundledSunshineApp 在程序位于 <X>.app/Contents/Resources/desk-link 时返回应用包内 Sunshine.app 的路径。
func getBundledSunshineApp(executablePath string) (string, bool) {
	resourcesDir := filepath.Dir(executablePath)
	contentsDir := filepath.Dir(resourcesDir)
	appDir := filepath.Dir(contentsDir)

	isBundled := filepath.Base(executablePath) == bundledCoreExecutableName &&
		filepath.Base(resourcesDir) == "Resources" &&
		filepath.Base(contentsDir) == "Contents" &&
		strings.HasSuffix(filepath.Base(appDir), ".app")

	if !isBundled {
		return "", false
	}

	return filepath.Join(appDir, filepath.FromSlash(macdeploy.SunshineBundleRelativePath)), true
}

// isRegularFile 返回路径是否存在且不是目录。
func isRegularFile(path string) bool {
	info, err := os.Stat(path)

	return err == nil && !info.IsDir()
}

// createDefaultAppWatch 按当前系统、环境变量与程序路径创建应用包监视，不满足条件时返回 nil。
func createDefaultAppWatch() (AppWatcher, error) {
	if os.Getenv(DataDirEnv) != "" || os.Getenv(DisableAppWatchEnv) == "1" {
		return nil, nil
	}

	layout, err := macdeploy.NewLayout("")
	if err != nil {
		return nil, fmt.Errorf("创建部署布局失败: %w", err)
	}

	executablePath, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("获取当前程序路径失败: %w", err)
	}

	return createAppWatch(runtime.GOOS, executablePath, layout, slog.Default())
}

// createAppWatch 仅在系统为 macOS 且当前程序是已部署的服务程序时创建应用包监视，否则返回 nil。
func createAppWatch(goos string, executablePath string, layout macdeploy.Layout, logger *slog.Logger) (AppWatcher, error) {
	if goos != "darwin" || executablePath != layout.HelperBinary() {
		return nil, nil
	}

	return newInstallWatcher(layout, logger, nil)
}

func newInstallWatcher(layout macdeploy.Layout, logger *slog.Logger, verifyDeletion func() error) (*appwatch.Watcher, error) {
	runner := macdeploy.ExecRunner{}

	watcher, err := appwatch.NewWatcher(appwatch.WatcherOptions{
		Layout: layout,
		Finder: appwatch.SystemCopyFinder{Layout: layout, Runner: runner, Logger: logger},
		Logger: logger,
		OnConfirmDelete: func(ctx context.Context) error {
			if verifyDeletion != nil {
				if err := verifyDeletion(); err != nil {
					return err
				}
			}

			report := cleanup.Run(ctx, cleanup.Options{Layout: layout, Runner: runner, Logger: logger})
			if len(report.FailedSteps) > 0 {
				return fmt.Errorf("卸载清理有 %d 个步骤失败，服务继续运行", len(report.FailedSteps))
			}

			return nil
		},
	})
	if err != nil {
		return nil, fmt.Errorf("创建监视器失败: %w", err)
	}

	return watcher, nil
}

// getLocalAPIAccess 返回发现文件的权限与属组：只有 macOS 系统数据目录需要开放给 admin 组，覆盖数据目录时说明在开发环境，保持只有所有者可读。
func getLocalAPIAccess() localapi.DiscoveryAccess {
	if runtime.GOOS != "darwin" || os.Getenv(DataDirEnv) != "" {
		return localapi.DiscoveryAccess{}
	}

	return localapi.DiscoveryAccess{
		Mode:      macOSLocalAPIFileMode,
		GroupName: macOSLocalAPIGroup,
	}
}

// getDataDir 返回服务数据目录：优先环境变量，其次 Windows 的 ProgramData、macOS 的系统 Application Support，其他系统用用户配置目录。
func getDataDir() (string, error) {
	return getDataDirForSystem(runtime.GOOS, os.Getenv)
}

// getDataDirForSystem 按指定系统与环境变量读取函数返回服务数据目录，规则同 getDataDir。
func getDataDirForSystem(goos string, getenv func(name string) string) (string, error) {
	if override := getenv(DataDirEnv); override != "" {
		return override, nil
	}

	switch goos {
	case "windows":
		programData := getenv("ProgramData")

		if programData == "" {
			return "", errors.New("环境变量 ProgramData 为空")
		}

		return filepath.Join(programData, "DeskLink"), nil
	case "darwin":
		return "/Library/Application Support/DeskLink", nil
	default:
		configDir, err := os.UserConfigDir()

		if err != nil {
			return "", err
		}

		return filepath.Join(configDir, "DeskLink"), nil
	}
}

// getReceiveDirectoryPath 获取文件接收目录记录文件的路径，位于控制端设备记录文件所在的数据目录，记录文件路径为空时返回空串表示不启用文件接收。
func getReceiveDirectoryPath(options Options) string {
	if options.ConnectionStatePath == "" {
		return ""
	}

	return filepath.Join(filepath.Dir(options.ConnectionStatePath), filerecv.DirectoryFileName)
}
