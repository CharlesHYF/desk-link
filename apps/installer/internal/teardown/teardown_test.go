// 卸载引擎主流程、数据保留、组件隔离、前置校验与会话探测的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-12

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

// fixture 是一份已安装的 DeskLink 环境：磁盘上的文件放在临时目录，系统状态放在 winsysfake。
type fixture struct {
	layout       layout.Layout
	fake         *winsysfake.Fake
	userDataDir  string
	userSunshine string
}

// activeSessionProbe 是返回固定结果的会话探测器。
type activeSessionProbe struct {
	hasSession bool
	err        error
}

// HasActiveSession 返回预置的探测结果。
func (probe activeSessionProbe) HasActiveSession(context.Context) (bool, error) {
	return probe.hasSession, probe.err
}

// newFixture 在临时目录下创建已安装的 DeskLink，并在 fake 中预置服务、规则、卸载项、快捷方式与进程。
func newFixture(t *testing.T) *fixture {
	t.Helper()

	base := t.TempDir()
	roots := layout.Roots{
		ProgramFiles:   filepath.Join(base, "Program Files"),
		ProgramData:    filepath.Join(base, "ProgramData"),
		CommonPrograms: filepath.Join(base, "Programs"),
		CommonDesktop:  filepath.Join(base, "Desktop"),
	}

	installLayout, err := layout.New(roots, "")
	require.NoError(t, err)

	writeTestFile(t, installLayout.MarkerFile(), "{}")
	writeTestFile(t, installLayout.DesktopExe(), "desktop")
	writeTestFile(t, installLayout.CoreServiceExe(), "core")
	writeTestFile(t, installLayout.SunshineServiceExe(), "sunshine")
	writeTestFile(t, installLayout.MoonlightExe(), "moonlight")
	writeTestFile(t, installLayout.UninstallerExe(), "uninstaller")
	writeTestFile(t, filepath.Join(installLayout.DataDir(), "settings.json"), "{}")
	writeTestFile(t, installLayout.SunshineConfigFile(), "port=47989")
	writeTestFile(t, installLayout.StartMenuShortcut(), "lnk")
	writeTestFile(t, installLayout.DesktopShortcut(), "lnk")

	userDataDir := filepath.Join(base, "Users", "alice", "AppData", "Roaming", "DeskLink")
	writeTestFile(t, filepath.Join(userDataDir, "pairing.json"), "{}")

	userSunshine := filepath.Join(roots.ProgramFiles, "Sunshine")
	writeTestFile(t, filepath.Join(userSunshine, "sunshine.exe"), "user sunshine")

	fake := winsysfake.New()
	fake.SetUserAppDataDirs([]string{userDataDir})

	for _, definition := range installLayout.Services() {
		fake.SeedService(winsys.ServiceSpec{Name: definition.Name, BinaryPath: definition.BinaryPath}, winsys.ServiceStateRunning)
	}

	for _, rule := range installLayout.FirewallRules() {
		fake.SeedFirewallRule(winsys.FirewallRule{Name: rule.Name, ProgramPath: rule.ProgramPath})
	}

	fake.SeedUninstallEntry(winsys.UninstallEntry{KeyName: layout.UninstallKeyName, DisplayName: "DeskLink"})
	fake.SeedUserRunValue("current", desktopRunValueName, `"C:\Users\a\DeskLink.exe" --background`)
	fake.SeedUserRunValue("S-1-5-21-1-2-3-1001", desktopRunValueName, `"C:\Users\b\DeskLink.exe" --background`)
	fake.SeedShortcut(winsys.Shortcut{Path: installLayout.StartMenuShortcut()})
	fake.SeedShortcut(winsys.Shortcut{Path: installLayout.UninstallShortcut()})
	fake.SeedShortcut(winsys.Shortcut{Path: installLayout.DesktopShortcut()})
	fake.SeedProcess(winsys.ProcessInfo{PID: 100, ImagePath: installLayout.DesktopExe()})
	fake.SeedProcess(winsys.ProcessInfo{PID: 101, ImagePath: installLayout.MoonlightExe()})

	return &fixture{
		layout:       installLayout,
		fake:         fake,
		userDataDir:  userDataDir,
		userSunshine: userSunshine,
	}
}

// writeTestFile 创建文件及其父目录。
func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

