// winsys Windows 真实实现的集成测试，需要管理员权限的用例在非提权时跳过，CI 设置 DESKLINK_REQUIRE_ELEVATED 后改为失败
// 创建日期：2026-12-04
// 修改日期：2026-12-12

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
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	testServiceName   = "DeskLinkWinsysTestService"
	testFirewallName  = "DeskLinkWinsysTestRule"
	testUninstallKey  = "DeskLinkWinsysTestUninstall"
	testRunValueName  = "DeskLinkWinsysTestRun"
	testOperationWait = 30 * time.Second
)

const (
	// testUsersForbiddenMask 是 Users 不得在数据目录上拥有的写入、删除与改权限位。
	testUsersForbiddenMask = windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_EA |
		windows.FILE_WRITE_ATTRIBUTES | windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER
)

const (
	testShellLinkTextCapacity     = 1024
	testShellLinkRawPath          = 0x4
	testShellLinkMethodGetPath    = 3
	testShellLinkMethodGetArgs    = 10
	testShellLinkMethodGetIcon    = 16
	testPersistFileMethodLoad     = 5
	testPersistFileLoadReadAccess = 0
)

// requireElevatedEnv 非空时，需要管理员权限的用例在未提权时失败而不是跳过。
const requireElevatedEnv = "DESKLINK_REQUIRE_ELEVATED"

func newTestSystem(t *testing.T) System {
	t.Helper()

	system, err := NewSystem()
	require.NoError(t, err)

	return system
}

