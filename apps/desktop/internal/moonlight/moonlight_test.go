// Moonlight 定位、配置目录与配对命令的单元测试
// 创建日期：2026-12-05
// 修改日期：2026-12-13

package moonlight

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// helperEnv 为 1 时当前测试二进制作为假 Moonlight 运行，不执行测试。
const helperEnv = "DESKLINK_TEST_MOONLIGHT_HELPER"

// helperRecordEnv 是假 Moonlight 写入参数与工作目录的文件路径。
const helperRecordEnv = "DESKLINK_TEST_MOONLIGHT_RECORD"

// helperExitEnv 是假 Moonlight 的退出码。
const helperExitEnv = "DESKLINK_TEST_MOONLIGHT_EXIT"

// helperDelayEnv 是假 Moonlight 退出前的等待毫秒数。
const helperDelayEnv = "DESKLINK_TEST_MOONLIGHT_DELAY_MS"

// helperHangEnv 为 1 时假 Moonlight 不会自行退出。
const helperHangEnv = "DESKLINK_TEST_MOONLIGHT_HANG"

// helperIgnoreTermEnv 为 1 时假 Moonlight 忽略 SIGTERM。
const helperIgnoreTermEnv = "DESKLINK_TEST_MOONLIGHT_IGNORE_TERM"

// helperOutputEnv 是假 Moonlight 输出到标准输出的文本。
const helperOutputEnv = "DESKLINK_TEST_MOONLIGHT_OUTPUT"

// helperSettingsPathEnv 是假 Moonlight 在等待结束后写入配置的路径，模拟配对成功后保存被控端证书。
const helperSettingsPathEnv = "DESKLINK_TEST_MOONLIGHT_SETTINGS_PATH"

// helperSettingsContentEnv 是假 Moonlight 写入配置的内容。
const helperSettingsContentEnv = "DESKLINK_TEST_MOONLIGHT_SETTINGS_CONTENT"

// helperLogEnv 是假 Moonlight 写入工作目录 Moonlight-<秒>.log 并输出到标准错误的日志内容，在等待之前写入。
const helperLogEnv = "DESKLINK_TEST_MOONLIGHT_LOG"

// testWait 是等待异步结果的上限，只在测试失败时才会耗尽。
const testWait = 5 * time.Second

// helperRecord 是假 Moonlight 记录的启动信息。
type helperRecord struct {
	Args       []string `json:"args"`
	WorkingDir string   `json:"workingDir"`
}

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "1" {
		runHelper()

		return
	}

	os.Exit(m.Run())
}

// runHelper 模拟 Moonlight 命令行：记录参数，按环境变量决定输出、等待与退出码。
func runHelper() {
	workingDir, _ := os.Getwd()
	content, _ := json.Marshal(helperRecord{
		Args:       os.Args[1:],
		WorkingDir: workingDir,
	})

	if recordPath := os.Getenv(helperRecordEnv); recordPath != "" {
		_ = os.WriteFile(recordPath, content, 0o600)
	}

	if os.Getenv(helperIgnoreTermEnv) == "1" {
		signal.Ignore(syscall.SIGTERM)
	}

	if output := os.Getenv(helperOutputEnv); output != "" {
		_, _ = os.Stdout.WriteString(output)
	}

	// macOS 版 Moonlight 把日志写在工作目录，Windows 版在标准错误被重定向时只写标准错误，两处都写以覆盖两个平台。
	if logContent := os.Getenv(helperLogEnv); logContent != "" {
		logName := "Moonlight-" + strconv.FormatInt(time.Now().Unix(), 10) + ".log"
		_ = os.WriteFile(filepath.Join(workingDir, logName), []byte(logContent), 0o600)
		_, _ = os.Stderr.WriteString(logContent)
	}

	if delay, err := strconv.Atoi(os.Getenv(helperDelayEnv)); err == nil {
		time.Sleep(time.Duration(delay) * time.Millisecond)
	}

	if settingsPath := os.Getenv(helperSettingsPathEnv); settingsPath != "" {
		_ = os.MkdirAll(filepath.Dir(settingsPath), 0o700)
		_ = os.WriteFile(settingsPath, []byte(os.Getenv(helperSettingsContentEnv)), 0o600)
	}

	if os.Getenv(helperHangEnv) == "1" {
		time.Sleep(time.Hour)
	}

	exitCode, _ := strconv.Atoi(os.Getenv(helperExitEnv))
	os.Exit(exitCode)
}