// dependencies 返回指向 fake 的卸载依赖。
func (env *fixture) dependencies() Dependencies {
	system := env.fake.System()

	return Dependencies{
		Services:  system.Services,
		Firewall:  system.Firewall,
		Registry:  system.Registry,
		Shortcuts: system.Shortcuts,
		Processes: system.Processes,
		Info:      system.Info,
		Files:     system.Files,
	}
}

// options 返回默认卸载参数。
func (env *fixture) options(keepData bool) Options {
	return Options{Layout: env.layout, KeepData: keepData}
}

// pathExists 判断路径是否存在。
func pathExists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

// collectProgress 返回记录全部进度事件的 Reporter 与事件列表指针。
func collectProgress() (progress.Reporter, *[]progress.Progress) {
	events := &[]progress.Progress{}

	return func(event progress.Progress) {
		*events = append(*events, event)
	}, events
}

// finalStates 返回每个步骤最后一次上报的状态，同时返回步骤首次出现的顺序。
func finalStates(events []progress.Progress) (map[string]progress.StepState, []string) {
	states := map[string]progress.StepState{}
	order := []string{}

	for _, event := range events {
		if _, isSeen := states[event.StepID]; !isSeen {
			order = append(order, event.StepID)
		}

		states[event.StepID] = event.State
	}

	return states, order
}

func TestRunRemovesEverythingWhenNotKeepingData(t *testing.T) {
	env := newFixture(t)
	reporter, events := collectProgress()

	report, err := Run(context.Background(), env.options(false), env.dependencies(), reporter)
	require.NoError(t, err)

	assert.Empty(t, report.Leftovers)
	assert.Empty(t, report.KeptDataDirs)
	assert.False(t, report.RebootRequired)

	assert.Empty(t, env.fake.ServiceNames())
	assert.Empty(t, env.fake.FirewallNames())
	assert.Empty(t, env.fake.ShortcutPaths())
	_, hasEntry := env.fake.UninstallEntry(layout.UninstallKeyName)
	assert.False(t, hasEntry)

	_, hasCurrentRun := env.fake.UserRunValue("current", desktopRunValueName)
	assert.False(t, hasCurrentRun)

	_, hasOtherUserRun := env.fake.UserRunValue("S-1-5-21-1-2-3-1001", desktopRunValueName)
	assert.False(t, hasOtherUserRun)

	assert.Empty(t, env.fake.RunningProcesses())

	assert.False(t, pathExists(env.layout.InstallDir()))
	assert.False(t, pathExists(env.layout.DataDir()))
	assert.False(t, pathExists(env.userDataDir))
	assert.False(t, pathExists(env.layout.StartMenuDir()))

	states, order := finalStates(*events)
	assert.Equal(t, progress.UninstallSteps(), order)

	for _, stepID := range progress.UninstallSteps() {
		if stepID == progress.StepRemoveVirtualDisplay {
			assert.Equal(t, progress.StateSkipped, states[stepID], stepID)

			continue
		}

		assert.Equal(t, progress.StateDone, states[stepID], stepID)
	}
}

func TestRunCallsSystemInDocumentedOrder(t *testing.T) {
	env := newFixture(t)

	_, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	expected := []string{
		winsysfake.MethodProcessTerminate + " " + env.layout.InstallDir(),
		winsysfake.MethodServiceStop + " " + layout.ServiceSunshineName,
		winsysfake.MethodServiceDelete + " " + layout.ServiceSunshineName,
		winsysfake.MethodServiceStop + " " + layout.ServiceCoreName,
		winsysfake.MethodServiceDelete + " " + layout.ServiceCoreName,
		winsysfake.MethodFirewallList + " " + layout.FirewallRulePrefix,
		winsysfake.MethodFirewallDelete + " DeskLink Desktop",
		winsysfake.MethodFirewallDelete + " DeskLink Service",
		winsysfake.MethodShortcutDelete + " " + env.layout.StartMenuShortcut(),
		winsysfake.MethodShortcutDelete + " " + env.layout.UninstallShortcut(),
		winsysfake.MethodShortcutDelete + " " + env.layout.DesktopShortcut(),
		winsysfake.MethodRegistryDelete + " " + layout.UninstallKeyName,
		winsysfake.MethodRegistryDeleteRun + " " + desktopRunValueName,
		winsysfake.MethodInfoUserWebViewDataDirs,
		winsysfake.MethodInfoUserAppDataDirs,
	}

	assert.Equal(t, expected, env.fake.Calls())
}

