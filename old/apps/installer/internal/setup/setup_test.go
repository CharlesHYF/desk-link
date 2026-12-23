// 安装引擎的全新安装流程测试与三个测试文件共用的测试辅助
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package setup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/payload"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/progress"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys/winsysfake"
)

const (
	testRequiredBytes   int64 = 10 << 20
	foreignServiceName        = "SunshineService"
	foreignFirewallName       = "Tailscale-In"
	selfExeContent            = "installer-binary"
	largeSelfExeBytes   int64 = 100 << 20
	smallSelfExeBytes   int64 = 1 << 20
)

// fakePayload 是测试用组件包，把 files 写入目标目录，可在写入指定数量的文件后失败。
type fakePayload struct {
	version       string
	files         map[string]string
	requiredBytes int64
	failAfter     int
	extractErr    error
	onExtract     func()
}

// newFakePayload 创建不会失败的测试组件包。
func newFakePayload(version string, files map[string]string) *fakePayload {
	return &fakePayload{version: version, files: files, requiredBytes: testRequiredBytes, failAfter: -1}
}

func (payload *fakePayload) ProductVersion() string {
	return payload.version
}

func (payload *fakePayload) RequiredBytes() int64 {
	return payload.requiredBytes
}

func (payload *fakePayload) Extract(ctx context.Context, destDir string, onProgress func(written int64, total int64)) ([]string, error) {
	names := []string{}

	for name := range payload.files {
		names = append(names, name)
	}

	sort.Strings(names)

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, err
	}

	written := []string{}

	for index, name := range names {
		if payload.failAfter >= 0 && index >= payload.failAfter {
			if payload.onExtract != nil {
				payload.onExtract()
			}

			return written, payload.extractErr
		}

		target := filepath.Join(destDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return written, err
		}

		if err := os.WriteFile(target, []byte(payload.files[name]), 0o644); err != nil {
			return written, err
		}

		written = append(written, target)

		if onProgress != nil {
			onProgress(int64(index+1)*payload.requiredBytes/int64(len(names)), payload.requiredBytes)
		}
	}

	return written, nil
}

// testEnvironment 汇总一次安装测试需要的目录、内存系统与进度记录。
type testEnvironment struct {
	t           *testing.T
	root        string
	roots       layout.Roots
	layout      layout.Layout
	fake        *winsysfake.Fake
	deps        Dependencies
	selfExePath string
	events      []progress.Progress
}

// newTestEnvironment 在临时目录下创建系统目录根、安装器自身文件与内存系统，并预置不属于 DeskLink 的服务与规则。
func newTestEnvironment(t *testing.T) *testEnvironment {
	t.Helper()

	root := t.TempDir()
	roots := layout.Roots{
		ProgramFiles:   filepath.Join(root, "ProgramFiles"),
		ProgramData:    filepath.Join(root, "ProgramData"),
		CommonPrograms: filepath.Join(root, "Programs"),
		CommonDesktop:  filepath.Join(root, "Desktop"),
	}

	installLayout, err := layout.New(roots, "")
	require.NoError(t, err)

	selfExePath := filepath.Join(root, "setup.exe")
	require.NoError(t, os.WriteFile(selfExePath, []byte(selfExeContent), 0o755))

	fake := winsysfake.New()
	fake.SeedService(winsys.ServiceSpec{Name: foreignServiceName, BinaryPath: `C:\Sunshine\sunshinesvc.exe`}, winsys.ServiceStateRunning)
	fake.SeedFirewallRule(winsys.FirewallRule{Name: foreignFirewallName, ProgramPath: `C:\Tailscale\tailscaled.exe`})

	system := fake.System()

	return &testEnvironment{
		t:      t,
		root:   root,
		roots:  roots,
		layout: installLayout,
		fake:   fake,
		deps: Dependencies{
			Services:  system.Services,
			Firewall:  system.Firewall,
			Registry:  system.Registry,
			Shortcuts: system.Shortcuts,
			Processes: system.Processes,
			Info:      system.Info,
			Files:     system.Files,
		},
		selfExePath: selfExePath,
	}
}

// options 返回使用 payload 的安装选项。
func (env *testEnvironment) options(payload Payload, isDesktopShortcut bool) Options {
	return Options{
		Layout:                env.layout,
		Payload:               payload,
		CreateDesktopShortcut: isDesktopShortcut,
		SelfExePath:           env.selfExePath,
		LogPath:               filepath.Join(env.root, "setup.log"),
	}
}

// reporter 返回把进度事件追加到 env.events 的 Reporter。
func (env *testEnvironment) reporter() progress.Reporter {
	return func(event progress.Progress) {
		env.events = append(env.events, event)
	}
}

// install 以背景 ctx 执行一次安装并记录进度事件。
func (env *testEnvironment) install(payload Payload, isDesktopShortcut bool) (Result, error) {
	env.events = nil

	return Run(context.Background(), env.options(payload, isDesktopShortcut), env.deps, env.reporter())
}

