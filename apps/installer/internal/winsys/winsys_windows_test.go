// winsys Windows 真实实现的集成测试，需要管理员权限的用例在非提权时跳过
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package winsys

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

const (
	testServiceName   = "DeskLinkWinsysTestService"
	testFirewallName  = "DeskLinkWinsysTestRule"
	testUninstallKey  = "DeskLinkWinsysTestUninstall"
	testOperationWait = 30 * time.Second
)

func newTestSystem(t *testing.T) System {
	t.Helper()

	system, err := NewSystem()
	require.NoError(t, err)

	return system
}

func requireElevated(t *testing.T) {
	t.Helper()

	if !IsElevated() {
		t.Skip("需要管理员权限，当前进程未提权")
	}
}

func TestNewSystemReturnsAllControllersOnWindows(t *testing.T) {
	system := newTestSystem(t)

	assert.NotNil(t, system.Services)
	assert.NotNil(t, system.Firewall)
	assert.NotNil(t, system.Registry)
	assert.NotNil(t, system.Shortcuts)
	assert.NotNil(t, system.Processes)
	assert.NotNil(t, system.Info)
	assert.NotNil(t, system.Files)
}

func TestIsElevatedMatchesProcessToken(t *testing.T) {
	assert.Equal(t, windows.GetCurrentProcessToken().IsElevated(), IsElevated())
}

func TestFoldersReturnsExistingSystemDirectories(t *testing.T) {
	folders, err := newTestSystem(t).Info.Folders()
	require.NoError(t, err)

	for name, folderPath := range map[string]string{
		"ProgramFiles":   folders.ProgramFiles,
		"ProgramData":    folders.ProgramData,
		"CommonPrograms": folders.CommonPrograms,
		"CommonDesktop":  folders.CommonDesktop,
		"Temp":           folders.Temp,
	} {
		require.NotEmpty(t, folderPath, name)

		stat, err := os.Stat(folderPath)
		require.NoError(t, err, name)
		assert.True(t, stat.IsDir(), name)
	}

	assert.True(t, filepath.IsAbs(folders.ProgramData))
}

func TestFreeBytesReturnsPositiveValueForExistingAndMissingPath(t *testing.T) {
	info := newTestSystem(t).Info

	existingBytes, err := info.FreeBytes(os.TempDir())
	require.NoError(t, err)
	assert.Greater(t, existingBytes, uint64(0))

	missingBytes, err := info.FreeBytes(filepath.Join(t.TempDir(), "not", "created", "yet"))
	require.NoError(t, err)
	assert.Greater(t, missingBytes, uint64(0))
}

func TestUserAppDataDirsReturnsOnlyExistingDirectories(t *testing.T) {
	dirs, err := newTestSystem(t).Info.UserAppDataDirs()
	require.NoError(t, err)

	for _, dir := range dirs {
		assert.True(t, strings.HasSuffix(strings.ToLower(dir), `appdata\roaming\desklink`), dir)

		stat, err := os.Stat(dir)
		require.NoError(t, err, dir)
		assert.True(t, stat.IsDir(), dir)
	}
}

func TestQueryReportsMissingServiceWithoutElevation(t *testing.T) {
	status, err := newTestSystem(t).Services.Query(testServiceName)

	require.NoError(t, err)
	assert.Equal(t, ServiceStateNotFound, status.State)
	assert.Empty(t, status.BinaryPath)
}

func TestQueryReportsRunningSystemService(t *testing.T) {
	status, err := newTestSystem(t).Services.Query("EventLog")

	require.NoError(t, err)
	assert.Equal(t, ServiceStateRunning, status.State)
	assert.NotEmpty(t, status.BinaryPath)
}

func TestStopAndDeleteMissingServiceReturnNil(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), testOperationWait)
	defer cancel()

	services := newTestSystem(t).Services

	require.NoError(t, services.Stop(ctx, testServiceName))
	require.NoError(t, services.Delete(ctx, testServiceName))
}

func TestIsFileInUseRecognizesWindowsErrors(t *testing.T) {
	assert.True(t, IsFileInUse(fmt.Errorf("复制失败: %w", windows.ERROR_SHARING_VIOLATION)))
	assert.True(t, IsFileInUse(fmt.Errorf("复制失败: %w", windows.ERROR_LOCK_VIOLATION)))
	assert.True(t, IsFileInUse(&fs.PathError{Op: "remove", Path: `C:\a.dll`, Err: windows.ERROR_ACCESS_DENIED}))
	assert.False(t, IsFileInUse(windows.ERROR_ACCESS_DENIED))
	assert.False(t, IsFileInUse(&fs.PathError{Op: "remove", Path: `C:\a.dll`, Err: windows.ERROR_FILE_NOT_FOUND}))
}

func TestServiceLifecycleCreateUpdateDelete(t *testing.T) {
	requireElevated(t)

	ctx, cancel := context.WithTimeout(context.Background(), testOperationWait)
	defer cancel()

	services := newTestSystem(t).Services
	binaryPath := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	spec := ServiceSpec{
		Name:        testServiceName,
		DisplayName: "DeskLink Winsys Test",
		Description: "winsys 集成测试创建的临时服务",
		BinaryPath:  binaryPath,
		Args:        []string{"/c", "exit"},
	}

	t.Cleanup(func() {
		_ = services.Delete(context.Background(), testServiceName)
	})

	require.NoError(t, services.Delete(ctx, testServiceName))
	require.NoError(t, services.Create(spec))
	require.ErrorIs(t, services.Create(spec), ErrServiceExists)

	status, err := services.Query(testServiceName)
	require.NoError(t, err)
	assert.Equal(t, ServiceStateStopped, status.State)
	assert.True(t, strings.EqualFold(binaryPath, status.BinaryPath), status.BinaryPath)

	spec.DisplayName = "DeskLink Winsys Test Updated"
	require.NoError(t, services.UpdateConfig(spec))
	require.NoError(t, services.Stop(ctx, testServiceName))
	require.NoError(t, services.Delete(ctx, testServiceName))

	status, err = services.Query(testServiceName)
	require.NoError(t, err)
	assert.Equal(t, ServiceStateNotFound, status.State)
}

