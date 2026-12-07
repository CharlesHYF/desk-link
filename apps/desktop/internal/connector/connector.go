// 编排控制端连接流程：检查网络、验证身份、自动配对与启动 Moonlight 串流
// 创建日期：2026-12-05
// 修改日期：2026-12-07

// Package connector 把 ConnectionService 与 Moonlight 启动器串成一次完整的设备连接。
package connector

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/moonlight"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// Stage 是连接过程的步骤，对应 PRD 3.4 的四步进度。
type Stage int

const (
	// StageCheckNetwork 是检查网络，包括向对端申请会话。
	StageCheckNetwork Stage = iota
	// StageVerifyIdentity 是验证身份，对端已确认是同一账号。
	StageVerifyIdentity
	// StagePairing 是自动配对。
	StagePairing
	// StageStartStream 是启动画面。
	StageStartStream
)

// String 返回步骤名称，用于日志与进度显示。
func (stage Stage) String() string {
	switch stage {
	case StageCheckNetwork:
		return "检查网络"
	case StageVerifyIdentity:
		return "验证身份"
	case StagePairing:
		return "配对"
	case StageStartStream:
		return "启动画面"
	default:
		return "未知步骤"
	}
}

// pairingTimeout 是自动配对的总时长上限，覆盖被控端 30 秒的配对窗口与网络往返。
const pairingTimeout = 70 * time.Second

// endConnectionTimeout 是会话清理调用的时长上限。
const endConnectionTimeout = 10 * time.Second

// errPairingDeadline 表示自动配对超过总时长上限。
var errPairingDeadline = errors.New("自动配对超过时长上限")

// ProgressReporter 在每个步骤开始时被调用。
type ProgressReporter func(stage Stage)

// StreamHandle 是运行中的串流进程。
type StreamHandle interface {
	// Wait 阻塞到进程退出。
	Wait() error
	// Stop 终止进程并等待退出。
	Stop() error
}

// MoonlightRunner 是 Moonlight 启动器，测试中用替身实现。
type MoonlightRunner interface {
	// Pair 执行配对命令。
	Pair(ctx context.Context, address string, pin string) error
	// Stream 启动串流进程。
	Stream(ctx context.Context, address string, appName string) (StreamHandle, error)
}

// moonlightAdapter 把 moonlight.Launcher 适配为 MoonlightRunner。
type moonlightAdapter struct {
	launcher *moonlight.Launcher
}

// NewMoonlightRunner 用真实启动器创建 MoonlightRunner。
func NewMoonlightRunner(launcher *moonlight.Launcher) MoonlightRunner {
	return &moonlightAdapter{launcher: launcher}
}

func (adapter *moonlightAdapter) Pair(ctx context.Context, address string, pin string) error {
	return adapter.launcher.Pair(ctx, address, pin)
}

func (adapter *moonlightAdapter) Stream(ctx context.Context, address string, appName string) (StreamHandle, error) {
	process, err := adapter.launcher.Stream(ctx, address, appName)

	if err != nil {
		return nil, err
	}

	return process, nil
}

// Connector 向本机 desk-link 服务发起连接并启动 Moonlight。
type Connector struct {
	client         desklinkv1connect.ConnectionServiceClient
	runner         MoonlightRunner
	pairingTimeout time.Duration
}

// New 创建连接器。
func New(client desklinkv1connect.ConnectionServiceClient, runner MoonlightRunner) *Connector {
	return &Connector{
		client:         client,
		runner:         runner,
		pairingTimeout: pairingTimeout,
	}
}

// ActiveConnection 是已建立的连接，Moonlight 退出或 Stop 时清理服务端会话。
type ActiveConnection struct {
	client     desklinkv1connect.ConnectionServiceClient
	deviceID   string
	deviceName string
	process    StreamHandle
	endOnce    sync.Once
	endError   error
}

