// winservice 服务处理器的测试，用模拟的 ChangeRequest 通道驱动 Execute
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package winservice

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows/svc"
)

const testWaitTimeout = 5 * time.Second

// executeResult 是 Execute 返回的 svcSpecificEC 与退出码。
type executeResult struct {
	isServiceSpecific bool
	exitCode          uint32
}

// startExecute 在 goroutine 中运行 Execute，返回请求通道、状态通道与结果通道。
func startExecute(t *testing.T, run func(ctx context.Context) error) (chan svc.ChangeRequest, chan svc.Status, chan executeResult) {
	t.Helper()

	requests := make(chan svc.ChangeRequest, 4)
	statuses := make(chan svc.Status, 16)
	results := make(chan executeResult, 1)

	go func() {
		handler := &serviceHandler{
			run: run,
			getStartReason: func() (svc.StartReason, error) {
				return svc.StartReasonTrigger, nil
			},
		}
		isServiceSpecific, exitCode := handler.Execute(nil, requests, statuses)
		results <- executeResult{isServiceSpecific: isServiceSpecific, exitCode: exitCode}
	}()

	return requests, statuses, results
}

// waitStatus 读取下一个状态，超时则让测试失败。
func waitStatus(t *testing.T, statuses <-chan svc.Status) svc.Status {
	t.Helper()

	select {
	case status := <-statuses:
		return status
	case <-time.After(testWaitTimeout):
		t.Fatal("等待状态上报超时")

		return svc.Status{}
	}
}

// waitResult 读取 Execute 的返回值，超时则让测试失败。
func waitResult(t *testing.T, results <-chan executeResult) executeResult {
	t.Helper()

	select {
	case result := <-results:
		return result
	case <-time.After(testWaitTimeout):
		t.Fatal("等待 Execute 返回超时")

		return executeResult{}
	}
}

func TestExecuteCancelsContextAndReportsStoppedOnStop(t *testing.T) {
	for _, command := range []svc.Cmd{svc.Stop, svc.Shutdown} {
		runStarted := make(chan struct{})
		runExited := make(chan struct{})
		canceled := false

		requests, statuses, results := startExecute(t, func(ctx context.Context) error {
			close(runStarted)
			<-ctx.Done()

			canceled = ctx.Err() != nil

			close(runExited)

			return nil
		})

		assert.Equal(t, svc.StartPending, waitStatus(t, statuses).State)

		running := waitStatus(t, statuses)
		assert.Equal(t, svc.Running, running.State)
		assert.Equal(t, acceptedCommands, running.Accepts)

		<-runStarted
		requests <- svc.ChangeRequest{Cmd: command}

		stopPending := waitStatus(t, statuses)
		assert.Equal(t, svc.StopPending, stopPending.State)
		assert.Equal(t, stopWaitHintMillis, stopPending.WaitHint)

		assert.Equal(t, svc.Stopped, waitStatus(t, statuses).State)

		select {
		case <-runExited:
		default:
			t.Fatal("报告 stopped 之前 run 还没有返回")
		}

		assert.True(t, canceled)
		assert.Equal(t, executeResult{}, waitResult(t, results))
	}
}

func TestExecuteWaitsForRunToReturnBeforeReportingStopped(t *testing.T) {
	release := make(chan struct{})

	requests, statuses, results := startExecute(t, func(ctx context.Context) error {
		<-ctx.Done()
		<-release

		return nil
	})

	waitStatus(t, statuses)
	waitStatus(t, statuses)

	requests <- svc.ChangeRequest{Cmd: svc.Stop}

	assert.Equal(t, svc.StopPending, waitStatus(t, statuses).State)

	select {
	case status := <-statuses:
		t.Fatalf("run 返回前不应再上报状态，实际收到 %v", status.State)
	case <-time.After(100 * time.Millisecond):
	}

	close(release)

	assert.Equal(t, svc.Stopped, waitStatus(t, statuses).State)
	assert.Equal(t, executeResult{}, waitResult(t, results))
}

func TestExecuteEchoesCurrentStatusOnInterrogate(t *testing.T) {
	requests, statuses, results := startExecute(t, func(ctx context.Context) error {
		<-ctx.Done()

		return nil
	})

	waitStatus(t, statuses)
	waitStatus(t, statuses)

	current := svc.Status{State: svc.Running, Accepts: acceptedCommands}
	requests <- svc.ChangeRequest{Cmd: svc.Interrogate, CurrentStatus: current}

	assert.Equal(t, current, waitStatus(t, statuses))

	requests <- svc.ChangeRequest{Cmd: svc.Stop}
	waitStatus(t, statuses)
	waitStatus(t, statuses)
	waitResult(t, results)
}

func TestExecuteReturnsFailureExitCodeWhenRunFails(t *testing.T) {
	_, statuses, results := startExecute(t, func(ctx context.Context) error {
		return errors.New("启动失败")
	})

	waitStatus(t, statuses)

	assert.Equal(t, executeResult{exitCode: runFailedExitCode}, waitResult(t, results))
}

func TestExecuteUsesStartReasonBeforeRunning(t *testing.T) {
	launchReasons := make(chan LaunchReason, 1)
	_, statuses, results := startExecute(t, func(ctx context.Context) error {
		reason, isService := GetLaunchReason(ctx)
		assert.True(t, isService)
		launchReasons <- reason

		return nil
	})

	waitStatus(t, statuses)
	require.Equal(t, executeResult{}, waitResult(t, results))
	assert.Equal(t, LaunchTrigger, <-launchReasons)
}

func TestConvertLaunchReasonRequiresUnambiguousSCMValue(t *testing.T) {
	assert.Equal(t, LaunchAuto, convertLaunchReason(svc.StartReasonAuto))
	assert.Equal(t, LaunchDelayedAuto, convertLaunchReason(svc.StartReasonDelayedAuto))
	assert.Equal(t, LaunchDemand, convertLaunchReason(svc.StartReasonDemand))
	assert.Equal(t, LaunchRestartOnFailure, convertLaunchReason(svc.StartReasonRestartOnFailure))
	assert.Equal(t, LaunchTrigger, convertLaunchReason(svc.StartReasonTrigger))
	assert.Equal(t, LaunchTrigger, convertLaunchReason(svc.StartReasonDemand|svc.StartReasonTrigger))
	assert.Equal(t, LaunchUnknown, convertLaunchReason(svc.StartReasonAuto|svc.StartReasonTrigger))
	assert.Equal(t, LaunchUnknown, convertLaunchReason(0))
	assert.Equal(t, LaunchUnknown, convertLaunchReason(0x20))
}

func TestQueryLaunchReasonTreatsFailedLookupAsUnknown(t *testing.T) {
	handler := &serviceHandler{
		getStartReason: func() (svc.StartReason, error) {
			return svc.StartReasonAuto, errors.New("无法读取 SCM 状态")
		},
	}
	assert.Equal(t, LaunchUnknown, handler.queryLaunchReason())
}

func TestRunExecutesInForegroundWhenNotStartedByScm(t *testing.T) {
	expected := errors.New("前台运行结果")
	called := false

	err := Run("desk-link", func(ctx context.Context) error {
		called = true

		assert.NoError(t, ctx.Err())
		_, isService := GetLaunchReason(ctx)
		assert.False(t, isService)

		return expected
	})

	require.ErrorIs(t, err, expected)
	assert.True(t, called)
}
