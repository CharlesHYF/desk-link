//go:build !windows

// 校验部署状态查询在各种部署情况下的返回
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package macdeploy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// commandCall 记录一次假命令调用。
type commandCall struct {
	name string
	args []string
}

// fakeRunner 按命令名返回预设结果，并记录调用。
type fakeRunner struct {
	helperOutput  string
	helperErr     error
	failedLabels  map[string]bool
	recordedCalls []commandCall
}

// Run 实现 CommandRunner。
func (runner *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	runner.recordedCalls = append(runner.recordedCalls, commandCall{name: name, args: args})

	if name == "launchctl" {
		if len(args) == 2 && runner.failedLabels[args[1]] {
			return nil, errors.New("命令 launchctl 退出码 113")
		}

		return []byte("service = {}"), nil
	}

	if runner.helperErr != nil {
		return nil, runner.helperErr
	}

	return []byte(runner.helperOutput), nil
}

// writeDeployedFiles 在临时布局中创建服务程序与两个 plist。
func writeDeployedFiles(t *testing.T, layout Layout) {
	t.Helper()

	files := []string{layout.HelperBinary(), layout.CorePlist(), layout.SunshinePlist()}
	for _, file := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
		require.NoError(t, os.WriteFile(file, []byte("x"), 0o755))
	}
}

// writeSkippedSunshineFiles 在临时布局中只创建服务程序与 desk-link plist，模拟跳过 Sunshine 的部署。
func writeSkippedSunshineFiles(t *testing.T, layout Layout) {
	t.Helper()

	files := []string{layout.HelperBinary(), layout.CorePlist()}
	for _, file := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
		require.NoError(t, os.WriteFile(file, []byte("x"), 0o755))
	}
}

// hasPrintCall 判断假执行器是否收到过对指定服务的 launchctl print 调用。
func hasPrintCall(runner *fakeRunner, label string) bool {
	for _, call := range runner.recordedCalls {
		if call.name == "launchctl" && len(call.args) == 2 && call.args[0] == "print" && call.args[1] == "system/"+label {
			return true
		}
	}

	return false
}

func newTestLayout(t *testing.T) Layout {
	t.Helper()

	layout, err := NewLayout(t.TempDir())
	require.NoError(t, err)

	return layout
}

func skipUnlessDarwin(t *testing.T) {
	t.Helper()

	if runtime.GOOS != "darwin" {
		t.Skip("部署状态查询只在 macOS 上执行")
	}
}

func TestQueryStatusUnsupportedOffDarwin(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("本用例只在非 macOS 上断言")
	}

	status, err := QueryStatus(context.Background(), newTestLayout(t), &fakeRunner{}, ExpectedService{Version: "1.0.0"})
	require.NoError(t, err)

	assert.Equal(t, StateUnsupported, status.State)
}

func TestQueryStatusNotDeployedWithoutResidue(t *testing.T) {
	skipUnlessDarwin(t)

	status, err := QueryStatus(context.Background(), newTestLayout(t), &fakeRunner{}, ExpectedService{Version: "1.0.0"})
	require.NoError(t, err)

	assert.Equal(t, DeployStatus{State: StateNotDeployed, HasResidue: false}, status)
}

func TestQueryStatusNotDeployedWithResidue(t *testing.T) {
	skipUnlessDarwin(t)

	testCases := []struct {
		name       string
		residueDir func(layout Layout) string
	}{
		{name: "数据目录残留", residueDir: func(layout Layout) string { return layout.DataDir() }},
		{name: "日志目录残留", residueDir: func(layout Layout) string { return layout.LogDir() }},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			layout := newTestLayout(t)
			require.NoError(t, os.MkdirAll(testCase.residueDir(layout), 0o755))

			status, err := QueryStatus(context.Background(), layout, &fakeRunner{}, ExpectedService{Version: "1.0.0"})
			require.NoError(t, err)

			assert.Equal(t, StateNotDeployed, status.State)
			assert.True(t, status.HasResidue)
		})
	}
}

