//go:build !windows

// 校验清理执行器的步骤顺序、保留范围、失败继续与残留模式
// 创建日期：2026-12-05
// 修改日期：2026-12-09

package cleanup

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	pkillCommand           = `pkill -f DeskLink\.app/Contents/`
	bootoutSunshineCommand = "/bin/launchctl bootout system/com.desklink.sunshine"
	querySunshineCommand   = "/bin/launchctl print system/com.desklink.sunshine"
	bootoutPrivacyCommand  = "launchctl bootout system/com.desklink.privacy"
	pfctlCommand           = "pfctl -a com.desklink -F all"
	tccScreenCommand       = "tccutil reset ScreenCapture com.desklink.app"
	tccAccessibilityCmd    = "tccutil reset Accessibility com.desklink.app"
	bootoutCoreCommand     = "launchctl bootout system/com.desklink.core"
)

// fakeRunner 记录命令、按命令全文返回预设错误，并在执行前回调用于检查文件系统状态。
type fakeRunner struct {
	commands        []string
	errorsByCommand map[string]error
	beforeRun       func(command string)
}

// Run 记录命令全文，测试里不执行任何真实命令。
func (runner *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	command := strings.Join(append([]string{name}, args...), " ")

	if runner.beforeRun != nil {
		runner.beforeRun(command)
	}

	runner.commands = append(runner.commands, command)

	return nil, runner.errorsByCommand[command]
}

// hasCommand 判断命令是否执行过。
func (runner *fakeRunner) hasCommand(command string) bool {
	for _, executed := range runner.commands {
		if executed == command {
			return true
		}
	}

	return false
}

// deployment 描述测试用的完整部署：根目录下所有 DeskLink 文件与应保留的无关文件。
type deployment struct {
	layout          macdeploy.Layout
	usersRoot       string
	privacyPlist    string
	privacyBinary   string
	pfAnchor        string
	userPaths       []string
	preservedPaths  []string
	rootsOfAllUsers []string
}

// writeTestFile 创建文件及其父目录。
func writeTestFile(t *testing.T, path string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("content"), 0o644))
}

// newDeployment 在临时根目录下创建完整部署与应保留的无关文件。
func newDeployment(t *testing.T) *deployment {
	t.Helper()

	root := t.TempDir()
	layout, err := macdeploy.NewLayout(root)
	require.NoError(t, err)

	state := &deployment{
		layout:        layout,
		usersRoot:     filepath.Join(root, "Users"),
		privacyPlist:  filepath.Join(root, "Library", "LaunchDaemons", "com.desklink.privacy.plist"),
		privacyBinary: filepath.Join(root, "Library", "PrivilegedHelperTools", "com.desklink.privacy"),
		pfAnchor:      filepath.Join(root, "etc", "pf.anchors", "com.desklink"),
	}

	writeTestFile(t, layout.CorePlist())
	writeTestFile(t, layout.SunshinePlist())
	writeTestFile(t, layout.HelperBinary())
	require.NoError(t, macdeploy.WriteInstallRecord(layout, macdeploy.InstallRecord{Version: "1.0.0"}))
	writeTestFile(t, layout.SunshineConfigFile())
	writeTestFile(t, filepath.Join(layout.LogDir(), "core.log"))
	writeTestFile(t, state.privacyPlist)
	writeTestFile(t, state.privacyBinary)
	writeTestFile(t, state.pfAnchor)

	for _, userName := range []string{"alice", "bob"} {
		home := filepath.Join(state.usersRoot, userName)
		state.rootsOfAllUsers = append(state.rootsOfAllUsers, home)

		for _, userPath := range layout.UserDataPaths(home) {
			writeTestFile(t, filepath.Join(userPath, "file.txt"))
			state.userPaths = append(state.userPaths, userPath)
		}

		preserved := []string{
			filepath.Join(home, "Library", "Application Support", "Tailscale", "state.json"),
			filepath.Join(home, "Library", "Application Support", "Moonlight Game Streaming Project", "Moonlight.conf"),
		}
		for _, preservedPath := range preserved {
			writeTestFile(t, preservedPath)
			state.preservedPaths = append(state.preservedPaths, preservedPath)
		}
	}

	otherPreserved := []string{
		filepath.Join(root, "Applications", "Sunshine.app", "Contents", "Info.plist"),
		filepath.Join(root, "Library", "LaunchDaemons", "com.example.other.plist"),
		filepath.Join(state.usersRoot, "Shared", "readme.txt"),
		filepath.Join(state.usersRoot, "nolibrary", "Documents", "keep.txt"),
	}
	for _, preservedPath := range otherPreserved {
		writeTestFile(t, preservedPath)
		state.preservedPaths = append(state.preservedPaths, preservedPath)
	}

	return state
}

