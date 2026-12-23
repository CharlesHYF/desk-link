// 解析 desk-link 服务的日志目录
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

// LogFileName 是 desk-link 服务在日志目录下的日志文件名。
const LogFileName = "desk-link.log"

// logDirName 是数据目录下保存日志的子目录名，与安装器 layout.LogDir 一致。
const logDirName = "logs"

// GetLogDir 按当前系统返回服务日志目录。
func GetLogDir() (string, error) {
	return getLogDirForSystem(runtime.GOOS, os.Getenv)
}

// getLogDirForSystem 按指定系统与环境变量返回服务日志目录：覆盖数据目录时为其下 logs，macOS 为部署布局的 LogDir，其他系统为数据目录下 logs。
func getLogDirForSystem(goos string, getenv func(name string) string) (string, error) {
	if getenv(DataDirEnv) == "" && goos == "darwin" {
		layout, err := macdeploy.NewLayout("")
		if err != nil {
			return "", fmt.Errorf("创建部署布局失败: %w", err)
		}

		return layout.LogDir(), nil
	}

	dataDir, err := getDataDirForSystem(goos, getenv)
	if err != nil {
		return "", fmt.Errorf("解析数据目录失败: %w", err)
	}

	return filepath.Join(dataDir, logDirName), nil
}
