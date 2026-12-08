// 解析桌面应用在各平台的日志目录
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package logging

import (
	"errors"
	"os"
	"path/filepath"
)

// logDirAppName 是日志目录下的应用目录名。
const logDirAppName = "DeskLink"

// DesktopLogDir 按系统返回桌面应用日志目录：darwin 为 ~/Library/Logs/DeskLink，windows 为 %LOCALAPPDATA%\DeskLink\logs，其他为用户缓存目录下 DeskLink/logs。
func DesktopLogDir(goos string, home string, localAppData string) (string, error) {
	switch goos {
	case "windows":
		if localAppData == "" {
			return "", errors.New("环境变量 LOCALAPPDATA 为空")
		}

		return filepath.Join(localAppData, logDirAppName, "logs"), nil
	case "darwin":
		if home == "" {
			return "", errors.New("用户主目录为空")
		}

		return filepath.Join(home, "Library", "Logs", logDirAppName), nil
	default:
		cacheDir := os.Getenv("XDG_CACHE_HOME")

		if cacheDir == "" || !filepath.IsAbs(cacheDir) {
			if home == "" {
				return "", errors.New("用户主目录为空")
			}

			cacheDir = filepath.Join(home, ".cache")
		}

		return filepath.Join(cacheDir, logDirAppName, "logs"), nil
	}
}
