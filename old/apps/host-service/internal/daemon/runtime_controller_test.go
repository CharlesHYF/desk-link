// 验证后台启停受理、认证边界和持久停止证据
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package daemon

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/winservice"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

type slowRuntimeNode struct {
	*fakeServiceNode
	entered   chan struct{}
	cancelled chan struct{}
	finish    chan struct{}
	exited    chan struct{}
	stops     atomic.Int32
}

func (node *slowRuntimeNode) Start(ctx context.Context) error {
	close(node.entered)
	<-ctx.Done()
	close(node.cancelled)
	<-node.finish
	close(node.exited)

	return nil
}

func (node *slowRuntimeNode) Stop() error {
	node.stops.Add(1)
	select {
	case <-node.exited:
		return nil
	default:
		return errors.New("节点启动未完成前不允许关闭")
	}
}

func newTestRuntimeController(directory, state string) *runtimeController {
	return &runtimeController{
		repository:     localapi.RuntimeRepository{Directory: directory},
		bootSession:    "test-boot",
		instanceID:     strings.Repeat("a", 64),
		processID:      410,
		processStarted: 9991,
		state:          state,
		started:        make(chan struct{}),
		stopRequested:  make(chan struct{}),
	}
}

func serveTestRuntime(t *testing.T, controller *runtimeController) (desklinkv1connect.RuntimeLifecycleServiceClient, string) {
	t.Helper()

	mux := http.NewServeMux()
	controller.mount(mux)
	token, err := localapi.GenerateToken()
	require.NoError(t, err)
	server := httptest.NewServer(localapi.NewGuard(token, mux))
	t.Cleanup(server.Close)

	return localapi.NewRuntimeClient(localapi.Discovery{Address: server.Listener.Addr().String(), Token: token}), server.URL
}

func TestRuntimeStopPersistsBeforeAcceptanceAndReturnsSameOperation(t *testing.T) {
	controller := newTestRuntimeController(t.TempDir(), localapi.RuntimeRunning)
	client, address := serveTestRuntime(t, controller)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	untrusted := desklinkv1connect.NewRuntimeLifecycleServiceClient(http.DefaultClient, address)
	_, deniedErr := untrusted.GetRuntimeStatus(ctx, connect.NewRequest(&desklinkv1.GetRuntimeStatusRequest{}))
	require.Error(t, deniedErr)
	require.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(deniedErr))

	request := &desklinkv1.StopRuntimeRequest{
		InstanceId: controller.instanceID,
		RequestId:  strings.Repeat("b", 64),
	}
	response, err := client.StopRuntime(ctx, connect.NewRequest(request))
	require.NoError(t, err)

	intent, err := controller.repository.ReadIntent()
	require.NoError(t, err)
	require.Equal(t, localapi.RuntimeStoppedIntent, intent.DesiredState)
	require.True(t, localapi.MatchesRuntimeStop(intent.StopOperation, response.Msg.GetOperation()))
	select {
	case <-controller.stopRequested:
	case <-ctx.Done():
		t.Fatal("停止答复完成后未通知停止任务")
	}

	repeated, err := client.StopRuntime(ctx, connect.NewRequest(request))
	require.NoError(t, err)
	require.True(t, localapi.MatchesRuntimeStop(response.Msg.GetOperation(), repeated.Msg.GetOperation()))
}

func TestRuntimeStopDoesNotBeginWhenIntentCannotBeSaved(t *testing.T) {
	controller := newTestRuntimeController(filepath.Join(t.TempDir(), "missing"), localapi.RuntimeRunning)
	client, _ := serveTestRuntime(t, controller)

	_, err := client.StopRuntime(context.Background(), connect.NewRequest(&desklinkv1.StopRuntimeRequest{
		InstanceId: controller.instanceID,
		RequestId:  strings.Repeat("b", 64),
	}))
	require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	require.Nil(t, controller.stopOperation)

	select {
	case <-controller.stopRequested:
		t.Fatal("持久化失败后错误启动停止任务")
	default:
	}
}

