// 数据目录解析规则的单元测试
// 创建日期：2026-12-06
// 修改日期：2026-12-08

package deskservice

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newGetenv 返回只认 values 的环境变量读取函数。
func newGetenv(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestGetDataDirIn(t *testing.T) {
	getUserConfigDir := func() (string, error) {
		return "/home/me/.config", nil
	}

	testCases := []struct {
		name string
		goos string
		env  map[string]string
		want string
	}{
		{name: "环境变量优先", goos: "darwin", env: map[string]string{"DESKLINK_DATA_DIR": "/tmp/desklink"}, want: "/tmp/desklink"},
		{name: "Windows 使用 ProgramData", goos: "windows", env: map[string]string{"ProgramData": "C:\\ProgramData"}, want: filepath.Join("C:\\ProgramData", "DeskLink")},
		{name: "macOS 使用系统数据目录", goos: "darwin", env: map[string]string{}, want: "/Library/Application Support/DeskLink"},
		{name: "其他系统使用用户配置目录", goos: "linux", env: map[string]string{}, want: filepath.Join("/home/me/.config", "DeskLink")},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			dataDir, err := getDataDirIn(testCase.goos, newGetenv(testCase.env), getUserConfigDir)

			require.NoError(t, err)
			assert.Equal(t, testCase.want, dataDir)
		})
	}
}

func TestGetDataDirInWindowsWithoutProgramData(t *testing.T) {
	_, err := getDataDirIn("windows", newGetenv(nil), func() (string, error) { return "", nil })

	assert.EqualError(t, err, "环境变量 ProgramData 为空")
}

func TestGetDataDirInReturnsConfigDirError(t *testing.T) {
	configError := errors.New("没有配置目录")

	_, err := getDataDirIn("linux", newGetenv(nil), func() (string, error) { return "", configError })

	assert.ErrorIs(t, err, configError)
}

func TestGetDataDirReadsEnvironment(t *testing.T) {
	t.Setenv("DESKLINK_DATA_DIR", "/tmp/desklink-env")

	dataDir, err := GetDataDir()

	require.NoError(t, err)
	assert.Equal(t, "/tmp/desklink-env", dataDir)
}

func TestResolveDesktopLogDirIn(t *testing.T) {
	getHomeDir := func() (string, error) {
		return "/Users/me", nil
	}
	getCacheDir := func() (string, error) {
		return "/home/me/.cache", nil
	}

	testCases := []struct {
		name string
		goos string
		env  map[string]string
		want string
	}{
		{name: "macOS 使用用户日志目录", goos: "darwin", env: map[string]string{}, want: filepath.Join("/Users/me", "Library", "Logs", "DeskLink")},
		{name: "Windows 使用 LOCALAPPDATA", goos: "windows", env: map[string]string{"LOCALAPPDATA": "C:\\Users\\me\\AppData\\Local"}, want: filepath.Join("C:\\Users\\me\\AppData\\Local", "DeskLink", "logs")},
		{name: "其他系统使用用户缓存目录", goos: "linux", env: map[string]string{}, want: filepath.Join("/home/me/.cache", "DeskLink", "logs")},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := resolveDesktopLogDirIn(testCase.goos, newGetenv(testCase.env), getHomeDir, getCacheDir)

			require.NoError(t, err)
			assert.Equal(t, testCase.want, got)
		})
	}
}

func TestResolveDesktopLogDirInErrors(t *testing.T) {
	failure := func() (string, error) {
		return "", errors.New("无法获取")
	}

	_, err := resolveDesktopLogDirIn("windows", newGetenv(map[string]string{}), failure, failure)
	require.Error(t, err)

	_, err = resolveDesktopLogDirIn("darwin", newGetenv(map[string]string{}), failure, failure)
	require.Error(t, err)

	_, err = resolveDesktopLogDirIn("linux", newGetenv(map[string]string{}), failure, failure)
	require.Error(t, err)
}