// collapseEvents 把进度事件转为"步骤:状态"列表，连续重复的项只保留一个。
func collapseEvents(events []progress.Progress) []string {
	collapsed := []string{}

	for _, event := range events {
		label := event.StepID + ":" + string(event.State)
		if len(collapsed) > 0 && collapsed[len(collapsed)-1] == label {
			continue
		}

		collapsed = append(collapsed, label)
	}

	return collapsed
}

// filterEvents 返回指定状态的事件的步骤 ID，保持出现顺序。
func filterEvents(events []progress.Progress, state progress.StepState) []string {
	stepIDs := []string{}

	for _, event := range events {
		if event.State == state {
			stepIDs = append(stepIDs, event.StepID)
		}
	}

	return stepIDs
}

// indexOfCall 返回调用记录里首次出现 call 的下标，没有时返回 -1。
func indexOfCall(calls []string, call string) int {
	for index, recorded := range calls {
		if recorded == call {
			return index
		}
	}

	return -1
}

// lastIndexOfPrefix 返回调用记录里最后一个以 prefix 开头的下标，没有时返回 -1。
func lastIndexOfPrefix(calls []string, prefix string) int {
	for index := len(calls) - 1; index >= 0; index-- {
		if strings.HasPrefix(calls[index], prefix) {
			return index
		}
	}

	return -1
}

// firstIndexOfPrefix 返回调用记录里第一个以 prefix 开头的下标，没有时返回 -1。
func firstIndexOfPrefix(calls []string, prefix string) int {
	for index, recorded := range calls {
		if strings.HasPrefix(recorded, prefix) {
			return index
		}
	}

	return -1
}

// assertForeignUntouched 断言不属于 DeskLink 的服务与规则仍在，且没有任何调用涉及它们。
func assertForeignUntouched(t *testing.T, env *testEnvironment) {
	t.Helper()

	assert.True(t, env.fake.HasService(foreignServiceName), "不属于 DeskLink 的服务被删除")
	assert.Equal(t, winsys.ServiceStateRunning, env.fake.ServiceState(foreignServiceName))

	_, isRulePresent := env.fake.FirewallRule(foreignFirewallName)
	assert.True(t, isRulePresent, "不属于 DeskLink 的防火墙规则被删除")

	for _, call := range env.fake.Calls() {
		assert.NotContains(t, call, foreignServiceName)
		assert.NotContains(t, call, foreignFirewallName)
	}
}

func TestRunFreshInstall(t *testing.T) {
	env := newTestEnvironment(t)
	payload := newFakePayload("1.0.0", map[string]string{
		"desklink.exe":             "desktop",
		"desk-link.exe":            "core",
		"sunshine/sunshinesvc.exe": "sunshine",
		"moonlight/Moonlight.exe":  "moonlight",
	})

	result, err := env.install(payload, true)
	require.NoError(t, err)

	assert.Equal(t, Result{IsUpgrade: false, PreviousVersion: "", InstallDir: env.layout.InstallDir()}, result)

	for relativePath, content := range payload.files {
		actual, readErr := os.ReadFile(filepath.Join(env.layout.InstallDir(), filepath.FromSlash(relativePath)))
		require.NoError(t, readErr)
		assert.Equal(t, content, string(actual))
	}

	uninstaller, err := os.ReadFile(env.layout.UninstallerExe())
	require.NoError(t, err)
	assert.Equal(t, selfExeContent, string(uninstaller))

	assert.ElementsMatch(t, []string{layout.ServiceSunshineName, layout.ServiceCoreName, foreignServiceName}, env.fake.ServiceNames())

	assert.Equal(t, winsys.ServiceStateStopped, env.fake.ServiceState(layout.ServiceSunshineName), "desk-link-sunshine 手动启动，安装结束时不应运行")
	assert.Equal(t, winsys.ServiceStateRunning, env.fake.ServiceState(layout.ServiceCoreName))

	sunshineSpec, isSunshineFound := env.fake.ServiceSpec(layout.ServiceSunshineName)
	require.True(t, isSunshineFound)
	assert.Equal(t, winsys.ServiceStartManual, sunshineSpec.StartType)

	coreSpec, isCoreFound := env.fake.ServiceSpec(layout.ServiceCoreName)
	require.True(t, isCoreFound)
	assert.Equal(t, winsys.ServiceStartAutomatic, coreSpec.StartType)

	for _, definition := range env.layout.Services() {
		spec, isFound := env.fake.ServiceSpec(definition.Name)
		require.True(t, isFound)
		assert.Equal(t, definition.BinaryPath, spec.BinaryPath)
		assert.Equal(t, definition.Args, spec.Args)
	}

	assert.Equal(t, []string{"DeskLink Desktop", "DeskLink Service", foreignFirewallName}, env.fake.FirewallNames())

	for _, definition := range env.layout.FirewallRules() {
		rule, isFound := env.fake.FirewallRule(definition.Name)
		require.True(t, isFound)
		assert.Equal(t, definition.ProgramPath, rule.ProgramPath)
	}

	entry, isFound := env.fake.UninstallEntry(layout.UninstallKeyName)
	require.True(t, isFound)
	assert.Equal(t, winsys.UninstallEntry{
		KeyName:         "DeskLink",
		DisplayName:     "DeskLink",
		DisplayVersion:  "1.0.0",
		DisplayIcon:     env.layout.IconFile(),
		Publisher:       "DeskLink 项目",
		UninstallString: env.layout.UninstallString(),
		InstallLocation: env.layout.InstallDir(),
		EstimatedSizeKB: uint32((testRequiredBytes + int64(len(selfExeContent))) / 1024),
	}, entry)

	assertShortcuts(t, env, true)
	assertMarker(t, env, payload)

	dataDir := env.layout.DataDir()
	assert.Equal(t, []string{dataDir}, env.fake.SecuredDataDirs())
	assert.DirExists(t, env.layout.SunshineConfigDir())
	assert.DirExists(t, env.layout.LogsDir())
	assert.NoDirExists(t, env.layout.InstallDir()+".backup")

	assertForeignUntouched(t, env)
}

