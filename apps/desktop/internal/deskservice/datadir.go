// 解析 host-service 数据目录，用于定位本地接口发现文件
// 创建日期：2026-12-06
// 修改日期：2026-12-09

package deskservice

import (
	"errors"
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
