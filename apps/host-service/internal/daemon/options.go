// 解析 desk-link 服务的数据目录、设备名等默认运行配置
// 创建日期：2026-12-04
// 修改日期：2026-12-06

package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/appwatch"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/cleanup"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

// DataDirEnv 是覆盖服务数据目录的环境变量，开发时用来避开系统目录的写权限。
const DataDirEnv = "DESKLINK_DATA_DIR"

// HostnameEnv 是覆盖 tailnet 设备名的环境变量，为空时使用电脑名。
const HostnameEnv = "DESKLINK_HOSTNAME"

// DisableAppWatchEnv 是关闭应用包删除监视的环境变量，设置为 1 时不监视。
const DisableAppWatchEnv = "DESKLINK_DISABLE_APPWATCH"

// tailnetDirName 是数据目录下保存 tsnet 状态的子目录名。
const tailnetDirName = "tailnet"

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

	return Options{
		TailnetConfig: tailnet.Config{
			Hostname: hostname,
			StateDir: filepath.Join(dataDir, tailnetDirName),
		},
		AppWatch: appWatch,
	}, nil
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

	runner := macdeploy.ExecRunner{}

	watcher, err := appwatch.NewWatcher(appwatch.WatcherOptions{
		Layout: layout,
		Finder: appwatch.SystemCopyFinder{Layout: layout, Runner: runner, Logger: logger},
		Logger: logger,
		OnConfirmDelete: func(ctx context.Context) error {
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

// getDataDir 返回服务数据目录：优先环境变量，其次 Windows 的 ProgramData、macOS 的系统 Application Support，其他系统用用户配置目录。
func getDataDir() (string, error) {
	if override := os.Getenv(DataDirEnv); override != "" {
		return override, nil
	}

	switch runtime.GOOS {
	case "windows":
		programData := os.Getenv("ProgramData")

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