// assertShortcuts 断言开始菜单两个快捷方式的内容，以及桌面快捷方式是否存在。
func assertShortcuts(t *testing.T, env *testEnvironment, isDesktopExpected bool) {
	t.Helper()

	startMenu, isFound := env.fake.Shortcut(env.layout.StartMenuShortcut())
	require.True(t, isFound)
	assert.Equal(t, env.layout.DesktopExe(), startMenu.TargetPath)
	assert.Equal(t, env.layout.InstallDir(), startMenu.WorkingDir)

	uninstall, isFound := env.fake.Shortcut(env.layout.UninstallShortcut())
	require.True(t, isFound)
	assert.Equal(t, env.layout.UninstallerExe(), uninstall.TargetPath)
	assert.Equal(t, "--uninstall", uninstall.Arguments)

	desktop, isDesktopPresent := env.fake.Shortcut(env.layout.DesktopShortcut())
	assert.Equal(t, isDesktopExpected, isDesktopPresent)

	if isDesktopExpected {
		assert.Equal(t, env.layout.DesktopExe(), desktop.TargetPath)
	}
}

// assertMarker 断言 desklink-install.json 记录了版本、安装时间与文件列表。
func assertMarker(t *testing.T, env *testEnvironment, payload *fakePayload) {
	t.Helper()

	content, err := os.ReadFile(env.layout.MarkerFile())
	require.NoError(t, err)

	var marker InstallMarkerDTO
	require.NoError(t, json.Unmarshal(content, &marker))

	assert.Equal(t, payload.version, marker.ProductVersion)
	assert.NotEmpty(t, marker.InstalledAt)

	expectedFiles := []string{"uninstall.exe"}

	for name := range payload.files {
		expectedFiles = append(expectedFiles, name)
	}

	assert.ElementsMatch(t, expectedFiles, marker.Files)
}

func TestRunReportsStepsInOrder(t *testing.T) {
	env := newTestEnvironment(t)

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)
	require.NoError(t, err)

	assert.Equal(t, []string{
		"check-space:running", "check-space:done",
		"stop-services:skipped",
		"stop-processes:skipped",
		"copy-files:running", "copy-files:done",
		"create-data-dir:running", "create-data-dir:done",
		"register-services:running", "register-services:done",
		"add-firewall-rules:running", "add-firewall-rules:done",
		"write-uninstall-entry:running", "write-uninstall-entry:done",
		"create-shortcuts:running", "create-shortcuts:done",
		"start-services:running", "start-services:done",
	}, collapseEvents(env.events))

	lastPercent := -1

	for _, event := range env.events {
		assert.GreaterOrEqual(t, event.Percent, lastPercent, "进度百分比不应回退: %s", event.StepID)
		assert.NotEmpty(t, event.Title)

		lastPercent = event.Percent
	}

	assert.Equal(t, 100, env.events[len(env.events)-1].Percent)
}

// countCallsWithPrefix 统计以 prefix 开头的调用记录条数。
func countCallsWithPrefix(calls []string, prefix string) int {
	count := 0

	for _, call := range calls {
		if strings.HasPrefix(call, prefix) {
			count++
		}
	}

	return count
}