func newLegacyDeployment(t *testing.T) *deployment {
	t.Helper()

	state := newDeployment(t)
	writeTestFile(t, state.layout.SunshineBinary())

	return state
}

// options 为临时部署提供命令执行与进程核验的测试实现。
func (state *deployment) options(runner *fakeRunner) Options {
	setLegacySunshineAbsent(runner)

	return Options{
		Layout:                      state.layout,
		Runner:                      runner,
		UsersRoot:                   state.usersRoot,
		stopLegacySunshineProcesses: func(context.Context, macdeploy.Layout) error { return nil },
	}
}

func setLegacySunshineAbsent(runner *fakeRunner) {
	if runner.errorsByCommand == nil {
		runner.errorsByCommand = make(map[string]error)
	}

	if _, isConfigured := runner.errorsByCommand[querySunshineCommand]; !isConfigured {
		runner.errorsByCommand[querySunshineCommand] = &macdeploy.ExitError{Name: "launchctl", ExitCode: 113}
	}
}

// assertPathsRemoved 断言所有路径都已不存在。
func assertPathsRemoved(t *testing.T, paths []string) {
	t.Helper()

	for _, path := range paths {
		assert.NoFileExists(t, path)
		assert.NoDirExists(t, path)
	}
}

// assertPathsKept 断言所有路径仍然存在。
func assertPathsKept(t *testing.T, paths []string) {
	t.Helper()

	for _, path := range paths {
		assert.FileExists(t, path)
	}
}

func TestRunExecutesCommandsInPRDOrder(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{}

	report := Run(context.Background(), state.options(runner))

	assert.Empty(t, report.FailedSteps)
	assert.Equal(t, []string{
		pkillCommand,
		bootoutSunshineCommand,
		querySunshineCommand,
		bootoutPrivacyCommand,
		pfctlCommand,
		tccScreenCommand,
		tccAccessibilityCmd,
		bootoutCoreCommand,
	}, runner.commands)
}

func TestRunInterleavesFileRemovalWithCommandsInPRDOrder(t *testing.T) {
	state := newLegacyDeployment(t)
	layout := state.layout
	runner := &fakeRunner{}
	runner.beforeRun = func(command string) {
		switch command {
		case pkillCommand:
			assert.FileExists(t, layout.SunshinePlist(), "结束进程前不得删除任何文件")
			assert.DirExists(t, layout.DataDir())
		case bootoutSunshineCommand:
			assert.FileExists(t, layout.SunshinePlist(), "先卸载服务再删 plist")
			assert.DirExists(t, layout.DataDir())
		case querySunshineCommand:
			assert.FileExists(t, layout.SunshinePlist(), "核验卸载结果前保留 plist")
			assert.DirExists(t, layout.DataDir())
		case bootoutPrivacyCommand:
			assert.NoFileExists(t, layout.SunshinePlist())
			assert.NoDirExists(t, layout.DataDir())
			assert.NoDirExists(t, layout.LogDir())
			assert.FileExists(t, state.privacyPlist)
		case pfctlCommand:
			assert.NoFileExists(t, state.privacyPlist)
			assert.NoFileExists(t, state.privacyBinary)
			assert.FileExists(t, state.pfAnchor)
			assert.DirExists(t, state.userPaths[0], "用户数据在 pf 之后删除")
		case tccScreenCommand:
			assert.NoFileExists(t, state.pfAnchor)
			assertPathsRemoved(t, state.userPaths)
			assert.FileExists(t, layout.CorePlist(), "授权重置在移除自身之前")
		case bootoutCoreCommand:
			assert.NoFileExists(t, layout.CorePlist())
			assert.NoFileExists(t, layout.HelperBinary())
		}
	}

	report := Run(context.Background(), state.options(runner))

	assert.Empty(t, report.FailedSteps)
	assert.Len(t, runner.commands, 8)
}