func TestRunKeepsDataWhenRequested(t *testing.T) {
	env := newFixture(t)
	reporter, events := collectProgress()

	report, err := Run(context.Background(), env.options(true), env.dependencies(), reporter)
	require.NoError(t, err)

	assert.Empty(t, report.Leftovers)
	assert.ElementsMatch(t, []string{env.layout.DataDir(), env.userDataDir}, report.KeptDataDirs)

	assert.True(t, pathExists(filepath.Join(env.layout.DataDir(), "settings.json")))
	assert.True(t, pathExists(filepath.Join(env.userDataDir, "pairing.json")))
	assert.False(t, pathExists(env.layout.InstallDir()))
	assert.Empty(t, env.fake.ServiceNames())

	states, _ := finalStates(*events)
	assert.Equal(t, progress.StateSkipped, states[progress.StepRemoveData])
}

func TestRunNeverTouchesOtherProductsComponents(t *testing.T) {
	env := newFixture(t)
	env.fake.SeedService(winsys.ServiceSpec{Name: "SunshineService", BinaryPath: `C:\Program Files\Sunshine\sunshinesvc.exe`}, winsys.ServiceStateRunning)
	env.fake.SeedService(winsys.ServiceSpec{Name: "Tailscale", BinaryPath: `C:\Program Files\Tailscale\tailscaled.exe`}, winsys.ServiceStateRunning)
	env.fake.SeedFirewallRule(winsys.FirewallRule{Name: "Tailscale-In"})
	env.fake.SeedFirewallRule(winsys.FirewallRule{Name: "Sunshine Gamestream"})
	env.fake.SeedFirewallRule(winsys.FirewallRule{Name: "desklink lowercase"})

	_, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	assert.ElementsMatch(t, []string{"SunshineService", "Tailscale"}, env.fake.ServiceNames())
	assert.Equal(t, winsys.ServiceStateRunning, env.fake.ServiceState("SunshineService"))
	assert.Equal(t, winsys.ServiceStateRunning, env.fake.ServiceState("Tailscale"))
	assert.ElementsMatch(t, []string{"Sunshine Gamestream", "Tailscale-In", "desklink lowercase"}, env.fake.FirewallNames())
	assert.True(t, pathExists(filepath.Join(env.userSunshine, "sunshine.exe")))

	for _, call := range env.fake.Calls() {
		assert.NotContains(t, call, "SunshineService")
		assert.NotContains(t, call, "Tailscale")
		assert.NotContains(t, call, "Sunshine Gamestream")
		assert.NotContains(t, call, "desklink lowercase")
	}
}

func TestRunRejectsDirectoryThatIsNotDeskLinkInstall(t *testing.T) {
	missingMarker := newFixture(t)
	require.NoError(t, os.Remove(missingMarker.layout.MarkerFile()))

	markerIsDir := newFixture(t)
	require.NoError(t, os.Remove(markerIsDir.layout.MarkerFile()))
	require.NoError(t, os.Mkdir(markerIsDir.layout.MarkerFile(), 0o755))

	emptyLayout := newFixture(t)
	dataDir := emptyLayout.layout.DataDir()
	emptyLayout.layout = layout.Layout{}

	cases := []struct {
		name    string
		env     *fixture
		dataDir string
	}{
		{name: "缺少安装标记", env: missingMarker, dataDir: missingMarker.layout.DataDir()},
		{name: "安装标记是目录", env: markerIsDir, dataDir: markerIsDir.layout.DataDir()},
		{name: "目录名不属于 DeskLink", env: emptyLayout, dataDir: dataDir},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			removedPaths := []string{}
			options := testCase.env.options(false)
			options.RemoveAll = func(path string) error {
				removedPaths = append(removedPaths, path)

				return os.RemoveAll(path)
			}

			_, err := Run(context.Background(), options, testCase.env.dependencies(), nil)

			require.ErrorIs(t, err, ErrNotDeskLinkInstall)
			assert.Empty(t, testCase.env.fake.Calls())
			assert.Empty(t, removedPaths)
			assert.Len(t, testCase.env.fake.ServiceNames(), 2)
			assert.True(t, pathExists(testCase.dataDir))
		})
	}
}

