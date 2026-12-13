// 编排控制端连接流程：检查网络、验证身份、自动配对与启动 Moonlight 串流
// 创建日期：2026-12-05
// 修改日期：2026-12-13

// Package connector 把 ConnectionService 与 Moonlight 启动器串成一次完整的设备连接。
package connector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/moonlight"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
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

// defaultReconnectDeadline 是被控端切换显示器后重新拉起 Moonlight 的期限，取 PRD 3.6 的 5 秒重连目标。
const defaultReconnectDeadline = 5 * time.Second

// defaultReconnectRetryInterval 是重连期间两次启动 Moonlight 之间的等待，Sunshine 仍在启动时用来重试。
const defaultReconnectRetryInterval = 500 * time.Millisecond

// ErrConnectionStopped 表示连接已经结束（Stop 或 Moonlight 自行退出），不能再重新串流。
var ErrConnectionStopped = errors.New("连接已结束")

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

// HostPreparer 在配对与串流前核对 Moonlight 已保存的主机，返回 Moonlight 是否保存了目标地址上当前被控端的配对。
type HostPreparer interface {
	PrepareHost(ctx context.Context, address string) (bool, error)
}

// ClientIdentityProvider 在配对前提供控制端 Moonlight 的 uniqueid，被控端据此只向该客户端的待配对请求提交 PIN。
type ClientIdentityProvider interface {
	EnsureClientUniqueID() (string, error)
}

// QualityRunner 是支持追加串流参数的 Moonlight 启动器，画质参数与会话中重新串流依赖它。
type QualityRunner interface {
	// StreamWithArgs 启动串流进程，extraArgs 追加在 stream <address> <appName> 之后。
	StreamWithArgs(ctx context.Context, address string, appName string, extraArgs []string) (StreamHandle, error)
}

// ErrQualityUnsupported 表示传入了画质参数，但启动器不支持追加串流参数。
var ErrQualityUnsupported = errors.New("当前 Moonlight 启动器不支持画质参数")

// ExitChecker 在 Moonlight 自行退出时判断是否由被控端切换显示器引起。
// 返回 true 时附带按新显示器重算的画质选择，连接据此重新启动 Moonlight。
type ExitChecker func(ctx context.Context) (quality.Selection, bool)

// ConnectOption 是 Connect 与 ConnectByCode 的可选项。
type ConnectOption func(settings *connectSettings)

// connectSettings 汇总 Connect 与 ConnectByCode 的可选项。
type connectSettings struct {
	isQualitySet bool
	selection    quality.Selection
	displayID    string
}