func TestQueryStatusNotDeployedWhenPlistMissing(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeDeployedFiles(t, layout)
	require.NoError(t, os.Remove(layout.SunshinePlist()))

	status, err := QueryStatus(context.Background(), layout, &fakeRunner{helperOutput: "1.0.0\n"}, ExpectedService{Version: "1.0.0"})
	require.NoError(t, err)

	assert.Equal(t, DeployStatus{State: StateNotDeployed, HasResidue: false}, status)
}

func TestQueryStatusReadyWhenSunshineSkippedByRecord(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeSkippedSunshineFiles(t, layout)
	require.NoError(t, WriteInstallRecord(layout, InstallRecord{Version: "1.0.0", IsSunshineSkipped: true}))
	runner := &fakeRunner{helperOutput: "1.0.0\n", failedLabels: map[string]bool{"system/" + SunshineLabel: true}}

	status, err := QueryStatus(context.Background(), layout, runner, ExpectedService{Version: "1.0.0"})
	require.NoError(t, err)

	assert.Equal(t, DeployStatus{State: StateReady, ServiceVersion: "1.0.0"}, status)
	assert.True(t, hasPrintCall(runner, CoreLabel))
	assert.False(t, hasPrintCall(runner, SunshineLabel))
}

func TestQueryStatusStoppedWhenSunshineSkippedAndCoreNotLoaded(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeSkippedSunshineFiles(t, layout)
	require.NoError(t, WriteInstallRecord(layout, InstallRecord{Version: "1.0.0", IsSunshineSkipped: true}))
	runner := &fakeRunner{helperOutput: "1.0.0\n", failedLabels: map[string]bool{"system/" + CoreLabel: true}}

	status, err := QueryStatus(context.Background(), layout, runner, ExpectedService{Version: "1.0.0"})
	require.NoError(t, err)

	assert.Equal(t, StateStopped, status.State)
}

func TestQueryStatusStrictWhenRecordDoesNotSkipSunshine(t *testing.T) {
	skipUnlessDarwin(t)

	testCases := []struct {
		name        string
		writeRecord func(t *testing.T, layout Layout)
	}{
		{
			name:        "没有安装记录",
			writeRecord: func(_ *testing.T, _ Layout) {},
		},
		{
			name: "记录未跳过 Sunshine",
			writeRecord: func(t *testing.T, layout Layout) {
				require.NoError(t, WriteInstallRecord(layout, InstallRecord{Version: "1.0.0", IsSunshineSkipped: false}))
			},
		},
		{
			name: "记录无法解析",
			writeRecord: func(t *testing.T, layout Layout) {
				require.NoError(t, os.MkdirAll(layout.DataDir(), 0o755))
				require.NoError(t, os.WriteFile(layout.InstallRecordFile(), []byte("{broken"), 0o644))
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			layout := newTestLayout(t)
			writeSkippedSunshineFiles(t, layout)
			testCase.writeRecord(t, layout)

			status, err := QueryStatus(context.Background(), layout, &fakeRunner{helperOutput: "1.0.0\n"}, ExpectedService{Version: "1.0.0"})
			require.NoError(t, err)

			assert.Equal(t, StateNotDeployed, status.State)
		})
	}
}

func TestQueryStatusStrictLabelsWhenRecordCorrupted(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeDeployedFiles(t, layout)
	require.NoError(t, os.MkdirAll(layout.DataDir(), 0o755))
	require.NoError(t, os.WriteFile(layout.InstallRecordFile(), []byte("{broken"), 0o644))
	runner := &fakeRunner{helperOutput: "1.0.0\n"}

	status, err := QueryStatus(context.Background(), layout, runner, ExpectedService{Version: "1.0.0"})
	require.NoError(t, err)

	assert.Equal(t, StateReady, status.State)
	assert.True(t, hasPrintCall(runner, SunshineLabel))
}

