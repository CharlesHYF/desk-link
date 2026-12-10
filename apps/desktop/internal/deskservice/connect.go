// 异步执行设备连接并推送进度、结果与会话结束事件
// 创建日期：2026-12-06
// 修改日期：2026-12-10

package deskservice

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/connector"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

const (
	// CodeMethodTemporary 是界面传入的临时连接码认证方式。
	CodeMethodTemporary = "code"
	// CodeMethodPassword 是界面传入的固定密码认证方式。
	CodeMethodPassword = "password"
)

// messageSessionEndedTransfer 是会话结束时中断进行中传输的结束文案。
const messageSessionEndedTransfer = "会话已结束，传输中断"

// errConnectBusy 表示已有连接正在进行或会话尚未结束。
var errConnectBusy = errors.New("已有连接正在进行")

// connectAttempt 是一次连接及其后续会话，从 ConnectDevice 开始到会话结束为止占用 DeskService。
type connectAttempt struct {
	deviceID   string
	deviceName string
	cancel     context.CancelFunc

	// codeMethod 与 credential 只在用连接码直连时有值，codeMethod 为空表示按设备 ID 连接。
	codeMethod desklinkv1.AuthMethod
	credential string
	// peerFingerprint 是用户核对过的被控端证书指纹，为空时被控端不会收到凭据。
	peerFingerprint string

	mutex       sync.Mutex
	active      *connector.ActiveConnection
	isCancelled bool
}

// stop 取消进行中的连接，已有会话时终止 Moonlight 并清理服务端会话。
func (attempt *connectAttempt) stop() error {
	active := attempt.cancelActive()
	if active == nil {
		return nil
	}

	return active.Stop()
}

func (attempt *connectAttempt) cancelActive() *connector.ActiveConnection {
	attempt.mutex.Lock()
	attempt.isCancelled = true
	active := attempt.active
	attempt.mutex.Unlock()

	attempt.cancel()

	return active
}

func (attempt *connectAttempt) stopForQuit(ctx context.Context, isRetry bool, hasVerifiedCoreStop bool) (bool, error) {
	active := attempt.cancelActive()
	if active == nil {
		return false, nil
	}

	return true, active.StopForQuit(ctx, isRetry, hasVerifiedCoreStop)
}

// ConnectDevice 异步连接设备并立即返回，进度与结果经事件推送。
// deviceName 用于失败文案，为空时使用 deviceID。
func (service *DeskService) ConnectDevice(deviceID string, deviceName string) error {
	if deviceID == "" {
		return errors.New("设备 ID 不能为空")
	}

	if deviceName == "" {
		deviceName = deviceID
	}

	return service.startAttempt(&connectAttempt{deviceID: deviceID, deviceName: deviceName})
}

// ConnectByCode 用临时连接码或固定密码按 IP 异步直连被控端并立即返回，进度与结果经事件推送，IP 同时作为设备 ID。
// method 取 CodeMethodTemporary 或 CodeMethodPassword，peerFingerprint 是用户核对过的被控端证书指纹，首次连接传空串以取得对端指纹。
func (service *DeskService) ConnectByCode(address string, method string, credential string, peerFingerprint string) error {
	if address == "" {
		return errors.New("对方 IP 不能为空")
	}

	if credential == "" {
		return errors.New("连接码或密码不能为空")
	}

	var authMethod desklinkv1.AuthMethod

	switch method {
	case CodeMethodTemporary:
		authMethod = desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE
	case CodeMethodPassword:
		authMethod = desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD
	default:
		return errors.New("认证方式只能是 code 或 password")
	}

	return service.startAttempt(&connectAttempt{
		deviceID:   address,
		deviceName: address,
		codeMethod: authMethod,
		credential: credential,

		peerFingerprint: peerFingerprint,
	})
}

