// 验证桌面后台停止的结果绑定与失联后的仅清理重试
// 创建日期：2026-12-09
// 修改日期：2026-12-10

package presence

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

type testDesktopRuntimeService struct {
	desklinkv1connect.UnimplementedRuntimeLifecycleServiceHandler
	repository       localapi.RuntimeRepository
	status           *desklinkv1.GetRuntimeStatusResponse
	responseResult   string
	stopRequests     chan *desklinkv1.StopRuntimeRequest
	dropStopResponse bool
	startCalls       atomic.Int32
	denyNextStop     atomic.Bool
}

func (service *testDesktopRuntimeService) GetRuntimeStatus(context.Context, *connect.Request[desklinkv1.GetRuntimeStatusRequest]) (*connect.Response[desklinkv1.GetRuntimeStatusResponse], error) {
	return connect.NewResponse(service.status), nil
}

func (service *testDesktopRuntimeService) StartRuntime(context.Context, *connect.Request[desklinkv1.StartRuntimeRequest]) (*connect.Response[desklinkv1.StartRuntimeResponse], error) {
	service.startCalls.Add(1)

	return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("测试服务仅负责停止"))
}

func (service *testDesktopRuntimeService) StopRuntime(_ context.Context, request *connect.Request[desklinkv1.StopRuntimeRequest]) (*connect.Response[desklinkv1.StopRuntimeResponse], error) {
	service.stopRequests <- request.Msg
	if service.denyNextStop.Swap(false) {
		return nil, connect.NewError(connect.CodeInternal, errors.New("保存停止意图失败"))
	}

	operation := &desklinkv1.RuntimeStopIdentity{
		InstanceId:         service.status.GetInstanceId(),
		RequestId:          request.Msg.GetRequestId(),
		OperationId:        strings.Repeat("f", 64),
		RetryOfInstanceId:  request.Msg.GetRetryOfInstanceId(),
		RetryOfOperationId: request.Msg.GetRetryOfOperationId(),
		ProcessId:          service.status.GetProcessId(),
		ProcessStartedAt:   service.status.GetProcessStartedAt(),
	}
	if service.responseResult != "" {
		if err := writeTestDesktopRuntimeResult(service.repository, operation, service.responseResult); err != nil {
			return nil, err
		}
	}

	if service.dropStopResponse {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("未收到停止应答"))
	}

	return connect.NewResponse(&desklinkv1.StopRuntimeResponse{
		State:     localapi.RuntimeStopping,
		Operation: operation,
	}), nil
}

func writeTestDesktopRuntimeResult(repository localapi.RuntimeRepository, operation *desklinkv1.RuntimeStopIdentity, outcome string) error {
	return repository.SaveStopResult(localapi.RuntimeStopResult{
		Operation:  operation,
		Result:     outcome,
		StartedAt:  time.Now().Add(-time.Second),
		FinishedAt: time.Now(),
		Stages: []localapi.RuntimeStopStage{
			{Name: "受控 Sunshine", Result: outcome, Message: "Sunshine 尚待核验"},
		},
	})
}

func createTestDesktopRuntime(t *testing.T, repository localapi.RuntimeRepository, status *desklinkv1.GetRuntimeStatusResponse, outcome string) (*testDesktopRuntimeService, localapi.Discovery) {
	t.Helper()

	service := &testDesktopRuntimeService{
		repository:     repository,
		status:         status,
		responseResult: outcome,
		stopRequests:   make(chan *desklinkv1.StopRuntimeRequest, 2),
	}
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewRuntimeLifecycleServiceHandler(service))
	token, err := localapi.GenerateToken()
	require.NoError(t, err)
	server := httptest.NewServer(localapi.NewGuard(token, mux))
	t.Cleanup(server.Close)

	return service, localapi.Discovery{Address: server.Listener.Addr().String(), Token: token}
}