// newTestLauncher 创建以当前测试二进制作为 Moonlight 的启动器，返回启动器与记录文件路径。
func newTestLauncher(t *testing.T) (*Launcher, string) {
	t.Helper()

	t.Setenv(helperEnv, "1")

	recordPath := filepath.Join(t.TempDir(), "record.json")
	t.Setenv(helperRecordEnv, recordPath)

	launcher := NewLauncher(Options{
		BinaryPath: os.Args[0],
		ConfigDir:  filepath.Join(t.TempDir(), "DeskLink", "moonlight"),
	})
	launcher.launchGrace = 300 * time.Millisecond
	launcher.stopGrace = 300 * time.Millisecond

	return launcher, recordPath
}

// readRecord 等待并读取假 Moonlight 写入的启动记录。
func readRecord(t *testing.T, recordPath string) helperRecord {
	t.Helper()

	var record helperRecord

	require.Eventually(t, func() bool {
		content, err := os.ReadFile(recordPath)

		if err != nil {
			return false
		}

		return json.Unmarshal(content, &record) == nil
	}, testWait, 10*time.Millisecond)

	return record
}

func TestLocateUsesBinaryFromEnv(t *testing.T) {
	t.Setenv(BinaryEnv, "/custom/moonlight")

	options, err := Locate()

	require.NoError(t, err)
	assert.Equal(t, "/custom/moonlight", options.BinaryPath)
}

func TestLocateBuildsConfigDirUnderUserConfigDir(t *testing.T) {
	t.Setenv(BinaryEnv, "/custom/moonlight")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AppData", t.TempDir())

	options, err := Locate()
	userConfigDir, configErr := os.UserConfigDir()

	require.NoError(t, err)
	require.NoError(t, configErr)
	assert.Equal(t, filepath.Join(userConfigDir, "DeskLink", "moonlight"), options.ConfigDir)
}

func TestLocateBinaryInPlatformDefaults(t *testing.T) {
	alwaysExists := func(string) bool { return true }
	neverExists := func(string) bool { return false }
	emptyEnv := func(string) string { return "" }
	programFilesEnv := func(name string) string {
		if name == "ProgramFiles" {
			return `C:\Program Files`
		}

		return ""
	}
	windowsDefault := filepath.Join(`C:\Program Files`, windowsBinaryRelativePath)

	tests := []struct {
		name       string
		goos       string
		getenv     func(string) string
		isExisting func(string) bool
		wantPath   string
		wantFound  bool
	}{
		{"macOS 默认位置存在", "darwin", emptyEnv, alwaysExists, macOSBinaryPath, true},
		{"macOS 默认位置不存在", "darwin", emptyEnv, neverExists, "", false},
		{"Windows 默认位置存在", "windows", programFilesEnv, alwaysExists, windowsDefault, true},
		{"Windows 默认位置不存在", "windows", programFilesEnv, neverExists, "", false},
		{"Windows 缺少 ProgramFiles", "windows", emptyEnv, alwaysExists, "", false},
		{"Linux 没有默认位置", "linux", emptyEnv, alwaysExists, "", false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			path, err := locateBinaryIn(testCase.goos, "", testCase.getenv, testCase.isExisting)

			if testCase.wantFound {
				require.NoError(t, err)
				assert.Equal(t, testCase.wantPath, path)

				return
			}

			require.ErrorIs(t, err, ErrMoonlightNotFound)
		})
	}
}

func TestLocateBinaryInPrefersEnvOverDefault(t *testing.T) {
	getenv := func(name string) string {
		if name == BinaryEnv {
			return "/env/moonlight"
		}

		return ""
	}

	path, err := locateBinaryIn("darwin", "", getenv, func(string) bool { return false })

	require.NoError(t, err)
	assert.Equal(t, "/env/moonlight", path)
}

// existsOnly 返回只认定给定路径存在的文件检查函数。
func existsOnly(paths ...string) func(string) bool {
	return func(path string) bool {
		for _, existing := range paths {
			if path == existing {
				return true
			}
		}

		return false
	}
}

