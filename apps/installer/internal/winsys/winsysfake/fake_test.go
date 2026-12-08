// winsysfake 内存实现的单元测试，覆盖调用记录、错误注入与预置状态隔离
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package winsysfake

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

func newDeskLinkSpec(name string) winsys.ServiceSpec {
	return winsys.ServiceSpec{
		Name:        name,
		DisplayName: name,
		BinaryPath:  `C:\Program Files\DeskLink\` + name + ".exe",
	}
}

func TestCallsRecordInvocationOrder(t *testing.T) {
	fake := New()
	system := fake.System()
	ctx := context.Background()

	require.NoError(t, system.Services.Stop(ctx, "desk-link"))
	require.NoError(t, system.Services.Create(newDeskLinkSpec("desk-link")))
	require.NoError(t, system.Services.Start(ctx, "desk-link"))
	require.NoError(t, system.Firewall.Add(winsys.FirewallRule{Name: "DeskLink App", ProgramPath: `C:\a.exe`}))
	require.NoError(t, system.Registry.WriteUninstallEntry(winsys.UninstallEntry{KeyName: "DeskLink", DisplayName: "DeskLink"}))
	require.NoError(t, system.Shortcuts.Create(winsys.Shortcut{Path: `C:\Menu\DeskLink.lnk`}))
	require.NoError(t, system.Files.SecureDataDir(`C:\ProgramData\DeskLink`))
	_, err := system.Info.Folders()
	require.NoError(t, err)

	assert.Equal(t, []string{
		"service.stop desk-link",
		"service.create desk-link",
		"service.start desk-link",
		"firewall.add DeskLink App",
		"registry.write DeskLink",
		`shortcut.create C:\Menu\DeskLink.lnk`,
		`file.secure-data-dir C:\ProgramData\DeskLink`,
		"info.folders",
	}, fake.Calls())

	fake.ResetCalls()
	assert.Empty(t, fake.Calls())
	assert.True(t, fake.HasService("desk-link"))
}

func TestSetErrorInjectsByMethodAndName(t *testing.T) {
	fake := New()
	system := fake.System()
	ctx := context.Background()
	injected := errors.New("拒绝停止")

	require.NoError(t, system.Services.Create(newDeskLinkSpec("desk-link")))
	require.NoError(t, system.Services.Create(newDeskLinkSpec("desk-link-sunshine")))

	fake.SetError(MethodServiceStop, "desk-link-sunshine", injected)

	require.NoError(t, system.Services.Stop(ctx, "desk-link"))
	require.ErrorIs(t, system.Services.Stop(ctx, "desk-link-sunshine"), injected)

	fake.SetError(MethodServiceStop, "", injected)
	require.ErrorIs(t, system.Services.Stop(ctx, "desk-link"), injected)

	fake.SetError(MethodServiceStop, "", nil)
	fake.SetError(MethodServiceStop, "desk-link-sunshine", nil)
	require.NoError(t, system.Services.Stop(ctx, "desk-link-sunshine"))

	assert.Contains(t, fake.Calls(), "service.stop desk-link-sunshine")
}

func TestSetErrorPreventsStateChange(t *testing.T) {
	fake := New()
	injected := errors.New("创建失败")

	fake.SetError(MethodServiceCreate, "desk-link", injected)

	require.ErrorIs(t, fake.System().Services.Create(newDeskLinkSpec("desk-link")), injected)
	assert.False(t, fake.HasService("desk-link"))
}

func TestDeleteOtherServiceKeepsSeededSunshineService(t *testing.T) {
	fake := New()
	system := fake.System()
	ctx := context.Background()

	fake.SeedService(winsys.ServiceSpec{Name: "SunshineService", BinaryPath: `C:\Program Files\Sunshine\sunshinesvc.exe`}, winsys.ServiceStateRunning)
	require.NoError(t, system.Services.Create(newDeskLinkSpec("desk-link-sunshine")))
	require.NoError(t, system.Services.Create(newDeskLinkSpec("desk-link")))

	require.NoError(t, system.Services.Delete(ctx, "desk-link-sunshine"))
	require.NoError(t, system.Services.Delete(ctx, "desk-link"))
	require.NoError(t, system.Services.Delete(ctx, "not-exists"))

	assert.Equal(t, []string{"SunshineService"}, fake.ServiceNames())
	assert.Equal(t, winsys.ServiceStateRunning, fake.ServiceState("SunshineService"))

	status, err := system.Services.Query("SunshineService")
	require.NoError(t, err)
	assert.Equal(t, winsys.ServiceStateRunning, status.State)
	assert.Equal(t, `C:\Program Files\Sunshine\sunshinesvc.exe`, status.BinaryPath)
}

func TestServiceControllerSemantics(t *testing.T) {
	fake := New()
	services := fake.System().Services
	ctx := context.Background()

	status, err := services.Query("desk-link")
	require.NoError(t, err)
	assert.Equal(t, winsys.ServiceStateNotFound, status.State)

	require.NoError(t, services.Stop(ctx, "desk-link"))
	require.Error(t, services.Start(ctx, "desk-link"))
	require.Error(t, services.UpdateConfig(newDeskLinkSpec("desk-link")))

	require.NoError(t, services.Create(newDeskLinkSpec("desk-link")))
	require.ErrorIs(t, services.Create(newDeskLinkSpec("desk-link")), winsys.ErrServiceExists)
	assert.Equal(t, winsys.ServiceStateStopped, fake.ServiceState("desk-link"))

	require.NoError(t, services.Start(ctx, "desk-link"))
	assert.Equal(t, winsys.ServiceStateRunning, fake.ServiceState("desk-link"))

	updated := newDeskLinkSpec("desk-link")
	updated.DisplayName = "DeskLink 服务"
	require.NoError(t, services.UpdateConfig(updated))

	spec, found := fake.ServiceSpec("desk-link")
	require.True(t, found)
	assert.Equal(t, "DeskLink 服务", spec.DisplayName)

	require.NoError(t, services.Stop(ctx, "desk-link"))
	assert.Equal(t, winsys.ServiceStateStopped, fake.ServiceState("desk-link"))
}

func TestServiceControllerRecordsStartType(t *testing.T) {
	fake := New()
	services := fake.System().Services

	spec := newDeskLinkSpec("desk-link-sunshine")
	spec.StartType = winsys.ServiceStartManual
	require.NoError(t, services.Create(spec))

	status, err := services.Query("desk-link-sunshine")
	require.NoError(t, err)
	assert.Equal(t, winsys.ServiceStartManual, status.StartType)

	spec.StartType = winsys.ServiceStartAutomatic
	require.NoError(t, services.UpdateConfig(spec))

	recorded, found := fake.ServiceSpec("desk-link-sunshine")
	require.True(t, found)
	assert.Equal(t, winsys.ServiceStartAutomatic, recorded.StartType)
}

func TestCanceledContextFailsServiceWaits(t *testing.T) {
	fake := New()
	services := fake.System().Services
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, services.Create(newDeskLinkSpec("desk-link")))
	require.ErrorIs(t, services.Start(ctx, "desk-link"), context.Canceled)
	require.ErrorIs(t, services.Stop(ctx, "desk-link"), context.Canceled)
	require.ErrorIs(t, services.Delete(ctx, "desk-link"), context.Canceled)
	assert.True(t, fake.HasService("desk-link"))
}

func TestFirewallPreservesSeededRulesAndFiltersByPrefix(t *testing.T) {
	fake := New()
	firewall := fake.System().Firewall

	fake.SeedFirewallRule(winsys.FirewallRule{Name: "Tailscale-In", ProgramPath: `C:\Program Files\Tailscale\tailscaled.exe`})
	require.NoError(t, firewall.Add(winsys.FirewallRule{Name: "DeskLink Service", ProgramPath: `C:\a.exe`}))
	require.NoError(t, firewall.Add(winsys.FirewallRule{Name: "DeskLink App", ProgramPath: `C:\b.exe`}))
	require.NoError(t, firewall.Add(winsys.FirewallRule{Name: "DeskLink App", ProgramPath: `C:\c.exe`}))

	names, err := firewall.ListNames("desklink")
	require.NoError(t, err)
	assert.Equal(t, []string{"DeskLink App", "DeskLink Service"}, names)

	rule, found := fake.FirewallRule("DeskLink App")
	require.True(t, found)
	assert.Equal(t, `C:\c.exe`, rule.ProgramPath)

	for _, name := range names {
		require.NoError(t, firewall.Delete(name))
	}

	require.NoError(t, firewall.Delete("DeskLink App"))
	assert.Equal(t, []string{"Tailscale-In"}, fake.FirewallNames())
}

func TestRegistryReadsSeededAndDeletesEntries(t *testing.T) {
	fake := New()
	registryController := fake.System().Registry

	fake.SeedUninstallEntry(winsys.UninstallEntry{KeyName: "DeskLink", DisplayName: "DeskLink", DisplayVersion: "0.9.0"})

	entry, found, err := registryController.ReadUninstallEntry("DeskLink")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "0.9.0", entry.DisplayVersion)

	require.NoError(t, registryController.WriteUninstallEntry(winsys.UninstallEntry{KeyName: "DeskLink", DisplayName: "DeskLink", DisplayVersion: "1.0.0"}))

	stored, found := fake.UninstallEntry("DeskLink")
	require.True(t, found)
	assert.Equal(t, "1.0.0", stored.DisplayVersion)

	require.NoError(t, registryController.DeleteUninstallEntry("DeskLink"))
	require.NoError(t, registryController.DeleteUninstallEntry("DeskLink"))

	_, found, err = registryController.ReadUninstallEntry("DeskLink")
	require.NoError(t, err)
	assert.False(t, found)
}

func TestRegistryDeletesUserRunValueFromEveryHive(t *testing.T) {
	fake := New()
	registryController := fake.System().Registry

	fake.SeedUserRunValue("current", "DeskLink", `"C:\DeskLink.exe" --background`)
	fake.SeedUserRunValue("S-1-5-21-1-2-3-1001", "DeskLink", `"C:\DeskLink.exe" --background`)
	fake.SeedUserRunValue("S-1-5-21-1-2-3-1001", "Other", "other.exe")

	require.NoError(t, registryController.DeleteUserRunValue("DeskLink"))
	require.NoError(t, registryController.DeleteUserRunValue("DeskLink"))

	_, found := fake.UserRunValue("current", "DeskLink")
	assert.False(t, found)

	_, found = fake.UserRunValue("S-1-5-21-1-2-3-1001", "DeskLink")
	assert.False(t, found)

	command, found := fake.UserRunValue("S-1-5-21-1-2-3-1001", "Other")
	assert.True(t, found)
	assert.Equal(t, "other.exe", command)
}

func TestShortcutsCreateAndDelete(t *testing.T) {
	fake := New()
	shortcuts := fake.System().Shortcuts

	fake.SeedShortcut(winsys.Shortcut{Path: `C:\Desktop\Other.lnk`})
	require.NoError(t, shortcuts.Create(winsys.Shortcut{Path: `C:\Menu\DeskLink.lnk`, TargetPath: `C:\a.exe`}))

	assert.Equal(t, []string{`C:\Desktop\Other.lnk`, `C:\Menu\DeskLink.lnk`}, fake.ShortcutPaths())

	shortcut, found := fake.Shortcut(`C:\Menu\DeskLink.lnk`)
	require.True(t, found)
	assert.Equal(t, `C:\a.exe`, shortcut.TargetPath)

	require.NoError(t, shortcuts.Delete(`C:\Menu\DeskLink.lnk`))
	require.NoError(t, shortcuts.Delete(`C:\Menu\DeskLink.lnk`))
	assert.Equal(t, []string{`C:\Desktop\Other.lnk`}, fake.ShortcutPaths())
}

func TestTerminateUnderDirOnlyEndsProcessesInsideDirectory(t *testing.T) {
	fake := New()
	processes := fake.System().Processes

	fake.SeedProcess(winsys.ProcessInfo{PID: 10, ImagePath: `C:\Program Files\DeskLink\desklink.exe`})
	fake.SeedProcess(winsys.ProcessInfo{PID: 20, ImagePath: `C:\Program Files\Sunshine\sunshine.exe`})

	terminated, err := processes.TerminateUnderDir(context.Background(), `C:\Program Files\DeskLink`)
	require.NoError(t, err)

	assert.Equal(t, []winsys.ProcessInfo{{PID: 10, ImagePath: `C:\Program Files\DeskLink\desklink.exe`}}, terminated)
	assert.Equal(t, []winsys.ProcessInfo{{PID: 20, ImagePath: `C:\Program Files\Sunshine\sunshine.exe`}}, fake.RunningProcesses())
}

func TestInfoAndFilesReturnConfiguredValues(t *testing.T) {
	fake := New()
	system := fake.System()

	folders, err := system.Info.Folders()
	require.NoError(t, err)
	assert.Equal(t, `C:\Program Files`, folders.ProgramFiles)

	fake.SetFolders(winsys.Folders{ProgramFiles: `D:\Apps`})
	folders, err = system.Info.Folders()
	require.NoError(t, err)
	assert.Equal(t, `D:\Apps`, folders.ProgramFiles)

	fake.SetFreeBytes(1024)
	freeBytes, err := system.Info.FreeBytes(`D:\Apps`)
	require.NoError(t, err)
	assert.Equal(t, uint64(1024), freeBytes)

	fake.SetUserAppDataDirs([]string{`C:\Users\a\AppData\Roaming\DeskLink`})
	dirs, err := system.Info.UserAppDataDirs()
	require.NoError(t, err)
	assert.Equal(t, []string{`C:\Users\a\AppData\Roaming\DeskLink`}, dirs)

	require.NoError(t, system.Files.ScheduleDeleteOnReboot(`C:\a\x.dll`))
	require.NoError(t, system.Files.ScheduleDeleteOnReboot(`C:\a`))
	require.NoError(t, system.Files.SecureDataDir(`C:\ProgramData\DeskLink`))

	assert.Equal(t, []string{`C:\a\x.dll`, `C:\a`}, fake.RebootDeletePaths())
	assert.Equal(t, []string{`C:\ProgramData\DeskLink`}, fake.SecuredDataDirs())
}

func TestInjectedErrorsReachEveryController(t *testing.T) {
	cases := []struct {
		name   string
		method string
		call   func(system winsys.System) error
	}{
		{name: "firewall.add", method: MethodFirewallAdd, call: func(system winsys.System) error {
			return system.Firewall.Add(winsys.FirewallRule{Name: "x"})
		}},
		{name: "firewall.list", method: MethodFirewallList, call: func(system winsys.System) error {
			_, err := system.Firewall.ListNames("x")

			return err
		}},
		{name: "registry.read", method: MethodRegistryRead, call: func(system winsys.System) error {
			_, _, err := system.Registry.ReadUninstallEntry("x")

			return err
		}},
		{name: "registry.delete-user-run", method: MethodRegistryDeleteRun, call: func(system winsys.System) error {
			return system.Registry.DeleteUserRunValue("x")
		}},
		{name: "shortcut.create", method: MethodShortcutCreate, call: func(system winsys.System) error {
			return system.Shortcuts.Create(winsys.Shortcut{Path: "x"})
		}},
		{name: "process.terminate", method: MethodProcessTerminate, call: func(system winsys.System) error {
			_, err := system.Processes.TerminateUnderDir(context.Background(), "x")

			return err
		}},
		{name: "info.free-bytes", method: MethodInfoFreeBytes, call: func(system winsys.System) error {
			_, err := system.Info.FreeBytes("x")

			return err
		}},
		{name: "file.schedule-delete", method: MethodFileScheduleDelete, call: func(system winsys.System) error {
			return system.Files.ScheduleDeleteOnReboot("x")
		}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fake := New()
			fake.SetError(testCase.method, "", winsys.ErrAccessDenied)

			require.ErrorIs(t, testCase.call(fake.System()), winsys.ErrAccessDenied)
			assert.Len(t, fake.Calls(), 1)
		})
	}
}

// makeProfileDirs 在用户配置目录下按相对路径创建目录并返回完整路径。
func makeProfileDirs(t *testing.T, profilePath string, relativeParts ...string) string {
	t.Helper()

	dir := filepath.Join(append([]string{profilePath}, relativeParts...)...)
	require.NoError(t, os.MkdirAll(dir, 0o755))

	return dir
}

// isExistingDirectory 判断路径是否存在且是目录。
func isExistingDirectory(path string) bool {
	stat, err := os.Stat(path)

	return err == nil && stat.IsDir()
}

func TestBuildUserAppDataDirsReturnsRoamingAndLocalWhenBothExist(t *testing.T) {
	profilePath := filepath.Join(t.TempDir(), "Users", "alice")
	roamingDir := makeProfileDirs(t, profilePath, "AppData", "Roaming", "DeskLink")
	localDir := makeProfileDirs(t, profilePath, "AppData", "Local", "DeskLink")

	dirs := winsys.BuildUserAppDataDirs([]string{profilePath}, isExistingDirectory)

	assert.Equal(t, []string{roamingDir, localDir}, dirs)
}

func TestBuildUserAppDataDirsReturnsOnlyExistingDirectory(t *testing.T) {
	roamingOnlyProfile := filepath.Join(t.TempDir(), "Users", "alice")
	roamingDir := makeProfileDirs(t, roamingOnlyProfile, "AppData", "Roaming", "DeskLink")
	localOnlyProfile := filepath.Join(t.TempDir(), "Users", "bob")
	localDir := makeProfileDirs(t, localOnlyProfile, "AppData", "Local", "DeskLink")

	assert.Equal(t, []string{roamingDir}, winsys.BuildUserAppDataDirs([]string{roamingOnlyProfile}, isExistingDirectory))
	assert.Equal(t, []string{localDir}, winsys.BuildUserAppDataDirs([]string{localOnlyProfile}, isExistingDirectory))
}

func TestBuildUserAppDataDirsReturnsEmptyWhenNoneExist(t *testing.T) {
	profilePath := filepath.Join(t.TempDir(), "Users", "alice")
	makeProfileDirs(t, profilePath, "AppData", "Local", "Other")

	dirs := winsys.BuildUserAppDataDirs([]string{profilePath}, isExistingDirectory)

	assert.NotNil(t, dirs)
	assert.Empty(t, dirs)
}

func TestBuildUserAppDataDirsCoversEveryProfileAndSkipsEmptyPath(t *testing.T) {
	baseDir := t.TempDir()
	aliceProfile := filepath.Join(baseDir, "Users", "alice")
	bobProfile := filepath.Join(baseDir, "Users", "bob")
	aliceLocal := makeProfileDirs(t, aliceProfile, "AppData", "Local", "DeskLink")
	bobRoaming := makeProfileDirs(t, bobProfile, "AppData", "Roaming", "DeskLink")

	dirs := winsys.BuildUserAppDataDirs([]string{aliceProfile, "", bobProfile}, isExistingDirectory)

	assert.Equal(t, []string{aliceLocal, bobRoaming}, dirs)
}

func TestBuildUserAppDataDirsUsesGivenExistenceCheck(t *testing.T) {
	profilePath := filepath.Join("base", "Users", "alice")
	localDir := filepath.Join(profilePath, "AppData", "Local", "DeskLink")

	dirs := winsys.BuildUserAppDataDirs([]string{profilePath}, func(path string) bool {
		return path == localDir
	})

	assert.Equal(t, []string{localDir}, dirs)
}