// Connect 依次完成检查网络、验证身份、配对与启动画面，任一步失败都会清理服务端会话。
// requestedName 是界面传入的设备名，用于失败文案，为空时使用 deviceID。
// 失败时返回 *ConnectError，调用方取消 ctx 时返回包装了 ctx 错误的普通错误。
func (connector *Connector) Connect(ctx context.Context, deviceID string, requestedName string, report ProgressReporter) (*ActiveConnection, error) {
	return connector.connectWith(ctx, &desklinkv1.ConnectDeviceRequest{DeviceId: deviceID}, deviceID, requestedName, report)
}

// ConnectByCode 用临时连接码或固定密码按 IP 直连被控端，后续配对与串流步骤与 Connect 相同，IP 同时作为设备 ID。
// peerFingerprint 是用户从被控端界面核对过的证书指纹，为空时被控端不会收到凭据。
func (connector *Connector) ConnectByCode(ctx context.Context, address string, method desklinkv1.AuthMethod, credential string, peerFingerprint string, report ProgressReporter) (*ActiveConnection, error) {
	peerID := normalizePeerAddress(address)
	request := &desklinkv1.ConnectDeviceRequest{
		DeviceId:    peerID,
		PeerAddress: peerID,
		AuthMethod:  method,
		Credential:  credential,

		PeerCertificateFingerprint: peerFingerprint,
	}

	active, err := connector.connectWith(ctx, request, peerID, address, report)

	if err == nil {
		return active, nil
	}

	var connectError *ConnectError

	if errors.As(err, &connectError) && connectError.Reason == ReasonPeerOffline {
		connectError.Message = BuildDirectUnreachableMessage(address)
	}

	return nil, err
}

// normalizePeerAddress 把用户输入的 IP 转为服务端登记连接时使用的规范形式，无法解析时原样返回。
// 服务端按规范形式登记连接，配对、结束与忘记配对必须用同一个标识才能命中。
func normalizePeerAddress(address string) string {
	parsed, err := netip.ParseAddr(strings.TrimSpace(address))

	if err != nil {
		return address
	}

	return parsed.Unmap().String()
}

// connectWith 按请求申请会话并完成配对与启动画面，deviceID 是清理会话与回滚配对时使用的设备标识。
func (connector *Connector) connectWith(ctx context.Context, request *desklinkv1.ConnectDeviceRequest, deviceID string, requestedName string, report ProgressReporter) (*ActiveConnection, error) {
	reportStage(report, StageCheckNetwork)

	deviceName := requestedName

	if deviceName == "" {
		deviceName = deviceID
	}

	response, err := connector.client.ConnectDevice(ctx, connect.NewRequest(request))

	if err != nil {
		return nil, connector.abort(ctx, deviceID, deviceName, StageCheckNetwork, err)
	}

	if responseName := response.Msg.GetDeviceName(); responseName != "" {
		deviceName = responseName
	}

	reportStage(report, StageVerifyIdentity)

	address := response.Msg.GetMoonlightAddress()

	if !response.Msg.GetIsPaired() {
		reportStage(report, StagePairing)

		if err := connector.pair(ctx, deviceID, address, response.Msg.GetPairingPin()); err != nil {
			// 服务端可能已在 PIN 被接受后写入 is_paired，配对失败必须回滚，否则下次连接会跳过配对。
			_ = forgetPairing(context.WithoutCancel(ctx), connector.client, deviceID)

			return nil, connector.abort(ctx, deviceID, deviceName, StagePairing, err)
		}
	}

	reportStage(report, StageStartStream)

	process, err := connector.runner.Stream(ctx, address, moonlight.DefaultAppName)

	if err != nil {
		return nil, connector.abort(ctx, deviceID, deviceName, StageStartStream, err)
	}

	return &ActiveConnection{
		client:     connector.client,
		deviceID:   deviceID,
		deviceName: deviceName,
		process:    process,
	}, nil
}