// programFilesGetenv 返回只提供 ProgramFiles 的环境变量读取函数。
func programFilesGetenv(programFiles string) func(string) string {
	return func(name string) string {
		if name == "ProgramFiles" {
			return programFiles
		}

		return ""
	}
}

func TestLocateBinaryInFindsWindowsBundledNextToExecutable(t *testing.T) {
	installDir := filepath.Join("setup-root", "DeskLink")
	executablePath := filepath.Join(installDir, "desklink.exe")
	bundledPath := filepath.Join(installDir, "moonlight", "Moonlight.exe")

	path, err := locateBinaryIn("windows", executablePath, programFilesGetenv(`C:\Program Files`), existsOnly(bundledPath))

	require.NoError(t, err)
	assert.Equal(t, bundledPath, path)
}

func TestLocateBinaryInFindsWindowsBundledWhenProgramFilesEmpty(t *testing.T) {
	installDir := filepath.Join("setup-root", "DeskLink")
	executablePath := filepath.Join(installDir, "desklink.exe")
	bundledPath := filepath.Join(installDir, "moonlight", "Moonlight.exe")

	path, err := locateBinaryIn("windows", executablePath, programFilesGetenv(""), existsOnly(bundledPath))

	require.NoError(t, err)
	assert.Equal(t, bundledPath, path)
}

func TestLocateBinaryInFindsMacOSBundledInsideAppBundle(t *testing.T) {
	appPath := filepath.Join("bundle-root", "DeskLink.app")
	executablePath := filepath.Join(appPath, "Contents", "MacOS", "desklink")
	bundledPath := filepath.Join(appPath, "Contents", "Resources", "Moonlight.app", "Contents", "MacOS", "Moonlight")

	path, err := locateBinaryIn("darwin", executablePath, programFilesGetenv(""), existsOnly(bundledPath, macOSBinaryPath))

	require.NoError(t, err)
	assert.Equal(t, bundledPath, path)
}

func TestLocateBinaryInIgnoresMacOSExecutableOutsideAppBundle(t *testing.T) {
	executablePath := filepath.Join("bin", "desklink")
	strayPath := filepath.Join("bin", "Contents", "Resources", "Moonlight.app", "Contents", "MacOS", "Moonlight")

	path, err := locateBinaryIn("darwin", executablePath, programFilesGetenv(""), existsOnly(strayPath, macOSBinaryPath))

	require.NoError(t, err)
	assert.Equal(t, macOSBinaryPath, path)
}

func TestLocateBinaryInFallsBackToSystemInstallWhenBundledMissing(t *testing.T) {
	installDir := filepath.Join("setup-root", "DeskLink")
	executablePath := filepath.Join(installDir, "desklink.exe")
	systemPath := filepath.Join(`C:\Program Files`, windowsBinaryRelativePath)

	path, err := locateBinaryIn("windows", executablePath, programFilesGetenv(`C:\Program Files`), existsOnly(systemPath))

	require.NoError(t, err)
	assert.Equal(t, systemPath, path)
}

func TestLocateBinaryInPrefersBundledOverSystemInstall(t *testing.T) {
	installDir := filepath.Join("setup-root", "DeskLink")
	executablePath := filepath.Join(installDir, "desklink.exe")
	bundledPath := filepath.Join(installDir, "moonlight", "Moonlight.exe")
	systemPath := filepath.Join(`C:\Program Files`, windowsBinaryRelativePath)

	path, err := locateBinaryIn("windows", executablePath, programFilesGetenv(`C:\Program Files`), existsOnly(bundledPath, systemPath))

	require.NoError(t, err)
	assert.Equal(t, bundledPath, path)
}

func TestLocateBinaryInEnvOverridesBundled(t *testing.T) {
	installDir := filepath.Join("setup-root", "DeskLink")
	executablePath := filepath.Join(installDir, "desklink.exe")
	bundledPath := filepath.Join(installDir, "moonlight", "Moonlight.exe")
	getenv := func(name string) string {
		if name == BinaryEnv {
			return "/env/moonlight"
		}

		return ""
	}

	path, err := locateBinaryIn("windows", executablePath, getenv, existsOnly(bundledPath))

	require.NoError(t, err)
	assert.Equal(t, "/env/moonlight", path)
}

