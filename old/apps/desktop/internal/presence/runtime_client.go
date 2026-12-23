// 桌面原生客户端启停后台服务并从系统核验停止
// 创建日期：2026-12-09
// 修改日期：2026-12-10

package presence

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

const (
	// runtimeOpenTimeout 覆盖后台服务启动全程，服务等 Sunshine 健康检查通过（上限 90 秒）后才报告运行中
	runtimeOpenTimeout            = 120 * time.Second
	runtimeRetryActivationTimeout = 5 * time.Second
	runtimeCallTimeout            = 2 * time.Second
	runtimePollInterval           = 180 * time.Millisecond
)

// RuntimeClientOptions 定义桌面可以使用的本机激活与只读核验能力。
type RuntimeClientOptions struct {
	Repository                localapi.RuntimeRepository
	Activate                  func(context.Context) error
	QueryService              func() (localapi.RuntimeServiceStatus, error)
	ProcessStart              func(int64) (uint64, error)
	VerifyUninstalled         func() error
	CanActivateRunningService bool
}

type desktopStopAttempt struct {
	instanceID     string
	requestID      string
	processID      int64
	processStarted uint64
	operation      *desklinkv1.RuntimeStopIdentity
	retryOf        *desklinkv1.RuntimeStopIdentity
	requiresIdle   bool
	hasFailed      bool
}

// RuntimeClient 仅供桌面 Go 使用，以受保护的发现文件识别后台实例。
type RuntimeClient struct {
	mutex           sync.Mutex
	options         RuntimeClientOptions
	stop            *desktopStopAttempt
	cancelRestore   context.CancelFunc
	isRestoring     bool
	isStopping      bool
	canRetryIdle    bool
	hasVerifiedStop bool
	restoreError    error
	restoreVersion  uint64
}

// ErrRuntimeStopNeedsRetry 表示后台上一次明确停止仍待用户核验或重试。
var ErrRuntimeStopNeedsRetry = errors.New("上次退出尚未清理完成，请重试退出")

// NewRuntimeClient 创建尚未发起任何业务激活的本机客户端。
func NewRuntimeClient(options RuntimeClientOptions) *RuntimeClient {
	return &RuntimeClient{options: options}
}

// Restore 处理普通用户明确打开应用时的后台恢复，重复请求共用一次恢复。
func (client *RuntimeClient) Restore(onComplete func(error)) {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.isStopping || client.isRestoring {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), runtimeOpenTimeout)
	client.isRestoring = true
	client.cancelRestore = cancel
	go func() {
		err := client.restore(ctx)
		cancel()

		client.mutex.Lock()
		client.isRestoring = false
		client.cancelRestore = nil
		isStopping := client.isStopping
		if !isStopping {
			client.restoreError = err
			client.restoreVersion++
		}

		client.mutex.Unlock()

		if !isStopping && onComplete != nil {
			onComplete(err)
		}
	}()
}

