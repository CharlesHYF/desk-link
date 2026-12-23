// 核验 macOS Sunshine 停止范围与进程代次
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStopSunshineProcessesUsesUIDPathConfigAndStartTime(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "session.c")
	binary := filepath.Join(root, "session-probe")
	sunshineConfig := filepath.Join(root, "sunshine.conf")
	otherConfig := filepath.Join(root, "other.conf")
	require.NoError(t, os.WriteFile(source, []byte("#include <unistd.h>\nint main(void) { pause(); return 0; }\n"), 0o600))
	output, err := exec.Command("clang", "-o", binary, source).CombinedOutput()
	require.NoError(t, err, "%s", output)

	owned := startSunshineProcessFixture(t, binary, sunshineConfig)
	other := startSunshineProcessFixture(t, binary, otherConfig)
	target := sunshineProcessTarget{
		uid:        uint32(os.Getuid()),
		binaryPath: binary,
		configPath: sunshineConfig,
	}

	var processes []ProcessIdentity

	require.Eventually(t, func() bool {
		var err error
		processes, err = listSunshineProcesses(target)
		return err == nil && len(processes) == 1
	}, 3*time.Second, 20*time.Millisecond)
	require.Equal(t, owned.Process.Pid, processes[0].PID)

	stale := processes[0]
	stale.StartedSec++
	require.NoError(t, signalSunshineProcess(target, stale, syscall.SIGTERM))
	require.NoError(t, owned.Process.Signal(syscall.Signal(0)))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, stopSunshineProcesses(ctx, target, sunshineProcessSource{
		list:   listSunshineProcesses,
		signal: signalSunshineProcess,
	}))
	assert.NoError(t, other.Process.Signal(syscall.Signal(0)))
}

func TestGetActiveSunshineProcessFindsRestartChildAndRejectsOtherConsole(t *testing.T) {
	owner := ConsoleUser{UID: 501, GID: 20}
	layout, err := NewLayout(t.TempDir())
	require.NoError(t, err)
	control := NewSunshineSessionControl(layout, owner, successfulConsoleRunner{})
	control.console = func() (ConsoleUser, error) {
		return owner, nil
	}
	control.processes.list = func(sunshineProcessTarget) ([]ProcessIdentity, error) {
		return []ProcessIdentity{
			{
				PID:        201,
				StartedSec: 1,
			},

			{
				PID:        202,
				ParentPID:  201,
				StartedSec: 2,
			},
		}, nil
	}

	active, err := control.GetActiveProcess(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 202, active.PID)

	control.console = func() (ConsoleUser, error) {
		return ConsoleUser{UID: 502, GID: 20}, nil
	}

	_, err = control.GetActiveProcess(context.Background())
	require.ErrorIs(t, err, ErrNoConsoleUser)
}

type successfulConsoleRunner struct{}

func (successfulConsoleRunner) Run(context.Context, string, ...string) ([]byte, error) {
	return nil, nil
}

func startSunshineProcessFixture(t *testing.T, path, configPath string) *exec.Cmd {
	t.Helper()

	command := exec.Command(path, configPath)
	require.NoError(t, command.Start())
	t.Cleanup(func() {
		_ = command.Process.Kill()
		_ = command.Wait()
	})

	return command
}

func TestMissingSunshineBinaryDoesNotProveKnownProcessExited(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "session.c")
	binary := filepath.Join(root, "session-probe")
	configPath := filepath.Join(root, "sunshine.conf")
	require.NoError(t, os.WriteFile(source, []byte("#include <unistd.h>\nint main(void) { pause(); return 0; }\n"), 0o600))
	output, err := exec.Command("clang", "-o", binary, source).CombinedOutput()
	require.NoError(t, err, "%s", output)
	owned := startSunshineProcessFixture(t, binary, configPath)
	target := sunshineProcessTarget{
		uid:        uint32(os.Getuid()),
		binaryPath: binary,
		configPath: configPath,
	}
	require.Eventually(t, func() bool {
		processes, err := listSunshineProcesses(target)
		return err == nil && len(processes) == 1 && processes[0].PID == owned.Process.Pid
	}, 3*time.Second, 20*time.Millisecond)

	require.NoError(t, os.Rename(binary, binary+".moved"))
	processSource := sunshineProcessSource{
		list:   listSunshineProcesses,
		signal: signalSunshineProcess,
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	require.Error(t, stopSunshineProcesses(ctx, target, processSource), "程序路径消失时不能声称存活的采集进程已退出")
	require.NoError(t, owned.Process.Signal(syscall.Signal(0)))

	require.NoError(t, owned.Process.Kill())
	require.Error(t, owned.Wait())
	require.NoError(t, stopSunshineProcesses(ctx, target, processSource), "未查询到匹配进程时允许报告退出")
}