func TestLocateBinaryInListsEveryCheckedPathWhenNotFound(t *testing.T) {
	installDir := filepath.Join("setup-root", "DeskLink")
	executablePath := filepath.Join(installDir, "desklink.exe")
	bundledPath := filepath.Join(installDir, "moonlight", "Moonlight.exe")
	systemPath := filepath.Join(`C:\Program Files`, windowsBinaryRelativePath)

	_, err := locateBinaryIn("windows", executablePath, programFilesGetenv(`C:\Program Files`), existsOnly())

	require.ErrorIs(t, err, ErrMoonlightNotFound)
	assert.Contains(t, err.Error(), bundledPath)
	assert.Contains(t, err.Error(), systemPath)
}

func TestLocateBinaryInListsMacOSPathsWhenNotFound(t *testing.T) {
	appPath := filepath.Join("bundle-root", "DeskLink.app")
	executablePath := filepath.Join(appPath, "Contents", "MacOS", "desklink")
	bundledPath := filepath.Join(appPath, "Contents", "Resources", "Moonlight.app", "Contents", "MacOS", "Moonlight")

	_, err := locateBinaryIn("darwin", executablePath, programFilesGetenv(""), existsOnly())

	require.ErrorIs(t, err, ErrMoonlightNotFound)
	assert.Contains(t, err.Error(), bundledPath)
	assert.Contains(t, err.Error(), macOSBinaryPath)
}

func TestLocateBinaryInReportsSkippedProgramFilesWhenNotFound(t *testing.T) {
	executablePath := filepath.Join("setup-root", "DeskLink", "desklink.exe")

	_, err := locateBinaryIn("windows", executablePath, programFilesGetenv(""), existsOnly())

	require.ErrorIs(t, err, ErrMoonlightNotFound)
	assert.Contains(t, err.Error(), "ProgramFiles")
}

func TestLocateBinaryInSkipsBundledWhenExecutableUnknown(t *testing.T) {
	systemPath := filepath.Join(`C:\Program Files`, windowsBinaryRelativePath)

	path, err := locateBinaryIn("windows", "", programFilesGetenv(`C:\Program Files`), existsOnly(systemPath))

	require.NoError(t, err)
	assert.Equal(t, systemPath, path)
}

func TestEnsureConfigDirWritesEmptyPortableFile(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "DeskLink", "moonlight")
	launcher := NewLauncher(Options{ConfigDir: configDir})

	require.NoError(t, launcher.EnsureConfigDir())
	require.NoError(t, launcher.EnsureConfigDir())

	info, err := os.Stat(filepath.Join(configDir, "portable.dat"))

	require.NoError(t, err)
	assert.Zero(t, info.Size())
}

func TestEnsureConfigDirFailsWhenParentIsFile(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	launcher := NewLauncher(Options{ConfigDir: filepath.Join(blocker, "moonlight")})

	assert.Error(t, launcher.EnsureConfigDir())
}

func TestPairFailsWithoutLaunchingWhenConfigDirUnavailable(t *testing.T) {
	launcher, recordPath := newTestLauncher(t)
	blocker := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	launcher.options.ConfigDir = filepath.Join(blocker, "moonlight")

	err := launcher.Pair(context.Background(), "127.0.0.1:47989", "4821")

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrPairFailed)
	assert.NotContains(t, err.Error(), "4821")
	assert.NoFileExists(t, recordPath)
}

func TestLocateReturnsErrorWhenUserConfigDirUnavailable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 的用户配置目录取自 AppData，此用例按 HOME 构造")
	}

	t.Setenv(BinaryEnv, "/custom/moonlight")
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	options, err := Locate()

	require.Error(t, err)
	assert.Equal(t, Options{}, options)
}

// pairedSettingsContent 返回 Moonlight 配对成功后保存的主机配置。
func pairedSettingsContent(t *testing.T, serverUUID string) string {
	t.Helper()

	certificate := encodeQtByteArray(buildTestKeyPair(t, "Sunshine Gamestream Host").certificatePEM)

	return "[hosts]\n1\\hostname=DeskLink\n1\\srvcert=" + certificate + "\n1\\uuid=" + serverUUID + "\nsize=1\n"
}