func TestRunRemovesAllDeskLinkPathsAndKeepsUnrelatedFiles(t *testing.T) {
	state := newLegacyDeployment(t)
	layout := state.layout

	report := Run(context.Background(), state.options(&fakeRunner{}))

	assert.Empty(t, report.FailedSteps)
	assertPathsRemoved(t, []string{
		layout.CorePlist(),
		layout.SunshinePlist(),
		layout.HelperBinary(),
		layout.DataDir(),
		layout.LogDir(),
		state.privacyPlist,
		state.privacyBinary,
		state.pfAnchor,
	})
	assertPathsRemoved(t, state.userPaths)
	assertPathsKept(t, state.preservedPaths)
}

func TestRunWithNothingDeployedSucceedsWithoutPfctl(t *testing.T) {
	root := t.TempDir()
	layout, err := macdeploy.NewLayout(root)
	require.NoError(t, err)
	runner := &fakeRunner{}
	setLegacySunshineAbsent(runner)

	report := Run(context.Background(), Options{Layout: layout, Runner: runner})

	assert.Empty(t, report.FailedSteps)
	assert.False(t, runner.hasCommand(pfctlCommand), "没有 pf anchor 文件时不执行 pfctl")
	assert.True(t, runner.hasCommand(bootoutCoreCommand))
}

func TestRunPreservesFilesWhenSunshineCannotStop(t *testing.T) {
	state := newLegacyDeployment(t)
	sunshineErr := &macdeploy.ExitError{Name: "launchctl", ExitCode: 1, Stderr: "Operation not permitted"}
	runner := &fakeRunner{errorsByCommand: map[string]error{bootoutSunshineCommand: sunshineErr}}

	report := Run(context.Background(), state.options(runner))

	require.Len(t, report.FailedSteps, 1)
	assert.Equal(t, stepRemoveSunshine, report.FailedSteps[0].Step)
	require.ErrorIs(t, report.FailedSteps[0].Err, sunshineErr)

	assert.False(t, runner.hasCommand(bootoutPrivacyCommand))
	assert.False(t, runner.hasCommand(pfctlCommand))
	assert.False(t, runner.hasCommand(tccScreenCommand))
	assert.False(t, runner.hasCommand(bootoutCoreCommand), "前序步骤失败时不移除自身")
	assert.FileExists(t, state.layout.CorePlist())
	assert.FileExists(t, state.layout.HelperBinary())
	assert.DirExists(t, state.layout.DataDir())
	assert.FileExists(t, state.layout.SunshinePlist())
}

func TestRunPreservesFilesWhenLegacyProcessInspectionFails(t *testing.T) {
	state := newLegacyDeployment(t)
	layout := state.layout
	runner := &fakeRunner{}
	inspectionError := errors.New("无法枚举测试部署的进程")
	options := state.options(runner)
	options.stopLegacySunshineProcesses = func(ctx context.Context, stopLayout macdeploy.Layout) error {
		assert.Same(t, t.Context(), ctx)
		assert.Equal(t, layout.SunshineBinary(), stopLayout.SunshineBinary())
		assert.Equal(t, layout.SunshineConfigFile(), stopLayout.SunshineConfigFile())
		assert.Equal(t, []string{pkillCommand, bootoutSunshineCommand, querySunshineCommand}, runner.commands)
		assert.FileExists(t, layout.SunshinePlist())
		assert.FileExists(t, layout.InstallRecordFile())

		return inspectionError
	}

	report := Run(t.Context(), options)

	require.ErrorIs(t, report.SunshineError, inspectionError)
	require.Len(t, report.FailedSteps, 1)
	assert.Equal(t, stepRemoveSunshine, report.FailedSteps[0].Step)
	assert.Equal(t, []string{pkillCommand, bootoutSunshineCommand, querySunshineCommand}, runner.commands)
	assert.FileExists(t, layout.SunshinePlist())
	assert.FileExists(t, layout.InstallRecordFile())
	assert.FileExists(t, layout.SunshineConfigFile())
	assert.FileExists(t, layout.CorePlist())
	assert.FileExists(t, layout.HelperBinary())
	assert.DirExists(t, layout.LogDir())
}