func TestRunStartsOnlyAutomaticServiceAfterEverythingElse(t *testing.T) {
	env := newTestEnvironment(t)

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)
	require.NoError(t, err)

	calls := env.fake.Calls()

	coreStart := indexOfCall(calls, "service.start desk-link")

	require.NotEqual(t, -1, coreStart)
	assert.Equal(t, -1, indexOfCall(calls, "service.start desk-link-sunshine"), "desk-link-sunshine 由 desk-link 启停，安装流程不得启动")
	assert.Equal(t, 1, countCallsWithPrefix(calls, "service.start"), "只应启动 desk-link 一个服务")
	assert.Less(t, lastIndexOfPrefix(calls, "shortcut.create"), coreStart)
	assert.Less(t, indexOfCall(calls, "service.create desk-link-sunshine"), indexOfCall(calls, "service.create desk-link"))
	assert.Equal(t, -1, firstIndexOfPrefix(calls, "service.delete"), "成功安装不应删除任何服务")
}

func TestRunWithoutDesktopShortcut(t *testing.T) {
	env := newTestEnvironment(t)

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), false)
	require.NoError(t, err)

	assertShortcuts(t, env, false)
	assert.Equal(t, []string{env.layout.StartMenuShortcut(), env.layout.UninstallShortcut()}, sortedStrings(env.fake.ShortcutPaths()))
}

func sortedStrings(values []string) []string {
	sorted := append([]string{}, values...)
	sort.Strings(sorted)

	return sorted
}

func TestRunDiskInsufficientWritesNothing(t *testing.T) {
	env := newTestEnvironment(t)
	payload := newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"})
	neededBytes := payload.requiredBytes + int64(len(selfExeContent)) + diskMarginBytes
	env.fake.SetFreeBytes(uint64(neededBytes) - 1)

	_, err := env.install(payload, true)
	require.Error(t, err)

	assert.ErrorIs(t, err, ErrDiskInsufficient)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepCheckSpace, installError.StepID)
	assert.Equal(t, ReasonDiskInsufficient, installError.Reason)
	assert.Equal(t, filepath.Join(env.root, "setup.log"), installError.LogPath)
	assert.Contains(t, installError.Cause.Error(), fmt.Sprint(neededBytes))
	assert.Contains(t, installError.Cause.Error(), fmt.Sprint(neededBytes-1))

	assert.NoDirExists(t, env.layout.InstallDir())
	assert.NoDirExists(t, env.layout.DataDir())
	assert.Equal(t, []string{foreignServiceName}, env.fake.ServiceNames())
	assert.Equal(t, []string{foreignFirewallName}, env.fake.FirewallNames())
	assert.Empty(t, env.fake.ShortcutPaths())
	assert.Equal(t, []string{"check-space:running", "check-space:failed"}, collapseEvents(env.events))
}

func TestRunDiskExactlyEnoughSucceeds(t *testing.T) {
	env := newTestEnvironment(t)
	payload := newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"})
	neededBytes := payload.requiredBytes + int64(len(selfExeContent)) + diskMarginBytes
	env.fake.SetFreeBytes(uint64(neededBytes))

	_, err := env.install(payload, true)

	require.NoError(t, err)
}

// resizeSelfExe 把安装器自身文件扩展为 sizeBytes 字节的稀疏文件，返回文件大小。
func resizeSelfExe(t *testing.T, env *testEnvironment, sizeBytes int64) int64 {
	t.Helper()

	require.NoError(t, os.Truncate(env.selfExePath, sizeBytes))

	return sizeBytes
}

func TestRunDiskInsufficientCountsUninstallerCopy(t *testing.T) {
	env := newTestEnvironment(t)
	payload := newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"})
	resizeSelfExe(t, env, largeSelfExeBytes)
	env.fake.SetFreeBytes(uint64(payload.requiredBytes + diskMarginBytes))

	_, err := env.install(payload, true)
	require.Error(t, err)

	assert.ErrorIs(t, err, ErrDiskInsufficient)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepCheckSpace, installError.StepID)
	assert.Equal(t, ReasonDiskInsufficient, installError.Reason)
	assert.NoDirExists(t, env.layout.InstallDir())
	assert.NoDirExists(t, env.layout.DataDir())
}

func TestRunDiskBoundaryIncludesSelfExeSize(t *testing.T) {
	env := newTestEnvironment(t)
	payload := newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"})
	selfExeBytes := resizeSelfExe(t, env, smallSelfExeBytes)
	neededBytes := payload.requiredBytes + selfExeBytes + diskMarginBytes

	env.fake.SetFreeBytes(uint64(neededBytes) - 1)

	_, err := env.install(payload, true)
	require.Error(t, err)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.ErrorIs(t, err, ErrDiskInsufficient)
	assert.Equal(t, progress.StepCheckSpace, installError.StepID)
	assert.Contains(t, installError.Cause.Error(), fmt.Sprint(neededBytes))
	assert.Contains(t, installError.Cause.Error(), fmt.Sprint(neededBytes-1))
	assert.NoDirExists(t, env.layout.InstallDir())

	env.fake.SetFreeBytes(uint64(neededBytes))

	_, err = env.install(payload, true)

	require.NoError(t, err)
}

