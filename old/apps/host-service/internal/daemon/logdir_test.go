// 校验 desk-link 服务在各平台的日志目录解析
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/stretchr/testify/require"
)

// 构造只返回指定环境变量的读取函数
func newFakeGetenv(values map[string]string) func(name string) string {
	return func(name string) string {
		return values[name]
	}
}

// windows 日志目录为 ProgramData\DeskLink\logs，与安装器 layout.LogDir 一致
func TestGetLogDirForSystemWindowsUsesProgramData(t *testing.T) {
	logDir, err := getLogDirForSystem("windows", newFakeGetenv(map[string]string{"ProgramData": `C:\ProgramData`}))
	require.NoError(t, err)
	require.Equal(t, filepath.Join(`C:\ProgramData`, "DeskLink", "logs"), logDir)
}

// windows 缺少 ProgramData 时返回错误
func TestGetLogDirForSystemWindowsFailsWithoutProgramData(t *testing.T) {
	_, err := getLogDirForSystem("windows", newFakeGetenv(nil))
	require.Error(t, err)
}

// macOS 日志目录与 plist 中 core.log 所在目录一致
func TestGetLogDirForSystemDarwinMatchesPlistLogDir(t *testing.T) {
	layout, err := macdeploy.NewLayout("")
	require.NoError(t, err)

	logDir, err := getLogDirForSystem("darwin", newFakeGetenv(nil))
	require.NoError(t, err)
	require.Equal(t, layout.LogDir(), logDir)
	require.Equal(t, filepath.FromSlash("/Library/Logs/DeskLink"), logDir)
}

// 设置数据目录覆盖变量时各系统都使用其下的 logs
func TestGetLogDirForSystemPrefersDataDirOverride(t *testing.T) {
	getenv := newFakeGetenv(map[string]string{DataDirEnv: "/tmp/desklink-dev", "ProgramData": `C:\ProgramData`})

	for _, goos := range []string{"windows", "darwin", "linux"} {
		logDir, err := getLogDirForSystem(goos, getenv)
		require.NoError(t, err)
		require.Equal(t, filepath.Join("/tmp/desklink-dev", "logs"), logDir)
	}
}

// 其他系统使用数据目录下的 logs
func TestGetLogDirForSystemLinuxUsesDataDir(t *testing.T) {
	configDir, err := os.UserConfigDir()
	require.NoError(t, err)

	logDir, err := getLogDirForSystem("linux", newFakeGetenv(nil))
	require.NoError(t, err)
	require.Equal(t, filepath.Join(configDir, "DeskLink", "logs"), logDir)
}

// GetLogDir 按当前系统解析且以 logs 或系统日志目录结尾
func TestGetLogDirUsesCurrentSystem(t *testing.T) {
	t.Setenv(DataDirEnv, "/tmp/desklink-dev")

	logDir, err := GetLogDir()
	require.NoError(t, err)
	require.Equal(t, filepath.Join("/tmp/desklink-dev", "logs"), logDir)
}