// setHelperSavesPairing 让假 Moonlight 在 delayMs 毫秒后保存被控端证书，然后停在成功提示上不退出。
func setHelperSavesPairing(t *testing.T, launcher *Launcher, delayMs string) {
	t.Helper()

	t.Setenv(helperDelayEnv, delayMs)
	t.Setenv(helperHangEnv, "1")
	t.Setenv(helperSettingsPathEnv, filepath.Join(launcher.options.ConfigDir, "moonlight-stream.com", "Moonlight.ini"))
	t.Setenv(helperSettingsContentEnv, pairedSettingsContent(t, testServerUUID))
}

func TestPairEndsMoonlightOnceServerCertificateSaved(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	address := startServerInfo(t, testServerUUID)
	setHelperSavesPairing(t, launcher, "300")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	err := launcher.Pair(ctx, address, "4821")

	require.NoError(t, err, "Moonlight 保存证书后应立即结束配对，不等待用户关闭成功提示")
}

func TestPairReportsFailureWhenMoonlightExitsWithoutCertificate(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	address := startServerInfo(t, testServerUUID)

	err := launcher.Pair(context.Background(), address, "4821")

	require.ErrorIs(t, err, ErrPairFailed, "Moonlight 配对失败也以 0 退出，没有保存证书时必须判定失败")
}

func TestPairRemovesStaleEntryOfSameServerBeforePairing(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	address := startServerInfo(t, testServerUUID)
	settingsPath := filepath.Join(launcher.options.ConfigDir, "moonlight-stream.com", "Moonlight.ini")
	require.NoError(t, os.MkdirAll(filepath.Dir(settingsPath), 0o700))
	require.NoError(t, os.WriteFile(settingsPath, []byte(pairedSettingsContent(t, testServerUUID)), 0o600))
	t.Setenv(helperHangEnv, "1")

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	err := launcher.Pair(ctx, address, "4821")

	require.ErrorIs(t, err, context.DeadlineExceeded, "旧证书不能被当作本次配对成功")

	content, readErr := os.ReadFile(settingsPath)
	require.NoError(t, readErr)
	assert.NotContains(t, string(content), testServerUUID, "Moonlight 保留旧证书时会以已经配对拒绝配对，配对前必须删除")
}

func TestPairPassesArgumentsAndRunsInConfigDir(t *testing.T) {
	launcher, recordPath := newTestLauncher(t)
	address := startServerInfo(t, testServerUUID)
	setHelperSavesPairing(t, launcher, "0")

	require.NoError(t, launcher.Pair(context.Background(), address, "4821"))

	record := readRecord(t, recordPath)
	expectedDir, err := filepath.EvalSymlinks(launcher.options.ConfigDir)
	require.NoError(t, err)
	actualDir, err := filepath.EvalSymlinks(record.WorkingDir)
	require.NoError(t, err)

	assert.Equal(t, []string{"pair", address, "--pin", "4821"}, record.Args)
	assert.Equal(t, expectedDir, actualDir)
	assert.FileExists(t, filepath.Join(launcher.options.ConfigDir, "portable.dat"))
}

func TestPairReturnsErrPairFailedWithoutLeakingPin(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	t.Setenv(helperExitEnv, "1")
	t.Setenv(helperOutputEnv, "pairing with pin 4821 rejected")

	err := launcher.Pair(context.Background(), "127.0.0.1:47989", "4821")

	require.ErrorIs(t, err, ErrPairFailed)
	assert.Contains(t, err.Error(), "退出码 1")
	assert.NotContains(t, err.Error(), "4821")
	assert.Contains(t, err.Error(), "rejected")
}

func TestPairWritesMoonlightOutputToLogFileWhenOutputLogged(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	launcher.isOutputLogged = true
	t.Setenv(helperExitEnv, "1")
	t.Setenv(helperOutputEnv, "Incorrect PIN")

	err := launcher.Pair(context.Background(), "127.0.0.1:47989", "4821")

	require.ErrorIs(t, err, ErrPairFailed)
	assert.Contains(t, err.Error(), "Incorrect PIN", "日志文件之外仍保留输出用于错误信息")
	assert.Contains(t, readOutputLogs(t, launcher.options.ConfigDir), "Incorrect PIN")
}

