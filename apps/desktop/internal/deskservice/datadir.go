// 解析 host-service 数据目录与桌面端日志目录，用于定位本地接口发现文件和导出诊断包
// 创建日期：2026-12-06
// 修改日期：2026-12-08

package deskservice

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// dataDirEnv 与 host-service 的数据目录环境变量同名，用来定位 local-api.json。
const dataDirEnv = "DESKLINK_DATA_DIR"

// GetDataDir 返回 host-service 的数据目录，规则与 daemon.getDataDir 一致。
func GetDataDir() (string, error) {
	return getDataDirIn(runtime.GOOS, os.Getenv, os.UserConfigDir)
}

// getDataDirIn 按指定系统、环境变量读取函数与用户配置目录函数解析数据目录。
func getDataDirIn(goos string, getenv func(string) string, getUserConfigDir func() (string, error)) (string, error) {
	if override := getenv(dataDirEnv); override != "" {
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
		configDir, err := getUserConfigDir()

		if err != nil {
			return "", err
		}

		return filepath.Join(configDir, "DeskLink"), nil
	}
}

// ResolveDesktopLogDir 返回桌面端日志目录：macOS 为 ~/Library/Logs/DeskLink，Windows 为 %LOCALAPPDATA%\DeskLink\logs，其他系统为用户缓存目录下的 DeskLink/logs。
func ResolveDesktopLogDir() (string, error) {
	return resolveDesktopLogDirIn(runtime.GOOS, os.Getenv, os.UserHomeDir, os.UserCacheDir)
}

// resolveDesktopLogDirIn 按指定系统、环境变量读取函数、用户主目录函数与用户缓存目录函数解析桌面端日志目录。
func resolveDesktopLogDirIn(goos string, getenv func(string) string, getHomeDir func() (string, error), getCacheDir func() (string, error)) (string, error) {
	switch goos {
	case "windows":
		localAppData := getenv("LOCALAPPDATA")

		if localAppData == "" {
			return "", errors.New("环境变量 LOCALAPPDATA 为空")
		}

		return filepath.Join(localAppData, "DeskLink", "logs"), nil
	case "darwin":
		homeDir, err := getHomeDir()

		if err != nil {
			return "", fmt.Errorf("获取用户主目录失败: %w", err)
		}

		return filepath.Join(homeDir, "Library", "Logs", "DeskLink"), nil
	default:
		cacheDir, err := getCacheDir()

		if err != nil {
			return "", fmt.Errorf("获取用户缓存目录失败: %w", err)
		}

		return filepath.Join(cacheDir, "DeskLink", "logs"), nil
	}
}
