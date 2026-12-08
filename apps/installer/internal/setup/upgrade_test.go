// 安装引擎的覆盖安装流程测试
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package setup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/progress"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// newVersionOnePayload 返回 1.0.0 版组件包，含一个新版本不再包含的文件。
func newVersionOnePayload() *fakePayload {
	return newFakePayload("1.0.0", map[string]string{
		"desklink.exe":  "desktop-v1",
		"desk-link.exe": "core-v1",
		"legacy.txt":    "only-in-v1",
	})
}

// newVersionTwoPayload 返回 2.0.0 版组件包，含一个旧版本没有的文件。
func newVersionTwoPayload() *fakePayload {
	return newFakePayload("2.0.0", map[string]string{
		"desklink.exe":  "desktop-v2",
		"desk-link.exe": "core-v2",
		"new.txt":       "only-in-v2",
	})
}

// installVersionOne 完成 1.0.0 全新安装，并在数据目录写入一个用户数据文件，返回该文件路径。
func installVersionOne(t *testing.T, env *testEnvironment) string {
	t.Helper()

	_, err := env.install(newVersionOnePayload(), true)
	require.NoError(t, err)

	userDataFile := filepath.Join(env.layout.SunshineConfigDir(), "credentials.json")
	require.NoError(t, os.WriteFile(userDataFile, []byte("user-data"), 0o600))

	env.fake.ResetCalls()

	return userDataFile
}

func TestRunUpgradeStopsServicesThenProcessesThenStartsServices(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	installDir := env.layout.InstallDir()
	env.fake.SeedProcess(winsys.ProcessInfo{PID: 11, ImagePath: filepath.Join(installDir, "desklink.exe")})
	env.fake.SeedProcess(winsys.ProcessInfo{PID: 12, ImagePath: filepath.Join(installDir, "moonlight", "Moonlight.exe")})
	env.fake.SeedProcess(winsys.ProcessInfo{PID: 13, ImagePath: filepath.Join(env.root, "elsewhere", "other.exe")})

	result, err := env.install(newVersionTwoPayload(), true)
	require.NoError(t, err)

	assert.Equal(t, Result{IsUpgrade: true, PreviousVersion: "1.0.0", InstallDir: installDir}, result)

	calls := env.fake.Calls()
	stopSunshine := indexOfCall(calls, "service.stop desk-link-sunshine")
	stopCore := indexOfCall(calls, "service.stop desk-link")
	terminate := indexOfCall(calls, "process.terminate "+installDir)
	firstUpdate := firstIndexOfPrefix(calls, "service.update-config")
	lastUpdate := lastIndexOfPrefix(calls, "service.update-config")
	firstStart := firstIndexOfPrefix(calls, "service.start")

	require.NotEqual(t, -1, stopSunshine)
	require.NotEqual(t, -1, stopCore)
	require.NotEqual(t, -1, terminate)
	assert.Less(t, stopSunshine, stopCore)
	assert.Less(t, stopCore, terminate)
	assert.Less(t, terminate, firstUpdate)
	assert.Less(t, lastUpdate, firstStart)
	assert.Equal(t, -1, firstIndexOfPrefix(calls, "service.create"), "已有服务应走 UpdateConfig 而不是 Create")
	assert.Equal(t, -1, firstIndexOfPrefix(calls, "service.delete"))
	assert.Less(t, indexOfCall(calls, "service.update-config desk-link-sunshine"), indexOfCall(calls, "service.update-config desk-link"))

	remaining := env.fake.RunningProcesses()
	require.Len(t, remaining, 1)
	assert.Equal(t, uint32(13), remaining[0].PID, "只应结束安装目录下的进程")

	assert.Equal(t, winsys.ServiceStateStopped, env.fake.ServiceState(layout.ServiceSunshineName), "desk-link-sunshine 升级时被停止后不再由安装器启动")
	assert.Equal(t, winsys.ServiceStateRunning, env.fake.ServiceState(layout.ServiceCoreName))
	assert.Equal(t, 1, countCallsWithPrefix(calls, "service.start"), "升级只应启动 desk-link")
	assert.Equal(t, -1, indexOfCall(calls, "service.start desk-link-sunshine"))
	assertForeignUntouched(t, env)
}