func TestRunWritesUninstallEntrySizeIncludingSelfExe(t *testing.T) {
	env := newTestEnvironment(t)
	payload := newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"})
	selfExeBytes := resizeSelfExe(t, env, smallSelfExeBytes)

	_, err := env.install(payload, true)
	require.NoError(t, err)

	entry, isFound := env.fake.UninstallEntry(layout.UninstallKeyName)
	require.True(t, isFound)
	assert.Equal(t, uint32((payload.requiredBytes+selfExeBytes)/1024), entry.EstimatedSizeKB)
}

func TestRequiredInstallBytesAddsSelfExeSize(t *testing.T) {
	env := newTestEnvironment(t)
	payload := newFakePayload("1.0.0", nil)
	selfExeBytes := resizeSelfExe(t, env, smallSelfExeBytes)

	requiredBytes, err := RequiredInstallBytes(payload, env.selfExePath)
	require.NoError(t, err)
	assert.Equal(t, payload.requiredBytes+selfExeBytes, requiredBytes)

	payload.requiredBytes = -5

	requiredBytes, err = RequiredInstallBytes(payload, env.selfExePath)
	require.NoError(t, err)
	assert.Equal(t, selfExeBytes, requiredBytes)
}

func TestRequiredInstallBytesFailsWithoutReadableSelfExe(t *testing.T) {
	env := newTestEnvironment(t)
	payload := newFakePayload("1.0.0", nil)

	_, err := RequiredInstallBytes(payload, "")
	assert.Error(t, err)

	_, err = RequiredInstallBytes(payload, filepath.Join(env.root, "missing-setup.exe"))
	require.Error(t, err)
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.NotErrorIs(t, err, ErrDiskInsufficient)
}

func TestRunFailsWhenSelfExeFileMissing(t *testing.T) {
	env := newTestEnvironment(t)
	options := env.options(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)
	options.SelfExePath = filepath.Join(env.root, "missing-setup.exe")

	_, err := Run(context.Background(), options, env.deps, nil)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepCheckSpace, installError.StepID)
	assert.NotErrorIs(t, err, ErrDiskInsufficient)
	assert.NotEqual(t, ReasonDiskInsufficient, installError.Reason)
	assert.NoDirExists(t, env.layout.InstallDir())
}

func TestRunQueryFreeBytesFailureFailsCheckSpace(t *testing.T) {
	env := newTestEnvironment(t)
	env.fake.SetError(winsysfake.MethodInfoFreeBytes, "", errors.New("查询失败"))

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepCheckSpace, installError.StepID)
	assert.NotErrorIs(t, err, ErrDiskInsufficient)
	assert.NoDirExists(t, env.layout.InstallDir())
}

func TestRunDataDirIsSecuredAndKeepsExistingFiles(t *testing.T) {
	env := newTestEnvironment(t)
	existingFile := filepath.Join(env.layout.SunshineConfigDir(), "credentials.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(existingFile), 0o755))
	require.NoError(t, os.WriteFile(existingFile, []byte("keep"), 0o600))

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)
	require.NoError(t, err)

	content, err := os.ReadFile(existingFile)
	require.NoError(t, err)
	assert.Equal(t, "keep", string(content))
	assert.Equal(t, []string{env.layout.DataDir()}, env.fake.SecuredDataDirs())
}

func TestRunRejectsIncompleteOptions(t *testing.T) {
	env := newTestEnvironment(t)

	_, err := Run(context.Background(), Options{Layout: env.layout}, env.deps, nil)
	assert.ErrorIs(t, err, ErrOptionsInvalid)

	incompleteDeps := env.deps
	incompleteDeps.Files = nil

	_, err = Run(context.Background(), env.options(newFakePayload("1.0.0", nil), true), incompleteDeps, nil)
	assert.ErrorIs(t, err, ErrOptionsInvalid)

	_, err = Run(context.Background(), Options{Payload: newFakePayload("1.0.0", nil)}, env.deps, nil)
	assert.ErrorIs(t, err, ErrOptionsInvalid)

	assert.Empty(t, env.fake.Calls())
}

func TestRunFailsWhenSelfExePathMissing(t *testing.T) {
	env := newTestEnvironment(t)
	options := env.options(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)
	options.SelfExePath = ""

	_, err := Run(context.Background(), options, env.deps, nil)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepCheckSpace, installError.StepID)
	assert.NotErrorIs(t, err, ErrDiskInsufficient)
	assert.NoDirExists(t, env.layout.InstallDir())
}

func TestRunInstallsIntoExistingEmptyDirWithoutDeletingIt(t *testing.T) {
	env := newTestEnvironment(t)
	require.NoError(t, os.MkdirAll(env.layout.InstallDir(), 0o755))

	payload := newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop", "sunshine/a.dll": "x", "zlast.txt": "y"})
	payload.failAfter = 2
	payload.extractErr = errors.New("磁盘写入失败")

	_, err := env.install(payload, true)
	require.Error(t, err)

	assert.DirExists(t, env.layout.InstallDir(), "安装前已存在的目录不应被删除")
	entries, readErr := os.ReadDir(env.layout.InstallDir())
	require.NoError(t, readErr)
	assert.Empty(t, entries, "本次写入的文件与子目录应全部撤销")
}

