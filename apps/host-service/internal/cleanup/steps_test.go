// 校验清理步骤的路径校验与命令错误判断
// 创建日期：2026-12-05
// 修改日期：2026-12-05

package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoveOwnedPathRejectsPathsOutsideDeskLink(t *testing.T) {
	root := t.TempDir()
	foreignApp := filepath.Join(root, "Applications", "Sunshine.app")
	foreignSupport := filepath.Join(root, "Library", "Application Support", "Tailscale")
	writeTestFile(t, filepath.Join(foreignApp, "Contents", "Info.plist"))
	writeTestFile(t, filepath.Join(foreignSupport, "state.json"))
	current := newCleaner(Options{})

	for _, path := range []string{foreignApp, foreignSupport, "relative/DeskLink", root + "/../DeskLink"} {
		err := current.removeOwnedPath(path)

		require.ErrorIs(t, err, macdeploy.ErrPathInvalid, path)
	}

	assert.DirExists(t, foreignApp)
	assert.DirExists(t, foreignSupport)
}

func TestRemoveOwnedPathTreatsMissingPathAsSuccess(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "DeskLink")

	require.NoError(t, newCleaner(Options{}).removeOwnedPath(missing))
}

func TestRemoveOwnedPathDeletesDirectoryTree(t *testing.T) {
	target := filepath.Join(t.TempDir(), "DeskLink")
	writeTestFile(t, filepath.Join(target, "nested", "file.txt"))

	require.NoError(t, newCleaner(Options{}).removeOwnedPath(target))
	assert.NoDirExists(t, target)
}

func TestRemoveOwnedPathDoesNotFollowSymlinkToForeignTarget(t *testing.T) {
	root := t.TempDir()
	foreignDir := filepath.Join(root, "Tailscale")
	writeTestFile(t, filepath.Join(foreignDir, "state.json"))
	link := filepath.Join(root, "DeskLink")
	require.NoError(t, os.Symlink(foreignDir, link))

	require.NoError(t, newCleaner(Options{}).removeOwnedPath(link))

	assert.NoFileExists(t, link)
	assert.FileExists(t, filepath.Join(foreignDir, "state.json"), "只删除符号链接本身，不删除指向的目录")
}

func TestIsServiceNotLoaded(t *testing.T) {
	assert.True(t, isServiceNotLoaded(&macdeploy.ExitError{ExitCode: 113}))
	assert.True(t, isServiceNotLoaded(&macdeploy.ExitError{ExitCode: 3}))
	assert.True(t, isServiceNotLoaded(&macdeploy.ExitError{ExitCode: 5, Stderr: "Boot-out failed: Could not find specified service"}))
	assert.False(t, isServiceNotLoaded(&macdeploy.ExitError{ExitCode: 1, Stderr: "Operation not permitted"}))
	assert.False(t, isServiceNotLoaded(errors.New("启动命令失败")))
}

func TestIsExitCodeUnwrapsWrappedErrors(t *testing.T) {
	wrapped := errors.Join(errors.New("外层"), &macdeploy.ExitError{ExitCode: 1})

	assert.True(t, isExitCode(wrapped, 1))
	assert.False(t, isExitCode(wrapped, 2))
	assert.False(t, isExitCode(nil, 1))
}

func TestRunRecordsFailureWhenPacketFilterAnchorDirectoryIsNotReadable(t *testing.T) {
	state := newDeployment(t)
	require.NoError(t, os.RemoveAll(filepath.Join(state.layout.Root(), "etc", "pf.anchors")))
	writeTestFile(t, filepath.Join(state.layout.Root(), "etc", "pf.anchors"))
	runner := &fakeRunner{}

	report := Run(context.Background(), state.options(runner))

	require.Len(t, report.FailedSteps, 1)
	assert.Equal(t, stepRemovePacketFilter, report.FailedSteps[0].Step)
	assert.False(t, runner.hasCommand(pfctlCommand), "无法确认 anchor 文件时不执行 pfctl")
	assert.False(t, runner.hasCommand(bootoutCoreCommand))
	assertPathsRemoved(t, state.userPaths)
}
