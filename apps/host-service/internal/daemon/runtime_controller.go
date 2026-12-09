// 本机后台运行状态和明确退出操作的受理
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package daemon

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

type runtimeResponseKey struct{}

type runtimeResponse struct {
	onWritten func()
}

type runtimeController struct {
	mutex          sync.Mutex
	repository     localapi.RuntimeRepository
	bootSession    string
	instanceID     string
	processID      int64
	processStarted uint64
	state          string
	isExiting      bool
	startOperation string
	stopOperation  *desklinkv1.RuntimeStopIdentity
	previousStop   *desklinkv1.RuntimeStopIdentity
	retrySource    *desklinkv1.RuntimeStopIdentity
	listenerErrors []error
	verifyStart    func(context.Context) error
	started        chan struct{}
	stopRequested  chan struct{}
	stopStartedAt  time.Time
}

func newRuntimeController(repository localapi.RuntimeRepository, bootSession string, state string, previousStop *desklinkv1.RuntimeStopIdentity) (*runtimeController, error) {
	instanceID, err := localapi.GenerateToken()
	if err != nil {
		return nil, err
	}

	processID := int64(os.Getpid())
	processStarted, err := localapi.RuntimeProcessStart(processID)
	if err != nil || processStarted == 0 {
		return nil, errors.Join(errors.New("无法核验当前后台服务进程的启动代次"), err)
	}

	return &runtimeController{
		repository:     repository,
		bootSession:    bootSession,
		instanceID:     instanceID,
		processID:      processID,
		processStarted: processStarted,
		state:          state,
		previousStop:   previousStop,
		started:        make(chan struct{}),
		stopRequested:  make(chan struct{}),
	}, nil
}

func (controller *runtimeController) mount(mux *http.ServeMux) {
	path, handler := desklinkv1connect.NewRuntimeLifecycleServiceHandler(controller, connect.WithReadMaxBytes(4<<10))
	mux.Handle(path, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		response := &runtimeResponse{}
		defer func() {
			if response.onWritten != nil {
				_ = http.NewResponseController(writer).Flush()
				response.onWritten()
			}
		}()

		handler.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), runtimeResponseKey{}, response)))
	}))
}

func (controller *runtimeController) guardBusiness(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !controller.allowsBusiness() {
			http.Error(writer, "DeskLink 后台正在停止", http.StatusServiceUnavailable)

			return
		}

		next.ServeHTTP(writer, request)
	})
}

func (controller *runtimeController) recordListenerError(err error) {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()

	controller.listenerErrors = append(controller.listenerErrors, err)
}

func (controller *runtimeController) markRunning() {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()

	if controller.state == localapi.RuntimeStarting {
		controller.state = localapi.RuntimeRunning
	}
}

func (controller *runtimeController) allowsBusiness() bool {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()

	return controller.state == localapi.RuntimeRunning || controller.state == localapi.RuntimeStarting
}

func (controller *runtimeController) canContinueAfterAuthentication(authErr error) bool {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()

	if authErr == nil && controller.state == localapi.RuntimeStarting {
		return true
	}

	controller.isExiting = true

	return false
}

func (controller *runtimeController) beginRuntimeExit() bool {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()

	controller.isExiting = true

	return controller.stopOperation != nil
}

func (controller *runtimeController) currentStop() (*desklinkv1.RuntimeStopIdentity, time.Time) {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()

	return controller.stopOperation, controller.stopStartedAt
}

func (controller *runtimeController) GetRuntimeStatus(_ context.Context, _ *connect.Request[desklinkv1.GetRuntimeStatusRequest]) (*connect.Response[desklinkv1.GetRuntimeStatusResponse], error) {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()

	operation := controller.stopOperation
	if operation == nil {
		operation = controller.previousStop
	}

	return connect.NewResponse(&desklinkv1.GetRuntimeStatusResponse{
		InstanceId:       controller.instanceID,
		State:            controller.state,
		ProcessId:        controller.processID,
		ProcessStartedAt: controller.processStarted,
		StopOperation:    operation,
	}), nil
}

func (controller *runtimeController) StartRuntime(ctx context.Context, request *connect.Request[desklinkv1.StartRuntimeRequest]) (*connect.Response[desklinkv1.StartRuntimeResponse], error) {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()

	if err := controller.validateInstance(request.Msg.GetInstanceId()); err != nil {
		return nil, err
	}

	if controller.isExiting {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("后台正在退出"))
	}

	switch controller.state {
	case localapi.RuntimeStarting, localapi.RuntimeRunning:
		return connect.NewResponse(&desklinkv1.StartRuntimeResponse{
			State:       controller.state,
			OperationId: controller.startOperation,
		}), nil
	case localapi.RuntimeWaiting:
	default:
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("当前后台状态无法启动业务"))
	}

	response, err := runtimeResponseFromContext(ctx)
	if err != nil {
		return nil, err
	}

	if controller.bootSession == "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("无法核验本次系统启动"))
	}

	if controller.verifyStart != nil {
		if err := controller.verifyStart(ctx); err != nil {
			return nil, connect.NewError(connect.CodeFailedPrecondition, err)
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, connect.NewError(connect.CodeCanceled, err)
	}

	operationID, err := localapi.GenerateToken()
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	if err := controller.repository.SaveIntent(localapi.RuntimeIntent{
		BootSession:  controller.bootSession,
		DesiredState: localapi.RuntimeActiveIntent,
	}); err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("保存后台启动意图失败: %w", err))
	}

	controller.startOperation = operationID
	controller.state = localapi.RuntimeStarting
	response.onWritten = func() { close(controller.started) }

	return connect.NewResponse(&desklinkv1.StartRuntimeResponse{State: controller.state, OperationId: operationID}), nil
}

