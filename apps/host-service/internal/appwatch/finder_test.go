//go:build !windows

// 校验副本查找器的目录扫描、Spotlight 合并与过滤规则
// 创建日期：2026-12-05
// 修改日期：2026-12-09

package appwatch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const infoPlistTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key>
	<string>DeskLink</string>
	<key>CFBundleIdentifier</key>
	<string>BUNDLE_ID</string>
	<key>CFBundleVersion</key>
	<string>1</string>
</dict>
</plist>
`

// fakeRunner 记录命令并返回预设输出，测试里不执行任何真实命令。
type fakeRunner struct {
	commands []string
	output   string
	err      error
	// errorsByCommand 按命令全文指定失败，优先于 err。
	errorsByCommand map[string]error
}

// Run 记录命令全文并返回预设结果。
func (runner *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	command := strings.Join(append([]string{name}, args...), " ")
	runner.commands = append(runner.commands, command)

	commandErr, hasCommandErr := runner.errorsByCommand[command]
	if hasCommandErr {
		return nil, commandErr
	}

	return []byte(runner.output), runner.err
}

// newTestLayout 创建以临时目录为根的部署布局。
func newTestLayout(t *testing.T) macdeploy.Layout {
	t.Helper()

	layout, err := macdeploy.NewLayout(t.TempDir())
	require.NoError(t, err)

	return layout
}

// writeBundle 在 appPath 下创建带指定应用标识的 Info.plist。
func writeBundle(t *testing.T, appPath string, bundleID string) {
	t.Helper()

	contentsDir := filepath.Join(appPath, "Contents")
	require.NoError(t, os.MkdirAll(contentsDir, 0o755))

	content := strings.ReplaceAll(infoPlistTemplate, "BUNDLE_ID", bundleID)
	require.NoError(t, os.WriteFile(filepath.Join(contentsDir, "Info.plist"), []byte(content), 0o644))
}

func TestFindCopiesReturnsOnlyValidCopiesOutsideTrash(t *testing.T) {
	layout := newTestLayout(t)
	root := layout.Root()
	systemCopy := filepath.Join(root, "Applications", "DeskLink.app")
	userCopy := filepath.Join(root, "Users", "a", "Applications", "Tools", "DeskLink.app")
	writeBundle(t, systemCopy, macdeploy.AppBundleID)
	writeBundle(t, userCopy, macdeploy.AppBundleID)
	writeBundle(t, filepath.Join(root, "Users", "a", ".Trash", "DeskLink.app"), macdeploy.AppBundleID)
	writeBundle(t, filepath.Join(root, "Applications", "Other.app"), "com.example.other")

	finder := SystemCopyFinder{Layout: layout, Runner: &fakeRunner{}}

	copies, err := finder.FindCopies(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []string{systemCopy, userCopy}, copies)
}

func TestFindCopiesStillScansDirectoriesWhenSpotlightFails(t *testing.T) {
	layout := newTestLayout(t)
	systemCopy := filepath.Join(layout.Root(), "Applications", "DeskLink.app")
	writeBundle(t, systemCopy, macdeploy.AppBundleID)
	runner := &fakeRunner{err: errors.New("mdfind 被关闭")}

	copies, err := SystemCopyFinder{Layout: layout, Runner: runner}.FindCopies(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []string{systemCopy}, copies)
	assert.Equal(t, []string{`mdfind kMDItemCFBundleIdentifier == "com.desklink.app"`}, runner.commands)
}

func TestFindCopiesMergesSpotlightResultsAndDeduplicates(t *testing.T) {
	layout := newTestLayout(t)
	root := layout.Root()
	scannedCopy := filepath.Join(root, "Applications", "DeskLink.app")
	externalCopy := filepath.Join(root, "Volumes", "Backup", "DeskLink.app")
	trashCopy := filepath.Join(root, ".Trashes", "501", "DeskLink.app")
	wrongIDCopy := filepath.Join(root, "Volumes", "Backup", "Wrong.app")
	writeBundle(t, scannedCopy, macdeploy.AppBundleID)
	writeBundle(t, externalCopy, macdeploy.AppBundleID)
	writeBundle(t, trashCopy, macdeploy.AppBundleID)
	writeBundle(t, wrongIDCopy, "com.example.other")

	output := strings.Join([]string{scannedCopy, externalCopy, trashCopy, wrongIDCopy, filepath.Join(root, "Missing.app"), ""}, "\n")
	finder := SystemCopyFinder{Layout: layout, Runner: &fakeRunner{output: output}}

	copies, err := finder.FindCopies(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []string{scannedCopy, externalCopy}, copies)
}

func TestFindCopiesSkipsSharedHiddenUsersAndRespectsDepthLimit(t *testing.T) {
	layout := newTestLayout(t)
	root := layout.Root()
	deepestAllowed := filepath.Join(root, "Applications", "Group", "Sub", "DeskLink.app")
	tooDeep := filepath.Join(root, "Applications", "Group", "Sub", "More", "DeskLink.app")
	sharedCopy := filepath.Join(root, "Users", "Shared", "Applications", "DeskLink.app")
	hiddenUserCopy := filepath.Join(root, "Users", ".hidden", "Applications", "DeskLink.app")
	nestedInApp := filepath.Join(root, "Applications", "Host.app", "Contents", "DeskLink.app")
	writeBundle(t, deepestAllowed, macdeploy.AppBundleID)
	writeBundle(t, tooDeep, macdeploy.AppBundleID)
	writeBundle(t, sharedCopy, macdeploy.AppBundleID)
	writeBundle(t, hiddenUserCopy, macdeploy.AppBundleID)
	writeBundle(t, nestedInApp, macdeploy.AppBundleID)
	writeBundle(t, filepath.Join(root, "Applications", "Host.app"), "com.example.host")

	copies, err := SystemCopyFinder{Layout: layout}.FindCopies(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []string{deepestAllowed}, copies)
}

func TestFindCopiesHonorsExplicitUsersRoot(t *testing.T) {
	layout := newTestLayout(t)
	usersRoot := t.TempDir()
	userCopy := filepath.Join(usersRoot, "bob", "Applications", "DeskLink.app")
	writeBundle(t, userCopy, macdeploy.AppBundleID)

	copies, err := SystemCopyFinder{Layout: layout, UsersRoot: usersRoot}.FindCopies(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []string{userCopy}, copies)
}

func TestFindCopiesWithoutAnyDirectoriesReturnsEmpty(t *testing.T) {
	copies, err := SystemCopyFinder{Layout: newTestLayout(t)}.FindCopies(context.Background())

	require.NoError(t, err)
	assert.Empty(t, copies)
}

func TestFindCopiesRejectsUnparsablePlistFromScanButAcceptsFromSpotlight(t *testing.T) {
	layout := newTestLayout(t)
	root := layout.Root()
	scannedBinary := filepath.Join(root, "Applications", "DeskLink.app")
	spotlightBinary := filepath.Join(root, "Volumes", "Backup", "DeskLink.app")

	for _, appPath := range []string{scannedBinary, spotlightBinary} {
		contentsDir := filepath.Join(appPath, "Contents")
		require.NoError(t, os.MkdirAll(contentsDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(contentsDir, "Info.plist"), []byte("bplist00\x00\x01"), 0o644))
	}

	finder := SystemCopyFinder{Layout: layout, Runner: &fakeRunner{output: spotlightBinary + "\n"}}

	copies, err := finder.FindCopies(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []string{spotlightBinary}, copies)
}

func TestFindCopiesReturnsErrorWhenContextCancelled(t *testing.T) {
	layout := newTestLayout(t)
	writeBundle(t, filepath.Join(layout.Root(), "Applications", "DeskLink.app"), macdeploy.AppBundleID)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := SystemCopyFinder{Layout: layout}.FindCopies(ctx)

	require.ErrorIs(t, err, context.Canceled)
}

func TestReadBundleIdentifier(t *testing.T) {
	layout := newTestLayout(t)
	appPath := filepath.Join(layout.Root(), "DeskLink.app")
	writeBundle(t, appPath, macdeploy.AppBundleID)

	identifier, err := ReadBundleIdentifier(appPath)
	require.NoError(t, err)
	assert.Equal(t, macdeploy.AppBundleID, identifier)

	_, err = ReadBundleIdentifier(filepath.Join(layout.Root(), "Missing.app"))
	require.ErrorIs(t, err, os.ErrNotExist)

	brokenPath := filepath.Join(layout.Root(), "Broken.app")
	require.NoError(t, os.MkdirAll(filepath.Join(brokenPath, "Contents"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(brokenPath, "Contents", "Info.plist"), []byte("<plist><dict><key>CFBundleName</key><string>x</string></dict></plist>"), 0o644))

	_, err = ReadBundleIdentifier(brokenPath)
	require.ErrorIs(t, err, ErrPlistUnsupported)
}

func TestHasTrashSegment(t *testing.T) {
	assert.True(t, hasTrashSegment("/Users/a/.Trash/DeskLink.app"))
	assert.True(t, hasTrashSegment("/Volumes/X/.Trashes/501/DeskLink.app"))
	assert.False(t, hasTrashSegment("/Applications/Trash.app"))
	assert.False(t, hasTrashSegment("/Applications/DeskLink.app"))
}

func TestFindCopiesReturnsFailureForUnreadableApplicationDirectory(t *testing.T) {
	layout := newTestLayout(t)
	applications := filepath.Join(layout.Root(), "Applications")
	require.NoError(t, os.WriteFile(applications, []byte("无法枚举的测试目录"), 0o600))

	finder := SystemCopyFinder{Layout: layout}
	copies, err := finder.FindCopies(context.Background())

	require.Error(t, err)
	require.Empty(t, copies)
}

func TestFindCopiesKeepsVerifiedAlternativeWhenAnotherDirectoryFails(t *testing.T) {
	layout := newTestLayout(t)
	applications := filepath.Join(layout.Root(), "Applications")
	require.NoError(t, os.WriteFile(applications, []byte("无法枚举的目录"), 0o600))
	validCopy := filepath.Join(layout.Root(), "Users", "charles", "Applications", "DeskLink.app")
	writeBundle(t, validCopy, macdeploy.AppBundleID)

	copies, err := (SystemCopyFinder{Layout: layout}).FindCopies(context.Background())

	require.NoError(t, err)
	require.Equal(t, []string{validCopy}, copies)
}