func requireElevated(t *testing.T) {
	t.Helper()

	if IsElevated() {
		return
	}

	if os.Getenv(requireElevatedEnv) != "" {
		t.Fatalf("环境变量 %s 要求以管理员身份运行，当前进程未提权", requireElevatedEnv)
	}

	t.Skip("需要管理员权限，当前进程未提权")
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
		lowerDir := strings.ToLower(dir)
		isRoamingDir := strings.HasSuffix(lowerDir, `appdata\roaming\desklink`)
		isLocalDir := strings.HasSuffix(lowerDir, `appdata\local\desklink`)
		assert.True(t, isRoamingDir || isLocalDir, dir)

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
	assert.Equal(t, ServiceStartAutomatic, status.StartType)
	assert.True(t, strings.EqualFold(binaryPath, status.BinaryPath), status.BinaryPath)

	spec.DisplayName = "DeskLink Winsys Test Updated"
	spec.StartType = ServiceStartManual
	require.NoError(t, services.UpdateConfig(spec))

	status, err = services.Query(testServiceName)
	require.NoError(t, err)
	assert.Equal(t, ServiceStartManual, status.StartType)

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

func TestRegistryDeletesCurrentUserRunValue(t *testing.T) {
	requireElevated(t)

	registryController := newTestSystem(t).Registry

	runKey, _, err := registry.CreateKey(registry.CURRENT_USER, UserRunRegistryPath, registry.SET_VALUE|registry.QUERY_VALUE)
	require.NoError(t, err)
	defer runKey.Close()

	t.Cleanup(func() {
		_ = runKey.DeleteValue(testRunValueName)
	})

	require.NoError(t, runKey.SetStringValue(testRunValueName, `"C:\Windows\System32\cmd.exe" --background`))
	require.NoError(t, registryController.DeleteUserRunValue(testRunValueName))

	_, _, err = runKey.GetStringValue(testRunValueName)
	assert.ErrorIs(t, err, registry.ErrNotExist)

	require.NoError(t, registryController.DeleteUserRunValue(testRunValueName))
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

type testShortcutContent struct {
	targetPath string
	arguments  string
	iconPath   string
	iconIndex  int
}

func readTestShortcut(t *testing.T, shortcutPath string) testShortcutContent {
	t.Helper()

	var content testShortcutContent

	require.NoError(t, withCOM(func() error {
		link, err := createShellLink()
		if err != nil {
			return err
		}
		defer releaseComObject(link)

		persist, err := queryPersistFile(link)
		if err != nil {
			return err
		}
		defer releaseComObject(persist)

		if err := callTextMethod(persist, testPersistFileMethodLoad, shortcutPath, testPersistFileLoadReadAccess); err != nil {
			return fmt.Errorf("读取快捷方式 %s 失败: %w", shortcutPath, err)
		}

		targetBuffer := make([]uint16, testShellLinkTextCapacity)
		argumentsBuffer := make([]uint16, testShellLinkTextCapacity)
		iconBuffer := make([]uint16, testShellLinkTextCapacity)
		var iconIndex int32

		if err := checkHResult(invokeComMethod(
			link,
			testShellLinkMethodGetPath,
			uintptr(unsafe.Pointer(&targetBuffer[0])),
			testShellLinkTextCapacity,
			0,
			testShellLinkRawPath,
		)); err != nil {
			return err
		}

		if err := checkHResult(invokeComMethod(
			link,
			testShellLinkMethodGetArgs,
			uintptr(unsafe.Pointer(&argumentsBuffer[0])),
			testShellLinkTextCapacity,
		)); err != nil {
			return err
		}

		if err := checkHResult(invokeComMethod(
			link,
			testShellLinkMethodGetIcon,
			uintptr(unsafe.Pointer(&iconBuffer[0])),
			testShellLinkTextCapacity,
			uintptr(unsafe.Pointer(&iconIndex)),
		)); err != nil {
			return err
		}

		content = testShortcutContent{
			targetPath: windows.UTF16ToString(targetBuffer),
			arguments:  windows.UTF16ToString(argumentsBuffer),
			iconPath:   windows.UTF16ToString(iconBuffer),
			iconIndex:  int(iconIndex),
		}

		return nil
	}))

	return content
}

// assertPathHasSuffix 忽略大小写校验路径以指定相对路径结尾，避免临时目录 8.3 短名与长名差异影响比较。
func assertPathHasSuffix(t *testing.T, gotPath string, wantSuffix string) {
	t.Helper()

	assert.True(
		t,
		strings.HasSuffix(strings.ToLower(gotPath), strings.ToLower(string(filepath.Separator)+wantSuffix)),
		"路径 %q 应以 %q 结尾",
		gotPath,
		wantSuffix,
	)
}

func TestShortcutSavesNonAnsiPathAndTarget(t *testing.T) {
	shortcuts := newTestSystem(t).Shortcuts
	rootDir := t.TempDir()
	shortcutPath := filepath.Join(rootDir, "子目录", "卸载 DeskLink.lnk")
	targetPath := filepath.Join(rootDir, "安装目录", "uninstall.exe")
	iconPath := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")

	require.NoError(t, shortcuts.Create(Shortcut{
		Path:        shortcutPath,
		TargetPath:  targetPath,
		Arguments:   "/uninstall 中文参数",
		WorkingDir:  rootDir,
		IconPath:    iconPath + ",0",
		Description: "卸载 DeskLink",
	}))

	_, err := os.Stat(shortcutPath)
	require.NoError(t, err)

	content := readTestShortcut(t, shortcutPath)
	assertPathHasSuffix(t, content.targetPath, filepath.Join("安装目录", "uninstall.exe"))
	assert.Equal(t, "/uninstall 中文参数", content.arguments)
	assertPathHasSuffix(t, content.iconPath, filepath.Join("System32", "cmd.exe"))
	assert.Equal(t, 0, content.iconIndex)

	require.NoError(t, shortcuts.Delete(shortcutPath))
	require.NoError(t, shortcuts.Delete(shortcutPath))

	_, err = os.Stat(shortcutPath)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestShortcutOverwritesExistingFileAndSkipsEmptyFields(t *testing.T) {
	shortcuts := newTestSystem(t).Shortcuts
	shortcutPath := filepath.Join(t.TempDir(), "覆盖.lnk")
	cmdPath := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")

	require.NoError(t, shortcuts.Create(Shortcut{
		Path:       shortcutPath,
		TargetPath: cmdPath,
		Arguments:  "/c first",
	}))
	require.NoError(t, shortcuts.Create(Shortcut{
		Path:       shortcutPath,
		TargetPath: cmdPath,
	}))

	content := readTestShortcut(t, shortcutPath)
	assertPathHasSuffix(t, content.targetPath, filepath.Join("System32", "cmd.exe"))
	assert.Empty(t, content.arguments)
}

func TestShortcutCreateFailsWhenParentIsFile(t *testing.T) {
	shortcuts := newTestSystem(t).Shortcuts
	blockerPath := filepath.Join(t.TempDir(), "占位文件")

	require.NoError(t, os.WriteFile(blockerPath, []byte("x"), 0o600))

	err := shortcuts.Create(Shortcut{
		Path:       filepath.Join(blockerPath, "DeskLink.lnk"),
		TargetPath: filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"),
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "创建快捷方式目录失败")
}

func TestParseIconLocationSplitsPathAndIndex(t *testing.T) {
	cases := []struct {
		name         string
		iconLocation string
		wantPath     string
		wantIndex    int
	}{
		{"带索引", `C:\Windows\System32\cmd.exe,0`, `C:\Windows\System32\cmd.exe`, 0},
		{"非零索引", `C:\app.exe,3`, `C:\app.exe`, 3},
		{"负索引", `C:\app.exe,-101`, `C:\app.exe`, -101},
		{"无逗号", `C:\app.ico`, `C:\app.ico`, 0},
		{"逗号后不是数字", `C:\a,b\app.ico`, `C:\a,b\app.ico`, 0},
		{"路径含逗号且带索引", `C:\a,b\app.exe,2`, `C:\a,b\app.exe`, 2},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			gotPath, gotIndex := parseIconLocation(testCase.iconLocation)

			assert.Equal(t, testCase.wantPath, gotPath)
			assert.Equal(t, testCase.wantIndex, gotIndex)
		})
	}
}

func TestCheckHResultMapsAccessDenied(t *testing.T) {
	assert.NoError(t, checkHResult(0))
	assert.NoError(t, checkHResult(1))

	err := mapAccessDenied(checkHResult(uintptr(comAccessDeniedResult)))
	assert.ErrorIs(t, err, ErrAccessDenied)

	err = mapAccessDenied(checkHResult(uintptr(0x80004005)))
	assert.Error(t, err)
	assert.NotErrorIs(t, err, ErrAccessDenied)
}

func TestTerminateUnderDirEndsProcessesInsideDirectoryAndTheirChildren(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), testOperationWait)
	defer cancel()

	targetDir := t.TempDir()
	otherDir := t.TempDir()

	inside := startCopiedProcess(t, targetDir)
	outside := startCopiedProcess(t, otherDir)
	insideChildPID := waitChildPID(t, uint32(inside.Process.Pid), "ping.exe")
	outsideChildPID := waitChildPID(t, uint32(outside.Process.Pid), "ping.exe")

	terminated, err := newTestSystem(t).Processes.TerminateUnderDir(ctx, targetDir)
	require.NoError(t, err)
	require.NotEmpty(t, terminated)
	assert.Equal(t, uint32(inside.Process.Pid), terminated[0].PID)
	assert.True(t, IsPathUnderDir(terminated[0].ImagePath, targetDir), terminated[0].ImagePath)

	terminatedPIDs := []uint32{}

	for _, process := range terminated {
		terminatedPIDs = append(terminatedPIDs, process.PID)
	}

	assert.Contains(t, terminatedPIDs, insideChildPID, "目录外的子进程 ping.exe 一并结束")
	assert.NotContains(t, terminatedPIDs, outsideChildPID)

	assert.Nil(t, outside.ProcessState)
	assert.True(t, isProcessAlive(outsideChildPID), "目录外进程的子进程不受影响")
}