func TestRuntimeCrossInstanceRetryMustMatchFailedOperationAndKeepsStopped(t *testing.T) {
	controller := newTestRuntimeController(t.TempDir(), localapi.RuntimeRetryOnly)
	previous := &desklinkv1.RuntimeStopIdentity{
		InstanceId:       strings.Repeat("a1", 32),
		RequestId:        strings.Repeat("a2", 32),
		OperationId:      strings.Repeat("a3", 32),
		ProcessId:        410,
		ProcessStartedAt: 1001,
	}
	controller.previousStop = previous
	require.NoError(t, controller.repository.SaveIntent(localapi.RuntimeIntent{
		BootSession:   controller.bootSession,
		DesiredState:  localapi.RuntimeStoppedIntent,
		StopOperation: previous,
	}))

	client, _ := serveTestRuntime(t, controller)
	ctx := context.Background()
	_, err := client.StartRuntime(ctx, connect.NewRequest(&desklinkv1.StartRuntimeRequest{InstanceId: controller.instanceID}))
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))

	retry := &desklinkv1.StopRuntimeRequest{
		InstanceId:         controller.instanceID,
		RequestId:          strings.Repeat("f", 64),
		RetryOfInstanceId:  previous.GetInstanceId(),
		RetryOfOperationId: strings.Repeat("bad1", 16),
	}
	_, err = client.StopRuntime(ctx, connect.NewRequest(retry))
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))

	retry.RetryOfOperationId = previous.GetOperationId()
	reply, err := client.StopRuntime(ctx, connect.NewRequest(retry))
	require.NoError(t, err)
	require.NotEqual(t, previous.GetOperationId(), reply.Msg.GetOperation().GetOperationId())
	require.Equal(t, previous.GetOperationId(), reply.Msg.GetOperation().GetRetryOfOperationId())

	intent, err := controller.repository.ReadIntent()
	require.NoError(t, err)
	require.Equal(t, localapi.RuntimeStoppedIntent, intent.DesiredState)
	require.True(t, localapi.MatchesRuntimeStop(intent.StopOperation, reply.Msg.GetOperation()))
}

func TestRuntimeRunPublishesVerifiedResultAndStopsNode(t *testing.T) {
	controller := newTestRuntimeController(t.TempDir(), localapi.RuntimeStarting)
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	options := newServiceOptions(node, filepath.Join(controller.repository.Directory, localapi.DiscoveryFileName), "")
	options.runtime = controller

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	finished := make(chan error, 1)
	go func() { finished <- Run(ctx, logger, options) }()

	var client desklinkv1connect.RuntimeLifecycleServiceClient
	require.Eventually(t, func() bool {
		discovery, err := controller.repository.ReadRuntimeDiscovery()
		if err != nil {
			return false
		}

		client = localapi.NewRuntimeClient(discovery)
		status, err := client.GetRuntimeStatus(ctx, connect.NewRequest(&desklinkv1.GetRuntimeStatusRequest{}))

		return err == nil && status.Msg.GetState() == localapi.RuntimeRunning
	}, 3*time.Second, 10*time.Millisecond)

	stop, err := client.StopRuntime(ctx, connect.NewRequest(&desklinkv1.StopRuntimeRequest{
		InstanceId: controller.instanceID,
		RequestId:  strings.Repeat("d", 64),
	}))
	require.NoError(t, err)
	select {
	case err := <-finished:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("已确认停止后后台未退出")
	}

	result, err := controller.repository.ReadStopResult()
	require.NoError(t, err)
	require.Equal(t, localapi.RuntimeStopSucceeded, result.Result)
	require.True(t, localapi.MatchesRuntimeStop(result.Operation, stop.Msg.GetOperation()))
	require.Equal(t, 1, node.stopCount)
}

