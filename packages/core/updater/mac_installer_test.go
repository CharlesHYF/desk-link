// 校验 macOS 更新安装的挂载、替换脚本、取消与失败处理
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package updater

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testBundlePath = "/Applications/DeskLink.app"

// newMacFixture 返回假执行器：hdiutil attach 时在挂载点建出 DeskLink.app，其余命令成功。
func newMacFixture(t *testing.T, hasBundleInImage bool) (*MacInstaller, *fakeRunner, *[]string) {
	relaunched := []string{}
	runner := &fakeRunner{}
	runner.handler = func(call commandCall) ([]byte, error) {
		isAttach := call.name == "hdiutil" && len(call.args) > 0 && call.args[0] == "attach"
		if isAttach && hasBundleInImage {
			mountPoint := call.args[len(call.args)-2]
			if err := os.MkdirAll(filepath.Join(mountPoint, "DeskLink.app", "Contents"), 0o755); err != nil {
				return nil, err
			}
		}

		return nil, nil
	}

	installer := &MacInstaller{
		Runner:     runner,
		BundlePath: testBundlePath,
		HelperPath: "/Library/PrivilegedHelperTools/com.desklink.core",
		MountRoot:  t.TempDir(),
		Relaunch: func(bundlePath string) error {
			relaunched = append(relaunched, bundlePath)

			return nil
		},
	}

	return installer, runner, &relaunched
}

func TestMacInstallerReplacesBundleAndRelaunches(t *testing.T) {
	installer, runner, relaunched := newMacFixture(t, true)

	err := installer.Install(context.Background(), "/cache/DeskLink.dmg", Release{})
	require.NoError(t, err)

	require.Len(t, runner.calls, 3)
	attach := runner.calls[0]
	assert.Equal(t, "hdiutil", attach.name)
	assert.Equal(t, []string{"attach", "-nobrowse", "-readonly", "-mountpoint"}, attach.args[:4])
	assert.Equal(t, "/cache/DeskLink.dmg", attach.args[5])
	mountPoint := attach.args[4]

	script := runner.calls[1]
	assert.Equal(t, "osascript", script.name)
	scriptText := script.args[1]
	assert.True(t, strings.HasSuffix(scriptText, `" with administrator privileges`))
	assert.Contains(t, scriptText, "/Library/PrivilegedHelperTools/com.desklink.core")
	assert.Contains(t, scriptText, escapeAppleScriptString(filepath.Join(mountPoint, "DeskLink.app")))

	pauseIndex := strings.Index(scriptText, "pause-watch")
	replaceIndex := strings.Index(scriptText, `mv \"$BUNDLE\" \"$BACKUP\"`)
	resumeIndex := strings.Index(scriptText, "resume-watch")
	assert.True(t, pauseIndex >= 0 && pauseIndex < replaceIndex, "必须先暂停监视再替换")
	assert.True(t, resumeIndex >= 0, "必须登记恢复监视")
	assert.Contains(t, scriptText, "trap")
	assert.Contains(t, scriptText, "EXIT")

	assert.Equal(t, commandCall{name: "hdiutil", args: []string{"detach", mountPoint}}, runner.calls[2])
	assert.Equal(t, []string{testBundlePath}, *relaunched)
}

func TestMacInstallerQuotesPathsWithSpacesAndQuotes(t *testing.T) {
	script := buildReplaceScript("/Library/Helper Tools/it's", "/Applications/Desk Link.app", `/Volumes/mount "x"/DeskLink.app`)

	assert.Contains(t, script, `HELPER='/Library/Helper Tools/it'\\''s'`)
	assert.Contains(t, script, `BUNDLE='/Applications/Desk Link.app'`)
	assert.Contains(t, script, `SOURCE='/Volumes/mount \"x\"/DeskLink.app'`)
	assert.NotContains(t, script, "\n", "换行必须转义，整条脚本是一个 AppleScript 字符串")
}

func TestMacInstallerEscapesBackslashesInWindowsStylePaths(t *testing.T) {
	sourceBundle := `C:\Users\RUNNER~1\AppData\Local\Temp\mount\DeskLink.app`

	script := buildReplaceScript("/Library/PrivilegedHelperTools/com.desklink.core", testBundlePath, sourceBundle)

	assert.Contains(t, script, escapeAppleScriptString(sourceBundle))
	assert.NotContains(t, script, sourceBundle, "反斜杠必须转义为双反斜杠")
	assert.Contains(t, script, `SOURCE='C:\\Users\\RUNNER~1\\AppData\\Local\\Temp\\mount\\DeskLink.app'`)
}