func TestRunRejectsIncompleteDependencies(t *testing.T) {
	env := newFixture(t)
	deps := env.dependencies()
	deps.Files = nil

	_, err := Run(context.Background(), env.options(false), deps, nil)

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrNotDeskLinkInstall)
	assert.Empty(t, env.fake.Calls())
	assert.True(t, pathExists(env.layout.InstallDir()))
}

func TestRunWithCancelledContextRecordsLeftoversWithoutDeleting(t *testing.T) {
	env := newFixture(t)
	reporter, events := collectProgress()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	report, err := Run(ctx, env.options(false), env.dependencies(), reporter)
	require.NoError(t, err)

	assert.Empty(t, env.fake.Calls())
	assert.True(t, pathExists(env.layout.InstallDir()))
	assert.True(t, pathExists(env.layout.DataDir()))

	items := []string{}

	for _, leftover := range report.Leftovers {
		items = append(items, leftover.Item)

		assert.Equal(t, cancelledReason, leftover.Reason)
		assert.NotEmpty(t, leftover.ManualAction)
	}

	assert.Contains(t, items, "服务 desk-link")
	assert.Contains(t, items, "服务 desk-link-sunshine")
	assert.Len(t, report.Leftovers, len(progress.UninstallSteps())-1)

	states, _ := finalStates(*events)
	for _, stepID := range progress.UninstallSteps() {
		assert.Equal(t, progress.StateSkipped, states[stepID], stepID)
	}
}

func TestRunWithCancelledContextRemoveDataLeftoverMentionsBothUserDirs(t *testing.T) {
	env := newFixture(t)
	userLocalDir := seedUserLocalDir(t, env)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	report, err := Run(ctx, env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	leftover := findLeftover(t, report.Leftovers, "数据目录 "+env.layout.DataDir())
	assert.Contains(t, leftover.ManualAction, `%APPDATA%\DeskLink`)
	assert.Contains(t, leftover.ManualAction, `%LOCALAPPDATA%\DeskLink`)
	assert.True(t, pathExists(userLocalDir))
}

func TestCheckActiveSession(t *testing.T) {
	cases := []struct {
		name     string
		probe    SessionProbe
		expected bool
	}{
		{name: "有会话", probe: activeSessionProbe{hasSession: true}, expected: true},
		{name: "没有会话", probe: activeSessionProbe{hasSession: false}, expected: false},
		{name: "探测出错按没有会话处理", probe: activeSessionProbe{hasSession: true, err: errors.New("连接服务失败")}, expected: false},
		{name: "默认探测器", probe: NoSessionProbe{}, expected: false},
		{name: "探测器为空", probe: nil, expected: false},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			hasSession, err := CheckActiveSession(context.Background(), testCase.probe)

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, hasSession)
		})
	}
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

// seedUserLocalDir 在 fixture 的用户目录旁创建含桌面端日志的 Local\DeskLink 并登记到 fake。
func seedUserLocalDir(t *testing.T, env *fixture) string {
	t.Helper()

	userLocalDir := filepath.Join(filepath.Dir(filepath.Dir(env.userDataDir)), "Local", "DeskLink")
	writeTestFile(t, filepath.Join(userLocalDir, "logs", "desklink.log"), "log")
	env.fake.SetUserAppDataDirs([]string{env.userDataDir, userLocalDir})

	return userLocalDir
}

func TestRunRemovesUserLocalAppDataWhenNotKeepingData(t *testing.T) {
	env := newFixture(t)
	userLocalDir := seedUserLocalDir(t, env)

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	assert.Empty(t, report.Leftovers)
	assert.Empty(t, report.KeptDataDirs)
	assert.False(t, pathExists(env.userDataDir))
	assert.False(t, pathExists(userLocalDir))
	assert.False(t, pathExists(env.layout.DataDir()))
}

func TestRunKeepsUserLocalAppDataWhenKeepingData(t *testing.T) {
	env := newFixture(t)
	userLocalDir := seedUserLocalDir(t, env)

	report, err := Run(context.Background(), env.options(true), env.dependencies(), nil)
	require.NoError(t, err)

	assert.Empty(t, report.Leftovers)
	assert.ElementsMatch(t, []string{env.layout.DataDir(), env.userDataDir, userLocalDir}, report.KeptDataDirs)
	assert.True(t, pathExists(env.userDataDir))
	assert.True(t, pathExists(filepath.Join(userLocalDir, "logs", "desklink.log")))
}
