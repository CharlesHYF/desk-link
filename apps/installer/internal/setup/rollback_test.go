// 安装引擎的失败回滚测试，覆盖全新安装与覆盖安装的各步骤失败
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/progress"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys/winsysfake"
)

var errInjected = errors.New("注入的失败")

// failingStartServices 让指定服务的前 failCount 次 Start 失败，之后恢复正常。
type failingStartServices struct {
	winsys.ServiceController
	failName  string
	failCount int
}

func (controller *failingStartServices) Start(ctx context.Context, name string) error {
	if name == controller.failName && controller.failCount > 0 {
		controller.failCount--

		return errInjected
	}

	return controller.ServiceController.Start(ctx, name)
}

// assertFreshInstallRolledBack 断言全新安装回滚后安装目录、数据目录、服务、规则、卸载项与快捷方式全部不存在。
func assertFreshInstallRolledBack(t *testing.T, env *testEnvironment) {
	t.Helper()

	assert.NoDirExists(t, env.layout.InstallDir())
	assert.NoDirExists(t, env.layout.DataDir())
	assert.Equal(t, []string{foreignServiceName}, env.fake.ServiceNames())
	assert.Equal(t, []string{foreignFirewallName}, env.fake.FirewallNames())

	_, isEntryPresent := env.fake.UninstallEntry(layout.UninstallKeyName)
	assert.False(t, isEntryPresent)
	assert.Empty(t, env.fake.ShortcutPaths())
	assertForeignUntouched(t, env)
}

func TestRunFreshInstallRollsBackEveryFailingStep(t *testing.T) {
	uninstallShortcutPath := func(env *testEnvironment) string { return env.layout.UninstallShortcut() }

	tests := []struct {
		name          string
		stepID        string
		reason        string
		method        string
		target        func(env *testEnvironment) string
		rolledBackIDs []string
		expectedCalls []string
	}{
		{
			name:          "创建数据目录失败",
			stepID:        progress.StepCreateDataDir,
			reason:        reasonOtherPrefix + "创建数据目录失败",
			method:        winsysfake.MethodFileSecureDataDir,
			rolledBackIDs: []string{"create-data-dir", "copy-files"},
		},
		{
			name:   "注册服务失败",
			stepID: progress.StepRegisterServices,
			reason: ReasonServiceCreateFailed,
			method: winsysfake.MethodServiceCreate,
			target: func(*testEnvironment) string { return layout.ServiceCoreName },
			rolledBackIDs: []string{
				"register-services", "create-data-dir", "copy-files",
			},
			expectedCalls: []string{"service.delete desk-link-sunshine"},
		},
		{
			name:   "添加防火墙规则失败",
			stepID: progress.StepAddFirewallRules,
			reason: reasonOtherPrefix + "添加防火墙规则失败",
			method: winsysfake.MethodFirewallAdd,
			target: func(*testEnvironment) string { return "DeskLink Desktop" },
			rolledBackIDs: []string{
				"add-firewall-rules", "register-services", "create-data-dir", "copy-files",
			},
			expectedCalls: []string{"firewall.delete DeskLink Service", "service.delete desk-link", "service.delete desk-link-sunshine"},
		},
		{
			name:   "写入卸载项失败",
			stepID: progress.StepWriteUninstallEntry,
			reason: reasonOtherPrefix + "写入卸载项失败",
			method: winsysfake.MethodRegistryWrite,
			rolledBackIDs: []string{
				"write-uninstall-entry", "add-firewall-rules", "register-services", "create-data-dir", "copy-files",
			},
		},
		{
			name:   "创建快捷方式失败",
			stepID: progress.StepCreateShortcuts,
			reason: reasonOtherPrefix + "创建快捷方式失败",
			method: winsysfake.MethodShortcutCreate,
			target: uninstallShortcutPath,
			rolledBackIDs: []string{
				"create-shortcuts", "write-uninstall-entry", "add-firewall-rules", "register-services", "create-data-dir", "copy-files",
			},
		},
		{
			name:   "启动服务失败",
			stepID: progress.StepStartServices,
			reason: reasonOtherPrefix + "启动后台服务失败",
			method: winsysfake.MethodServiceStart,
			target: func(*testEnvironment) string { return layout.ServiceCoreName },
			rolledBackIDs: []string{
				"start-services", "create-shortcuts", "write-uninstall-entry", "add-firewall-rules",
				"register-services", "create-data-dir", "copy-files",
			},
			expectedCalls: []string{"service.stop desk-link", "service.stop desk-link-sunshine"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			env := newTestEnvironment(t)
			target := ""

			if test.target != nil {
				target = test.target(env)
			}

			env.fake.SetError(test.method, target, errInjected)

			_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)
			require.Error(t, err)

			var installError *InstallError
			require.ErrorAs(t, err, &installError)
			assert.Equal(t, test.stepID, installError.StepID)
			assert.Equal(t, test.reason, installError.Reason)
			assert.ErrorIs(t, err, errInjected)
			assert.Empty(t, installError.RollbackErrors)
			assert.Equal(t, filepath.Join(env.root, "setup.log"), installError.LogPath)

			assertFreshInstallRolledBack(t, env)
			assert.Equal(t, []string{test.stepID}, filterEvents(env.events, progress.StateFailed))
			assert.Equal(t, test.rolledBackIDs, filterEvents(env.events, progress.StateRolledBack))

			for _, call := range test.expectedCalls {
				assert.Contains(t, env.fake.Calls(), call)
			}
		})
	}
}

