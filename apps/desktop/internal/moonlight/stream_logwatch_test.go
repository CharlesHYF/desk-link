// 验证串流期间 Moonlight 日志出现错误标记时结束 Moonlight 并返回界面文案
// 创建日期：2026-12-12
// 修改日期：2026-12-13

package moonlight

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// connectionTerminatedLog 是 Moonlight 串流中网络不佳导致会话结束时写入的日志。
const connectionTerminatedLog = "00:01:02 - SDL Info (0): Connection status update: 1\n00:01:05 - SDL Error (0): Connection terminated: -101\n"

// requireStreamTerminated 断言错误是 ErrStreamTerminated 类别的失败并返回界面文案。
func requireStreamTerminated(t *testing.T, err error) string {
	t.Helper()

	require.ErrorIs(t, err, ErrStreamTerminated)

	var failure *StreamFailure

	require.True(t, errors.As(err, &failure))

	return failure.Message
}

func TestStreamEndsMoonlightWhenLogShowsConnectionTerminated(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	launcher.launchGrace = 10 * time.Millisecond
	launcher.logPollInterval = 200 * time.Millisecond
	t.Setenv(helperLogEnv, connectionTerminatedLog)
	t.Setenv(helperHangEnv, "1")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)

	require.NoError(t, err)

	waitResult := make(chan error, 1)

	go func() { waitResult <- process.Wait() }()

	select {
	case waitError := <-waitResult:
		message := requireStreamTerminated(t, waitError)

		assert.Equal(t, "网络状况不佳，画面无法连续传输，连接已中断；可降低画质后重试", message)
	case <-time.After(testWait):
		_ = process.Stop()
		t.Fatal("Moonlight 停在错误对话框时没有被结束")
	}
}

func TestStreamReturnsFailureWhenLogShowsErrorDuringLaunchGrace(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	launcher.launchGrace = testWait
	launcher.logPollInterval = 20 * time.Millisecond
	t.Setenv(helperLogEnv, "00:00:01 - SDL Info (0): Starting RTSP handshake...\n00:00:02 - SDL Info (0): failed: 10060\n")
	t.Setenv(helperHangEnv, "1")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)

	assert.Nil(t, process)
	assert.NotErrorIs(t, err, ErrStreamLaunchFailed, "日志已给出原因时不按画面组件启动失败处理")
	assert.Equal(t, "建立画面连接失败（错误码 10060），请重试；多次失败可导出诊断信息", requireStreamTerminated(t, err))
}

func TestStreamReportsFailureWhenUserClosesErrorDialogBeforePoll(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	launcher.launchGrace = 10 * time.Millisecond
	launcher.logPollInterval = time.Hour
	t.Setenv(helperLogEnv, connectionTerminatedLog)
	t.Setenv(helperDelayEnv, "200")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)

	require.NoError(t, err)
	assert.Equal(t, "网络状况不佳，画面无法连续传输，连接已中断；可降低画质后重试", requireStreamTerminated(t, process.Wait()))
}

func TestStreamKeepsRunningAfterGracefulTerminationLog(t *testing.T) {
	launcher, _ := newTestLauncher(t)
	launcher.launchGrace = 10 * time.Millisecond
	launcher.logPollInterval = 20 * time.Millisecond
	t.Setenv(helperLogEnv, "00:01:05 - SDL Error (0): Connection terminated: 0\n")
	t.Setenv(helperHangEnv, "1")

	process, err := launcher.Stream(context.Background(), "127.0.0.1:47989", DefaultAppName, nil)

	require.NoError(t, err)

	select {
	case <-process.done:
		t.Fatal("正常结束的日志不能结束 Moonlight")
	case <-time.After(300 * time.Millisecond):
	}

	require.NoError(t, process.Stop())
	assert.NoError(t, process.Wait(), "用户主动结束的会话不返回错误")
}