func TestQueryStatusOutdatedWhenVersionDiffers(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeDeployedFiles(t, layout)

	status, err := QueryStatus(context.Background(), layout, &fakeRunner{helperOutput: "0.9.0\nextra\n"}, ExpectedService{Version: "1.0.0"})
	require.NoError(t, err)

	assert.Equal(t, StateOutdated, status.State)
	assert.Equal(t, "0.9.0", status.ServiceVersion)
}

// writeHelperSource 创建应用内服务程序并返回路径。
func writeHelperSource(t *testing.T, content string) string {
	t.Helper()

	helperSourcePath := filepath.Join(t.TempDir(), "desk-link")
	require.NoError(t, os.WriteFile(helperSourcePath, []byte(content), 0o755))

	return helperSourcePath
}

func TestQueryStatusOutdatedWhenSameVersionButContentDiffers(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeDeployedFiles(t, layout)
	helperSourcePath := writeHelperSource(t, "new-build")
	runner := &fakeRunner{helperOutput: "0.0.0-dev\n"}

	status, err := QueryStatus(context.Background(), layout, runner, ExpectedService{Version: "0.0.0-dev", HelperSourcePath: helperSourcePath})
	require.NoError(t, err)

	assert.Equal(t, DeployStatus{State: StateOutdated, ServiceVersion: "0.0.0-dev"}, status)
	assert.False(t, hasPrintCall(runner, CoreLabel))
}

func TestQueryStatusContinuesToLaunchctlWhenContentSame(t *testing.T) {
	skipUnlessDarwin(t)

	testCases := []struct {
		name          string
		failedLabels  map[string]bool
		expectedState DeployState
	}{
		{name: "服务已加载", expectedState: StateReady},
		{name: "服务未加载", failedLabels: map[string]bool{"system/" + CoreLabel: true}, expectedState: StateStopped},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			layout := newTestLayout(t)
			writeDeployedFiles(t, layout)
			helperSourcePath := writeHelperSource(t, "x")
			runner := &fakeRunner{helperOutput: "0.0.0-dev\n", failedLabels: testCase.failedLabels}

			status, err := QueryStatus(context.Background(), layout, runner, ExpectedService{Version: "0.0.0-dev", HelperSourcePath: helperSourcePath})
			require.NoError(t, err)

			assert.Equal(t, testCase.expectedState, status.State)
			assert.Equal(t, "0.0.0-dev", status.ServiceVersion)
			assert.True(t, hasPrintCall(runner, CoreLabel))
		})
	}
}

func TestQueryStatusOutdatedWhenVersionDiffersEvenIfContentSame(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeDeployedFiles(t, layout)
	helperSourcePath := writeHelperSource(t, "x")

	status, err := QueryStatus(context.Background(), layout, &fakeRunner{helperOutput: "0.9.0\n"}, ExpectedService{Version: "1.0.0", HelperSourcePath: helperSourcePath})
	require.NoError(t, err)

	assert.Equal(t, StateOutdated, status.State)
	assert.Equal(t, "0.9.0", status.ServiceVersion)
}

func TestQueryStatusSkipsContentCompareWhenSourcePathEmpty(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeDeployedFiles(t, layout)

	status, err := QueryStatus(context.Background(), layout, &fakeRunner{helperOutput: "1.0.0\n"}, ExpectedService{Version: "1.0.0"})
	require.NoError(t, err)

	assert.Equal(t, StateReady, status.State)
}