// useInstallDir 把测试环境的安装布局换成以 installDir 为安装目录的布局。
func useInstallDir(t *testing.T, env *testEnvironment, installDir string) {
	t.Helper()

	installLayout, err := layout.New(env.roots, installDir)
	require.NoError(t, err)

	env.layout = installLayout
}

func TestRunRejectsNonEmptyExistingInstallDir(t *testing.T) {
	env := newTestEnvironment(t)
	notesDir := filepath.Join(env.root, "Documents", "DeskLinkNotes")
	notesFile := filepath.Join(notesDir, "my-notes.txt")
	require.NoError(t, os.MkdirAll(notesDir, 0o755))
	require.NoError(t, os.WriteFile(notesFile, []byte("my private notes"), 0o644))
	useInstallDir(t, env, notesDir)
	require.Equal(t, notesDir, env.layout.InstallDir())

	result, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInstallDirNotEmpty)
	assert.Equal(t, Result{}, result)

	content, readErr := os.ReadFile(notesFile)
	require.NoError(t, readErr)
	assert.Equal(t, "my private notes", string(content))

	entries, readDirErr := os.ReadDir(notesDir)
	require.NoError(t, readDirErr)
	require.Len(t, entries, 1)
	assert.Equal(t, "my-notes.txt", entries[0].Name())
	assert.NoFileExists(t, env.layout.MarkerFile())
	assert.NoFileExists(t, env.layout.UninstallerExe())
	assert.NoDirExists(t, notesDir+".backup")
	assert.NoDirExists(t, env.layout.DataDir())

	assert.Empty(t, env.events, "拒绝发生在任何步骤之前，不应上报进度")
	assert.Equal(t, []string{"registry.read DeskLink"}, env.fake.Calls())
	assert.Equal(t, []string{foreignServiceName}, env.fake.ServiceNames())
	assert.Equal(t, []string{foreignFirewallName}, env.fake.FirewallNames())
	assert.Empty(t, env.fake.ShortcutPaths())
	assert.Empty(t, env.fake.SecuredDataDirs())

	_, isEntryFound := env.fake.UninstallEntry(layout.UninstallKeyName)
	assert.False(t, isEntryFound)
}

func TestRunRejectsExistingInstallDirContainingMarkerFile(t *testing.T) {
	env := newTestEnvironment(t)
	require.NoError(t, os.MkdirAll(env.layout.InstallDir(), 0o755))
	require.NoError(t, os.WriteFile(env.layout.MarkerFile(), []byte("{}"), 0o644))

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)

	assert.ErrorIs(t, err, ErrInstallDirNotEmpty)
	assert.NoFileExists(t, env.layout.DesktopExe())
}

func TestRunRejectsInstallDirThatIsAFile(t *testing.T) {
	env := newTestEnvironment(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(env.layout.InstallDir()), 0o755))
	require.NoError(t, os.WriteFile(env.layout.InstallDir(), []byte("not a dir"), 0o644))

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)

	assert.ErrorIs(t, err, ErrInstallDirNotEmpty)

	content, readErr := os.ReadFile(env.layout.InstallDir())
	require.NoError(t, readErr)
	assert.Equal(t, "not a dir", string(content))
}

func TestRunInstallsIntoExistingEmptyDir(t *testing.T) {
	env := newTestEnvironment(t)
	require.NoError(t, os.MkdirAll(env.layout.InstallDir(), 0o755))

	result, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)
	require.NoError(t, err)

	assert.Equal(t, Result{IsUpgrade: false, PreviousVersion: "", InstallDir: env.layout.InstallDir()}, result)
	assert.FileExists(t, env.layout.DesktopExe())
	assert.FileExists(t, env.layout.MarkerFile())
}

func TestRunInstallsIntoMissingInstallDir(t *testing.T) {
	env := newTestEnvironment(t)
	require.NoDirExists(t, env.layout.InstallDir())

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)

	require.NoError(t, err)
	assert.FileExists(t, env.layout.DesktopExe())
}

func TestRunUpgradeIntoNonEmptyDirStillSucceeds(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	oldFile := filepath.Join(env.layout.InstallDir(), "legacy.txt")
	require.FileExists(t, oldFile)

	result, err := env.install(newVersionTwoPayload(), true)
	require.NoError(t, err)

	assert.True(t, result.IsUpgrade)
	assert.NotErrorIs(t, err, ErrInstallDirNotEmpty)
	assert.NoFileExists(t, oldFile)
	assert.FileExists(t, filepath.Join(env.layout.InstallDir(), "new.txt"))
}