func TestRuntimeLaunchPolicyUsesVerifiedSourceAndCurrentIntent(t *testing.T) {
	intent := localapi.RuntimeIntent{BootSession: "previous", DesiredState: localapi.RuntimeStoppedIntent}
	require.False(t, shouldLaunchBusiness(true, winservice.LaunchUnknown, "previous", intent, nil))
	require.True(t, shouldLaunchBusiness(true, winservice.LaunchUnknown, "current", intent, nil))
	require.False(t, shouldLaunchBusiness(true, winservice.LaunchUnknown, "current", intent, errors.New("记录不可核验")))
	require.False(t, shouldLaunchBusiness(false, winservice.LaunchTrigger, "current", intent, nil))
	require.True(t, shouldLaunchBusiness(false, winservice.LaunchAuto, "current", intent, nil))
	require.False(t, shouldLaunchBusiness(false, winservice.LaunchRestartOnFailure, "previous", intent, nil))
}

func TestRuntimeIdleStopRequiresSuccessfulStopInCurrentBoot(t *testing.T) {
	previous := &desklinkv1.RuntimeStopIdentity{
		InstanceId:       strings.Repeat("1", 64),
		RequestId:        strings.Repeat("2", 64),
		OperationId:      strings.Repeat("3", 64),
		ProcessId:        91,
		ProcessStartedAt: 818,
	}
	cases := []struct {
		name         string
		state        string
		bootSession  string
		outcome      string
		shouldAccept bool
	}{
		{name: "本次系统内已停止", state: localapi.RuntimeWaiting, bootSession: "test-boot", outcome: localapi.RuntimeStopSucceeded, shouldAccept: true},
		{name: "其他系统启动代次", state: localapi.RuntimeWaiting, bootSession: "previous-boot", outcome: localapi.RuntimeStopSucceeded},
		{name: "缺少可信意图", state: localapi.RuntimeWaiting},
		{name: "失败需关联原操作", state: localapi.RuntimeRetryOnly, bootSession: "test-boot", outcome: localapi.RuntimeStopFailedResult},
		{name: "业务已启动", state: localapi.RuntimeStarting, bootSession: "test-boot", outcome: localapi.RuntimeStopSucceeded},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			controller := newTestRuntimeController(t.TempDir(), testCase.state)
			if testCase.bootSession != "" {
				require.NoError(t, controller.repository.SaveIntent(localapi.RuntimeIntent{
					BootSession: testCase.bootSession, DesiredState: localapi.RuntimeStoppedIntent, StopOperation: previous,
				}))
				require.NoError(t, controller.repository.SaveStopResult(localapi.RuntimeStopResult{
					Operation: previous, Result: testCase.outcome, StartedAt: time.Now().Add(-time.Second), FinishedAt: time.Now(),
					Stages: []localapi.RuntimeStopStage{{Name: "受控 Sunshine", Result: testCase.outcome}},
				}))
			}

			client, _ := serveTestRuntime(t, controller)
			response, err := client.StopRuntime(context.Background(), connect.NewRequest(&desklinkv1.StopRuntimeRequest{
				InstanceId: controller.instanceID, RequestId: strings.Repeat("4", 64), RequireIdleStop: true,
			}))
			if !testCase.shouldAccept {
				require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
				operation, _ := controller.currentStop()
				require.Nil(t, operation)

				return
			}

			require.NoError(t, err)
			require.NotEqual(t, previous.GetOperationId(), response.Msg.GetOperation().GetOperationId())
			intent, err := controller.repository.ReadIntent()
			require.NoError(t, err)
			require.Equal(t, testCase.bootSession, intent.BootSession)
			require.Equal(t, localapi.RuntimeStoppedIntent, intent.DesiredState)
			require.True(t, localapi.MatchesRuntimeStop(intent.StopOperation, response.Msg.GetOperation()))
		})
	}
}

func TestRuntimeStopWhileNodeIsStarting(t *testing.T) {
	t.Run("系统启动", func(t *testing.T) { verifyStopWhileRuntimeNodeIsStarting(t, false) })
	t.Run("本机认证启动", func(t *testing.T) { verifyStopWhileRuntimeNodeIsStarting(t, true) })
}

