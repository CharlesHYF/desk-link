// 组装桌面应用使用的真实更新器：数据目录、存储位置与平台安装器
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package update

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/setup"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/updater"
	"github.com/CharlesHYF/desk-link/packages/core/version"
)

const (
	// dataDirEnv 与 host-service 的数据目录环境变量同名，用来定位 local-api.json。
	dataDirEnv = "DESKLINK_DATA_DIR"

	// appDirName 是用户配置目录与缓存目录下的应用目录名。
	appDirName = "DeskLink"

	// stateFileName 是用户配置目录下保存更新设置的文件名。
	stateFileName = "update.json"

	// cacheDirName 是用户缓存目录下存放更新安装包的子目录名。
	cacheDirName = "updates"
)

// unsupportedInstaller 在没有平台安装流程的系统上拒绝安装。
type unsupportedInstaller struct {
	goos string
}

// Install 返回不支持自动更新的错误。
func (installer unsupportedInstaller) Install(context.Context, string, updater.Release) error {
	return fmt.Errorf("%w: %s", updater.ErrPlatformUnsupported, installer.goos)
}

// NewDefaultService 创建使用真实来源、下载目录与本机会话探测的服务。
func NewDefaultService(emitter Emitter, quitApp func()) (*Service, error) {
	dataDir, err := getDataDir(runtime.GOOS)
	if err != nil {
		return nil, fmt.Errorf("解析数据目录失败: %w", err)
	}

	sessions := &updater.SessionCounter{}
	probe := updater.AnyProbe{
		LocalSessionProbe{DiscoveryPath: filepath.Join(dataDir, localapi.DiscoveryFileName)},
		sessions,
	}

	installer, err := newInstaller(runtime.GOOS, setup.ExecutableBundleResolver{})
	if err != nil {
		return nil, err
	}

	options := updater.Options{
		CurrentVersion: version.Get(),
		Source:         updater.NewGitHubSource(),
		Downloader:     updater.NewDownloader(&http.Client{}, resolveCacheDir()),
		Installer:      installer,
		Probe:          probe,
		Store:          updater.NewFileStore(resolveStatePath()),
		QuitApp:        quitApp,
	}

	return NewService(options, emitter, sessions)
}

// newInstaller 按系统选择安装器，macOS 的应用包路径取不到时留空，安装时报告未安装在应用程序目录。
func newInstaller(goos string, resolver setup.BundlePathResolver) (updater.Installer, error) {
	switch goos {
	case updater.PlatformWindows:
		return &updater.WindowsInstaller{Runner: updater.ExecRunner{}}, nil
	case updater.PlatformMacOS:
		layout, err := macdeploy.NewLayout("")
		if err != nil {
			return nil, fmt.Errorf("创建部署布局失败: %w", err)
		}

		bundlePath, resolveErr := resolver.ResolveBundlePath()
		if resolveErr != nil && !errors.Is(resolveErr, setup.ErrBundleNotFound) {
			return nil, resolveErr
		}

		return &updater.MacInstaller{
			Runner:     updater.ExecRunner{},
			BundlePath: bundlePath,
			HelperPath: layout.HelperBinary(),
		}, nil
	}

	return unsupportedInstaller{goos: goos}, nil
}

// getDataDir 获取 desk-link 服务的数据目录，环境变量优先。
func getDataDir(goos string) (string, error) {
	if override := os.Getenv(dataDirEnv); override != "" {
		return override, nil
	}

	switch goos {
	case updater.PlatformWindows:
		programData := os.Getenv("ProgramData")
		if programData == "" {
			return "", errors.New("环境变量 ProgramData 为空")
		}

		return filepath.Join(programData, appDirName), nil
	case updater.PlatformMacOS:
		return "/Library/Application Support/DeskLink", nil
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(configDir, appDirName), nil
}

// resolveStatePath 获取当前用户的更新设置文件路径，取不到配置目录时退回临时目录。
func resolveStatePath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = os.TempDir()
	}

	return filepath.Join(configDir, appDirName, stateFileName)
}

// resolveCacheDir 获取更新安装包的下载目录，取不到缓存目录时退回临时目录。
func resolveCacheDir() string {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}

	return filepath.Join(cacheDir, appDirName, cacheDirName)
}