func TestRunUpgradeChangesSunshineServiceFromAutomaticToManual(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	oldSunshine, isFound := env.fake.ServiceSpec(layout.ServiceSunshineName)
	require.True(t, isFound)

	oldSunshine.StartType = winsys.ServiceStartAutomatic
	env.fake.SeedService(oldSunshine, winsys.ServiceStateRunning)

	_, err := env.install(newVersionTwoPayload(), true)
	require.NoError(t, err)

	sunshineSpec, isSunshineFound := env.fake.ServiceSpec(layout.ServiceSunshineName)
	require.True(t, isSunshineFound)
	assert.Equal(t, winsys.ServiceStartManual, sunshineSpec.StartType, "覆盖安装应把旧版的自动启动改为手动")
	assert.Equal(t, env.layout.SunshineServiceExe(), sunshineSpec.BinaryPath)
	assert.Empty(t, sunshineSpec.Args, "sunshinesvc 不转交服务参数，升级后不再保留旧版的 conf 参数")

	coreSpec, isCoreFound := env.fake.ServiceSpec(layout.ServiceCoreName)
	require.True(t, isCoreFound)
	assert.Equal(t, winsys.ServiceStartAutomatic, coreSpec.StartType)
}

func TestRunUpgradeReportsStopStepsAndReplacesFiles(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	_, err := env.install(newVersionTwoPayload(), true)
	require.NoError(t, err)

	assert.Equal(t, []string{
		"check-space:running", "check-space:done",
		"stop-services:running", "stop-services:done",
		"stop-processes:running", "stop-processes:done",
		"copy-files:running", "copy-files:done",
		"create-data-dir:running", "create-data-dir:done",
		"register-services:running", "register-services:done",
		"add-firewall-rules:running", "add-firewall-rules:done",
		"write-uninstall-entry:running", "write-uninstall-entry:done",
		"create-shortcuts:running", "create-shortcuts:done",
		"start-services:running", "start-services:done",
	}, collapseEvents(env.events))

	desktopContent, err := os.ReadFile(env.layout.DesktopExe())
	require.NoError(t, err)
	assert.Equal(t, "desktop-v2", string(desktopContent))
	assert.FileExists(t, filepath.Join(env.layout.InstallDir(), "new.txt"))
	assert.NoFileExists(t, filepath.Join(env.layout.InstallDir(), "legacy.txt"))
	assert.NoDirExists(t, env.layout.InstallDir()+".backup", "安装成功后应删除备份目录")

	entry, isFound := env.fake.UninstallEntry(layout.UninstallKeyName)
	require.True(t, isFound)
	assert.Equal(t, "2.0.0", entry.DisplayVersion)
	assertMarker(t, env, newVersionTwoPayload())
}

func TestRunUpgradeKeepsExistingDataDir(t *testing.T) {
	env := newTestEnvironment(t)
	userDataFile := installVersionOne(t, env)
	logFile := filepath.Join(env.layout.LogsDir(), "service.log")
	require.NoError(t, os.WriteFile(logFile, []byte("old-log"), 0o600))

	_, err := env.install(newVersionTwoPayload(), true)
	require.NoError(t, err)

	userData, err := os.ReadFile(userDataFile)
	require.NoError(t, err)
	assert.Equal(t, "user-data", string(userData))

	logContent, err := os.ReadFile(logFile)
	require.NoError(t, err)
	assert.Equal(t, "old-log", string(logContent))
	assert.Contains(t, env.fake.SecuredDataDirs(), env.layout.DataDir())
}

func TestRunUpgradeRejectsDifferentInstallDir(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	otherLayout, err := layout.New(env.roots, filepath.Join(env.root, "Elsewhere", "DeskLink"))
	require.NoError(t, err)

	options := env.options(newVersionTwoPayload(), true)
	options.Layout = otherLayout

	env.events = nil
	_, err = Run(context.Background(), options, env.deps, env.reporter())

	require.ErrorIs(t, err, ErrInstallDirMismatch)
	assert.Contains(t, err.Error(), env.layout.InstallDir())
	assert.Empty(t, env.events, "目录不一致时不应执行任何步骤")
	assert.NoDirExists(t, otherLayout.InstallDir())

	for _, call := range env.fake.Calls() {
		assert.Equal(t, "registry.read DeskLink", call, "目录不一致时只允许读取卸载项")
	}

	desktopContent, readErr := os.ReadFile(env.layout.DesktopExe())
	require.NoError(t, readErr)
	assert.Equal(t, "desktop-v1", string(desktopContent))
}

func TestRunUpgradeAcceptsSameDirWithDifferentCase(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	entry, isFound := env.fake.UninstallEntry(layout.UninstallKeyName)
	require.True(t, isFound)

	entry.InstallLocation = entry.InstallLocation + string(filepath.Separator)
	env.fake.SeedUninstallEntry(entry)

	result, err := env.install(newVersionTwoPayload(), true)
	require.NoError(t, err)

	assert.True(t, result.IsUpgrade)
}