// WithQuality 指定生效的画质选择与开始串流的显示器，displayID 为空时使用对端主屏。
func WithQuality(selection quality.Selection, displayID string) ConnectOption {
	return func(settings *connectSettings) {
		settings.isQualitySet = true
		settings.selection = selection
		settings.displayID = displayID
	}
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

func (adapter *moonlightAdapter) EnsureClientUniqueID() (string, error) {
	return adapter.launcher.EnsureClientUniqueID()
}

func (adapter *moonlightAdapter) Stream(ctx context.Context, address string, appName string) (StreamHandle, error) {
	return adapter.StreamWithArgs(ctx, address, appName, nil)
}

func (adapter *moonlightAdapter) PrepareHost(ctx context.Context, address string) (bool, error) {
	state, err := adapter.launcher.ReconcileHost(ctx, address)

	if err != nil {
		return false, err
	}

	if state.RemovedCount > 0 {
		slog.Info("已删除 Moonlight 中同一地址的旧主机", "address", address, "count", state.RemovedCount)
	}

	return state.IsPaired, nil
}

// StreamWithArgs 先预检被控端，避免 Moonlight 弹出未配对、找不到应用或退出其他应用的对话框，预检通过后启动串流。
func (adapter *moonlightAdapter) StreamWithArgs(ctx context.Context, address string, appName string, extraArgs []string) (StreamHandle, error) {
	if err := adapter.launcher.CheckStreamReady(ctx, address, appName); err != nil {
		return nil, err
	}

	process, err := adapter.launcher.Stream(ctx, address, appName, extraArgs)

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
	client       desklinkv1connect.ConnectionServiceClient
	runner       MoonlightRunner
	deviceID     string
	deviceName   string
	address      string
	endSessionID string
	endOnce      sync.Once
	endError     error

	// controlMutex 串行化 Restream、RestreamWithSwitch、被控端切换后的重连与 Stop，stateMutex 保护下面的字段。
	controlMutex          sync.Mutex
	stateMutex            sync.Mutex
	process               StreamHandle
	selection             quality.Selection
	isEnded               bool
	isRestreaming         bool
	restreamDone          chan struct{}
	hasQuitProcessStopped bool
	hasQuitSessionEnded   bool

	// exitChecker 为空时 Moonlight 退出直接结束会话；两个重连参数为 0 时取默认值。
	exitChecker            ExitChecker
	reconnectDeadline      time.Duration
	reconnectRetryInterval time.Duration

	// lifecycleCtx 在 Stop 或会话结束时取消，用来中断正在进行的重连。
	lifecycleCtx    context.Context
	cancelLifecycle context.CancelFunc
}

// Connect 依次完成检查网络、验证身份、配对与启动画面，任一步失败都会清理服务端会话。
// options 里的 WithQuality 透传 display_id 与档位，并把画质参数追加到串流命令；requestedName 为空时用 deviceID。
// 失败时返回 *ConnectError，调用方取消 ctx 时返回包装了 ctx 错误的普通错误。
func (connector *Connector) Connect(ctx context.Context, deviceID string, requestedName string, report ProgressReporter, options ...ConnectOption) (*ActiveConnection, error) {
	settings := connectSettings{}

	for _, option := range options {
		option(&settings)
	}

	request := &desklinkv1.ConnectDeviceRequest{
		DeviceId:      deviceID,
		QualityPreset: convertQualityPreset(settings.selection.Preset),
		DisplayId:     settings.displayID,
	}

	return connector.connectWith(ctx, request, deviceID, requestedName, report, settings)
}

// ConnectByCode 用临时连接码或固定密码按 IP 直连被控端，后续配对与串流步骤与 Connect 相同，IP 同时作为设备 ID。
// peerFingerprint 是用户从被控端界面核对过的证书指纹，为空时被控端不会收到凭据。
// options 里的 WithQuality 与 Connect 一样透传 display_id 与档位，并把画质参数追加到串流命令。
func (connector *Connector) ConnectByCode(ctx context.Context, address string, method desklinkv1.AuthMethod, credential string, peerFingerprint string, report ProgressReporter, options ...ConnectOption) (*ActiveConnection, error) {
	settings := connectSettings{}

	for _, option := range options {
		option(&settings)
	}

	peerID := normalizePeerAddress(address)
	request := &desklinkv1.ConnectDeviceRequest{
		DeviceId:      peerID,
		PeerAddress:   peerID,
		AuthMethod:    method,
		Credential:    credential,
		QualityPreset: convertQualityPreset(settings.selection.Preset),
		DisplayId:     settings.displayID,

		PeerCertificateFingerprint: peerFingerprint,
	}

	active, err := connector.connectWith(ctx, request, peerID, address, report, settings)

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
// settings 提供选择的画质，用于 Moonlight 参数与 ActiveConnection.Selection。
func (connector *Connector) connectWith(ctx context.Context, request *desklinkv1.ConnectDeviceRequest, deviceID string, requestedName string, report ProgressReporter, settings connectSettings) (*ActiveConnection, error) {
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

	response, err = connector.prepareHost(ctx, request, deviceID, response)

	if err != nil {
		return nil, connector.abort(ctx, deviceID, deviceName, StageVerifyIdentity, err)
	}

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

	process, err := connector.startStream(ctx, address, settings)

	if err != nil {
		return nil, connector.abort(ctx, deviceID, deviceName, StageStartStream, err)
	}

	lifecycleCtx, cancelLifecycle := context.WithCancel(context.Background())

	var endSessionID string
	if response.Msg.GetCanEndBySessionId() {
		endSessionID = response.Msg.GetSessionId()
	}

	return &ActiveConnection{
		client:          connector.client,
		runner:          connector.runner,
		deviceID:        deviceID,
		deviceName:      deviceName,
		address:         address,
		endSessionID:    endSessionID,
		process:         process,
		selection:       settings.selection,
		lifecycleCtx:    lifecycleCtx,
		cancelLifecycle: cancelLifecycle,
	}, nil
}

// prepareHost 核对 Moonlight 已保存的主机；被控端记录已配对但 Moonlight 没有当前被控端的配对时，忘记配对并重新申请会话以取得 PIN。
// 核对失败只记录日志，按被控端记录继续连接。
func (connector *Connector) prepareHost(ctx context.Context, request *desklinkv1.ConnectDeviceRequest, deviceID string, response *connect.Response[desklinkv1.ConnectDeviceResponse]) (*connect.Response[desklinkv1.ConnectDeviceResponse], error) {
	preparer, isSupported := connector.runner.(HostPreparer)

	if !isSupported {
		return response, nil
	}

	isMoonlightPaired, err := preparer.PrepareHost(ctx, response.Msg.GetMoonlightAddress())

	if err != nil {
		slog.Warn("核对 Moonlight 已保存的主机失败，按被控端记录继续连接", "device_id", deviceID, "error", err)

		return response, nil
	}

	if !response.Msg.GetIsPaired() || isMoonlightPaired {
		return response, nil
	}

	slog.Info("Moonlight 没有当前被控端的配对，重新配对", "device_id", deviceID)

	if err := forgetPairing(ctx, connector.client, deviceID); err != nil {
		return nil, fmt.Errorf("清除失效的配对记录失败: %w", err)
	}

	_ = endConnection(context.WithoutCancel(ctx), connector.client, deviceID, "")

	retried, err := connector.client.ConnectDevice(ctx, connect.NewRequest(request))

	if err != nil {
		return nil, err
	}

	if _, err := preparer.PrepareHost(ctx, retried.Msg.GetMoonlightAddress()); err != nil {
		slog.Warn("核对 Moonlight 已保存的主机失败，按被控端记录继续连接", "device_id", deviceID, "error", err)
	}

	return retried, nil
}

// startStream 启动串流，设置了画质时按生效选择追加 Moonlight 参数。
func (connector *Connector) startStream(ctx context.Context, address string, settings connectSettings) (StreamHandle, error) {
	if !settings.isQualitySet {
		return connector.runner.Stream(ctx, address, moonlight.DefaultAppName)
	}

	return startQualityStream(ctx, connector.runner, address, settings.selection)
}

// startQualityStream 用画质参数启动串流，启动器不支持追加参数时返回 ErrQualityUnsupported。
func startQualityStream(ctx context.Context, runner MoonlightRunner, address string, selection quality.Selection) (StreamHandle, error) {
	qualityRunner, isSupported := runner.(QualityRunner)

	if !isSupported {
		return nil, ErrQualityUnsupported
	}

	return qualityRunner.StreamWithArgs(ctx, address, moonlight.DefaultAppName, quality.BuildMoonlightArgs(selection))
}

// convertQualityPreset 把档位转换为 ConnectDevice 的档位枚举，自定义与未知档位为未指定。
func convertQualityPreset(preset quality.Preset) desklinkv1.QualityPreset {
	switch preset {
	case quality.PresetHD:
		return desklinkv1.QualityPreset_QUALITY_PRESET_HIGH
	case quality.PresetBalanced:
		return desklinkv1.QualityPreset_QUALITY_PRESET_BALANCED
	case quality.PresetSmooth:
		return desklinkv1.QualityPreset_QUALITY_PRESET_SMOOTH
	default:
		return desklinkv1.QualityPreset_QUALITY_PRESET_UNSPECIFIED
	}
}

// getClientUniqueID 获取控制端 Moonlight 的 uniqueid，启动器不支持或读取失败时返回空串，被控端按旧规则选择待配对请求。
func (connector *Connector) getClientUniqueID(deviceID string) string {
	provider, isSupported := connector.runner.(ClientIdentityProvider)

	if !isSupported {
		return ""
	}

	uniqueID, err := provider.EnsureClientUniqueID()

	if err != nil {
		slog.Warn("读取 Moonlight 客户端 uniqueid 失败，被控端将无法按客户端绑定配对请求", "device_id", deviceID, "error", err)

		return ""
	}

	slog.Info("配对使用的 Moonlight 客户端 uniqueid", "device_id", deviceID, "client_unique_id", uniqueID)

	return uniqueID
}

// pair 并发执行 Moonlight 配对与 PairDevice，二者都成功才算成功，任一失败取消另一方。
func (connector *Connector) pair(ctx context.Context, deviceID string, address string, pin string) error {
	pairCtx, cancel := context.WithTimeoutCause(ctx, connector.pairingTimeout, errPairingDeadline)
	defer cancel()

	clientUniqueID := connector.getClientUniqueID(deviceID)
	results := make(chan error, 2)

	go func() {
		results <- connector.runner.Pair(pairCtx, address, pin)
	}()

	go func() {
		_, err := connector.client.PairDevice(pairCtx, connect.NewRequest(&desklinkv1.PairDeviceRequest{DeviceId: deviceID, ClientUniqueId: clientUniqueID}))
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
	_ = endConnection(context.WithoutCancel(ctx), connector.client, deviceID, "")

	if ctx.Err() != nil {
		return fmt.Errorf("连接已取消: %w", ctx.Err())
	}

	slog.Warn("连接设备失败", "device_id", deviceID, "stage", stage, "error", cause)

	return newConnectError(stage, deviceName, cause)
}

// endConnection 调用 EndConnection 清理会话，返回调用错误。
func endConnection(ctx context.Context, client desklinkv1connect.ConnectionServiceClient, deviceID string, sessionID string) error {
	endCtx, cancel := context.WithTimeout(ctx, endConnectionTimeout)
	defer cancel()

	_, err := client.EndConnection(endCtx, connect.NewRequest(&desklinkv1.EndConnectionRequest{DeviceId: deviceID, SessionId: sessionID}))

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

// Selection 返回当前串流使用的画质选择。
func (active *ActiveConnection) Selection() quality.Selection {
	active.stateMutex.Lock()
	defer active.stateMutex.Unlock()

	return active.selection
}

// SetExitChecker 注入退出检查钩子，Moonlight 自行退出时先调用它，再决定结束会话还是重新串流。
func (active *ActiveConnection) SetExitChecker(checker ExitChecker) {
	active.stateMutex.Lock()
	defer active.stateMutex.Unlock()

	active.exitChecker = checker
}

// SetReconnectPolicy 设置被控端切换显示器后的重连期限与重试间隔，值不大于 0 时使用默认值。
func (active *ActiveConnection) SetReconnectPolicy(deadline time.Duration, retryInterval time.Duration) {
	active.stateMutex.Lock()
	defer active.stateMutex.Unlock()

	active.reconnectDeadline = deadline
	active.reconnectRetryInterval = retryInterval
}

// beginRestream 在 controlMutex 下标记开始重新串流，返回旧进程、旧画质与结束函数，连接已结束时返回 ErrConnectionStopped。
func (active *ActiveConnection) beginRestream() (StreamHandle, quality.Selection, func(), error) {
	active.stateMutex.Lock()

	if active.isEnded || active.lifecycleCtx.Err() != nil {
		active.stateMutex.Unlock()

		return nil, quality.Selection{}, nil, ErrConnectionStopped
	}

	oldProcess := active.process
	oldSelection := active.selection
	done := make(chan struct{})
	active.isRestreaming = true
	active.restreamDone = done
	active.stateMutex.Unlock()

	finish := func() {
		active.stateMutex.Lock()
		active.isRestreaming = false
		active.stateMutex.Unlock()

		close(done)
	}

	return oldProcess, oldSelection, finish, nil
}

// installProcess 保存重新启动的进程与画质。
func (active *ActiveConnection) installProcess(process StreamHandle, selection quality.Selection) {
	active.stateMutex.Lock()
	active.process = process
	active.selection = selection
	active.stateMutex.Unlock()
}

// Restream 停止当前 Moonlight 进程并以新画质参数重新串流，复用同一回环地址，不重新配对。
// 重新串流期间 Wait 不返回；新进程启动失败时会话按串流结束处理，连接已结束时返回 ErrConnectionStopped。
func (active *ActiveConnection) Restream(ctx context.Context, selection quality.Selection) error {
	active.controlMutex.Lock()
	defer active.controlMutex.Unlock()

	oldProcess, _, finish, err := active.beginRestream()

	if err != nil {
		return err
	}

	defer finish()

	if err := oldProcess.Stop(); err != nil {
		return fmt.Errorf("停止旧串流失败: %w", err)
	}

	process, err := startQualityStream(ctx, active.runner, active.address, selection)

	if err != nil {
		return fmt.Errorf("重新串流失败: %w", err)
	}

	active.installProcess(process, selection)

	return nil
}

// RestreamWithSwitch 先停止 Moonlight，再执行 switchFn 切换被控端显示器，最后用 selection 重新启动 Moonlight。
// switchFn 失败时用原画质重新启动并返回 switchFn 的错误，整个过程 Wait 不返回，连接已结束时返回 ErrConnectionStopped。
func (active *ActiveConnection) RestreamWithSwitch(ctx context.Context, selection quality.Selection, switchFn func(ctx context.Context) error) error {
	active.controlMutex.Lock()
	defer active.controlMutex.Unlock()

	oldProcess, oldSelection, finish, err := active.beginRestream()

	if err != nil {
		return err
	}

	defer finish()

	if err := oldProcess.Stop(); err != nil {
		return fmt.Errorf("停止旧串流失败: %w", err)
	}

	switchError := switchFn(ctx)
	startSelection := selection

	if switchError != nil {
		startSelection = oldSelection
	}

	// 被控端已经重启完 Sunshine，调用方取消 ctx 也必须拉起 Moonlight，否则会话中断。
	process, startError := startQualityStream(context.WithoutCancel(ctx), active.runner, active.address, startSelection)

	if startError != nil {
		return errors.Join(switchError, fmt.Errorf("重新串流失败: %w", startError))
	}

	active.installProcess(process, startSelection)

	return switchError
}

// Wait 阻塞到 Moonlight 退出，然后清理服务端会话；重新串流期间等待新进程。
// 注入了退出检查钩子时，Moonlight 自行退出后先检查是否由被控端切换显示器引起，是则在重连期限内重新串流。
func (active *ActiveConnection) Wait() error {
	for {
		active.stateMutex.Lock()
		process := active.process
		active.stateMutex.Unlock()

		processError := process.Wait()

		active.stateMutex.Lock()
		isRestreaming := active.isRestreaming
		done := active.restreamDone
		isReplaced := active.process != process
		shouldCheckExit := !isRestreaming && !isReplaced && !active.isEnded && active.exitChecker != nil

		// 与 Restream 共用 stateMutex 标记连接结束，之后的 Restream 不再启动新进程。
		if !isRestreaming && !isReplaced && !shouldCheckExit {
			active.isEnded = true
		}

		active.stateMutex.Unlock()

		if isRestreaming {
			<-done

			continue
		}

		if isReplaced {
			continue
		}

		if shouldCheckExit && active.reconnectAfterExit(process) {
			continue
		}

		active.cancelLifecycle()

		return errors.Join(processError, active.end())
	}
}

// reconnectAfterExit 在 Moonlight 退出后检查被控端是否切换了显示器，是则在期限内重新启动，返回 true 表示 Wait 应继续等待新进程。
func (active *ActiveConnection) reconnectAfterExit(exited StreamHandle) bool {
	active.controlMutex.Lock()
	defer active.controlMutex.Unlock()

	isContinued := false

	// 不继续等待新进程时在释放 controlMutex 前标记结束，之后的 Restream 不会再启动 Moonlight。
	defer func() {
		if !isContinued {
			active.markEnded()
		}
	}()

	active.stateMutex.Lock()
	isReplaced := active.process != exited
	isEnded := active.isEnded
	checker := active.exitChecker
	deadline := active.reconnectDeadline
	retryInterval := active.reconnectRetryInterval
	active.stateMutex.Unlock()

	if isReplaced {
		isContinued = true

		return true
	}

	if isEnded {
		return false
	}

	if deadline <= 0 {
		deadline = defaultReconnectDeadline
	}

	if retryInterval <= 0 {
		retryInterval = defaultReconnectRetryInterval
	}

	selection, isHostSwitched := checker(active.lifecycleCtx)

	if !isHostSwitched {
		return false
	}

	expireAt := time.Now().Add(deadline)

	for {
		// 退出检查返回前连接可能已被 Stop 结束，迟到的检查结果不能再启动 Moonlight。
		if active.lifecycleCtx.Err() != nil {
			return false
		}

		process, err := startQualityStream(active.lifecycleCtx, active.runner, active.address, selection)

		if err == nil {
			isContinued = active.installReconnected(process, selection)

			return isContinued
		}

		if active.lifecycleCtx.Err() != nil || time.Now().Add(retryInterval).After(expireAt) {
			return false
		}

		select {
		case <-active.lifecycleCtx.Done():
			return false
		case <-time.After(retryInterval):
		}
	}
}

// installReconnected 保存重连后的进程，连接已结束或已请求停止时终止新进程并返回 false。
func (active *ActiveConnection) installReconnected(process StreamHandle, selection quality.Selection) bool {
	active.stateMutex.Lock()

	if active.isEnded || active.lifecycleCtx.Err() != nil {
		active.stateMutex.Unlock()
		_ = process.Stop()

		return false
	}

	active.process = process
	active.selection = selection
	active.stateMutex.Unlock()

	return true
}

// markEnded 标记连接已结束并取消重连用的 ctx。
func (active *ActiveConnection) markEnded() {
	active.stateMutex.Lock()
	active.isEnded = true
	active.stateMutex.Unlock()

	active.cancelLifecycle()
}

// Stop 终止 Moonlight 并清理服务端会话，可重复调用。
func (active *ActiveConnection) Stop() error {
	// 先取消生命周期 ctx，正在重连的 Wait 立即放弃，避免 Stop 等待整个重连期限。
	active.cancelLifecycle()

	active.controlMutex.Lock()
	defer active.controlMutex.Unlock()

	return errors.Join(active.stopProcess(), active.end())
}

// StopForQuit 核验 Moonlight 退出，显式重试只结束已核对编号的原会话。
func (active *ActiveConnection) StopForQuit(ctx context.Context, isRetry bool, hasVerifiedCoreStop bool) error {
	active.cancelLifecycle()

	active.controlMutex.Lock()
	defer active.controlMutex.Unlock()

	var processErr error
	if !active.hasQuitProcessStopped {
		processErr = active.stopProcess()
		active.hasQuitProcessStopped = processErr == nil
	}

	var sessionErr error
	if hasVerifiedCoreStop {
		active.hasQuitSessionEnded = true
	}

	if !active.hasQuitSessionEnded {
		sessionErr = active.end()
		if sessionErr != nil && isRetry && active.endSessionID != "" {
			sessionErr = endConnection(ctx, active.client, active.deviceID, active.endSessionID)
		}

		active.hasQuitSessionEnded = sessionErr == nil
	}

	return errors.Join(processErr, sessionErr)
}

func (active *ActiveConnection) stopProcess() error {
	active.stateMutex.Lock()
	active.isEnded = true
	process := active.process
	active.stateMutex.Unlock()

	return process.Stop()
}

// end 清理服务端会话，只执行一次，之后返回同一个结果。
func (active *ActiveConnection) end() error {
	active.endOnce.Do(func() {
		// 会话结束时调用方的 ctx 可能早已取消，清理必须独立于它完成。
		active.endError = endConnection(context.Background(), active.client, active.deviceID, active.endSessionID)
	})

	return active.endError
}