func TestUserWebViewDataDirsReturnsOnlyDeskLinkExeNamedDirectories(t *testing.T) {
	dirs, err := newTestSystem(t).Info.UserWebViewDataDirs()
	require.NoError(t, err)

	for _, dir := range dirs {
		assert.True(t, IsWebViewDataDirName(filepath.Base(dir)), dir)
		assert.True(t, strings.HasSuffix(strings.ToLower(filepath.Dir(dir)), `appdata\roaming`), dir)
	}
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

func TestSecureDataDirGrantsUsersReadOnRootFilesOnly(t *testing.T) {
	requireElevated(t)

	dataDir := filepath.Join(t.TempDir(), "DeskLink")
	sunshineDir := filepath.Join(dataDir, "sunshine")
	existingRootFile := filepath.Join(dataDir, "local-api.json")
	existingSunshineFile := filepath.Join(sunshineDir, "credentials.json")

	require.NoError(t, os.MkdirAll(sunshineDir, 0o700))
	require.NoError(t, os.WriteFile(existingRootFile, []byte("{}"), 0o600))
	require.NoError(t, os.WriteFile(existingSunshineFile, []byte("{}"), 0o600))

	require.NoError(t, newTestSystem(t).Files.SecureDataDir(dataDir))

	newRootFile := filepath.Join(dataDir, "connections.json")
	newSunshineFile := filepath.Join(sunshineDir, "state.json")

	require.NoError(t, os.WriteFile(newRootFile, []byte("{}"), 0o600))
	require.NoError(t, os.WriteFile(newSunshineFile, []byte("{}"), 0o600))

	readMask := windows.ACCESS_MASK(windows.FILE_GENERIC_READ)

	rootMasks, isRootProtected := readUsersAllowedMasks(t, dataDir)
	assert.True(t, isRootProtected, "数据目录 DACL 应为保护型")
	assert.True(t, hasMaskCovering(rootMasks, readMask), "数据目录应允许 Users 读取与遍历")

	for _, rootFile := range []string{existingRootFile, newRootFile} {
		fileMasks, _ := readUsersAllowedMasks(t, rootFile)
		assert.True(t, hasMaskCovering(fileMasks, readMask), "根目录下文件应允许 Users 读取: %s", rootFile)
		assert.Zero(t, getOverlappingMask(fileMasks, testUsersForbiddenMask), "Users 不得拥有写入或修改权限: %s", rootFile)
	}

	assert.Zero(t, getOverlappingMask(rootMasks, testUsersForbiddenMask), "Users 不得拥有数据目录的写入或修改权限")

	for _, protectedPath := range []string{sunshineDir, existingSunshineFile, newSunshineFile} {
		protectedMasks, _ := readUsersAllowedMasks(t, protectedPath)
		assert.Empty(t, protectedMasks, "子目录及其文件不得授予 Users: %s", protectedPath)
	}
}

// readUsersAllowedMasks 读取 path 的 DACL，返回授予 BUILTIN\Users 的允许 ACE 访问掩码与 DACL 是否为保护型。
func readUsersAllowedMasks(t *testing.T, path string) ([]windows.ACCESS_MASK, bool) {
	t.Helper()

	usersSid, err := windows.CreateWellKnownSid(windows.WinBuiltinUsersSid)
	require.NoError(t, err)

	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	require.NoError(t, err)

	control, _, err := descriptor.Control()
	require.NoError(t, err)

	dacl, _, err := descriptor.DACL()
	require.NoError(t, err)
	require.NotNil(t, dacl, path)

	var usersMasks []windows.ACCESS_MASK

	for aceIndex := uint32(0); aceIndex < uint32(dacl.AceCount); aceIndex++ {
		var ace *windows.ACCESS_ALLOWED_ACE

		require.NoError(t, windows.GetAce(dacl, aceIndex, &ace))

		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			continue
		}

		aceSid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if !aceSid.Equals(usersSid) {
			continue
		}

		usersMasks = append(usersMasks, ace.Mask)
	}

	return usersMasks, control&windows.SE_DACL_PROTECTED != 0
}