// RuntimeRecoveryMessage 返回最近一次明确打开的失败原因，业务已就绪时清除该提示。
func (client *RuntimeClient) RuntimeRecoveryMessage(ctx context.Context) string {
	client.mutex.Lock()
	restoreErr := client.restoreError
	version := client.restoreVersion
	isStopping := client.isStopping
	client.mutex.Unlock()

	if isStopping || restoreErr == nil || errors.Is(restoreErr, ErrRuntimeStopNeedsRetry) {
		return ""
	}

	status, _, err := client.getStatus(ctx)
	if err != nil || status.GetState() != localapi.RuntimeRunning {
		return restoreErr.Error()
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if client.restoreVersion == version {
		client.restoreError = nil
	}

	if client.restoreError == nil || errors.Is(client.restoreError, ErrRuntimeStopNeedsRetry) {
		return ""
	}

	return client.restoreError.Error()
}

func (client *RuntimeClient) restore(ctx context.Context) error {
	service, err := client.options.QueryService()
	if err != nil {
		return err
	}

	if !service.IsInstalled {
		return nil
	}

	var hasActivated bool
	var hasSubmittedStart bool
	var statusErr error
	for ctx.Err() == nil {
		status, endpoint, err := client.getStatus(ctx)
		statusErr = err
		if err == nil {
			switch status.GetState() {
			case localapi.RuntimeRunning:
				return nil
			case localapi.RuntimeRetryOnly:
				client.recoverPreviousStop(status.GetStopOperation())

				return ErrRuntimeStopNeedsRetry
			case localapi.RuntimeWaiting:
				if !hasSubmittedStart {
					callCtx, cancel := context.WithTimeout(ctx, runtimeCallTimeout)
					_, callErr := endpoint.StartRuntime(callCtx, connect.NewRequest(&desklinkv1.StartRuntimeRequest{
						InstanceId: status.GetInstanceId(),
					}))
					cancel()

					if callErr != nil && (connect.CodeOf(callErr) == connect.CodeFailedPrecondition ||
						connect.CodeOf(callErr) == connect.CodeInternal || connect.CodeOf(callErr) == connect.CodeInvalidArgument) {
						return callErr
					}

					hasSubmittedStart = callErr == nil
				}
			}
		} else if !hasActivated && client.canActivateService(service) {
			if err := client.options.Activate(ctx); err != nil {
				return err
			}

			hasActivated = true
		}

		if !waitRuntimePoll(ctx) {
			break
		}

		if refreshed, queryErr := client.options.QueryService(); queryErr == nil {
			service = refreshed
		}
	}

	return fmt.Errorf("等待后台恢复超时: %w", errors.Join(ctx.Err(), statusErr))
}

func (client *RuntimeClient) recoverPreviousStop(operation *desklinkv1.RuntimeStopIdentity) {
	if !localapi.IsRuntimeStopIdentity(operation) {
		return
	}

	client.mutex.Lock()
	defer client.mutex.Unlock()

	if !client.isStopping {
		client.stop = previousDesktopStopAttempt(operation)
	}
}

// StopRestoring 暂停同一桌面实例的后台恢复入口。
func (client *RuntimeClient) StopRestoring() {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	client.isStopping = true
	if client.cancelRestore != nil {
		client.cancelRestore()
	}
}

// HasVerifiedStop 返回是否已核验本次后台停止结果及原进程退出。
func (client *RuntimeClient) HasVerifiedStop() bool {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	return client.hasVerifiedStop
}

// Stop 停止当前后台实例，明确重试时允许唤醒只做清理的替代实例。
func (client *RuntimeClient) Stop(ctx context.Context) error {
	client.StopRestoring()

	client.mutex.Lock()
	attempt := client.stop
	client.mutex.Unlock()

	if attempt != nil {
		if result, err := client.options.Repository.ReadStopResult(); err == nil && attempt.matchesResult(result) {
			attempt.operation = result.Operation
			if result.Result == localapi.RuntimeStopSucceeded {
				return client.verifyStopped(ctx, attempt)
			}

			attempt.hasFailed = true
		}

		if !attempt.hasFailed {
			if result, endpoint, err := client.getStatus(ctx); err == nil && result.GetInstanceId() == attempt.instanceID && attempt.operation == nil {
				return client.submitStop(ctx, attempt, endpoint)
			}
		}

		return client.retryStoppedCore(ctx, attempt)
	}

	status, endpoint, err := client.getStatus(ctx)
	if err != nil {
		service, queryErr := client.options.QueryService()
		if queryErr != nil {
			return errors.Join(err, queryErr)
		}

		if !service.IsInstalled && client.options.VerifyUninstalled != nil {
			return client.options.VerifyUninstalled()
		}

		if service.IsInstalled && client.markIdleStopRetry() && client.canActivateService(service) {
			return client.retryStoppedCore(ctx, nil)
		}

		return fmt.Errorf("无法联系后台服务核验停止: %w", err)
	}

	if status.GetState() == localapi.RuntimeRetryOnly {
		if operation := status.GetStopOperation(); localapi.IsRuntimeStopIdentity(operation) {
			client.storeAttempt(previousDesktopStopAttempt(operation))
		}

		return ErrRuntimeStopNeedsRetry
	}

	attempt, err = newDesktopStopAttempt(status)
	if err != nil {
		return err
	}

	return client.submitStop(ctx, attempt, endpoint)
}

func (client *RuntimeClient) markIdleStopRetry() bool {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	canRetry := client.canRetryIdle
	client.canRetryIdle = true

	return canRetry
}

func (client *RuntimeClient) retryStoppedCore(ctx context.Context, previous *desktopStopAttempt) error {
	retryCtx, cancel := context.WithTimeout(ctx, runtimeRetryActivationTimeout)
	defer cancel()

	hasActivated := false
	for retryCtx.Err() == nil {
		status, endpoint, err := client.getStatus(retryCtx)
		if err == nil {
			retryOf := status.GetStopOperation()
			if previous == nil {
				switch status.GetState() {
				case localapi.RuntimeWaiting:
					attempt, err := newDesktopStopAttempt(status)
					if err != nil {
						return err
					}

					attempt.requiresIdle = true

					return client.submitStop(ctx, attempt, endpoint)
				case localapi.RuntimeRetryOnly:
					if !localapi.IsRuntimeStopIdentity(retryOf) {
						return errors.New("无法核验需重试的原停止操作")
					}

					previous = previousDesktopStopAttempt(retryOf)
					client.storeAttempt(previous)
				default:
					return errors.New("后台当前未处于可重试的停止状态")
				}
			}

			if status.GetInstanceId() == previous.instanceID {
				if previous.matchesOperation(retryOf) {
					previous.operation = retryOf
				}

				return client.waitStopResult(ctx, previous)
			}

			if status.GetState() != localapi.RuntimeRetryOnly || !previous.matchesOperation(retryOf) {
				return errors.New("现有后台服务与原停止操作不匹配")
			}

			attempt, err := newDesktopStopAttempt(status)
			if err != nil {
				return err
			}

			attempt.retryOf = retryOf

			return client.submitStop(ctx, attempt, endpoint)
		}

		if result, readErr := client.options.Repository.ReadStopResult(); previous != nil && readErr == nil &&
			previous.matchesResult(result) && result.Result == localapi.RuntimeStopSucceeded {
			previous.operation = result.Operation

			return client.verifyStopped(ctx, previous)
		}

		service, serviceErr := client.options.QueryService()
		if serviceErr != nil {
			return serviceErr
		}

		if !hasActivated && client.canActivateService(service) {
			canActivate, processErr := client.canActivateForStop(previous)
			if processErr != nil {
				return processErr
			}

			if canActivate {
				if err := client.options.Activate(retryCtx); err != nil {
					return err
				}

				hasActivated = true
			}
		}

		if !waitRuntimePoll(retryCtx) {
			break
		}
	}

	return errors.New("未能激活仅用于停止重试的后台实例")
}

func (client *RuntimeClient) canActivateService(service localapi.RuntimeServiceStatus) bool {
	return service.IsInstalled && (!service.IsRunning || client.options.CanActivateRunningService)
}

func (client *RuntimeClient) canActivateForStop(previous *desktopStopAttempt) (bool, error) {
	if previous == nil {
		return true, nil
	}

	birth, err := client.options.ProcessStart(previous.processID)
	if errors.Is(err, fs.ErrPermission) {
		return false, nil
	}

	return birth != previous.processStarted && err == nil, err
}

func newDesktopStopAttempt(status *desklinkv1.GetRuntimeStatusResponse) (*desktopStopAttempt, error) {
	if status.GetProcessId() <= 0 || status.GetProcessStartedAt() == 0 || !localapi.IsRuntimeID(status.GetInstanceId()) {
		return nil, errors.New("后台服务进程身份不可核验")
	}

	requestID, err := localapi.GenerateToken()
	if err != nil {
		return nil, err
	}

	return &desktopStopAttempt{
		instanceID:     status.GetInstanceId(),
		requestID:      requestID,
		processID:      status.GetProcessId(),
		processStarted: status.GetProcessStartedAt(),
	}, nil
}

func previousDesktopStopAttempt(operation *desklinkv1.RuntimeStopIdentity) *desktopStopAttempt {
	return &desktopStopAttempt{
		instanceID:     operation.GetInstanceId(),
		requestID:      operation.GetRequestId(),
		processID:      operation.GetProcessId(),
		processStarted: operation.GetProcessStartedAt(),
		operation:      operation,
		hasFailed:      true,
	}
}

func (client *RuntimeClient) storeAttempt(attempt *desktopStopAttempt) {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	client.stop = attempt
}

func (client *RuntimeClient) getStatus(ctx context.Context) (*desklinkv1.GetRuntimeStatusResponse, desklinkv1connect.RuntimeLifecycleServiceClient, error) {
	discovery, err := client.options.Repository.ReadRuntimeDiscovery()
	if err != nil {
		return nil, nil, err
	}

	callCtx, cancel := context.WithTimeout(ctx, runtimeCallTimeout)
	defer cancel()

	endpoint := localapi.NewRuntimeClient(discovery)
	status, err := endpoint.GetRuntimeStatus(callCtx, connect.NewRequest(&desklinkv1.GetRuntimeStatusRequest{}))
	if err != nil {
		return nil, nil, err
	}

	return status.Msg, endpoint, nil
}

func (client *RuntimeClient) submitStop(ctx context.Context, attempt *desktopStopAttempt, endpoint desklinkv1connect.RuntimeLifecycleServiceClient) error {
	callCtx, cancel := context.WithTimeout(ctx, runtimeCallTimeout)
	response, err := endpoint.StopRuntime(callCtx, connect.NewRequest(&desklinkv1.StopRuntimeRequest{
		InstanceId:         attempt.instanceID,
		RequestId:          attempt.requestID,
		RetryOfInstanceId:  attempt.retryOf.GetInstanceId(),
		RetryOfOperationId: attempt.retryOf.GetOperationId(),
		RequireIdleStop:    attempt.requiresIdle,
	}))
	cancel()

	if err == nil {
		operation := response.Msg.GetOperation()
		if !attempt.matchesOperation(operation) {
			return errors.New("后台停止受理身份不匹配")
		}

		attempt.operation = operation
	} else if connect.CodeOf(err) == connect.CodeFailedPrecondition || connect.CodeOf(err) == connect.CodeInvalidArgument || connect.CodeOf(err) == connect.CodeInternal {
		return err
	}

	client.storeAttempt(attempt)

	return client.waitStopResult(ctx, attempt)
}

func (client *RuntimeClient) waitStopResult(ctx context.Context, attempt *desktopStopAttempt) error {
	for ctx.Err() == nil {
		result, err := client.options.Repository.ReadStopResult()
		if err == nil && attempt.matchesResult(result) {
			attempt.operation = result.Operation
			if result.Result != localapi.RuntimeStopSucceeded {
				attempt.hasFailed = true

				return localapi.RuntimeStopError(result)
			}

			return client.verifyStopped(ctx, attempt)
		}

		if !waitRuntimePoll(ctx) {
			break
		}
	}

	return errors.New("超过退出期限，未取得本次后台停止结果")
}

func (client *RuntimeClient) verifyStopped(ctx context.Context, attempt *desktopStopAttempt) error {
	var processErr error
	for ctx.Err() == nil {
		service, err := client.options.QueryService()
		if err != nil {
			return err
		}

		if !service.IsRunning {
			var birth uint64
			birth, processErr = client.options.ProcessStart(attempt.processID)
			if processErr != nil && !errors.Is(processErr, fs.ErrPermission) {
				return processErr
			}

			if processErr == nil && birth != attempt.processStarted {
				client.mutex.Lock()
				client.hasVerifiedStop = true
				client.mutex.Unlock()

				return nil
			}
		}

		if !waitRuntimePoll(ctx) {
			break
		}
	}

	return errors.Join(errors.New("超过退出期限，未核验后台进程退出"), processErr)
}

func (attempt *desktopStopAttempt) matchesOperation(operation *desklinkv1.RuntimeStopIdentity) bool {
	return localapi.IsRuntimeStopIdentity(operation) &&
		attempt.instanceID == operation.GetInstanceId() && attempt.requestID == operation.GetRequestId() &&
		attempt.processID == operation.GetProcessId() && attempt.processStarted == operation.GetProcessStartedAt() &&
		(attempt.operation != nil && localapi.MatchesRuntimeStop(operation, attempt.operation) ||
			attempt.operation == nil && operation.GetRetryOfInstanceId() == attempt.retryOf.GetInstanceId() &&
				operation.GetRetryOfOperationId() == attempt.retryOf.GetOperationId())
}

func (attempt *desktopStopAttempt) matchesResult(result localapi.RuntimeStopResult) bool {
	return attempt.matchesOperation(result.Operation)
}

func waitRuntimePoll(ctx context.Context) bool {
	timer := time.NewTimer(runtimePollInterval)
	defer timer.Stop()

	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}