func TestSunshineProcessMatchesExecutableSpellingOnCaseInsensitiveVolume(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "session.c")
	binary := filepath.Join(root, "Sunshine")
	launchPath := filepath.Join(root, "sunshine")
	configPath := filepath.Join(root, "sunshine.conf")
	require.NoError(t, os.WriteFile(source, []byte("#include <unistd.h>\nint main(void) { pause(); return 0; }\n"), 0o600))
	output, err := exec.Command("clang", "-o", binary, source).CombinedOutput()
	require.NoError(t, err, "%s", output)
	if _, err := os.Stat(launchPath); os.IsNotExist(err) {
		t.Skip("文件系统区分文件名大小写")
	}

	owned := startSunshineProcessFixture(t, launchPath, configPath)
	target := sunshineProcessTarget{
		uid:        uint32(os.Getuid()),
		binaryPath: launchPath,
		configPath: configPath,
	}
	require.Eventually(t, func() bool {
		processes, err := listSunshineProcesses(target)
		return err == nil && len(processes) == 1 && processes[0].PID == owned.Process.Pid
	}, 3*time.Second, 20*time.Millisecond)
}

type sunshineStopJobRunner struct {
	printError  error
	printOutput []byte
}

func (runner sunshineStopJobRunner) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	if args[0] == "print" {
		return runner.printOutput, runner.printError
	}

	return nil, nil
}

func TestStopSunshineDoesNotTreatLaunchctlIOFailureAsMissing(t *testing.T) {
	owner := ConsoleUser{UID: 501, GID: 20}
	layout, err := NewLayout(t.TempDir())
	require.NoError(t, err)
	control := NewSunshineSessionControl(layout, owner, sunshineStopJobRunner{
		printError: &ExitError{
			ExitCode: 5,
			Stderr:   "Input/output error",
		},
	})
	control.processes.list = func(sunshineProcessTarget) ([]ProcessIdentity, error) {
		return nil, nil
	}

	require.ErrorContains(t, control.Stop(t.Context()), "Input/output error")
}

func TestStopSunshineVerifiesLaunchJobIsUnloaded(t *testing.T) {
	owner := ConsoleUser{UID: 501, GID: 20}
	layout, err := NewLayout(t.TempDir())
	require.NoError(t, err)
	control := NewSunshineSessionControl(layout, owner, sunshineStopJobRunner{
		printOutput: []byte("path = " + layout.SunshineAgentPlist() + "\nprogram = " + layout.SunshineBinary()),
	})
	control.processes.list = func(sunshineProcessTarget) ([]ProcessIdentity, error) {
		return nil, nil
	}

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	err = control.Stop(ctx)
	require.Error(t, err, "bootout 后作业仍存在时不能宣称停止")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.ErrorContains(t, err, "停止后仍能查到 Sunshine 用户服务")
}

type sunshineStopCommand func(string, string) ([]byte, error)

func (command sunshineStopCommand) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	return command(args[0], args[1])
}

func TestStopSunshineRejectsUnverifiedJobAfterProcessStop(t *testing.T) {
	for _, scenario := range []struct {
		name         string
		verifyJob    func(string, context.CancelFunc) ([]byte, error)
		message      string
		contextError error
	}{
		{
			name: "归属变化",
			verifyJob: func(output string, _ context.CancelFunc) ([]byte, error) {
				return []byte(output + ".replaced"), nil
			},
			message: "无法核验 Sunshine 用户服务的归属",
		},
		{
			name: "查询失败",
			verifyJob: func(string, context.CancelFunc) ([]byte, error) {
				return nil, &ExitError{
					Name:     launchctlPath,
					ExitCode: 5,
					Stderr:   "Input/output error",
				}
			},
			message: "查询 Sunshine 用户服务失败",
		},
		{
			name: "确认退出前取消",
			verifyJob: func(_ string, cancel context.CancelFunc) ([]byte, error) {
				cancel()

				return nil, &ExitError{
					Name:     launchctlPath,
					ExitCode: 113,
					Stderr:   "Could not find service",
				}
			},
			contextError: context.Canceled,
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			layout, err := NewLayout(t.TempDir())
			require.NoError(t, err)
			loaded := "path = " + layout.SunshineAgentPlist() + "\nprogram = " + layout.SunshineBinary()
			var stops, queries int
			isProcessStopped := false
			runner := sunshineStopCommand(func(action, target string) ([]byte, error) {
				require.Equal(t, "gui/501/com.desklink.sunshine", target)
				if action == "bootout" {
					stops++

					return nil, nil
				}

				require.Equal(t, "print", action)
				queries++
				if queries == 1 {
					return []byte(loaded), nil
				}

				assert.True(t, isProcessStopped)

				return scenario.verifyJob(loaded, cancel)
			})
			control := NewSunshineSessionControl(layout, ConsoleUser{UID: 501, GID: 20}, runner)
			process := ProcessIdentity{PID: 272, StartedSec: 1}
			control.processes.list = func(sunshineProcessTarget) ([]ProcessIdentity, error) {
				if isProcessStopped {
					return nil, nil
				}

				return []ProcessIdentity{process}, nil
			}
			control.processes.signal = func(_ sunshineProcessTarget, current ProcessIdentity, signal syscall.Signal) error {
				assert.Equal(t, process, current)
				assert.Equal(t, syscall.SIGTERM, signal)
				isProcessStopped = true

				return nil
			}

			err = control.Stop(ctx)

			require.Error(t, err)
			if scenario.message != "" {
				require.ErrorContains(t, err, scenario.message)
			}

			if scenario.contextError != nil {
				require.ErrorIs(t, err, scenario.contextError)
			}

			assert.True(t, isProcessStopped)
			assert.Equal(t, 1, stops)
			assert.Equal(t, 2, queries)
		})
	}
}