func TestRunFreshInstallRollsBackCopyFilesFailure(t *testing.T) {
	env := newTestEnvironment(t)
	payload := newFakePayload("1.0.0", map[string]string{
		"desklink.exe":      "desktop",
		"sunshine/a.dll":    "x",
		"zlast/payload.bin": "y",
	})
	payload.failAfter = 2
	payload.extractErr = errInjected

	_, err := env.install(payload, true)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepCopyFiles, installError.StepID)
	assert.Equal(t, reasonOtherPrefix+"复制程序文件失败", installError.Reason)
	assert.Empty(t, installError.RollbackErrors)
	assert.Equal(t, []string{"copy-files"}, filterEvents(env.events, progress.StateRolledBack))
	assertFreshInstallRolledBack(t, env)
	assert.Empty(t, env.fake.SecuredDataDirs())
}

func TestRunReportsFileInUseReason(t *testing.T) {
	env := newTestEnvironment(t)
	payload := newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"})
	payload.failAfter = 0
	payload.extractErr = fmt.Errorf("替换 desklink.exe 失败: %w", winsys.ErrFileInUse)

	_, err := env.install(payload, true)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepCopyFiles, installError.StepID)
	assert.Equal(t, ReasonFileInUse, installError.Reason)
	assert.ErrorIs(t, err, winsys.ErrFileInUse)
	assertFreshInstallRolledBack(t, env)
}

func TestRunReportsFileInUseReasonForRenamedBackup(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)
	env.fake.SetError(winsysfake.MethodProcessTerminate, "", fmt.Errorf("%w: desklink.exe", winsys.ErrFileInUse))

	_, err := env.install(newVersionTwoPayload(), true)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepStopProcesses, installError.StepID)
	assert.Equal(t, ReasonFileInUse, installError.Reason)
}

func TestRunFreshInstallKeepsExistingDataDirOnRollback(t *testing.T) {
	env := newTestEnvironment(t)
	existingFile := filepath.Join(env.layout.DataDir(), "connections.db")
	require.NoError(t, os.MkdirAll(env.layout.DataDir(), 0o755))
	require.NoError(t, os.WriteFile(existingFile, []byte("keep"), 0o600))
	env.fake.SetError(winsysfake.MethodServiceStart, layout.ServiceCoreName, errInjected)

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)
	require.Error(t, err)

	content, readErr := os.ReadFile(existingFile)
	require.NoError(t, readErr)
	assert.Equal(t, "keep", string(content))
	assert.NoDirExists(t, env.layout.SunshineConfigDir(), "本次创建的子目录应被撤销")
	assert.NoDirExists(t, env.layout.LogsDir())
	assert.NoDirExists(t, env.layout.InstallDir())
}