// startAttempt 占用 DeskService 并在后台执行连接，已有连接时返回 errConnectBusy。
func (service *DeskService) startAttempt(attempt *connectAttempt) error {
	service.mutex.Lock()

	if service.isClosed {
		service.mutex.Unlock()

		return errDesktopClosing
	}

	if service.attempt != nil {
		service.mutex.Unlock()

		return errConnectBusy
	}

	clients, err := service.provider.reload()

	if err != nil {
		service.mutex.Unlock()

		return err
	}

	connectCtx, cancel := context.WithCancel(service.lifecycleCtx)
	attempt.cancel = cancel
	service.attempt = attempt
	service.tasks.Add(1)
	service.mutex.Unlock()

	go func() {
		defer service.tasks.Done()
		defer service.recoverTask("设备连接")
		defer service.finishAttempt(attempt)

		service.runConnect(connectCtx, attempt, clients)
	}()

	return nil
}

// CancelConnect 取消进行中的连接并推送 cancelled 结果，没有进行中的连接时直接返回。
func (service *DeskService) CancelConnect() error {
	service.mutex.Lock()
	attempt := service.attempt
	service.mutex.Unlock()

	if attempt == nil {
		return nil
	}

	attempt.mutex.Lock()
	isConnecting := attempt.active == nil && !attempt.isCancelled
	attempt.mutex.Unlock()

	if !isConnecting {
		return nil
	}

	if err := attempt.stop(); err != nil {
		return fmt.Errorf("取消连接失败: %w", err)
	}

	service.emit(EventConnectFinished, ConnectFinishedEvent{
		DeviceID:   attempt.deviceID,
		DeviceName: attempt.deviceName,
		Stage:      stageNetwork,
		Reason:     reasonCancelled,
		Message:    "连接已取消",
	})

	return nil
}

// EndConnection 结束当前会话，没有会话时返回 nil。
func (service *DeskService) EndConnection() error {
	service.mutex.Lock()
	attempt := service.attempt
	service.mutex.Unlock()

	if attempt == nil {
		return nil
	}

	attempt.mutex.Lock()
	active := attempt.active
	attempt.mutex.Unlock()

	if active == nil {
		return nil
	}

	if err := active.Stop(); err != nil {
		return fmt.Errorf("结束连接失败: %w", err)
	}

	return nil
}

// finishAttempt 释放连接占用，只在当前占用者是 attempt 时清除。
func (service *DeskService) finishAttempt(attempt *connectAttempt) {
	attempt.cancel()

	service.mutex.Lock()
	defer service.mutex.Unlock()

	if service.attempt == attempt {
		service.attempt = nil
	}
}

// runConnect 执行连接，成功后等待会话结束并推送 desk:session-ended。
func (service *DeskService) runConnect(ctx context.Context, attempt *connectAttempt, clients Clients) {
	deviceID := attempt.deviceID
	runner, err := service.newRunner()

	if err != nil {
		service.logger.Error("创建 Moonlight 启动器失败", "error", err)
		service.emit(EventConnectFinished, ConnectFinishedEvent{
			DeviceID:   deviceID,
			DeviceName: attempt.deviceName,
			Stage:      stageStreaming,
			Reason:     reasonMoonlightLaunchFailed,
			Message:    connector.BuildFailureMessage(connector.ReasonMoonlightLaunchFailed, attempt.deviceName, ""),
		})

		return
	}

	deskConnector := connector.New(clients.Connection, runner)
	plan, connectOptions := service.buildConnectOptions(ctx, deviceID)

	reportProgress := func(stage connector.Stage) {
		service.emit(EventConnectProgress, ConnectProgressEvent{
			DeviceID: deviceID,
			Stage:    convertStage(stage),
		})
	}

	var active *connector.ActiveConnection

	if attempt.codeMethod != desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED {
		active, err = deskConnector.ConnectByCode(ctx, deviceID, attempt.codeMethod, attempt.credential, attempt.peerFingerprint, reportProgress, connectOptions...)
	} else {
		active, err = deskConnector.Connect(ctx, deviceID, attempt.deviceName, reportProgress, connectOptions...)
	}

	if err != nil {
		service.reportConnectFailure(ctx, attempt, err)

		return
	}

	attempt.mutex.Lock()
	isCancelled := attempt.isCancelled
	attempt.active = active
	attempt.mutex.Unlock()

	if isCancelled {
		if stopError := active.Stop(); stopError != nil {
			service.logger.Warn("取消后结束连接失败", "error", stopError)
		}

		return
	}

	service.emit(EventConnectFinished, ConnectFinishedEvent{
		DeviceID:   deviceID,
		DeviceName: active.DeviceName(),
		IsSuccess:  true,
		Stage:      stageStreaming,
	})

	stopWatch := service.startSessionWatch(ctx, deviceID, active, plan)
	waitError := active.Wait()

	service.sender.Interrupt(messageSessionEndedTransfer)
	stopWatch()

	endedEvent := SessionEndedEvent{DeviceID: deviceID}

	if waitError != nil {
		endedEvent.ErrorMessage = waitError.Error()
	}

	service.emit(EventSessionEnded, endedEvent)
}