// pair 并发执行 Moonlight 配对与 PairDevice，二者都成功才算成功，任一失败取消另一方。
func (connector *Connector) pair(ctx context.Context, deviceID string, address string, pin string) error {
	pairCtx, cancel := context.WithTimeoutCause(ctx, connector.pairingTimeout, errPairingDeadline)
	defer cancel()

	results := make(chan error, 2)

	go func() {
		results <- connector.runner.Pair(pairCtx, address, pin)
	}()

	go func() {
		_, err := connector.client.PairDevice(pairCtx, connect.NewRequest(&desklinkv1.PairDeviceRequest{DeviceId: deviceID}))
		results <- err
	}()

	var firstError error

	for range 2 {
		err := <-results

		if err != nil && firstError == nil {
			firstError = err

			cancel()
		}
	}

	if firstError == nil {
		return nil
	}

	if cause := context.Cause(pairCtx); errors.Is(cause, errPairingDeadline) && ctx.Err() == nil {
		return fmt.Errorf("%w: %w", errPairingDeadline, firstError)
	}

	return firstError
}

// abort 清理服务端会话并把失败转换为返回给调用方的错误。
func (connector *Connector) abort(ctx context.Context, deviceID string, deviceName string, stage Stage, cause error) error {
	_ = endConnection(context.WithoutCancel(ctx), connector.client, deviceID)

	if ctx.Err() != nil {
		return fmt.Errorf("连接已取消: %w", ctx.Err())
	}

	return newConnectError(stage, deviceName, cause)
}

// endConnection 调用 EndConnection 清理会话，返回调用错误。
func endConnection(ctx context.Context, client desklinkv1connect.ConnectionServiceClient, deviceID string) error {
	endCtx, cancel := context.WithTimeout(ctx, endConnectionTimeout)
	defer cancel()

	_, err := client.EndConnection(endCtx, connect.NewRequest(&desklinkv1.EndConnectionRequest{DeviceId: deviceID}))

	if err != nil {
		return fmt.Errorf("结束连接失败: %w", err)
	}

	return nil
}

// forgetPairing 调用 ForgetPairing 把服务端的配对记录回滚为未配对，返回调用错误。
func forgetPairing(ctx context.Context, client desklinkv1connect.ConnectionServiceClient, deviceID string) error {
	forgetCtx, cancel := context.WithTimeout(ctx, endConnectionTimeout)
	defer cancel()

	_, err := client.ForgetPairing(forgetCtx, connect.NewRequest(&desklinkv1.ForgetPairingRequest{DeviceId: deviceID}))

	if err != nil {
		return fmt.Errorf("回滚配对记录失败: %w", err)
	}

	return nil
}

// reportStage 上报步骤，report 为 nil 时跳过。
func reportStage(report ProgressReporter, stage Stage) {
	if report != nil {
		report(stage)
	}
}

// DeviceID 返回对端设备 ID。
func (active *ActiveConnection) DeviceID() string {
	return active.deviceID
}

// DeviceName 返回对端设备显示名，未取得时为设备 ID。
func (active *ActiveConnection) DeviceName() string {
	return active.deviceName
}

// Wait 阻塞到 Moonlight 退出，然后清理服务端会话。
func (active *ActiveConnection) Wait() error {
	processError := active.process.Wait()

	return errors.Join(processError, active.end())
}

// Stop 终止 Moonlight 并清理服务端会话，可重复调用。
func (active *ActiveConnection) Stop() error {
	stopError := active.process.Stop()

	return errors.Join(stopError, active.end())
}

// end 清理服务端会话，只执行一次，之后返回同一个结果。
func (active *ActiveConnection) end() error {
	active.endOnce.Do(func() {
		// 会话结束时调用方的 ctx 可能早已取消，清理必须独立于它完成。
		active.endError = endConnection(context.Background(), active.client, active.deviceID)
	})

	return active.endError
}