func TestRunRequiresRegisteredSunshineJobVerificationBeforeLegacyProcesses(t *testing.T) {
	state := newLegacyDeployment(t)
	layout := state.layout
	writeTestFile(t, layout.SunshineAgentPlist())
	owner := macdeploy.ConsoleUser{
		UID: 501,
		GID: 20,
	}
	require.NoError(t, macdeploy.WriteInstallRecord(layout, macdeploy.InstallRecord{
		Version:            "1.0.0",
		SunshineUser:       &owner,
		SunshineExecutable: macdeploy.SunshineExecutableName,
	}))

	const queryUserJob = "/bin/launchctl print gui/501/com.desklink.sunshine"
	queryError := &macdeploy.ExitError{
		Name:     "launchctl",
		ExitCode: 5,
		Stderr:   "Input/output error",
	}
	runner := &fakeRunner{errorsByCommand: map[string]error{queryUserJob: queryError}}
	options := state.options(runner)
	options.stopLegacySunshineProcesses = func(context.Context, macdeploy.Layout) error {
		t.Fatal("用户会话作业未核验，不应继续处理旧系统进程")

		return nil
	}

	report := Run(t.Context(), options)

	require.ErrorIs(t, report.SunshineError, queryError)
	require.Len(t, report.FailedSteps, 1)
	assert.Equal(t, stepRemoveSunshine, report.FailedSteps[0].Step)
	assert.Equal(t, []string{pkillCommand, bootoutSunshineCommand, querySunshineCommand, queryUserJob}, runner.commands)
	assert.FileExists(t, layout.SunshineAgentPlist())
	assert.FileExists(t, layout.SunshinePlist())
	assert.FileExists(t, layout.InstallRecordFile())
	assert.FileExists(t, layout.SunshineConfigFile())
}

func TestRunPreservesFilesWhenSunshineInstallRecordIsInvalid(t *testing.T) {
	state := newLegacyDeployment(t)
	require.NoError(t, os.WriteFile(state.layout.InstallRecordFile(), []byte("{broken"), 0o644))
	runner := &fakeRunner{}

	report := Run(t.Context(), state.options(runner))

	require.Len(t, report.FailedSteps, 1)
	assert.Equal(t, stepRemoveSunshine, report.FailedSteps[0].Step)
	assert.False(t, runner.hasCommand(bootoutCoreCommand))
	assert.FileExists(t, state.layout.InstallRecordFile())
	assert.FileExists(t, state.layout.SunshinePlist())
	assert.FileExists(t, state.layout.HelperBinary())
}

func TestRunContinuesAfterFileRemovalFailureAndSkipsSelfRemoval(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root 不受目录权限限制，无法构造删除失败")
	}

	state := newLegacyDeployment(t)
	lockedDir := filepath.Join(state.layout.DataDir(), "locked")
	writeTestFile(t, filepath.Join(lockedDir, "pinned.txt"))
	require.NoError(t, os.Chmod(lockedDir, 0o500))
	t.Cleanup(func() {
		_ = os.Chmod(lockedDir, 0o755)
	})
	runner := &fakeRunner{}

	report := Run(context.Background(), state.options(runner))

	require.Len(t, report.FailedSteps, 1)
	assert.Equal(t, stepRemoveData, report.FailedSteps[0].Step)
	assert.NoDirExists(t, state.layout.LogDir(), "数据目录失败后仍继续删除日志目录")
	assertPathsRemoved(t, state.userPaths)
	assert.False(t, runner.hasCommand(bootoutCoreCommand))
	assert.FileExists(t, state.layout.HelperBinary())
}

func TestRunTreatsNoMatchAndNotLoadedAsSuccess(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{errorsByCommand: map[string]error{
		pkillCommand:           &macdeploy.ExitError{Name: "pkill", ExitCode: 1},
		bootoutSunshineCommand: &macdeploy.ExitError{Name: "launchctl", ExitCode: 113, Stderr: "Could not find service"},
		bootoutPrivacyCommand:  &macdeploy.ExitError{Name: "launchctl", ExitCode: 3, Stderr: "No such process"},
	}}

	report := Run(context.Background(), state.options(runner))

	assert.Empty(t, report.FailedSteps)
	assert.True(t, runner.hasCommand(bootoutCoreCommand))
}