// hasMaskCovering 判断 masks 中是否有一项完整包含 requiredMask 的全部权限位。
func hasMaskCovering(masks []windows.ACCESS_MASK, requiredMask windows.ACCESS_MASK) bool {
	for _, mask := range masks {
		if mask&requiredMask == requiredMask {
			return true
		}
	}

	return false
}

// getOverlappingMask 返回 masks 与 forbiddenMask 重叠的权限位，没有重叠时为 0。
func getOverlappingMask(masks []windows.ACCESS_MASK, forbiddenMask windows.ACCESS_MASK) windows.ACCESS_MASK {
	var overlappingMask windows.ACCESS_MASK

	for _, mask := range masks {
		overlappingMask |= mask & forbiddenMask
	}

	return overlappingMask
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

// waitChildPID 等待 parentPID 下映像名为 imageName 的子进程出现并返回其进程号。
func waitChildPID(t *testing.T, parentPID uint32, imageName string) uint32 {
	t.Helper()

	deadline := time.Now().Add(testOperationWait)

	for time.Now().Before(deadline) {
		entries, err := listProcessEntries()
		require.NoError(t, err)

		for _, entry := range entries {
			if entry.ParentPID != parentPID {
				continue
			}

			imagePath, err := queryProcessImagePath(entry.PID)
			if err == nil && strings.EqualFold(filepath.Base(imagePath), imageName) {
				return entry.PID
			}
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("进程 %d 没有启动子进程 %s", parentPID, imageName)

	return 0
}

// isProcessAlive 判断进程是否仍在运行。
func isProcessAlive(processID uint32) bool {
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, processID)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)

	waitResult, err := windows.WaitForSingleObject(handle, 0)

	return err == nil && waitResult == uint32(windows.WAIT_TIMEOUT)
}