func TestPairMasksPinInOutputLog(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	launcher.isOutputLogged = true
	t.Setenv(helperExitEnv, "1")
	t.Setenv(helperOutputEnv, "pairing with pin 4821 rejected")

	err := launcher.Pair(context.Background(), "127.0.0.1:47989", "4821")

	require.ErrorIs(t, err, ErrPairFailed)
	assert.NotContains(t, err.Error(), "4821")

	logs := readOutputLogs(t, launcher.options.ConfigDir)

	assert.Contains(t, logs, "pairing with pin **** rejected")
	assert.NotContains(t, logs, "4821", "Moonlight 输出日志不得出现配对 PIN 明文")
}

func TestPinMaskingWriterMasksPinSplitAcrossWrites(t *testing.T) {
	var target strings.Builder
	writer := newPinMaskingWriter(&target, "4821")

	for _, chunk := range []string{"pin 48", "21 end 4", "821"} {
		written, err := writer.Write([]byte(chunk))

		require.NoError(t, err)
		assert.Equal(t, len(chunk), written)
	}

	writer.Flush()

	assert.Equal(t, "pin **** end ****", target.String())
}

func TestPinMaskingWriterWritesTailThatCannotStartPin(t *testing.T) {
	var target strings.Builder
	writer := newPinMaskingWriter(&target, "4821")

	_, err := writer.Write([]byte("Failed pairing at stage #5\n"))
	require.NoError(t, err)

	assert.Equal(t, "Failed pairing at stage #5\n", target.String(), "末尾不是 PIN 开头时整段立即写出，日志监视才能及时读到失败标记")

	_, err = writer.Write([]byte("pin 48"))
	require.NoError(t, err)

	assert.Equal(t, "Failed pairing at stage #5\npin ", target.String(), "末尾可能是 PIN 开头时才暂存")
}

func TestPairKeepsLatestOutputLogsOnly(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	launcher.isOutputLogged = true
	t.Setenv(helperExitEnv, "1")
	require.NoError(t, os.MkdirAll(launcher.options.ConfigDir, 0o700))

	for index := 0; index < maxOutputLogFiles+2; index++ {
		name := outputLogPrefix + strconv.Itoa(1700000000000+index) + ".log"
		require.NoError(t, os.WriteFile(filepath.Join(launcher.options.ConfigDir, name), []byte("旧日志"), 0o600))
	}

	_ = launcher.Pair(context.Background(), "127.0.0.1:47989", "4821")

	paths, err := filepath.Glob(filepath.Join(launcher.options.ConfigDir, outputLogPrefix+"*.log"))
	require.NoError(t, err)
	assert.Len(t, paths, maxOutputLogFiles)
	assert.NoFileExists(t, filepath.Join(launcher.options.ConfigDir, outputLogPrefix+"1700000000000.log"))
}

func TestPairReturnsLaunchFailedWhenBinaryMissing(t *testing.T) {
	launcher := NewLauncher(Options{
		BinaryPath: filepath.Join(t.TempDir(), "missing"),
		ConfigDir:  t.TempDir(),
	})

	err := launcher.Pair(context.Background(), "127.0.0.1:47989", "4821")

	require.ErrorIs(t, err, ErrStreamLaunchFailed)
	assert.NotContains(t, err.Error(), "4821")
}

func TestPairStopsWhenContextCanceled(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	t.Setenv(helperHangEnv, "1")

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	startedAt := time.Now()
	err := launcher.Pair(ctx, "127.0.0.1:47989", "4821")

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(startedAt), testWait)
}

// readOutputLogs 读取配置目录里 DeskLink 记录的全部 Moonlight 输出日志。
func readOutputLogs(t *testing.T, configDir string) string {
	t.Helper()

	paths, err := filepath.Glob(filepath.Join(configDir, outputLogPrefix+"*.log"))
	require.NoError(t, err)
	require.NotEmpty(t, paths, "应写出 Moonlight 输出日志")

	content := ""

	for _, path := range paths {
		data, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		content += string(data)
	}

	return content
}
