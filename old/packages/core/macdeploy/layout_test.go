//go:build !windows

// 校验部署布局的路径拼接与自有路径判定
// 创建日期：2026-12-04
// 修改日期：2026-12-13

package macdeploy

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLayoutRejectsRelativeRoot(t *testing.T) {
	_, err := NewLayout("relative/root")

	assert.ErrorIs(t, err, ErrPathInvalid)
}

func TestNewLayoutEmptyRootMeansSystemRoot(t *testing.T) {
	layout, err := NewLayout("")
	require.NoError(t, err)

	assert.Equal(t, "/Library/PrivilegedHelperTools/com.desklink.core", layout.HelperBinary())
	assert.Equal(t, "/Library/LaunchDaemons/com.desklink.core.plist", layout.CorePlist())
	assert.Equal(t, "/Library/LaunchDaemons/com.desklink.sunshine.plist", layout.SunshinePlist())
	assert.Equal(t, "/Library/Application Support/DeskLink", layout.DataDir())
	assert.Equal(t, "/Library/Application Support/DeskLink/bin", layout.SunshineBinDir())
	assert.Equal(t, "/Library/Application Support/DeskLink/bin/Sunshine.app", layout.SunshineAppBundle())
	assert.Equal(t, "/Library/Application Support/DeskLink/bin/Sunshine.app/Contents/MacOS/"+SunshineExecutableName, layout.SunshineBinary())
	assert.Equal(t, "/Library/Application Support/DeskLink/sunshine", layout.SunshineConfigDir())
	assert.Equal(t, "/Library/Application Support/DeskLink/sunshine/sunshine.conf", layout.SunshineConfigFile())
	assert.Equal(t, "/Library/Logs/DeskLink", layout.LogDir())
	assert.Equal(t, "/Library/Application Support/DeskLink/install.json", layout.InstallRecordFile())
	assert.Equal(t, "/Library/Application Support/DeskLink/watch-pause.json", layout.PauseMarkerFile())
}

func TestLayoutPathsUseRootPrefix(t *testing.T) {
	root := t.TempDir()
	layout, err := NewLayout(root)
	require.NoError(t, err)

	paths := []string{
		layout.HelperBinary(),
		layout.CorePlist(),
		layout.SunshinePlist(),
		layout.DataDir(),
		layout.SunshineBinDir(),
		layout.SunshineAppBundle(),
		layout.SunshineBinary(),
		layout.SunshineConfigDir(),
		layout.SunshineConfigFile(),
		layout.LogDir(),
		layout.InstallRecordFile(),
		layout.PauseMarkerFile(),
	}

	for _, path := range paths {
		assert.True(t, filepath.IsAbs(path), path)
		assert.True(t, strings.HasPrefix(path, root+string(filepath.Separator)), path)
	}
}

func TestLayoutSystemPathStripsRoot(t *testing.T) {
	root := t.TempDir()
	layout, err := NewLayout(root)
	require.NoError(t, err)

	assert.Equal(t, "/Library/PrivilegedHelperTools/com.desklink.core", layout.SystemPath(layout.HelperBinary()))
	assert.Equal(t, "/Library/Application Support/DeskLink/sunshine", layout.SystemPath(layout.SunshineConfigDir()))
}

func TestLayoutUserDataPaths(t *testing.T) {
	layout, err := NewLayout("")
	require.NoError(t, err)

	paths := layout.UserDataPaths("/Users/alice")

	assert.Equal(t, []string{
		"/Users/alice/Library/Application Support/DeskLink",
		"/Users/alice/Library/Caches/com.desklink.app",
		"/Users/alice/Library/Logs/DeskLink",
		"/Users/alice/Library/Preferences/com.desklink.app.plist",
		"/Users/alice/Library/WebKit/com.desklink.app",
	}, paths)

	for _, path := range paths {
		assert.NoError(t, ValidateOwnedPath(path), path)
	}
}

func TestValidateOwnedPath(t *testing.T) {
	testCases := []struct {
		name    string
		path    string
		isValid bool
	}{
		{name: "系统数据目录", path: "/Library/Application Support/DeskLink", isValid: true},
		{name: "用户缓存目录", path: "/Users/alice/Library/Caches/com.desklink.app", isValid: true},
		{name: "助手程序", path: "/Library/PrivilegedHelperTools/com.desklink.core", isValid: true},
		{name: "大小写不敏感", path: "/Library/Logs/DESKLINK", isValid: true},
		{name: "父目录不属于 DeskLink", path: "/Library/Application Support", isValid: false},
		{name: "用户自己的 Sunshine", path: "/Applications/Sunshine.app", isValid: false},
		{name: "含 .. 越界", path: "/Library/Application Support/DeskLink/../Other", isValid: false},
		{name: "含 .. 且前缀目录在前", path: "/Library/DeskLink/../../etc", isValid: false},
		{name: "相对路径", path: "DeskLink/sunshine", isValid: false},
		{name: "空路径", path: "", isValid: false},
		{name: "根目录", path: "/", isValid: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			err := ValidateOwnedPath(testCase.path)
			if testCase.isValid {
				assert.NoError(t, err)

				return
			}

			assert.ErrorIs(t, err, ErrPathInvalid)
		})
	}
}

func TestSunshineBinaryUsesExecutableOverride(t *testing.T) {
	layout, err := NewLayout("")
	require.NoError(t, err)

	overridden := layout.WithSunshineExecutable("Sunshine")

	assert.Equal(t, "/Library/Application Support/DeskLink/bin/Sunshine.app/Contents/MacOS/Sunshine", overridden.SunshineBinary())
	assert.Equal(t, layout.SunshineAppBundle(), overridden.SunshineAppBundle())
	assert.Equal(t, "/Library/Application Support/DeskLink/bin/Sunshine.app/Contents/MacOS/"+SunshineExecutableName, layout.SunshineBinary())
}

func TestSunshineBundleRelativePathIsInsideAppBundle(t *testing.T) {
	assert.Equal(t, "Contents/Resources/Sunshine.app", SunshineBundleRelativePath)
	assert.NotEmpty(t, SunshineExecutableName)
	assert.NotContains(t, SunshineExecutableName, "/")
}
