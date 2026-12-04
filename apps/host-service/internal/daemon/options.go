// 解析 desk-link 服务的数据目录、设备名等默认运行配置
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

// DataDirEnv 是覆盖服务数据目录的环境变量，开发时用来避开系统目录的写权限。
const DataDirEnv = "DESKLINK_DATA_DIR"

// HostnameEnv 是覆盖 tailnet 设备名的环境变量，为空时使用电脑名。
const HostnameEnv = "DESKLINK_HOSTNAME"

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

	return Options{
		TailnetConfig: tailnet.Config{
			Hostname: hostname,
			StateDir: filepath.Join(dataDir, tailnetDirName),
		},
	}, nil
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