func TestRunUpgradeRemovesDesktopShortcutWhenNotRequested(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	_, isPresent := env.fake.Shortcut(env.layout.DesktopShortcut())
	require.True(t, isPresent)

	_, err := env.install(newVersionTwoPayload(), false)
	require.NoError(t, err)

	assertShortcuts(t, env, false)
	assert.Contains(t, env.fake.Calls(), "shortcut.delete "+env.layout.DesktopShortcut())
}

func TestRunFreshInstallDoesNotDeleteDesktopShortcut(t *testing.T) {
	env := newTestEnvironment(t)

	_, err := env.install(newVersionOnePayload(), false)
	require.NoError(t, err)

	assert.Equal(t, -1, firstIndexOfPrefix(env.fake.Calls(), "shortcut.delete"))
}

func TestRunUpgradeReplacesStaleBackupDir(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	staleFile := filepath.Join(env.layout.InstallDir()+".backup", "stale.txt")
	require.NoError(t, os.MkdirAll(filepath.Dir(staleFile), 0o755))
	require.NoError(t, os.WriteFile(staleFile, []byte("stale"), 0o644))

	_, err := env.install(newVersionTwoPayload(), true)
	require.NoError(t, err)

	assert.NoDirExists(t, env.layout.InstallDir()+".backup")
}

func TestRunUpgradeStopFailureRestartsAlreadyStoppedServices(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)
	env.fake.SetError("service.stop", layout.ServiceCoreName, assert.AnError)

	_, err := env.install(newVersionTwoPayload(), true)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepStopServices, installError.StepID)
	assert.Empty(t, installError.RollbackErrors)
	assert.Equal(t, winsys.ServiceStateStopped, env.fake.ServiceState(layout.ServiceSunshineName), "手动启动且原本停止的服务不应被回滚启动")
	assert.Equal(t, winsys.ServiceStateRunning, env.fake.ServiceState(layout.ServiceCoreName))

	desktopContent, readErr := os.ReadFile(env.layout.DesktopExe())
	require.NoError(t, readErr)
	assert.Equal(t, "desktop-v1", string(desktopContent))
}

func TestRunUpgradeMovesSunshineServiceFromRootToToolsDir(t *testing.T) {
	env := newTestEnvironment(t)
	legacyPayload := newFakePayload("1.0.0", map[string]string{
		"desklink.exe":             "desktop-v1",
		"desk-link.exe":            "core-v1",
		"sunshine/sunshine.exe":    "sunshine-v1",
		"sunshine/sunshinesvc.exe": "legacy-service",
	})

	_, err := env.install(legacyPayload, true)
	require.NoError(t, err)

	legacyServicePath := filepath.Join(env.layout.SunshineDir(), "sunshinesvc.exe")
	require.FileExists(t, legacyServicePath)

	legacySpec, isFound := env.fake.ServiceSpec(layout.ServiceSunshineName)
	require.True(t, isFound)

	legacySpec.BinaryPath = legacyServicePath
	legacySpec.Args = []string{filepath.Join(env.layout.SunshineConfigDir(), "sunshine.conf")}
	env.fake.SeedService(legacySpec, winsys.ServiceStateRunning)

	upgradedPayload := newFakePayload("2.0.0", map[string]string{
		"desklink.exe":                   "desktop-v2",
		"desk-link.exe":                  "core-v2",
		"sunshine/sunshine.exe":          "sunshine-v2",
		"sunshine/tools/sunshinesvc.exe": "tools-service",
	})

	_, err = env.install(upgradedPayload, true)
	require.NoError(t, err)

	assert.NoFileExists(t, legacyServicePath, "旧版根目录的 sunshinesvc.exe 必须被移除")

	toolsServicePath := filepath.Join(env.layout.SunshineDir(), "tools", "sunshinesvc.exe")
	assert.Equal(t, toolsServicePath, env.layout.SunshineServiceExe())
	assert.FileExists(t, toolsServicePath)

	sunshineSpec, isSunshineFound := env.fake.ServiceSpec(layout.ServiceSunshineName)
	require.True(t, isSunshineFound)
	assert.Equal(t, toolsServicePath, sunshineSpec.BinaryPath, "已存在的 desk-link-sunshine 服务必须指向 tools 子路径")
	assert.Empty(t, sunshineSpec.Args)
	assert.Equal(t, -1, firstIndexOfPrefix(env.fake.Calls(), "service.delete"))
}
