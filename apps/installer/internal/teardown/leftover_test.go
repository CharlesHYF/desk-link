// 卸载引擎遇到服务删除失败、文件占用与取消时继续执行并生成残留报告的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package teardown

import (
	"context"
	"errors"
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

// findLeftover 返回 Item 等于 item 的残留，找不到时让测试失败。
func findLeftover(t *testing.T, leftovers []Leftover, item string) Leftover {
	t.Helper()

	for _, leftover := range leftovers {
		if leftover.Item == item {
			return leftover
		}
	}

	require.Failf(t, "没有找到残留", "item=%s leftovers=%v", item, leftovers)

	return Leftover{}
}

// lockPath 返回把指定路径及安装目录整体删除都报告为占用的删除函数，其余路径正常删除。
func lockPath(lockedPaths ...string) func(path string) error {
	return func(path string) error {
		for _, lockedPath := range lockedPaths {
			if path == lockedPath {
				return winsys.ErrFileInUse
			}
		}

		return os.RemoveAll(path)
	}
}

func TestRunContinuesAfterServiceDeleteFails(t *testing.T) {
	env := newFixture(t)
	env.fake.SetError(winsysfake.MethodServiceDelete, layout.ServiceSunshineName, errors.New("拒绝访问"))
	reporter, events := collectProgress()

	report, err := Run(context.Background(), env.options(false), env.dependencies(), reporter)
	require.NoError(t, err)

	require.Len(t, report.Leftovers, 1)
	leftover := report.Leftovers[0]
	assert.Equal(t, "服务 desk-link-sunshine", leftover.Item)
	assert.Contains(t, leftover.Reason, "拒绝访问")
	assert.Equal(t, "以管理员身份运行 sc delete desk-link-sunshine", leftover.ManualAction)

	assert.False(t, env.fake.HasService(layout.ServiceCoreName))
	assert.Empty(t, env.fake.FirewallNames())
	assert.False(t, pathExists(env.layout.InstallDir()))
	assert.False(t, pathExists(env.layout.DataDir()))
	_, hasEntry := env.fake.UninstallEntry(layout.UninstallKeyName)
	assert.False(t, hasEntry)

	states, _ := finalStates(*events)
	assert.Equal(t, progress.StateFailed, states[progress.StepRemoveServiceSunshine])
	assert.Equal(t, progress.StateDone, states[progress.StepRemoveServiceCore])
	assert.Equal(t, progress.StateDone, states[progress.StepRemoveProgramFiles])
}

func TestRunDeletesServiceEvenWhenStopFails(t *testing.T) {
	env := newFixture(t)
	env.fake.SetError(winsysfake.MethodServiceStop, layout.ServiceCoreName, errors.New("等待停止超时"))

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	assert.Empty(t, report.Leftovers)
	assert.False(t, env.fake.HasService(layout.ServiceCoreName))
}

func TestRunReportsBothErrorsWhenStopAndDeleteFail(t *testing.T) {
	env := newFixture(t)
	env.fake.SetError(winsysfake.MethodServiceStop, layout.ServiceCoreName, errors.New("等待停止超时"))
	env.fake.SetError(winsysfake.MethodServiceDelete, layout.ServiceCoreName, errors.New("拒绝访问"))

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	leftover := findLeftover(t, report.Leftovers, "服务 desk-link")
	assert.Contains(t, leftover.Reason, "等待停止超时")
	assert.Contains(t, leftover.Reason, "拒绝访问")
	assert.Equal(t, "以管理员身份运行 sc delete desk-link", leftover.ManualAction)
}

func TestRunContinuesAfterFirewallRuleDeleteFails(t *testing.T) {
	env := newFixture(t)
	env.fake.SetError(winsysfake.MethodFirewallDelete, "DeskLink Service", errors.New("防火墙服务未运行"))

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	require.Len(t, report.Leftovers, 1)
	assert.Equal(t, "防火墙规则 DeskLink Service", report.Leftovers[0].Item)
	assert.Equal(t, "在 Windows 防火墙高级设置中删除规则 DeskLink Service", report.Leftovers[0].ManualAction)
	assert.Equal(t, []string{"DeskLink Service"}, env.fake.FirewallNames())
	assert.False(t, pathExists(env.layout.InstallDir()))
}

func TestRunContinuesAfterFirewallListFails(t *testing.T) {
	env := newFixture(t)
	env.fake.SetError(winsysfake.MethodFirewallList, "", errors.New("防火墙服务未运行"))

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	require.Len(t, report.Leftovers, 1)
	assert.Contains(t, report.Leftovers[0].ManualAction, "删除名称以 DeskLink 开头的入站规则")
	assert.False(t, pathExists(env.layout.InstallDir()))
}

func TestRunContinuesAfterProcessTerminateFails(t *testing.T) {
	env := newFixture(t)
	env.fake.SetError(winsysfake.MethodProcessTerminate, "", errors.New("枚举进程失败"))

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	require.Len(t, report.Leftovers, 1)
	assert.Contains(t, report.Leftovers[0].ManualAction, "任务管理器")
	assert.Empty(t, env.fake.ServiceNames())
	assert.False(t, pathExists(env.layout.InstallDir()))
}

func TestRunContinuesAfterUninstallEntryDeleteFails(t *testing.T) {
	env := newFixture(t)
	env.fake.SetError(winsysfake.MethodRegistryDelete, "", errors.New("注册表拒绝访问"))

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	leftover := findLeftover(t, report.Leftovers, "卸载项 DeskLink")
	assert.Contains(t, leftover.ManualAction, winsys.UninstallRegistryPath)
	assert.False(t, pathExists(env.layout.DataDir()))
}

func TestRunSchedulesLockedFileForRebootDelete(t *testing.T) {
	env := newFixture(t)
	lockedFile := env.layout.SunshineServiceExe()
	sunshineDir := env.layout.SunshineDir()
	options := env.options(false)
	options.RemoveAll = lockPath(env.layout.InstallDir(), lockedFile)

	report, err := Run(context.Background(), options, env.dependencies(), nil)
	require.NoError(t, err)

	assert.True(t, report.RebootRequired)
	leftover := findLeftover(t, report.Leftovers, "文件 "+lockedFile)
	assert.Equal(t, "重启电脑后自动删除", leftover.ManualAction)
	assert.Contains(t, leftover.Reason, winsys.ErrFileInUse.Error())
	assert.Len(t, report.Leftovers, 1)

	assert.Equal(t, []string{lockedFile, sunshineDir, env.layout.InstallDir()}, env.fake.RebootDeletePaths())

	assert.True(t, pathExists(lockedFile))
	assert.False(t, pathExists(env.layout.DesktopExe()))
	assert.False(t, pathExists(env.layout.MoonlightDir()))
	assert.False(t, pathExists(env.layout.DataDir()))
	assert.Empty(t, env.fake.ServiceNames())
	_, hasEntry := env.fake.UninstallEntry(layout.UninstallKeyName)
	assert.False(t, hasEntry)
}

func TestRunReportsManualActionWhenRebootScheduleFails(t *testing.T) {
	env := newFixture(t)
	lockedFile := env.layout.DesktopExe()
	env.fake.SetError(winsysfake.MethodFileScheduleDelete, "", errors.New("写注册表失败"))
	options := env.options(false)
	options.RemoveAll = lockPath(env.layout.InstallDir(), lockedFile)

	report, err := Run(context.Background(), options, env.dependencies(), nil)
	require.NoError(t, err)

	assert.False(t, report.RebootRequired)
	leftover := findLeftover(t, report.Leftovers, "文件 "+lockedFile)
	assert.Contains(t, leftover.Reason, "写注册表失败")
	assert.Equal(t, "关闭占用它的程序后手动删除 "+lockedFile, leftover.ManualAction)
	assert.Empty(t, env.fake.RebootDeletePaths())
}

func TestRunSchedulesSelfExeInsideInstallDirWithoutDeletingIt(t *testing.T) {
	env := newFixture(t)
	selfExe := env.layout.UninstallerExe()
	options := env.options(false)
	options.SelfExePath = selfExe

	report, err := Run(context.Background(), options, env.dependencies(), nil)
	require.NoError(t, err)

	assert.True(t, report.RebootRequired)
	leftover := findLeftover(t, report.Leftovers, "文件 "+selfExe)
	assert.Equal(t, "重启电脑后自动删除", leftover.ManualAction)
	assert.Equal(t, selfRunningReason, leftover.Reason)

	assert.True(t, pathExists(selfExe))
	assert.False(t, pathExists(env.layout.DesktopExe()))
	assert.Equal(t, []string{selfExe, env.layout.InstallDir()}, env.fake.RebootDeletePaths())
}

func TestRunIgnoresSelfExeOutsideInstallDir(t *testing.T) {
	env := newFixture(t)
	options := env.options(false)
	options.SelfExePath = filepath.Join(t.TempDir(), "uninstall.exe")

	report, err := Run(context.Background(), options, env.dependencies(), nil)
	require.NoError(t, err)

	assert.Empty(t, report.Leftovers)
	assert.False(t, report.RebootRequired)
	assert.Empty(t, env.fake.RebootDeletePaths())
}

func TestRunSchedulesLockedDataFileForRebootDelete(t *testing.T) {
	env := newFixture(t)
	lockedFile := filepath.Join(env.layout.DataDir(), "settings.json")
	options := env.options(false)
	options.RemoveAll = lockPath(env.layout.DataDir(), lockedFile)

	report, err := Run(context.Background(), options, env.dependencies(), nil)
	require.NoError(t, err)

	assert.True(t, report.RebootRequired)
	findLeftover(t, report.Leftovers, "文件 "+lockedFile)
	assert.Equal(t, []string{lockedFile, env.layout.DataDir()}, env.fake.RebootDeletePaths())
	assert.False(t, pathExists(env.userDataDir))
	assert.False(t, pathExists(env.layout.InstallDir()))
}

func TestRunSkipsDataDirectoryNotOwnedByDeskLink(t *testing.T) {
	env := newFixture(t)
	foreignDir := filepath.Join(env.userSunshine, "Roaming")
	writeTestFile(t, filepath.Join(foreignDir, "keep.txt"), "keep")
	env.fake.SetUserAppDataDirs([]string{foreignDir, env.userDataDir})

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	leftover := findLeftover(t, report.Leftovers, "数据目录 "+foreignDir)
	assert.Contains(t, leftover.ManualAction, foreignDir)
	assert.True(t, pathExists(filepath.Join(foreignDir, "keep.txt")))
	assert.False(t, pathExists(env.userDataDir))
	assert.False(t, pathExists(env.layout.DataDir()))
}

func TestRunReportsLeftoverWhenUserAppDataListFails(t *testing.T) {
	env := newFixture(t)
	env.fake.SetError(winsysfake.MethodInfoUserAppDataDirs, "", errors.New("读取用户列表失败"))

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	require.Len(t, report.Leftovers, 1)
	assert.Contains(t, report.Leftovers[0].ManualAction, `%APPDATA%\DeskLink`)
	assert.False(t, pathExists(env.layout.DataDir()))
	assert.True(t, pathExists(env.userDataDir))
}

func TestRunStopsRemainingStepsWhenContextCancelledMidway(t *testing.T) {
	env := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reporter := func(event progress.Progress) {
		if event.StepID == progress.StepRemoveServiceSunshine && event.State == progress.StateDone {
			cancel()
		}
	}

	report, err := Run(ctx, env.options(false), env.dependencies(), reporter)
	require.NoError(t, err)

	assert.False(t, env.fake.HasService(layout.ServiceSunshineName))
	assert.True(t, env.fake.HasService(layout.ServiceCoreName))
	assert.NotEmpty(t, env.fake.FirewallNames())
	assert.True(t, pathExists(env.layout.InstallDir()))

	assert.Equal(t, "以管理员身份运行 sc delete desk-link", findLeftover(t, report.Leftovers, "服务 desk-link").ManualAction)
	findLeftover(t, report.Leftovers, "程序目录 "+env.layout.InstallDir())
	findLeftover(t, report.Leftovers, "数据目录 "+env.layout.DataDir())
	assert.Len(t, report.Leftovers, 6)
}

func TestRunStopsDeletingTreeWhenContextCancelledDuringFileRemoval(t *testing.T) {
	env := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	options := env.options(false)
	options.SelfExePath = env.layout.UninstallerExe()
	options.RemoveAll = func(path string) error {
		cancel()

		return os.RemoveAll(path)
	}

	report, err := Run(ctx, options, env.dependencies(), nil)
	require.NoError(t, err)

	findLeftover(t, report.Leftovers, "目录 "+env.layout.InstallDir())
	assert.True(t, pathExists(env.layout.UninstallerExe()))
	assert.Empty(t, env.fake.RebootDeletePaths())
}

func TestRunKeepDataWithUserAppDataListFailureDoesNotAskToDeleteData(t *testing.T) {
	env := newFixture(t)
	env.fake.SetError(winsysfake.MethodInfoUserAppDataDirs, "", errors.New("读取用户列表失败"))
	reporter, events := collectProgress()

	report, err := Run(context.Background(), env.options(true), env.dependencies(), reporter)
	require.NoError(t, err)

	assert.Empty(t, report.Leftovers)
	assert.Equal(t, []string{env.layout.DataDir()}, report.KeptDataDirs)
	assert.True(t, pathExists(env.layout.DataDir()))
	assert.True(t, pathExists(env.userDataDir))

	states, _ := finalStates(*events)
	assert.Equal(t, progress.StateSkipped, states[progress.StepRemoveData])
}

func TestRunSucceedsWhenDesktopRunValueDoesNotExist(t *testing.T) {
	env := newFixture(t)
	require.NoError(t, env.fake.System().Registry.DeleteUserRunValue(desktopRunValueName))

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	assert.Empty(t, report.Leftovers)
}

func TestRunReportsDesktopRunValueLeftoverWhenDeleteFails(t *testing.T) {
	env := newFixture(t)
	env.fake.SetError(winsysfake.MethodRegistryDeleteRun, "", errors.New("注册表拒绝访问"))

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	leftover := findLeftover(t, report.Leftovers, "登录项 DeskLink")
	assert.Contains(t, leftover.ManualAction, winsys.UserRunRegistryPath)

	_, hasEntry := env.fake.UninstallEntry(layout.UninstallKeyName)
	assert.False(t, hasEntry)
}
