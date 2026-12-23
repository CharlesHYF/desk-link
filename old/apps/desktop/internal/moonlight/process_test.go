// Moonlight 串流进程的启动、等待与终止单元测试
// 创建日期：2026-12-05
// 修改日期：2026-12-11

package moonlight

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStreamFailsWithoutLaunchingWhenConfigDirUnavailable(t *testing.T) {
	launcher, recordPath := newTestLauncher(t)
	blocker := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))
	launcher.options.ConfigDir = filepath.Join(blocker, "moonlight")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47984", DefaultAppName, nil)

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrStreamLaunchFailed)
	assert.Nil(t, process)
	assert.NoFileExists(t, recordPath)
}

func TestStreamPassesArgumentsAndRunsInConfigDir(t *testing.T) {
	launcher, recordPath := newTestLauncher(t)
	t.Setenv(helperHangEnv, "1")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)

	require.NoError(t, err)
	defer func() { _ = process.Stop() }()

	record := readRecord(t, recordPath)
	expectedDir, err := filepath.EvalSymlinks(launcher.options.ConfigDir)
	require.NoError(t, err)
	actualDir, err := filepath.EvalSymlinks(record.WorkingDir)
	require.NoError(t, err)

	assert.Equal(t, []string{"stream", "127.0.0.1:47989", "Desktop", "--display-mode", "windowed", "--capture-system-keys", "always"}, record.Args)
	assert.Equal(t, expectedDir, actualDir)
	assert.FileExists(t, filepath.Join(launcher.options.ConfigDir, "portable.dat"))
}

func TestStreamWritesMoonlightOutputToLogFileWhenOutputLogged(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	launcher.isOutputLogged = true
	t.Setenv(helperOutputEnv, "Video stream is 1920x1080")
	t.Setenv(helperHangEnv, "1")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)

	require.NoError(t, err)
	defer func() { _ = process.Stop() }()

	require.Eventually(t, func() bool {
		paths, _ := filepath.Glob(filepath.Join(launcher.options.ConfigDir, outputLogPrefix+"*.log"))

		return len(paths) > 0 && strings.Contains(readOutputLogs(t, launcher.options.ConfigDir), "1920x1080")
	}, 5*time.Second, 50*time.Millisecond)
}

func TestStreamAppendsExtraArgsAfterAppName(t *testing.T) {
	launcher, recordPath := newTestLauncher(t)
	t.Setenv(helperHangEnv, "1")

	extraArgs := []string{"--resolution", "2560x1440", "--fps", "60", "--bitrate", "30000", "--video-codec", "HEVC", "--no-hdr"}
	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, extraArgs)

	require.NoError(t, err)
	defer func() { _ = process.Stop() }()

	record := readRecord(t, recordPath)
	expected := append([]string{"stream", "127.0.0.1:47989", "Desktop", "--display-mode", "windowed", "--capture-system-keys", "always"}, extraArgs...)

	assert.Equal(t, expected, record.Args)
}

func TestStreamReturnsLaunchFailedWhenBinaryMissing(t *testing.T) {
	launcher := NewLauncher(Options{
		BinaryPath: filepath.Join(t.TempDir(), "missing"),
		ConfigDir:  t.TempDir(),
	})

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)

	require.ErrorIs(t, err, ErrStreamLaunchFailed)
	assert.Nil(t, process)
}

func TestStreamReturnsLaunchFailedWhenExitsNonZeroWithinGrace(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	t.Setenv(helperExitEnv, "3")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)

	require.ErrorIs(t, err, ErrStreamLaunchFailed)
	assert.Nil(t, process)
}

func TestStreamAcceptsZeroExitWithinGrace(t *testing.T) {
	launcher, _ := newTestLauncher(t)

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)

	require.NoError(t, err)
	assert.NoError(t, process.Wait())
}

func TestStreamIgnoresNonZeroExitAfterGrace(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	t.Setenv(helperDelayEnv, "600")
	t.Setenv(helperExitEnv, "3")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)

	require.NoError(t, err)

	waitErr := process.Wait()

	var exitError *exec.ExitError
	require.Error(t, waitErr)
	assert.ErrorAs(t, waitErr, &exitError)
	assert.Equal(t, 3, exitError.ExitCode())
}

func TestStreamStopsWhenContextCanceledDuringGrace(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	launcher.launchGrace = testWait
	t.Setenv(helperHangEnv, "1")

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	process, err := launcher.Stream(ctx, "127.0.0.1:47989", DefaultAppName, nil)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Nil(t, process)
}

func TestStreamDoesNotLaunchWhenContextAlreadyCanceled(t *testing.T) {
	launcher, recordPath := newTestLauncher(t)
	t.Setenv(helperHangEnv, "1")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	process, err := launcher.Stream(ctx, "127.0.0.1:47989", DefaultAppName, nil)

	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, process)

	time.Sleep(200 * time.Millisecond)
	assert.NoFileExists(t, recordPath, "已取消时不能启动 Moonlight 进程")
}

func TestStopTerminatesRunningProcess(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	t.Setenv(helperHangEnv, "1")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)
	require.NoError(t, err)

	waitResult := make(chan error, 1)

	go func() {
		waitResult <- process.Wait()
	}()

	require.NoError(t, process.Stop())

	select {
	case waitErr := <-waitResult:
		assert.NoError(t, waitErr)
	case <-time.After(testWait):
		t.Fatal("Stop 之后 Wait 没有返回")
	}

	require.NotNil(t, process.command.ProcessState)
	assert.NoError(t, process.Stop())
}

func TestStopKillsProcessThatIgnoresTerminate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不使用 SIGTERM")
	}

	launcher, recordPath := newTestLauncher(t)
	t.Setenv(helperHangEnv, "1")
	t.Setenv(helperIgnoreTermEnv, "1")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)
	require.NoError(t, err)

	readRecord(t, recordPath)

	startedAt := time.Now()

	require.NoError(t, process.Stop())
	assert.GreaterOrEqual(t, time.Since(startedAt), launcher.stopGrace/2)
	require.NotNil(t, process.command.ProcessState)
	assert.False(t, process.command.ProcessState.Success())
}

func TestStopAfterProcessExitedReturnsImmediately(t *testing.T) {
	launcher, _ := newTestLauncher(t)

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)
	require.NoError(t, err)
	require.NoError(t, process.Wait())

	assert.NoError(t, process.Stop())
}

func TestLauncherDefaultsMatchSpecification(t *testing.T) {
	launcher := NewLauncher(Options{BinaryPath: os.Args[0]})

	assert.Equal(t, 3*time.Second, launcher.launchGrace)
	assert.Equal(t, "Desktop", DefaultAppName)
}