func TestRunFreshInstallKeepsPreExistingFirewallRuleAndService(t *testing.T) {
	env := newTestEnvironment(t)
	env.fake.SeedFirewallRule(winsys.FirewallRule{Name: "DeskLink Service", ProgramPath: `C:\Old\desk-link.exe`})
	env.fake.SeedService(winsys.ServiceSpec{Name: layout.ServiceCoreName, DisplayName: "old", BinaryPath: `C:\Old\desk-link.exe`}, winsys.ServiceStateStopped)
	env.fake.SetError(winsysfake.MethodServiceStart, layout.ServiceCoreName, errInjected)

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)
	require.Error(t, err)

	_, isRulePresent := env.fake.FirewallRule("DeskLink Service")
	assert.True(t, isRulePresent, "安装前已存在的规则不应被回滚删除")
	_, isDesktopRulePresent := env.fake.FirewallRule("DeskLink Desktop")
	assert.False(t, isDesktopRulePresent)

	spec, isServicePresent := env.fake.ServiceSpec(layout.ServiceCoreName)
	require.True(t, isServicePresent, "安装前已存在的服务不应被回滚删除")
	assert.Equal(t, `C:\Old\desk-link.exe`, spec.BinaryPath, "已有服务的启动路径应恢复")
	assert.False(t, env.fake.HasService(layout.ServiceSunshineName))
}

func TestRunRollsBackWhenContextCanceledDuringExtract(t *testing.T) {
	env := newTestEnvironment(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	payload := newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop", "zlast.txt": "y"})
	payload.failAfter = 1
	payload.extractErr = fmt.Errorf("解压已取消: %w", context.Canceled)
	payload.onExtract = cancel

	env.events = nil
	_, err := Run(ctx, env.options(payload, true), env.deps, env.reporter())

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepCopyFiles, installError.StepID)
	assert.Equal(t, ReasonCanceled, installError.Reason)
	assert.ErrorIs(t, err, context.Canceled)
	assertFreshInstallRolledBack(t, env)
}

func TestRunRollsBackServicesWhenContextCanceledBeforeStep(t *testing.T) {
	env := newTestEnvironment(t)
	ctx, cancel := context.WithCancel(context.Background())

	reporter := func(event progress.Progress) {
		env.events = append(env.events, event)

		if event.StepID == progress.StepAddFirewallRules && event.State == progress.StateDone {
			cancel()
		}
	}

	env.events = nil
	payload := newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"})
	_, err := Run(ctx, env.options(payload, true), env.deps, reporter)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepWriteUninstallEntry, installError.StepID)
	assert.Equal(t, ReasonCanceled, installError.Reason)
	assert.Empty(t, installError.RollbackErrors, "回滚不应受已取消的 ctx 影响")
	assertFreshInstallRolledBack(t, env)
}

func TestRunRollbackContinuesAfterRollbackErrors(t *testing.T) {
	env := newTestEnvironment(t)
	env.fake.SetError(winsysfake.MethodServiceStart, layout.ServiceCoreName, errInjected)
	env.fake.SetError(winsysfake.MethodServiceDelete, layout.ServiceCoreName, errors.New("删除被拒绝"))

	_, err := env.install(newFakePayload("1.0.0", map[string]string{"desklink.exe": "desktop"}), true)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepStartServices, installError.StepID)
	require.Len(t, installError.RollbackErrors, 1)
	assert.Contains(t, installError.RollbackErrors[0].Error(), "删除服务 desk-link 失败")

	assert.NoDirExists(t, env.layout.InstallDir())
	assert.NoDirExists(t, env.layout.DataDir())
	assert.Equal(t, []string{foreignFirewallName}, env.fake.FirewallNames())
	assert.False(t, env.fake.HasService(layout.ServiceSunshineName), "一个服务删除失败不应阻止其余回滚")
	assert.Empty(t, env.fake.ShortcutPaths())
	assertForeignUntouched(t, env)
}

