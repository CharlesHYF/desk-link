// launchd 与 Windows 服务控制的单元测试，命令执行用假 runner
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package sunshine

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

// 测试用的服务标签、plist 路径与 launchctl print 输出。
const (
	testLaunchdLabel = "com.desklink.sunshine"
	testLaunchdPlist = "/Library/LaunchDaemons/com.desklink.sunshine.plist"
	printWithPid     = "com.desklink.sunshine = {\n\tstate = running\n\tpid = 4321\n}\n"
	printWithoutPid  = "com.desklink.sunshine = {\n\tstate = not running\n}\n"
)

// fakeLaunchctlReply 是假 runner 对一次调用的返回。
type fakeLaunchctlReply struct {
	output string
	err    error
}

// fakeLaunchctlRunner 按子命令顺序返回预设结果，并记录每次调用的完整参数。
type fakeLaunchctlRunner struct {
	mutex   sync.Mutex
	calls   []string
	replies map[string][]fakeLaunchctlReply
}

// Run 记录调用，按子命令取出下一条预设返回，用尽后重复最后一条。
func (runner *fakeLaunchctlRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	runner.mutex.Lock()
	defer runner.mutex.Unlock()

	runner.calls = append(runner.calls, name+" "+strings.Join(args, " "))

	replies := runner.replies[args[0]]

	if len(replies) == 0 {
		return nil, nil
	}

	reply := replies[0]

	if len(replies) > 1 {
		runner.replies[args[0]] = replies[1:]
	}

	return []byte(reply.output), reply.err
}

// newTestLaunchdControl 创建轮询间隔很短的 launchd 控制。
func newTestLaunchdControl(runner *fakeLaunchctlRunner) *launchdServiceControl {
	return newLaunchdServiceControl(testLaunchdLabel, testLaunchdPlist, runner, 2*time.Second, time.Millisecond)
}

func TestLaunchdStartKickstartsLoadedService(t *testing.T) {
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"print": {{output: printWithPid}},
	}}

	require.NoError(t, newTestLaunchdControl(runner).Start(context.Background()))

	assert.Equal(t, []string{
		"launchctl kickstart system/com.desklink.sunshine",
		"launchctl print system/com.desklink.sunshine",
	}, runner.calls)
}

func TestLaunchdStartBootstrapsWhenServiceNotLoaded(t *testing.T) {
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"kickstart": {{err: &macdeploy.ExitError{Name: "launchctl", ExitCode: 113, Stderr: "Could not find service"}}, {}},
		"print":     {{output: printWithPid}},
	}}

	require.NoError(t, newTestLaunchdControl(runner).Start(context.Background()))

	assert.Equal(t, []string{
		"launchctl kickstart system/com.desklink.sunshine",
		"launchctl bootstrap system " + testLaunchdPlist,
		"launchctl kickstart system/com.desklink.sunshine",
		"launchctl print system/com.desklink.sunshine",
	}, runner.calls)
}

func TestLaunchdStartFailsWhenBootstrapFails(t *testing.T) {
	bootstrapErr := &macdeploy.ExitError{Name: "launchctl", ExitCode: 5, Stderr: "Bootstrap failed"}
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"kickstart": {{err: &macdeploy.ExitError{Name: "launchctl", ExitCode: 113}}},
		"bootstrap": {{err: bootstrapErr}},
	}}

	err := newTestLaunchdControl(runner).Start(context.Background())

	require.ErrorIs(t, err, bootstrapErr)
	assert.Contains(t, err.Error(), testLaunchdLabel)
	assert.Len(t, runner.calls, 2, "加载失败后不再 kickstart")
}

func TestLaunchdStartDoesNotBootstrapOnOtherKickstartErrors(t *testing.T) {
	kickstartErr := &macdeploy.ExitError{Name: "launchctl", ExitCode: 1, Stderr: "Operation not permitted"}
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"kickstart": {{err: kickstartErr}},
	}}

	err := newTestLaunchdControl(runner).Start(context.Background())

	require.ErrorIs(t, err, kickstartErr)
	assert.Equal(t, []string{"launchctl kickstart system/com.desklink.sunshine"}, runner.calls)
}