func TestFirewallAddReplacesListsAndDeletesRule(t *testing.T) {
	requireElevated(t)

	firewall := newTestSystem(t).Firewall
	rule := FirewallRule{
		Name:        testFirewallName,
		Description: "winsys 集成测试创建的临时规则",
		ProgramPath: filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"),
	}

	t.Cleanup(func() {
		_ = firewall.Delete(testFirewallName)
	})

	require.NoError(t, firewall.Add(rule))
	require.NoError(t, firewall.Add(rule))

	names, err := firewall.ListNames(strings.ToLower(testFirewallName[:8]))
	require.NoError(t, err)

	count := 0

	for _, name := range names {
		if name == testFirewallName {
			count++
		}
	}

	assert.Equal(t, 1, count)

	require.NoError(t, firewall.Delete(testFirewallName))
	require.NoError(t, firewall.Delete(testFirewallName))

	names, err = firewall.ListNames(testFirewallName)
	require.NoError(t, err)
	assert.Empty(t, names)
}

func TestRegistryWritesReadsAndDeletesUninstallEntry(t *testing.T) {
	requireElevated(t)

	registryController := newTestSystem(t).Registry
	entry := UninstallEntry{
		KeyName:         testUninstallKey,
		DisplayName:     "DeskLink Winsys Test",
		DisplayVersion:  "0.0.1",
		DisplayIcon:     `C:\Windows\System32\cmd.exe,0`,
		Publisher:       "DeskLink 项目",
		UninstallString: `"C:\Windows\System32\cmd.exe" /c exit`,
		InstallLocation: `C:\Windows\System32`,
		EstimatedSizeKB: 1234,
	}

	t.Cleanup(func() {
		_ = registryController.DeleteUninstallEntry(testUninstallKey)
	})

	require.NoError(t, registryController.WriteUninstallEntry(entry))

	restored, found, err := registryController.ReadUninstallEntry(testUninstallKey)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, entry, restored)

	require.NoError(t, registryController.DeleteUninstallEntry(testUninstallKey))
	require.NoError(t, registryController.DeleteUninstallEntry(testUninstallKey))

	_, found, err = registryController.ReadUninstallEntry(testUninstallKey)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestShortcutCreatesParentDirectoryAndDeletesFile(t *testing.T) {
	shortcuts := newTestSystem(t).Shortcuts
	shortcutPath := filepath.Join(t.TempDir(), "子目录", "DeskLink.lnk")

	require.NoError(t, shortcuts.Create(Shortcut{
		Path:        shortcutPath,
		TargetPath:  filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"),
		Arguments:   "/c exit",
		WorkingDir:  os.TempDir(),
		IconPath:    filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe") + ",0",
		Description: "winsys 集成测试快捷方式",
	}))

	_, err := os.Stat(shortcutPath)
	require.NoError(t, err)

	require.NoError(t, shortcuts.Delete(shortcutPath))
	require.NoError(t, shortcuts.Delete(shortcutPath))

	_, err = os.Stat(shortcutPath)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestTerminateUnderDirEndsOnlyProcessesInsideDirectory(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), testOperationWait)
	defer cancel()

	targetDir := t.TempDir()
	otherDir := t.TempDir()

	inside := startCopiedProcess(t, targetDir)
	outside := startCopiedProcess(t, otherDir)

	terminated, err := newTestSystem(t).Processes.TerminateUnderDir(ctx, targetDir)
	require.NoError(t, err)
	require.Len(t, terminated, 1)
	assert.Equal(t, uint32(inside.Process.Pid), terminated[0].PID)
	assert.True(t, IsPathUnderDir(terminated[0].ImagePath, targetDir), terminated[0].ImagePath)

	assert.Nil(t, outside.ProcessState)
}

func TestScheduleDeleteOnRebootAcceptsExistingFile(t *testing.T) {
	requireElevated(t)

	filePath := filepath.Join(t.TempDir(), "pending-delete.txt")
	require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o600))

	require.NoError(t, newTestSystem(t).Files.ScheduleDeleteOnReboot(filePath))
}

func TestSecureDataDirCreatesDirectory(t *testing.T) {
	requireElevated(t)

	dataDir := filepath.Join(t.TempDir(), "secure", "data")

	require.NoError(t, newTestSystem(t).Files.SecureDataDir(dataDir))

	stat, err := os.Stat(dataDir)
	require.NoError(t, err)
	assert.True(t, stat.IsDir())
}

// startCopiedProcess 把 cmd.exe 复制到 dir 并启动一个长时间运行的子进程，测试结束时清理。
func startCopiedProcess(t *testing.T, dir string) *exec.Cmd {
	t.Helper()

	sourcePath := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	copiedPath := filepath.Join(dir, "desklink-test-sleeper.exe")

	source, err := os.Open(sourcePath)
	require.NoError(t, err)
	defer source.Close()

	target, err := os.Create(copiedPath)
	require.NoError(t, err)

	_, err = io.Copy(target, source)
	require.NoError(t, err)
	require.NoError(t, target.Close())

	command := exec.Command(copiedPath, "/c", "ping -n 60 127.0.0.1 > nul")
	require.NoError(t, command.Start())

	t.Cleanup(func() {
		_ = command.Process.Kill()
		_, _ = command.Process.Wait()
	})

	return command
}