func TestRunTreatsExitCodeFiveWithEmptyStderrAsNotLoadedAndRemovesSelf(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{errorsByCommand: map[string]error{
		bootoutPrivacyCommand: &macdeploy.ExitError{Name: "launchctl", ExitCode: 5},
	}}

	report := Run(context.Background(), state.options(runner))

	assert.Empty(t, report.FailedSteps)
	assert.True(t, runner.hasCommand(bootoutCoreCommand), "隐私服务未加载不应阻止移除自身")
	assert.NoFileExists(t, state.layout.CorePlist())
	assert.NoFileExists(t, state.layout.HelperBinary())
}

func TestRunRecordsPkillFailureOtherThanNoMatch(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{errorsByCommand: map[string]error{
		pkillCommand: &macdeploy.ExitError{Name: "pkill", ExitCode: 2, Stderr: "invalid"},
	}}

	report := Run(context.Background(), state.options(runner))

	require.Len(t, report.FailedSteps, 1)
	assert.Equal(t, stepStopApps, report.FailedSteps[0].Step)
	assert.False(t, runner.hasCommand(bootoutCoreCommand))
}

func TestRunIgnoresTccutilFailureInReport(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{errorsByCommand: map[string]error{
		tccScreenCommand:    &macdeploy.ExitError{Name: "tccutil", ExitCode: 1, Stderr: "failed"},
		tccAccessibilityCmd: errors.New("tccutil 不可用"),
	}}

	report := Run(context.Background(), state.options(runner))

	assert.Empty(t, report.FailedSteps)
	assert.True(t, runner.hasCommand(tccAccessibilityCmd), "第一个 tccutil 失败后仍执行第二个")
	assert.True(t, runner.hasCommand(bootoutCoreCommand), "tccutil 失败不阻止移除自身")
	assert.NoFileExists(t, state.layout.HelperBinary())
}

func TestRunRecordsPfctlFailureButStillRemovesAnchorFile(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{errorsByCommand: map[string]error{
		pfctlCommand: &macdeploy.ExitError{Name: "pfctl", ExitCode: 1, Stderr: "pf not enabled"},
	}}

	report := Run(context.Background(), state.options(runner))

	require.Len(t, report.FailedSteps, 1)
	assert.Equal(t, stepRemovePacketFilter, report.FailedSteps[0].Step)
	assert.NoFileExists(t, state.pfAnchor)
	assert.False(t, runner.hasCommand(bootoutCoreCommand))
}

func TestRunResidueModePreservesRunningApplicationAndPermissionSettings(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{}
	options := state.options(runner)
	options.IsResidueMode = true

	report := Run(context.Background(), options)

	assert.Empty(t, report.FailedSteps)
	assert.Equal(t, []string{
		bootoutSunshineCommand,
		querySunshineCommand,
		bootoutPrivacyCommand,
		pfctlCommand,
	}, runner.commands)
	assert.FileExists(t, state.layout.CorePlist())
	assert.FileExists(t, state.layout.HelperBinary())
	assert.NoDirExists(t, state.layout.DataDir())
	assertPathsRemoved(t, state.userPaths)
}

func TestRunWritesFailureToLoggerBeforeLogDirRemoved(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{errorsByCommand: map[string]error{
		pkillCommand: &macdeploy.ExitError{Name: "pkill", ExitCode: 2, Stderr: "invalid"},
	}}
	var logBuffer bytes.Buffer
	options := state.options(runner)
	options.Logger = slog.New(slog.NewTextHandler(&logBuffer, nil))

	Run(context.Background(), options)

	assert.Contains(t, logBuffer.String(), "清理步骤失败")
	assert.Contains(t, logBuffer.String(), stepStopApps)

	for _, command := range runner.commands {
		assert.NotContains(t, command, "清理步骤失败", "日志目录删除前的失败不走 logger 命令")
	}
}