func TestRunUpgradeRollsBackStartFailureAndRestoresOldVersion(t *testing.T) {
	env := newTestEnvironment(t)
	userDataFile := installVersionOne(t, env)

	entryBefore, isFound := env.fake.UninstallEntry(layout.UninstallKeyName)
	require.True(t, isFound)

	specBefore, isServicePresent := env.fake.ServiceSpec(layout.ServiceCoreName)
	require.True(t, isServicePresent)

	flaky := &failingStartServices{ServiceController: env.deps.Services, failName: layout.ServiceCoreName, failCount: 1}
	env.deps.Services = flaky

	_, err := env.install(newVersionTwoPayload(), true)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepStartServices, installError.StepID)
	assert.Empty(t, installError.RollbackErrors)

	installDir := env.layout.InstallDir()
	desktopContent, readErr := os.ReadFile(env.layout.DesktopExe())
	require.NoError(t, readErr)
	assert.Equal(t, "desktop-v1", string(desktopContent))
	assert.FileExists(t, filepath.Join(installDir, "legacy.txt"))
	assert.NoFileExists(t, filepath.Join(installDir, "new.txt"))
	assert.NoDirExists(t, installDir+".backup")

	entryAfter, isEntryPresent := env.fake.UninstallEntry(layout.UninstallKeyName)
	require.True(t, isEntryPresent)
	assert.Equal(t, entryBefore, entryAfter)
	assert.Equal(t, "1.0.0", entryAfter.DisplayVersion)

	specAfter, isServiceStillPresent := env.fake.ServiceSpec(layout.ServiceCoreName)
	require.True(t, isServiceStillPresent)
	assert.Equal(t, specBefore, specAfter)
	assert.Equal(t, winsys.ServiceStateStopped, env.fake.ServiceState(layout.ServiceSunshineName), "手动启动且原本停止的旧服务不应被回滚启动")
	assert.Equal(t, winsys.ServiceStateRunning, env.fake.ServiceState(layout.ServiceCoreName), "原本运行的旧服务应被重新启动")

	userData, readErr := os.ReadFile(userDataFile)
	require.NoError(t, readErr)
	assert.Equal(t, "user-data", string(userData))

	assert.Equal(t, []string{
		"start-services", "create-shortcuts", "write-uninstall-entry", "add-firewall-rules",
		"register-services", "create-data-dir", "copy-files", "stop-services",
	}, filterEvents(env.events, progress.StateRolledBack))

	assert.Equal(t, -1, firstIndexOfPrefix(env.fake.Calls(), "service.delete"), "覆盖安装回滚不应删除已有服务")
	assertForeignUntouched(t, env)
}

func TestRunUpgradeRollbackDoesNotStartStoppedSunshine(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)
	require.Equal(t, winsys.ServiceStateStopped, env.fake.ServiceState(layout.ServiceSunshineName))

	flaky := &failingStartServices{ServiceController: env.deps.Services, failName: layout.ServiceCoreName, failCount: 1}
	env.deps.Services = flaky

	_, err := env.install(newVersionTwoPayload(), true)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Empty(t, installError.RollbackErrors)
	assert.Equal(t, -1, firstIndexOfPrefix(env.fake.Calls(), "service.start "+layout.ServiceSunshineName), "回滚不应启动原本停止的 desk-link-sunshine")
	assert.Equal(t, winsys.ServiceStateStopped, env.fake.ServiceState(layout.ServiceSunshineName))
}