func TestValidateFreshInstallDir(t *testing.T) {
	root := t.TempDir()
	emptyDir := filepath.Join(root, "empty")
	filledDir := filepath.Join(root, "filled")
	subDirOnly := filepath.Join(root, "sub-only")
	plainFile := filepath.Join(root, "plain.txt")

	require.NoError(t, os.MkdirAll(emptyDir, 0o755))
	require.NoError(t, os.MkdirAll(filledDir, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(subDirOnly, "child"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(filledDir, "a.txt"), []byte("a"), 0o644))
	require.NoError(t, os.WriteFile(plainFile, []byte("x"), 0o644))

	tests := []struct {
		name       string
		path       string
		isRejected bool
	}{
		{name: "不存在", path: filepath.Join(root, "missing")},
		{name: "空目录", path: emptyDir},
		{name: "含文件", path: filledDir, isRejected: true},
		{name: "只含空子目录", path: subDirOnly, isRejected: true},
		{name: "是文件", path: plainFile, isRejected: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateFreshInstallDir(test.path)

			if test.isRejected {
				require.Error(t, err)
				assert.ErrorIs(t, err, ErrInstallDirNotEmpty)
				assert.Contains(t, err.Error(), test.path)

				return
			}

			assert.NoError(t, err)
		})
	}
}

func TestDetectExisting(t *testing.T) {
	tests := []struct {
		name         string
		entry        *winsys.UninstallEntry
		readErr      error
		expected     Existing
		isFound      bool
		isErrorFound bool
	}{
		{name: "没有卸载项", entry: nil},
		{
			name:     "卸载项完整",
			entry:    &winsys.UninstallEntry{KeyName: "DeskLink", DisplayName: "DeskLink", DisplayVersion: "1.2.3", InstallLocation: `D:\Apps\DeskLink`},
			expected: Existing{InstallDir: `D:\Apps\DeskLink`, Version: "1.2.3"},
			isFound:  true,
		},
		{
			name:  "安装位置为空视为未安装",
			entry: &winsys.UninstallEntry{KeyName: "DeskLink", DisplayName: "DeskLink", DisplayVersion: "1.2.3"},
		},
		{name: "读取注册表失败", readErr: errors.New("注册表不可用"), isErrorFound: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fake := winsysfake.New()
			if test.entry != nil {
				fake.SeedUninstallEntry(*test.entry)
			}

			if test.readErr != nil {
				fake.SetError(winsysfake.MethodRegistryRead, "", test.readErr)
			}

			existing, isFound, err := DetectExisting(fake.System().Registry)

			if test.isErrorFound {
				require.Error(t, err)
				assert.ErrorIs(t, err, test.readErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, test.isFound, isFound)
			assert.Equal(t, test.expected, existing)
		})
	}
}

func TestDetectExistingReadsKeyNameDeskLink(t *testing.T) {
	fake := winsysfake.New()

	_, _, err := DetectExisting(fake.System().Registry)
	require.NoError(t, err)

	assert.Equal(t, []string{"registry.read DeskLink"}, fake.Calls())
}

func TestIsSameDir(t *testing.T) {
	tests := []struct {
		name     string
		first    string
		second   string
		expected bool
	}{
		{name: "完全相同", first: `C:\Program Files\DeskLink`, second: `C:\Program Files\DeskLink`, expected: true},
		{name: "大小写不同", first: `C:\Program Files\DeskLink`, second: `c:\program files\desklink`, expected: true},
		{name: "正反斜杠与末尾分隔符", first: `C:/Program Files/DeskLink/`, second: `C:\Program Files\DeskLink`, expected: true},
		{name: "不同目录", first: `C:\Program Files\DeskLink`, second: `D:\DeskLink`, expected: false},
		{name: "同名前缀目录", first: `C:\DeskLink`, second: `C:\DeskLink2`, expected: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.expected, isSameDir(test.first, test.second))
		})
	}
}

func TestEstimateSizeKB(t *testing.T) {
	assert.Equal(t, uint32(0), estimateSizeKB(-1))
	assert.Equal(t, uint32(0), estimateSizeKB(1023))
	assert.Equal(t, uint32(1), estimateSizeKB(1024))
	assert.Equal(t, uint32(1<<32-1), estimateSizeKB(int64(1)<<50))
}

func TestRemoveOwnedTreeRefusesForeignDirectory(t *testing.T) {
	foreignDir := filepath.Join(t.TempDir(), "Other")
	require.NoError(t, os.MkdirAll(foreignDir, 0o755))

	err := removeOwnedTree(foreignDir)

	require.Error(t, err)
	assert.DirExists(t, foreignDir)

	ownedDir := filepath.Join(t.TempDir(), "DeskLink")
	require.NoError(t, os.MkdirAll(ownedDir, 0o755))
	require.NoError(t, removeOwnedTree(ownedDir))
	assert.NoDirExists(t, ownedDir)
}