func TestMacInstallerRefusesBundleOutsideApplications(t *testing.T) {
	for _, bundlePath := range []string{
		"",
		"/Volumes/DeskLink/DeskLink.app",
		"/private/var/folders/xx/AppTranslocation/ABC/d/DeskLink.app",
	} {
		installer, runner, relaunched := newMacFixture(t, true)
		installer.BundlePath = bundlePath

		err := installer.Install(context.Background(), "/cache/DeskLink.dmg", Release{})

		assert.ErrorIs(t, err, ErrBundleNotInstalled, bundlePath)
		assert.Empty(t, runner.calls, "不应执行任何命令")
		assert.Empty(t, *relaunched)
	}
}

func TestMacInstallerDetachesWhenImageHasNoBundle(t *testing.T) {
	installer, runner, relaunched := newMacFixture(t, false)

	err := installer.Install(context.Background(), "/cache/DeskLink.dmg", Release{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "DeskLink.app")
	require.Len(t, runner.calls, 2)
	assert.Equal(t, "detach", runner.calls[1].args[0])
	assert.Empty(t, *relaunched)
}

func TestMacInstallerMapsAuthorizationCancel(t *testing.T) {
	installer, runner, relaunched := newMacFixture(t, true)
	baseHandler := runner.handler
	runner.handler = func(call commandCall) ([]byte, error) {
		if call.name == "osascript" {
			return []byte("execution error: User canceled. (-128)"), errors.New("exit status 1")
		}

		return baseHandler(call)
	}

	err := installer.Install(context.Background(), "/cache/DeskLink.dmg", Release{})

	assert.ErrorIs(t, err, ErrInstallCanceled)
	assert.Empty(t, *relaunched)
	assert.Equal(t, "detach", runner.calls[len(runner.calls)-1].args[0], "取消后也要卸载映像")
}

func TestMacInstallerKeepsOldAppWhenReplaceFails(t *testing.T) {
	installer, runner, relaunched := newMacFixture(t, true)
	baseHandler := runner.handler
	runner.handler = func(call commandCall) ([]byte, error) {
		if call.name == "osascript" {
			return []byte("mv: Permission denied"), errors.New("exit status 1")
		}

		return baseHandler(call)
	}

	err := installer.Install(context.Background(), "/cache/DeskLink.dmg", Release{})

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrInstallCanceled)
	assert.Empty(t, *relaunched, "替换失败不能重新打开应用")
}

func TestMacInstallerForcesDetachWhenNormalDetachFails(t *testing.T) {
	installer, runner, _ := newMacFixture(t, true)
	baseHandler := runner.handler
	runner.handler = func(call commandCall) ([]byte, error) {
		isPlainDetach := call.name == "hdiutil" && len(call.args) == 2 && call.args[0] == "detach"
		if isPlainDetach {
			return nil, errors.New("resource busy")
		}

		return baseHandler(call)
	}

	require.NoError(t, installer.Install(context.Background(), "/cache/DeskLink.dmg", Release{}))

	last := runner.calls[len(runner.calls)-1]
	assert.Equal(t, "detach", last.args[0])
	assert.Equal(t, "-force", last.args[1])
}

func TestMacInstallerReportsAttachFailure(t *testing.T) {
	installer, runner, _ := newMacFixture(t, true)
	runner.handler = func(call commandCall) ([]byte, error) {
		return nil, errors.New("image corrupt")
	}

	err := installer.Install(context.Background(), "/cache/DeskLink.dmg", Release{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "挂载")
	assert.Len(t, runner.calls, 1)
}

func TestDetachedRelaunchPassesMaintenanceArgumentSeparately(t *testing.T) {
	command := createDetachedRelaunchCommand("/Applications/DeskLink 测试.app")

	require.Equal(t, []string{
		"/bin/sh",
		"-c",
		`sleep 1; open -n "$1" --args "$2"`,
		"sh",
		"/Applications/DeskLink 测试.app",
		MaintenanceRelaunchArgument,
	}, command.Args)
}