func verifyStopWhileRuntimeNodeIsStarting(t *testing.T, isActivated bool) {
	t.Helper()

	controller := newTestRuntimeController(t.TempDir(), localapi.RuntimeStarting)
	node := &slowRuntimeNode{
		fakeServiceNode: &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()},
		entered:         make(chan struct{}),
		cancelled:       make(chan struct{}),
		finish:          make(chan struct{}),
		exited:          make(chan struct{}),
	}
	options := newServiceOptions(node.fakeServiceNode, filepath.Join(controller.repository.Directory, localapi.DiscoveryFileName), "")
	options.NewTailnetNode = func(tailnet.Config) (TailnetNode, error) { return node, nil }
	options.runtime = controller
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var activationDiscovery localapi.Discovery
	if isActivated {
		controller.state = localapi.RuntimeWaiting
		control, err := startRuntimeControlServer(controller)
		require.NoError(t, err)
		defer func() { _ = control.stop(context.Background()) }()

		activationDiscovery, err = controller.repository.ReadRuntimeDiscovery()
		require.NoError(t, err)
		client := localapi.NewRuntimeClient(activationDiscovery)
		_, err = client.StartRuntime(ctx, connect.NewRequest(&desklinkv1.StartRuntimeRequest{
			InstanceId: controller.instanceID,
		}))
		require.NoError(t, err)
		require.NoError(t, control.waitForAuthentication(ctx, controller))
		require.True(t, controller.canContinueAfterAuthentication(nil))
		options.runtimeControl = control
	}

	done := make(chan error, 1)
	go func() { done <- Run(ctx, slog.New(slog.DiscardHandler), options) }()
	defer func() {
		cancel()
		select {
		case <-node.finish:
		default:
			close(node.finish)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(time.Second):
			t.Error("测试后台仍未结束")
		}
	}()

	select {
	case <-node.entered:
	case <-ctx.Done():
		t.Fatal("未进入节点启动阶段")
	}

	discovery, err := controller.repository.ReadRuntimeDiscovery()
	require.NoError(t, err, "节点启动中必须已发布认证停止入口")
	if isActivated {
		require.Equal(t, activationDiscovery, discovery)
	}

	client := localapi.NewRuntimeClient(discovery)
	status, err := client.GetRuntimeStatus(ctx, connect.NewRequest(&desklinkv1.GetRuntimeStatusRequest{}))
	require.NoError(t, err)
	require.Equal(t, localapi.RuntimeStarting, status.Msg.GetState())
	stop, err := client.StopRuntime(ctx, connect.NewRequest(&desklinkv1.StopRuntimeRequest{
		InstanceId: status.Msg.GetInstanceId(), RequestId: strings.Repeat("b", 64),
	}))
	require.NoError(t, err)

	select {
	case <-node.cancelled:
	case <-ctx.Done():
		t.Fatal("已受理停止却未向启动任务发取消信号")
	}
	require.Zero(t, node.stops.Load())
	stopping, err := client.GetRuntimeStatus(ctx, connect.NewRequest(&desklinkv1.GetRuntimeStatusRequest{}))
	require.NoError(t, err)
	require.Equal(t, localapi.RuntimeStopping, stopping.Msg.GetState())
	require.True(t, localapi.MatchesRuntimeStop(stopping.Msg.GetStopOperation(), stop.Msg.GetOperation()))

	_, err = controller.repository.ReadStopResult()
	require.Error(t, err, "真实启动未返回时不能发布完成结果")
	close(node.finish)
	require.Eventually(t, func() bool {
		result, readErr := controller.repository.ReadStopResult()

		return readErr == nil && result.Result == localapi.RuntimeStopSucceeded &&
			localapi.MatchesRuntimeStop(result.Operation, stop.Msg.GetOperation())
	}, 4*time.Second, 10*time.Millisecond)
	require.EqualValues(t, 1, node.stops.Load())
}