func TestLaunchdStartWaitsUntilPidAppears(t *testing.T) {
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"print": {{output: printWithoutPid}, {output: printWithoutPid}, {output: printWithPid}},
	}}

	require.NoError(t, newTestLaunchdControl(runner).Start(context.Background()))

	assert.Equal(t, 4, len(runner.calls), "1 次 kickstart 加 3 次 print")
}

func TestLaunchdStartFailsWhenContextExpiresWithoutPid(t *testing.T) {
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"print": {{output: printWithoutPid}},
	}}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := newTestLaunchdControl(runner).Start(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestLaunchdStopSendsTermAndWaitsUntilPidDisappears(t *testing.T) {
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"print": {{output: printWithPid}, {output: printWithoutPid}},
	}}

	require.NoError(t, newTestLaunchdControl(runner).Stop(context.Background()))

	assert.Equal(t, []string{
		"launchctl kill SIGTERM system/com.desklink.sunshine",
		"launchctl print system/com.desklink.sunshine",
		"launchctl print system/com.desklink.sunshine",
	}, runner.calls)
}

func TestLaunchdStopReturnsNilWhenServiceNotLoadedOrNotRunning(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{name: "退出码 113", err: &macdeploy.ExitError{Name: "launchctl", ExitCode: 113, Stderr: "Could not find service"}},
		{name: "没有进程", err: &macdeploy.ExitError{Name: "launchctl", ExitCode: 3, Stderr: "No such process"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
				"kill": {{err: testCase.err}},
			}}

			require.NoError(t, newTestLaunchdControl(runner).Stop(context.Background()))
			assert.Equal(t, []string{"launchctl kill SIGTERM system/com.desklink.sunshine"}, runner.calls)
		})
	}
}

func TestLaunchdStopReturnsNilWhenServiceUnloadsAfterKill(t *testing.T) {
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"print": {{err: &macdeploy.ExitError{Name: "launchctl", ExitCode: 113}}},
	}}

	require.NoError(t, newTestLaunchdControl(runner).Stop(context.Background()))
}

func TestLaunchdStopFailsOnOtherKillErrors(t *testing.T) {
	killErr := &macdeploy.ExitError{Name: "launchctl", ExitCode: 1, Stderr: "Operation not permitted"}
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"kill": {{err: killErr}},
	}}

	err := newTestLaunchdControl(runner).Stop(context.Background())

	require.ErrorIs(t, err, killErr)
	assert.Len(t, runner.calls, 1)
}

func TestLaunchdStopFailsWhenPidNeverDisappears(t *testing.T) {
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"print": {{output: printWithPid}},
	}}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := newTestLaunchdControl(runner).Stop(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestLaunchdStopFailsWhenPrintErrorIsUnrelated(t *testing.T) {
	printErr := errors.New("launchctl 无法执行")
	runner := &fakeLaunchctlRunner{replies: map[string][]fakeLaunchctlReply{
		"print": {{err: printErr}},
	}}

	err := newTestLaunchdControl(runner).Stop(context.Background())

	require.ErrorIs(t, err, printErr)
}

func TestLaunchdControlExposesLabelAsName(t *testing.T) {
	control := NewLaunchdServiceControl(testLaunchdLabel, testLaunchdPlist)

	named, isNamed := control.(interface{ Name() string })

	require.True(t, isNamed)
	assert.Equal(t, testLaunchdLabel, named.Name())
}

func TestWindowsServiceControlIsUnsupportedOffWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 上由真实服务控制管理器处理")
	}

	control := NewWindowsServiceControl("desk-link-sunshine", "sunshinesvc.exe")

	require.ErrorIs(t, control.Start(context.Background()), ErrServiceUnsupported)
	require.ErrorIs(t, control.Stop(context.Background()), ErrServiceUnsupported)
}