func TestQueryStatusReturnsErrorWhenSourceUnreadable(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeDeployedFiles(t, layout)
	missingSourcePath := filepath.Join(t.TempDir(), "missing", "desk-link")

	_, err := QueryStatus(context.Background(), layout, &fakeRunner{helperOutput: "1.0.0\n"}, ExpectedService{Version: "1.0.0", HelperSourcePath: missingSourcePath})

	require.Error(t, err)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestQueryStatusOutdatedWhenDeployedHelperUnreadable(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeDeployedFiles(t, layout)
	require.NoError(t, os.Chmod(layout.HelperBinary(), 0o000))
	t.Cleanup(func() {
		_ = os.Chmod(layout.HelperBinary(), 0o755)
	})

	if file, openErr := os.Open(layout.HelperBinary()); openErr == nil {
		_ = file.Close()
		t.Skip("当前用户可忽略文件权限，无法构造不可读的已部署服务程序")
	}

	helperSourcePath := writeHelperSource(t, "x")

	status, err := QueryStatus(context.Background(), layout, &fakeRunner{helperOutput: "1.0.0\n"}, ExpectedService{Version: "1.0.0", HelperSourcePath: helperSourcePath})
	require.NoError(t, err)

	assert.Equal(t, StateOutdated, status.State)
	assert.Equal(t, "1.0.0", status.ServiceVersion)
}

func TestQueryStatusOutdatedWhenHelperFails(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeDeployedFiles(t, layout)

	status, err := QueryStatus(context.Background(), layout, &fakeRunner{helperErr: errors.New("exec format error")}, ExpectedService{Version: "1.0.0"})
	require.NoError(t, err)

	assert.Equal(t, StateOutdated, status.State)
	assert.Empty(t, status.ServiceVersion)
}

func TestQueryStatusStoppedWhenLaunchctlFails(t *testing.T) {
	skipUnlessDarwin(t)

	for _, failedLabel := range []string{CoreLabel, SunshineLabel} {
		t.Run(failedLabel, func(t *testing.T) {
			layout := newTestLayout(t)
			writeDeployedFiles(t, layout)
			runner := &fakeRunner{helperOutput: "1.0.0\n", failedLabels: map[string]bool{"system/" + failedLabel: true}}

			status, err := QueryStatus(context.Background(), layout, runner, ExpectedService{Version: "1.0.0"})
			require.NoError(t, err)

			assert.Equal(t, StateStopped, status.State)
			assert.Equal(t, "1.0.0", status.ServiceVersion)
		})
	}
}

func TestQueryStatusReady(t *testing.T) {
	skipUnlessDarwin(t)

	layout := newTestLayout(t)
	writeDeployedFiles(t, layout)
	runner := &fakeRunner{helperOutput: " 1.0.0 \n"}

	status, err := QueryStatus(context.Background(), layout, runner, ExpectedService{Version: "1.0.0"})
	require.NoError(t, err)

	assert.Equal(t, DeployStatus{State: StateReady, ServiceVersion: "1.0.0"}, status)
	assert.Equal(t, commandCall{name: layout.HelperBinary(), args: []string{"version"}}, runner.recordedCalls[0])
	assert.Equal(t, commandCall{name: "launchctl", args: []string{"print", "system/" + CoreLabel}}, runner.recordedCalls[1])
	assert.Equal(t, commandCall{name: "launchctl", args: []string{"print", "system/" + SunshineLabel}}, runner.recordedCalls[2])
}

func TestExecRunnerReturnsStdoutAndStderrSummary(t *testing.T) {
	runner := ExecRunner{}

	stdout, err := runner.Run(context.Background(), "sh", "-c", "echo hello")
	require.NoError(t, err)
	assert.Equal(t, "hello\n", string(stdout))

	_, err = runner.Run(context.Background(), "sh", "-c", "echo boom >&2; exit 3")
	require.Error(t, err)

	var exitError *ExitError
	require.ErrorAs(t, err, &exitError)
	assert.Equal(t, 3, exitError.ExitCode)
	assert.Contains(t, err.Error(), "boom")

	_, err = runner.Run(context.Background(), "/nonexistent/desklink-command")
	assert.Error(t, err)
}

func TestParseServiceVersionTakesFirstLine(t *testing.T) {
	assert.Equal(t, "1.2.3", parseServiceVersion([]byte("  1.2.3  \nsecond\n")))
	assert.Equal(t, "", parseServiceVersion(nil))
}
