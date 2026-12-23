// 校验桌面应用在各平台的日志目录解析
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package logging

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// 各平台日志目录符合约定
func TestDesktopLogDirPerPlatform(t *testing.T) {
	testCases := []struct {
		name         string
		goos         string
		home         string
		localAppData string
		expected     string
	}{
		{
			name:     "darwin 使用用户 Library/Logs",
			goos:     "darwin",
			home:     "/Users/alice",
			expected: filepath.Join("/Users/alice", "Library", "Logs", "DeskLink"),
		},
		{
			name:         "windows 使用 LOCALAPPDATA",
			goos:         "windows",
			home:         `C:\Users\alice`,
			localAppData: `C:\Users\alice\AppData\Local`,
			expected:     filepath.Join(`C:\Users\alice\AppData\Local`, "DeskLink", "logs"),
		},
		{
			name:     "linux 使用用户缓存目录",
			goos:     "linux",
			home:     "/home/alice",
			expected: filepath.Join("/home/alice", ".cache", "DeskLink", "logs"),
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("XDG_CACHE_HOME", "")

			logDir, err := DesktopLogDir(testCase.goos, testCase.home, testCase.localAppData)
			require.NoError(t, err)
			require.Equal(t, testCase.expected, logDir)
		})
	}
}

// windows 缺少 LOCALAPPDATA 时返回错误
func TestDesktopLogDirFailsWithoutLocalAppDataOnWindows(t *testing.T) {
	_, err := DesktopLogDir("windows", `C:\Users\alice`, "")
	require.Error(t, err)
}

// darwin 与 linux 缺少主目录时返回错误
func TestDesktopLogDirFailsWithoutHome(t *testing.T) {
	_, err := DesktopLogDir("darwin", "", "")
	require.Error(t, err)

	_, err = DesktopLogDir("linux", "", "")
	require.Error(t, err)
}

// linux 优先使用 XDG_CACHE_HOME
func TestDesktopLogDirPrefersXDGCacheHomeOnLinux(t *testing.T) {
	cacheHome := filepath.Join(t.TempDir(), "cache")
	t.Setenv("XDG_CACHE_HOME", cacheHome)

	logDir, err := DesktopLogDir("linux", "/home/alice", "")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(cacheHome, "DeskLink", "logs"), logDir)
}