func TestRunWritesFailureToSystemLogAfterLogDirRemoved(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{errorsByCommand: map[string]error{
		bootoutPrivacyCommand: &macdeploy.ExitError{Name: "launchctl", ExitCode: 1, Stderr: "boom"},
	}}
	var logBuffer bytes.Buffer
	options := state.options(runner)
	options.Logger = slog.New(slog.NewTextHandler(&logBuffer, nil))

	Run(context.Background(), options)

	var loggerCommands []string

	for _, command := range runner.commands {
		if strings.HasPrefix(command, "logger -t desk-link ") {
			loggerCommands = append(loggerCommands, command)
		}
	}

	require.NotEmpty(t, loggerCommands)
	assert.Contains(t, loggerCommands[0], stepRemovePrivacy)
	assert.Contains(t, loggerCommands[0], "com.desklink.privacy")
	assert.NotContains(t, logBuffer.String(), stepRemovePrivacy, "logger 命令成功时不再写 Logger")
}

func TestRunFallsBackToLoggerWhenSystemLogCommandFails(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{errorsByCommand: map[string]error{
		bootoutPrivacyCommand: &macdeploy.ExitError{Name: "launchctl", ExitCode: 1, Stderr: "boom"},
	}}
	runner.beforeRun = func(command string) {
		if strings.HasPrefix(command, "logger ") {
			runner.errorsByCommand[command] = errors.New("logger 不可用")
		}
	}
	var logBuffer bytes.Buffer
	options := state.options(runner)
	options.Logger = slog.New(slog.NewTextHandler(&logBuffer, nil))

	Run(context.Background(), options)

	assert.Contains(t, logBuffer.String(), stepRemovePrivacy)
}

func TestRunPreservesLegacySunshineWhenBundleWasRemoved(t *testing.T) {
	state := newDeployment(t)
	require.NoDirExists(t, state.layout.SunshineAppBundle())
	runner := &fakeRunner{}

	report := Run(t.Context(), state.options(runner))

	require.Len(t, report.FailedSteps, 1)
	assert.Equal(t, stepRemoveSunshine, report.FailedSteps[0].Step)
	assert.FileExists(t, state.layout.SunshinePlist())
	assert.FileExists(t, state.layout.InstallRecordFile())
	assert.FileExists(t, state.layout.HelperBinary())
}

func TestRunRequiresProofAfterLegacySunshineBootoutIOError(t *testing.T) {
	state := newLegacyDeployment(t)
	bootoutError := &macdeploy.ExitError{Name: "launchctl", ExitCode: 5, Stderr: "Input/output error"}
	runner := &fakeRunner{errorsByCommand: map[string]error{
		bootoutSunshineCommand: bootoutError,
		querySunshineCommand:   &macdeploy.ExitError{Name: "launchctl", ExitCode: 5, Stderr: "Input/output error"},
	}}

	report := Run(t.Context(), state.options(runner))

	assert.True(t, runner.hasCommand(querySunshineCommand))
	require.Len(t, report.FailedSteps, 1)
	require.ErrorIs(t, report.FailedSteps[0].Err, bootoutError)
	assert.FileExists(t, state.layout.SunshinePlist())
	assert.FileExists(t, state.layout.InstallRecordFile())
	assert.FileExists(t, state.layout.HelperBinary())
}

func TestRunAcceptsConfirmedLegacyAbsenceAfterBootoutIOError(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{errorsByCommand: map[string]error{
		bootoutSunshineCommand: &macdeploy.ExitError{Name: "launchctl", ExitCode: 5, Stderr: "Input/output error"},
		querySunshineCommand:   &macdeploy.ExitError{Name: "launchctl", ExitCode: 113, Stderr: "Could not find service"},
	}}

	report := Run(t.Context(), state.options(runner))

	require.Empty(t, report.FailedSteps)
	assert.True(t, runner.hasCommand(querySunshineCommand))
	assert.NoFileExists(t, state.layout.SunshinePlist())
}

func TestRunRetainsLegacySunshineWhenJobRemainsLoaded(t *testing.T) {
	state := newLegacyDeployment(t)
	runner := &fakeRunner{errorsByCommand: map[string]error{querySunshineCommand: nil}}

	report := Run(t.Context(), state.options(runner))

	require.Len(t, report.FailedSteps, 1)
	require.ErrorContains(t, report.FailedSteps[0].Err, "仍能查到旧 Sunshine 系统服务")
	assert.FileExists(t, state.layout.SunshinePlist())
	assert.FileExists(t, state.layout.InstallRecordFile())
}