func (controller *runtimeController) StopRuntime(ctx context.Context, request *connect.Request[desklinkv1.StopRuntimeRequest]) (*connect.Response[desklinkv1.StopRuntimeResponse], error) {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()

	if err := controller.validateInstance(request.Msg.GetInstanceId()); err != nil {
		return nil, err
	}

	requestID := request.Msg.GetRequestId()
	if !localapi.IsRuntimeID(requestID) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("停止请求编号无效"))
	}

	if controller.stopOperation != nil {
		if controller.stopOperation.GetRequestId() == requestID {
			return connect.NewResponse(&desklinkv1.StopRuntimeResponse{State: controller.state, Operation: controller.stopOperation}), nil
		}

		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("后台已有停止操作"))
	}

	if controller.isExiting {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("后台正在退出"))
	}

	previous := controller.previousStop
	if request.Msg.GetRequireIdleStop() {
		idleStop, err := controller.validateIdleStop(request.Msg)
		if err != nil {
			return nil, err
		}

		previous = idleStop
	} else if err := controller.validateStopRetry(request.Msg); err != nil {
		return nil, err
	}

	if controller.bootSession == "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("无法保存本次系统的停止意图"))
	}

	response, err := runtimeResponseFromContext(ctx)
	if err != nil {
		return nil, err
	}

	operationID, err := localapi.GenerateToken()
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	operation := &desklinkv1.RuntimeStopIdentity{
		InstanceId:         controller.instanceID,
		RequestId:          requestID,
		OperationId:        operationID,
		ProcessId:          controller.processID,
		ProcessStartedAt:   controller.processStarted,
		RetryOfInstanceId:  request.Msg.GetRetryOfInstanceId(),
		RetryOfOperationId: request.Msg.GetRetryOfOperationId(),
	}
	if err := controller.repository.SaveIntent(localapi.RuntimeIntent{
		BootSession:   controller.bootSession,
		DesiredState:  localapi.RuntimeStoppedIntent,
		StopOperation: operation,
	}); err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("保存后台停止意图失败: %w", err))
	}

	controller.stopOperation = operation
	controller.retrySource = previous
	controller.previousStop = nil
	controller.stopStartedAt = time.Now()
	controller.state = localapi.RuntimeStopping
	response.onWritten = func() { close(controller.stopRequested) }

	return connect.NewResponse(&desklinkv1.StopRuntimeResponse{State: controller.state, Operation: operation}), nil
}

func (controller *runtimeController) validateInstance(instanceID string) error {
	if !localapi.IsRuntimeID(instanceID) {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("后台实例编号无效"))
	}

	if instanceID != controller.instanceID {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("后台实例已经更换"))
	}

	return nil
}

func (controller *runtimeController) validateIdleStop(request *desklinkv1.StopRuntimeRequest) (*desklinkv1.RuntimeStopIdentity, error) {
	rejected := connect.NewError(connect.CodeFailedPrecondition, errors.New("无法核验后台在本次系统启动中已停止"))
	if controller.state != localapi.RuntimeWaiting || request.GetRetryOfInstanceId() != "" || request.GetRetryOfOperationId() != "" {
		return nil, rejected
	}

	intent, err := controller.repository.ReadIntent()
	if err != nil || intent.BootSession != controller.bootSession || intent.DesiredState != localapi.RuntimeStoppedIntent {
		return nil, rejected
	}

	result, err := controller.repository.ReadStopResult()
	if err != nil || result.Result != localapi.RuntimeStopSucceeded || !localapi.MatchesRuntimeStop(result.Operation, intent.StopOperation) {
		return nil, rejected
	}

	return intent.StopOperation, nil
}

func (controller *runtimeController) validateStopRetry(request *desklinkv1.StopRuntimeRequest) error {
	retryInstanceID := request.GetRetryOfInstanceId()
	retryOperationID := request.GetRetryOfOperationId()
	if controller.state != localapi.RuntimeRetryOnly {
		if retryInstanceID != "" || retryOperationID != "" {
			return connect.NewError(connect.CodeFailedPrecondition, errors.New("当前后台不接受上一停止操作的重试"))
		}

		return nil
	}

	if retryInstanceID != controller.previousStop.GetInstanceId() ||
		retryOperationID != controller.previousStop.GetOperationId() || !localapi.IsRuntimeID(retryOperationID) {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("停止重试缺少匹配的原操作"))
	}

	intent, err := controller.repository.ReadIntent()
	if err != nil || intent.DesiredState != localapi.RuntimeStoppedIntent || intent.BootSession != controller.bootSession ||
		!localapi.MatchesRuntimeStop(intent.StopOperation, controller.previousStop) {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("无法核验上一停止操作"))
	}

	result, err := controller.repository.ReadStopResult()
	if err == nil && localapi.MatchesRuntimeStop(result.Operation, controller.previousStop) && result.Result == localapi.RuntimeStopSucceeded {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("上一停止操作已经成功"))
	}

	return nil
}

func runtimeResponseFromContext(ctx context.Context) (*runtimeResponse, error) {
	response, isRuntimeResponse := ctx.Value(runtimeResponseKey{}).(*runtimeResponse)
	if !isRuntimeResponse {
		return nil, connect.NewError(connect.CodeInternal, errors.New("缺少后台操作响应状态"))
	}

	return response, nil
}