func TestClassifyReason(t *testing.T) {
	tests := []struct {
		name     string
		stepID   string
		cause    error
		expected string
	}{
		{name: "磁盘不足", stepID: progress.StepCheckSpace, cause: fmt.Errorf("x: %w", ErrDiskInsufficient), expected: ReasonDiskInsufficient},
		{name: "文件被占用", stepID: progress.StepCopyFiles, cause: fmt.Errorf("x: %w", winsys.ErrFileInUse), expected: ReasonFileInUse},
		{name: "服务创建失败", stepID: progress.StepRegisterServices, cause: errors.New("拒绝访问"), expected: ReasonServiceCreateFailed},
		{name: "取消", stepID: progress.StepCopyFiles, cause: fmt.Errorf("x: %w", context.Canceled), expected: ReasonCanceled},
		{name: "其他", stepID: progress.StepAddFirewallRules, cause: errors.New("COM 失败"), expected: "安装过程中出现错误：添加防火墙规则失败"},
		{name: "占用优先于服务创建", stepID: progress.StepRegisterServices, cause: winsys.ErrFileInUse, expected: ReasonFileInUse},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.expected, classifyReason(test.stepID, test.cause))
		})
	}
}

// newRealBundle 用 payload.Open 打开一个内存组件包，文件集合满足全部必需项。
func newRealBundle(t *testing.T, files map[string]string) *payload.Bundle {
	t.Helper()

	manifest := payload.Manifest{
		ProductVersion: "3.4.5",
		Components: []payload.Component{
			{ID: payload.ComponentDeskLink, Name: "DeskLink", Version: "3.4.5", License: "GPL-3.0", LicenseFile: payload.PathProductLicense},
			{ID: payload.ComponentCore, Name: "DeskLink 后台服务", Version: "3.4.5", License: "GPL-3.0", LicenseFile: payload.PathProductLicense},
			{ID: payload.ComponentSunshine, Name: "Sunshine", Version: "1", License: "GPL-3.0", LicenseFile: payload.PathProductLicense},
			{ID: payload.ComponentMoonlight, Name: "Moonlight", Version: "1", License: "GPL-3.0"},
		},
	}

	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)

	for path, content := range files {
		sum := sha256.Sum256([]byte(content))
		manifest.Files = append(manifest.Files, payload.FileEntry{
			Path:      path,
			Size:      int64(len(content)),
			SHA256:    hex.EncodeToString(sum[:]),
			Component: payload.ComponentDeskLink,
		})

		entry, err := writer.Create(path)
		require.NoError(t, err)

		_, err = entry.Write([]byte(content))
		require.NoError(t, err)
	}

	require.NoError(t, writer.Close())

	manifestJSON, err := json.Marshal(manifest)
	require.NoError(t, err)

	bundle, err := payload.Open(fstest.MapFS{
		payload.ManifestFileName: {Data: manifestJSON},
		payload.PayloadFileName:  {Data: archive.Bytes()},
	})
	require.NoError(t, err)

	return bundle
}

func TestRunInstallsFromRealBundleThroughAdapter(t *testing.T) {
	env := newTestEnvironment(t)
	files := map[string]string{
		payload.PathDesktopExe:      "desktop exe",
		payload.PathCoreExe:         "core exe",
		payload.PathIcon:            "icon",
		payload.PathSunshineService: "sunshine service",
		payload.PathSunshineExe:     "sunshine exe",
		payload.PathMoonlightExe:    "moonlight exe",
		payload.PathProductLicense:  "GPL-3.0",
	}
	bundle := newRealBundle(t, files)

	var adapter Payload = NewBundlePayload(bundle)
	assert.Equal(t, "3.4.5", adapter.ProductVersion())
	assert.Equal(t, bundle.RequiredBytes(), adapter.RequiredBytes())

	result, err := env.install(adapter, true)
	require.NoError(t, err)
	assert.False(t, result.IsUpgrade)

	for relativePath, content := range files {
		actual, readErr := os.ReadFile(filepath.Join(env.layout.InstallDir(), filepath.FromSlash(relativePath)))
		require.NoError(t, readErr)
		assert.Equal(t, content, string(actual))
	}

	entry, isFound := env.fake.UninstallEntry(layout.UninstallKeyName)
	require.True(t, isFound)
	assert.Equal(t, "3.4.5", entry.DisplayVersion)
}

func TestInstallErrorMessageAndUnwrap(t *testing.T) {
	cause := fmt.Errorf("包装: %w", ErrDiskInsufficient)
	installError := &InstallError{StepID: progress.StepCheckSpace, Reason: ReasonDiskInsufficient, Cause: cause}

	assert.Contains(t, installError.Error(), "check-space")
	assert.Contains(t, installError.Error(), ReasonDiskInsufficient)
	assert.Equal(t, cause, installError.Unwrap())
	assert.ErrorIs(t, installError, ErrDiskInsufficient)
}