// buildConnectOptions 构建画质计划并转换为 Connect 的可选项，构建失败时只记录日志并返回零值计划与空可选项。
func (service *DeskService) buildConnectOptions(ctx context.Context, deviceID string) (ConnectQuality, []connector.ConnectOption) {
	if service.quality == nil {
		return ConnectQuality{}, nil
	}

	plan, err := service.quality.BuildConnectQuality(ctx, deviceID)

	if errors.Is(err, ErrConnectQualityUnavailable) {
		service.logger.Info("局域网直连按默认画质连接", "deviceId", deviceID)

		return ConnectQuality{}, nil
	}

	if err != nil {
		service.logger.Warn("构建连接画质失败，按默认画质连接", "deviceId", deviceID, "error", err)

		return ConnectQuality{}, nil
	}

	return plan, []connector.ConnectOption{connector.WithQuality(plan.Selection, plan.DisplayID)}
}

// startSessionWatch 在后台启动会话画质监视，返回的函数取消监视并等待其退出，没有注入画质服务时返回空操作。
func (service *DeskService) startSessionWatch(ctx context.Context, deviceID string, active *connector.ActiveConnection, plan ConnectQuality) func() {
	if service.quality == nil {
		return func() {}
	}

	watchCtx, cancelWatch := context.WithCancel(ctx)
	watchDone := make(chan struct{})

	service.tasks.Add(1)

	go func() {
		defer service.tasks.Done()
		defer close(watchDone)
		defer service.recoverTask("会话画质监视")

		service.quality.WatchSession(watchCtx, deviceID, active, plan)
	}()

	return func() {
		cancelWatch()
		<-watchDone
	}
}

// reportConnectFailure 把连接失败转换为 desk:connect-finished 事件，已取消的连接不重复推送。
func (service *DeskService) reportConnectFailure(ctx context.Context, attempt *connectAttempt, err error) {
	attempt.mutex.Lock()
	isCancelled := attempt.isCancelled
	attempt.mutex.Unlock()

	if isCancelled || ctx.Err() != nil {
		return
	}

	var connectError *connector.ConnectError

	if errors.As(err, &connectError) {
		service.emit(EventConnectFinished, ConnectFinishedEvent{
			DeviceID:   attempt.deviceID,
			DeviceName: attempt.deviceName,
			Stage:      convertStage(connectError.Stage),
			Reason:     convertReason(connectError.Reason),
			Message:    connectError.Message,

			PeerCertificateFingerprint: connectError.PeerCertificateFingerprint,
		})

		return
	}

	service.logger.Error("连接失败", "error", err)
	service.emit(EventConnectFinished, ConnectFinishedEvent{
		DeviceID:   attempt.deviceID,
		DeviceName: attempt.deviceName,
		Stage:      stageNetwork,
		Reason:     reasonUnknown,
		Message:    connector.BuildFailureMessage(connector.ReasonUnknown, attempt.deviceName, ""),
	})
}