func TestRuntimeClientStopsOnLostResponseWithMatchingResult(t *testing.T) {
	repository := localapi.RuntimeRepository{Directory: t.TempDir()}
	status := &desklinkv1.GetRuntimeStatusResponse{InstanceId: strings.Repeat("a", 64), ProcessId: 13, ProcessStartedAt: 101, State: localapi.RuntimeRunning}
	service, discovery := createTestDesktopRuntime(t, repository, status, localapi.RuntimeStopSucceeded)
	service.dropStopResponse = true
	require.NoError(t, localapi.WriteDiscovery(filepath.Join(repository.Directory, localapi.DiscoveryFileName), discovery))

	client := NewRuntimeClient(RuntimeClientOptions{
		Repository: repository,
		Activate:   func(context.Context) error { return errors.New("首次停止不得激活") },
		QueryService: func() (localapi.RuntimeServiceStatus, error) {
			return localapi.RuntimeServiceStatus{IsInstalled: true}, nil
		},
		ProcessStart: func(int64) (uint64, error) { return 0, nil },
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	require.NoError(t, client.Stop(ctx))
	require.Len(t, service.stopRequests, 1)
	result, err := repository.ReadStopResult()
	require.NoError(t, err)
	require.Equal(t, (<-service.stopRequests).GetRequestId(), result.Operation.GetRequestId())
}

func TestRuntimeClientRefusesOldSuccessForDifferentStop(t *testing.T) {
	repository := localapi.RuntimeRepository{Directory: t.TempDir()}
	status := &desklinkv1.GetRuntimeStatusResponse{InstanceId: strings.Repeat("a", 64), ProcessId: 13, ProcessStartedAt: 101, State: localapi.RuntimeRunning}
	service, discovery := createTestDesktopRuntime(t, repository, status, "")
	require.NoError(t, localapi.WriteDiscovery(filepath.Join(repository.Directory, localapi.DiscoveryFileName), discovery))
	require.NoError(t, writeTestDesktopRuntimeResult(repository, &desklinkv1.RuntimeStopIdentity{
		InstanceId:       status.GetInstanceId(),
		RequestId:        strings.Repeat("b", 64),
		OperationId:      strings.Repeat("f", 64),
		ProcessId:        status.GetProcessId(),
		ProcessStartedAt: status.GetProcessStartedAt(),
	}, localapi.RuntimeStopSucceeded))

	client := NewRuntimeClient(RuntimeClientOptions{
		Repository: repository,
		Activate:   func(context.Context) error { return errors.New("首次停止不得激活") },
		QueryService: func() (localapi.RuntimeServiceStatus, error) {
			return localapi.RuntimeServiceStatus{IsInstalled: true}, nil
		},
		ProcessStart: func(int64) (uint64, error) { return 0, nil },
	})
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()

	require.ErrorContains(t, client.Stop(ctx), "未取得本次后台停止结果")
	require.Len(t, service.stopRequests, 1)
}

func TestRuntimeClientExplicitRetryStartsOnlyReplacementStop(t *testing.T) {
	repository := localapi.RuntimeRepository{Directory: t.TempDir()}
	discoveryPath := filepath.Join(repository.Directory, localapi.DiscoveryFileName)
	_, discovery := createTestDesktopRuntime(t, repository, &desklinkv1.GetRuntimeStatusResponse{
		InstanceId: strings.Repeat("a", 64), ProcessId: 13, ProcessStartedAt: 101, State: localapi.RuntimeRunning,
	}, localapi.RuntimeStopFailedResult)
	require.NoError(t, localapi.WriteDiscovery(discoveryPath, discovery))

	var activationCalls int
	var replacement *testDesktopRuntimeService
	client := NewRuntimeClient(RuntimeClientOptions{
		Repository: repository,
		Activate: func(context.Context) error {
			activationCalls++
			previous, err := repository.ReadStopResult()
			require.NoError(t, err)
			service, replacementDiscovery := createTestDesktopRuntime(t, repository, &desklinkv1.GetRuntimeStatusResponse{
				InstanceId: strings.Repeat("c", 64), ProcessId: 17, ProcessStartedAt: 102,
				State: localapi.RuntimeRetryOnly, StopOperation: previous.Operation,
			}, localapi.RuntimeStopSucceeded)
			replacement = service

			return localapi.WriteDiscovery(discoveryPath, replacementDiscovery)
		},
		QueryService: func() (localapi.RuntimeServiceStatus, error) {
			return localapi.RuntimeServiceStatus{IsInstalled: true}, nil
		},
		ProcessStart: func(int64) (uint64, error) { return 0, nil },
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	require.ErrorContains(t, client.Stop(ctx), "Sunshine 尚待核验")
	previous, err := repository.ReadStopResult()
	require.NoError(t, err)
	require.NoError(t, localapi.RemoveDiscovery(discoveryPath))
	require.NoError(t, client.Stop(ctx))
	require.Equal(t, 1, activationCalls)
	require.Zero(t, replacement.startCalls.Load())
	require.Len(t, replacement.stopRequests, 1)

	request := <-replacement.stopRequests
	require.Equal(t, previous.Operation.GetInstanceId(), request.GetRetryOfInstanceId())
	require.Equal(t, previous.Operation.GetOperationId(), request.GetRetryOfOperationId())
	require.NotEqual(t, previous.Operation.GetRequestId(), request.GetRequestId())
}

func TestRuntimeClientKeepsPreviousOperationWhenReplacementRejectsStop(t *testing.T) {
	repository := localapi.RuntimeRepository{Directory: t.TempDir()}
	discoveryPath := filepath.Join(repository.Directory, localapi.DiscoveryFileName)
	previousOperation := &desklinkv1.RuntimeStopIdentity{
		InstanceId:       strings.Repeat("a", 64),
		RequestId:        strings.Repeat("b", 64),
		OperationId:      strings.Repeat("c", 64),
		ProcessId:        13,
		ProcessStartedAt: 101,
	}
	require.NoError(t, writeTestDesktopRuntimeResult(repository, previousOperation, localapi.RuntimeStopFailedResult))

	service, discovery := createTestDesktopRuntime(t, repository, &desklinkv1.GetRuntimeStatusResponse{
		InstanceId:       strings.Repeat("d", 64),
		ProcessId:        17,
		ProcessStartedAt: 102,
		State:            localapi.RuntimeRetryOnly,
		StopOperation:    previousOperation,
	}, localapi.RuntimeStopSucceeded)
	service.denyNextStop.Store(true)
	require.NoError(t, localapi.WriteDiscovery(discoveryPath, discovery))
	client := NewRuntimeClient(RuntimeClientOptions{
		Repository: repository,
		QueryService: func() (localapi.RuntimeServiceStatus, error) {
			return localapi.RuntimeServiceStatus{IsInstalled: true}, nil
		},
		ProcessStart: func(int64) (uint64, error) { return 0, nil },
	})
	client.recoverPreviousStop(previousOperation)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	require.ErrorContains(t, client.Stop(ctx), "保存停止意图失败")
	require.NoError(t, client.Stop(ctx))
	require.Len(t, service.stopRequests, 2)
	for range 2 {
		request := <-service.stopRequests
		require.Equal(t, previousOperation.GetInstanceId(), request.GetRetryOfInstanceId())
		require.Equal(t, previousOperation.GetOperationId(), request.GetRetryOfOperationId())
	}
}

func TestRuntimeClientWaitsForInaccessibleProcessToExit(t *testing.T) {
	repository := localapi.RuntimeRepository{Directory: t.TempDir()}
	status := &desklinkv1.GetRuntimeStatusResponse{
		InstanceId: strings.Repeat("a", 64), ProcessId: 13, ProcessStartedAt: 101, State: localapi.RuntimeRunning,
	}
	_, discovery := createTestDesktopRuntime(t, repository, status, localapi.RuntimeStopSucceeded)
	require.NoError(t, localapi.WriteDiscovery(filepath.Join(repository.Directory, localapi.DiscoveryFileName), discovery))

	var processChecks int
	client := NewRuntimeClient(RuntimeClientOptions{
		Repository: repository,
		QueryService: func() (localapi.RuntimeServiceStatus, error) {
			return localapi.RuntimeServiceStatus{IsInstalled: true}, nil
		},
		ProcessStart: func(processID int64) (uint64, error) {
			require.Equal(t, status.GetProcessId(), processID)
			processChecks++
			if processChecks == 1 {
				return 0, fs.ErrPermission
			}

			return 0, nil
		},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	require.NoError(t, client.Stop(ctx))
	require.Equal(t, 2, processChecks)
}

func TestRuntimeClientExplicitRetryCreatesFreshStopWhenCoreAlreadyIdle(t *testing.T) {
	repository := localapi.RuntimeRepository{Directory: t.TempDir()}
	discoveryPath := filepath.Join(repository.Directory, localapi.DiscoveryFileName)
	previousOperation := &desklinkv1.RuntimeStopIdentity{
		InstanceId: strings.Repeat("a", 64), RequestId: strings.Repeat("b", 64),
		OperationId: strings.Repeat("c", 64), ProcessId: 13, ProcessStartedAt: 101,
	}
	require.NoError(t, writeTestDesktopRuntimeResult(repository, previousOperation, localapi.RuntimeStopSucceeded))

	var activationCalls int
	var replacement *testDesktopRuntimeService
	client := NewRuntimeClient(RuntimeClientOptions{
		Repository: repository,
		Activate: func(context.Context) error {
			activationCalls++
			service, discovery := createTestDesktopRuntime(t, repository, &desklinkv1.GetRuntimeStatusResponse{
				InstanceId: strings.Repeat("d", 64), ProcessId: 17, ProcessStartedAt: 102, State: localapi.RuntimeWaiting,
			}, localapi.RuntimeStopSucceeded)
			replacement = service

			return localapi.WriteDiscovery(discoveryPath, discovery)
		},
		QueryService: func() (localapi.RuntimeServiceStatus, error) {
			return localapi.RuntimeServiceStatus{IsInstalled: true}, nil
		},
		ProcessStart: func(int64) (uint64, error) { return 0, nil },
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	require.ErrorContains(t, client.Stop(ctx), "无法联系后台服务")
	require.Zero(t, activationCalls)

	require.NoError(t, client.Stop(ctx))
	require.Equal(t, 1, activationCalls)
	require.Len(t, replacement.stopRequests, 1)
	require.Zero(t, replacement.startCalls.Load())
	request := <-replacement.stopRequests
	require.True(t, request.GetRequireIdleStop())
	require.Empty(t, request.GetRetryOfOperationId())
	require.NotEqual(t, previousOperation.GetRequestId(), request.GetRequestId())
	result, err := repository.ReadStopResult()
	require.NoError(t, err)
	require.Equal(t, request.GetRequestId(), result.Operation.GetRequestId())
}

func TestRuntimeClientVerifiesFirstDeploymentCancellationWithoutActivation(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		residueErr error
	}{
		{name: "从未安装"},
		{name: "仍有部署残留", residueErr: errors.New("无法核验部署残留")},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var verificationCalls int
			client := NewRuntimeClient(RuntimeClientOptions{
				Repository: localapi.RuntimeRepository{Directory: t.TempDir()},
				QueryService: func() (localapi.RuntimeServiceStatus, error) {
					return localapi.RuntimeServiceStatus{}, nil
				},
				Activate: func(context.Context) error {
					t.Fatal("未安装后台不得触发激活")

					return nil
				},
				VerifyUninstalled: func() error {
					verificationCalls++

					return testCase.residueErr
				},
			})
			if testCase.residueErr == nil {
				require.NoError(t, client.Stop(context.Background()))
			} else {
				require.ErrorIs(t, client.Stop(context.Background()), testCase.residueErr)
				require.ErrorIs(t, client.Stop(context.Background()), testCase.residueErr)
			}

			require.Positive(t, verificationCalls)
		})
	}
}

func TestRuntimeRestoreActivatesMacMaintenanceWithoutDiscovery(t *testing.T) {
	var activationCalls int
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	client := NewRuntimeClient(RuntimeClientOptions{
		Repository:                localapi.RuntimeRepository{Directory: t.TempDir()},
		CanActivateRunningService: true,
		QueryService: func() (localapi.RuntimeServiceStatus, error) {
			return localapi.RuntimeServiceStatus{IsInstalled: true, IsRunning: true}, nil
		},
		Activate: func(context.Context) error {
			activationCalls++
			cancel()

			return nil
		},
	})
	_ = client.restore(ctx)

	require.Equal(t, 1, activationCalls)
}

func TestRuntimeRetryDuringMacMaintenanceChecksPreviousProcessGeneration(t *testing.T) {
	repository := localapi.RuntimeRepository{Directory: t.TempDir()}
	operation := &desklinkv1.RuntimeStopIdentity{
		InstanceId: strings.Repeat("a", 64), RequestId: strings.Repeat("b", 64),
		OperationId: strings.Repeat("c", 64), ProcessId: 13, ProcessStartedAt: 101,
	}
	require.NoError(t, writeTestDesktopRuntimeResult(repository, operation, localapi.RuntimeStopFailedResult))
	var activationCalls int
	processGeneration := operation.GetProcessStartedAt()
	client := NewRuntimeClient(RuntimeClientOptions{
		Repository:                repository,
		CanActivateRunningService: true,
		QueryService: func() (localapi.RuntimeServiceStatus, error) {
			return localapi.RuntimeServiceStatus{IsInstalled: true, IsRunning: true, ProcessID: 17}, nil
		},
		ProcessStart: func(processID int64) (uint64, error) {
			require.Equal(t, operation.GetProcessId(), processID)

			return processGeneration, nil
		},
		Activate: func(context.Context) error {
			activationCalls++

			return errors.New("仅记录唤醒请求")
		},
	})
	client.recoverPreviousStop(operation)

	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	require.Error(t, client.Stop(ctx))
	require.Zero(t, activationCalls)

	processGeneration = 0
	retryCtx, cancelRetry := context.WithTimeout(context.Background(), time.Second)
	defer cancelRetry()
	require.ErrorContains(t, client.Stop(retryCtx), "仅记录唤醒请求")
	require.Equal(t, 1, activationCalls)
}

func TestRuntimeRestorePublishesFailureAndClearsItWhenRunning(t *testing.T) {
	repository := localapi.RuntimeRepository{Directory: t.TempDir()}
	failure := errors.New("本机激活入口拒绝连接")
	queryErr := failure
	client := NewRuntimeClient(RuntimeClientOptions{
		Repository: repository,
		QueryService: func() (localapi.RuntimeServiceStatus, error) {
			return localapi.RuntimeServiceStatus{IsInstalled: true, IsRunning: true}, queryErr
		},
	})
	require.Empty(t, client.RuntimeRecoveryMessage(context.Background()))
	results := make(chan error, 1)

	waitResult := func() error {
		select {
		case err := <-results:
			return err
		case <-time.After(time.Second):
			t.Fatal("未发布恢复结果")

			return nil
		}
	}
	client.Restore(func(err error) { results <- err })
	require.ErrorIs(t, waitResult(), failure)
	require.Equal(t, failure.Error(), client.RuntimeRecoveryMessage(context.Background()))

	status := &desklinkv1.GetRuntimeStatusResponse{
		InstanceId: strings.Repeat("a", 64), ProcessId: 13, ProcessStartedAt: 101, State: localapi.RuntimeRunning,
	}
	_, discovery := createTestDesktopRuntime(t, repository, status, "")
	require.NoError(t, localapi.WriteDiscovery(filepath.Join(repository.Directory, localapi.DiscoveryFileName), discovery))
	queryErr = nil
	require.Empty(t, client.RuntimeRecoveryMessage(context.Background()), "后来成功启动也应清除先前的恢复提示")

	client.Restore(func(err error) { results <- err })
	require.NoError(t, waitResult())
	require.Empty(t, client.RuntimeRecoveryMessage(context.Background()))
}

func TestRuntimeOpenTimeoutCoversCoreStartupWithSlowSunshine(t *testing.T) {
	// 实机 Windows x64 上后台服务从启动到报告运行中用时约 40 秒，其中 Sunshine 编码器探测约 35 秒，Sunshine 启动上限为 90 秒
	measuredCoreStartup := 40 * time.Second
	sunshineStartLimit := 90 * time.Second

	require.Greater(t, runtimeOpenTimeout, measuredCoreStartup, "打开应用时等待后台恢复的时长短于实测服务启动耗时，会先显示超时再自行恢复")
	require.GreaterOrEqual(t, runtimeOpenTimeout, sunshineStartLimit, "等待时长需覆盖 Sunshine 启动上限")
}