func TestRunUpgradeRollbackRestartsRunningSunshine(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	oldSunshine, isFound := env.fake.ServiceSpec(layout.ServiceSunshineName)
	require.True(t, isFound)

	env.fake.SeedService(oldSunshine, winsys.ServiceStateRunning)

	flaky := &failingStartServices{ServiceController: env.deps.Services, failName: layout.ServiceCoreName, failCount: 1}
	env.deps.Services = flaky

	_, err := env.install(newVersionTwoPayload(), true)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Empty(t, installError.RollbackErrors)
	assert.Equal(t, winsys.ServiceStateRunning, env.fake.ServiceState(layout.ServiceSunshineName), "原本运行的 desk-link-sunshine 应被回滚重新启动")
}

func TestRunUpgradeRollbackRestoresPreviousServiceStartType(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	oldSunshine, isFound := env.fake.ServiceSpec(layout.ServiceSunshineName)
	require.True(t, isFound)

	oldSunshine.StartType = winsys.ServiceStartAutomatic
	env.fake.SeedService(oldSunshine, winsys.ServiceStateRunning)

	flaky := &failingStartServices{ServiceController: env.deps.Services, failName: layout.ServiceCoreName, failCount: 1}
	env.deps.Services = flaky

	_, err := env.install(newVersionTwoPayload(), true)
	require.Error(t, err)

	sunshineSpec, isSunshineFound := env.fake.ServiceSpec(layout.ServiceSunshineName)
	require.True(t, isSunshineFound)
	assert.Equal(t, winsys.ServiceStartAutomatic, sunshineSpec.StartType, "回滚应恢复覆盖安装前的启动类型")
}

func TestRunUpgradeRollsBackCopyFilesFailureAndRestoresOldVersion(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	payload := newVersionTwoPayload()
	payload.failAfter = 1
	payload.extractErr = fmt.Errorf("替换 desklink.exe 失败: %w", winsys.ErrFileInUse)

	_, err := env.install(payload, true)

	var installError *InstallError
	require.ErrorAs(t, err, &installError)
	assert.Equal(t, progress.StepCopyFiles, installError.StepID)
	assert.Equal(t, ReasonFileInUse, installError.Reason)
	assert.Empty(t, installError.RollbackErrors)

	installDir := env.layout.InstallDir()
	coreContent, readErr := os.ReadFile(env.layout.CoreServiceExe())
	require.NoError(t, readErr)
	assert.Equal(t, "core-v1", string(coreContent))
	assert.FileExists(t, filepath.Join(installDir, "legacy.txt"))
	assert.NoFileExists(t, filepath.Join(installDir, "desktop-v2"))
	assert.NoDirExists(t, installDir+".backup")

	entry, isFound := env.fake.UninstallEntry(layout.UninstallKeyName)
	require.True(t, isFound)
	assert.Equal(t, "1.0.0", entry.DisplayVersion)
	assert.Equal(t, winsys.ServiceStateStopped, env.fake.ServiceState(layout.ServiceSunshineName), "手动启动且原本停止的服务不应被回滚启动")
	assert.Equal(t, winsys.ServiceStateRunning, env.fake.ServiceState(layout.ServiceCoreName))
}

func TestRunUpgradeRollbackRestoresDeletedDesktopShortcut(t *testing.T) {
	env := newTestEnvironment(t)
	installVersionOne(t, env)

	require.NoError(t, os.MkdirAll(env.roots.CommonDesktop, 0o755))
	require.NoError(t, os.WriteFile(env.layout.DesktopShortcut(), []byte("lnk"), 0o644))

	flaky := &failingStartServices{ServiceController: env.deps.Services, failName: layout.ServiceCoreName, failCount: 1}
	env.deps.Services = flaky

	_, err := env.install(newVersionTwoPayload(), false)
	require.Error(t, err)

	_, isDesktopPresent := env.fake.Shortcut(env.layout.DesktopShortcut())
	assert.True(t, isDesktopPresent, "回滚应恢复被删除的桌面快捷方式")
	_, isStartMenuPresent := env.fake.Shortcut(env.layout.StartMenuShortcut())
	assert.True(t, isStartMenuPresent, "覆盖安装回滚不应删除旧安装已有的快捷方式")
}
