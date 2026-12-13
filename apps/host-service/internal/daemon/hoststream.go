// 被控端串流：启动本机 Sunshine、转发 tailnet 标准端口、提交配对 PIN 并在会话结束时关闭串流
// 创建日期：2026-12-05
// 修改日期：2026-12-13

package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/pairing"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

// sunshineStopTimeout 是退出时等待 Sunshine 停止的上限。
const sunshineStopTimeout = 15 * time.Second

// closeStreamTimeout 是会话结束时请求 Sunshine 关闭串流的超时。
const closeStreamTimeout = 5 * time.Second

// 转发器名称，写入转发诊断日志的 forwarder 字段，区分被控端 tailnet、被控端局域网、控制端 tailnet 与控制端连接码直连转发。
const (
	forwarderNameHostTailnet     = "host-tailnet"
	forwarderNameHostLAN         = "host-lan"
	forwarderNameLoopbackTailnet = "loopback-tailnet"
	forwarderNameLoopbackDirect  = "loopback-direct"
)

// summaryReasonSessionEnd 是会话结束时转发流量汇总的 reason 字段。
const summaryReasonSessionEnd = "session_end"

// trafficSummarizer 是能按需记录流量汇总的转发器，*ports.Forwarder 满足它。
type trafficSummarizer interface {
	LogTrafficSummary(reason string)
}

// revokePairingsTimeout 是启动与退出时取消残留配对的总超时。
const revokePairingsTimeout = 10 * time.Second

// errSunshineNotRunning 表示本机 Sunshine 没有创建或没有启动成功。
var errSunshineNotRunning = errors.New("本机没有运行 Sunshine")

// SunshineAPI 是被控端用到的 Sunshine 接口，由 sunshine.Client 实现。
type SunshineAPI interface {
	pairing.SunshineClient
	CloseApp(ctx context.Context) error
	ListClients(ctx context.Context) ([]sunshine.PairedClient, error)
	UnpairClient(ctx context.Context, uuid string) error
	UnpairAllClients(ctx context.Context) error
}

// ActiveSessionSource 提供当前会话，由 session.Manager 实现。
type ActiveSessionSource interface {
	GetActive() (session.Session, bool)
}

// sessionEnder 是可以按原因结束会话的会话来源，由 session.Manager 实现。
type sessionEnder interface {
	EndWithReason(sessionID string, reason session.EndReason) error
}

// LANConnectSource 提供允许局域网连接码连接的设置值，由 connectcode.Manager 实现。
type LANConnectSource interface {
	IsLANConnectAllowed() bool
}

// RemoteControlSource 提供被控开关的当前值与变化通知，由 hostinfo.Provider 实现。
type RemoteControlSource interface {
	GetRemoteControlState() (bool, uint64)
	WatchChanges(ctx context.Context) <-chan struct{}
}

// SunshineInstance 是被控端管理的 Sunshine 实例，由 sunshine.Manager 经 newManagerInstance 适配，测试用替身替换。
type SunshineInstance interface {
	Start(ctx context.Context) (ports.PortSet, error)
	Stop(ctx context.Context) error
	NewClient() (SunshineAPI, error)
	GetCertFile() string
}

// managerInstance 把 sunshine.Manager 适配为 SunshineInstance。
type managerInstance struct {
	manager *sunshine.Manager
}

// newManagerInstance 按选项创建真实的 Sunshine 实例。
func newManagerInstance(options sunshine.Options) (SunshineInstance, error) {
	manager, err := sunshine.NewManager(options)

	if err != nil {
		return nil, err
	}

	return &managerInstance{manager: manager}, nil
}

func (instance *managerInstance) Start(ctx context.Context) (ports.PortSet, error) {
	return instance.manager.Start(ctx)
}

func (instance *managerInstance) Stop(ctx context.Context) error {
	return instance.manager.Stop(ctx)
}

func (instance *managerInstance) NewClient() (SunshineAPI, error) {
	client, err := instance.manager.NewClient()

	if err != nil {
		return nil, err
	}

	return client, nil
}

func (instance *managerInstance) GetCertFile() string {
	return instance.manager.Layout().CertFile()
}

func (instance *managerInstance) GetStateFile() string {
	return instance.manager.Layout().StateFile()
}

// hostStream 管理被控端串流的全部资源，没有配置 Sunshine 二进制时所有方法都不做任何事。
type hostStream struct {
	logger          *slog.Logger
	node            ServiceNode
	options         Options
	permissionState *sunshinePermissionState

	// reconcileMutex 串行执行转发的启停判定，避免并发事件重复启动同一组转发。
	reconcileMutex sync.Mutex
	remoteControl  RemoteControlSource

	mutex     sync.Mutex
	instance  SunshineInstance
	actualSet ports.PortSet
	// suspended 是因被控开关关闭而没有运行的 Sunshine 实例，开关重新开启时再启动。
	suspended  SunshineInstance
	lanConnect LANConnectSource
	isRunning  bool
	forwarding io.Closer
	lanForward io.Closer
	lanAPI     *lanAPIServer
	pairings   *sessionPairingTracker
	sessions   ActiveSessionSource
	// privacyMode 提供被控时本机屏幕是否显示遮罩的设置，未绑定时按关闭处理。
	privacyMode PrivacyModeSource
	// revocations 保存尚未取消的连接码会话配对编号，只在配置了 Sunshine 时创建。
	revocations *revocablePairingStore
}

var _ remoteapi.CertificateSource = (*hostStream)(nil)

// newHostStream 创建被控端串流，节点不是 ServiceNode 时无法转发，只记录告警。
func newHostStream(logger *slog.Logger, node TailnetNode, options Options) *hostStream {
	stream := &hostStream{
		logger:  logger,
		options: options,
	}

	if options.SunshineCapture != nil {
		stream.permissionState = &sunshinePermissionState{}
	}

	serviceNode, isServiceNode := node.(ServiceNode)

	if stream.isEnabled() {
		stream.revocations = newRevocablePairingStore(logger, options.RevocablePairingsPath)
	}

	if isServiceNode {
		stream.node = serviceNode
	} else if stream.isEnabled() {
		logger.Warn("tailnet 节点不支持端口转发，被控端串流不可用")
	}

	return stream
}

// isEnabled 返回是否配置了 Sunshine 二进制。
func (stream *hostStream) isEnabled() bool {
	return stream.options.SunshineBinaryPath != ""
}

// buildPairingSubmitter 创建配对提交器，没有配置 Sunshine 时返回 nil，使 SubmitPairingPin 保持未实现。
func (stream *hostStream) buildPairingSubmitter() remoteapi.PairingSubmitter {
	if !stream.isEnabled() {
		return nil
	}

	submitter := pairing.NewSubmitter(func() (pairing.SunshineClient, error) {
		return stream.newSunshineClient()
	}, pairing.Options{})
	tracker := newSessionPairingTracker(stream.logger, stream, submitter)

	stream.mutex.Lock()
	stream.pairings = tracker
	stream.mutex.Unlock()

	return tracker
}

// buildCertificateSource 返回证书指纹来源，没有配置 Sunshine 时返回 nil。
func (stream *hostStream) buildCertificateSource() remoteapi.CertificateSource {
	if !stream.isEnabled() {
		return nil
	}

	return stream
}

// Start 启动 Sunshine 并等待健康检查通过，失败只记录错误日志，服务继续运行。
// 被控开关关闭时只创建实例不启动，开关重新开启后再启动。
func (stream *hostStream) Start(ctx context.Context) {
	if !stream.isEnabled() {
		return
	}

	instance, err := stream.createInstance()

	if err != nil {
		stream.logger.Error("创建 Sunshine 实例失败，被控端串流不可用", "error", err)

		return
	}

	if stream.permissionState != nil {
		stream.reconcileMutex.Lock()
		stream.permissionState.context = ctx
		stream.mutex.Lock()
		stream.suspended = instance
		stream.mutex.Unlock()

		stopCtx, cancel := context.WithTimeout(ctx, sunshineStopTimeout)

		if err := stream.options.SunshineServiceControl.Stop(stopCtx); err != nil {
			stream.permissionState.isStopPending = true
			stream.logger.Warn("上次 Sunshine 进程尚未完成清理", "error", err)
		}

		cancel()
		stream.reconcileMutex.Unlock()
		stream.reconcileForwarding(ctx)

		return
	}

	if !stream.isRemoteControlAllowed() {
		stream.mutex.Lock()
		stream.suspended = instance
		stream.mutex.Unlock()

		stream.logger.Info("被控开关已关闭，暂不启动 Sunshine")

		return
	}

	if !stream.startInstance(ctx, instance) {
		// 保留实例为挂起状态，下一次转发复核时重新启动
		stream.mutex.Lock()
		stream.suspended = instance
		stream.mutex.Unlock()

		return
	}

	stream.reconcileForwarding(ctx)
}

// startInstance 启动 Sunshine 实例、取消残留配对并登记为运行中，失败只记录错误日志并返回 false。
func (stream *hostStream) startInstance(ctx context.Context, instance SunshineInstance) bool {
	actualSet, err := instance.Start(ctx)

	if err != nil {
		stream.logger.Error("启动 Sunshine 失败，被控端串流不可用", "error", err)

		if stream.permissionState != nil {
			stream.permissionState.isStopPending = true
		}

		return false
	}

	if stream.permissionState == nil && stream.isRemoteControlAllowed() {
		stream.revokeLeftoverPairings(ctx, instance)
	}

	stream.removeDuplicateIdentities(ctx, instance, nil)
	stream.resetSunshinePrivacy(instance)

	stream.mutex.Lock()
	stream.instance = instance
	stream.actualSet = actualSet
	stream.isRunning = true
	stream.suspended = nil
	stream.mutex.Unlock()

	stream.logger.Info("Sunshine 已启动", "baseTCP", actualSet.TCP[0], "baseUDP", actualSet.UDP[0])

	return true
}

// BindSessions 绑定会话来源，记录配对时据此判断会话是否为连接码或固定密码会话。
func (stream *hostStream) BindSessions(sessions ActiveSessionSource) {
	stream.mutex.Lock()
	stream.sessions = sessions
	stream.mutex.Unlock()
}

// isRevocableSession 判断指定会话是否为当前的连接码或固定密码会话，没有绑定会话来源时返回 false。
func (stream *hostStream) isRevocableSession(sessionID string) bool {
	stream.mutex.Lock()
	sessions := stream.sessions
	stream.mutex.Unlock()

	if sessions == nil {
		return false
	}

	activeSession, hasActive := sessions.GetActive()

	return hasActive && activeSession.ID == sessionID && activeSession.IsPairingRevocable
}

// BindRemoteControl 绑定被控开关来源，转发的启停据此判定，未绑定时按开关开启处理。
func (stream *hostStream) BindRemoteControl(source RemoteControlSource) {
	stream.mutex.Lock()
	stream.remoteControl = source
	stream.mutex.Unlock()
}

// BindLANConnect 绑定允许局域网连接码连接的设置来源，未绑定时只按 Options 的 IsLANForwardingEnabled 判定。
func (stream *hostStream) BindLANConnect(source LANConnectSource) {
	stream.mutex.Lock()
	stream.lanConnect = source
	stream.mutex.Unlock()
}

// isLANForwardingEnabled 返回是否允许局域网连接码连接：Options 与用户设置都允许才为 true。
func (stream *hostStream) isLANForwardingEnabled() bool {
	if !stream.options.IsLANForwardingEnabled {
		return false
	}

	stream.mutex.Lock()
	source := stream.lanConnect
	stream.mutex.Unlock()

	return source == nil || source.IsLANConnectAllowed()
}

// HandleLANConnectChanged 在允许局域网连接码连接的设置变化后重新判定局域网接口与局域网转发的启停。
func (stream *hostStream) HandleLANConnectChanged(ctx context.Context) {
	stream.reconcileForwarding(ctx)
}

// BindLANAPI 绑定局域网接口，其监听的启停按被控开关与登录状态判定，传入 nil 表示没有局域网接口。
func (stream *hostStream) BindLANAPI(server *lanAPIServer) {
	stream.mutex.Lock()
	stream.lanAPI = server
	stream.mutex.Unlock()
}

// GetLANCertificateFingerprint 返回局域网接口证书的指纹，没有局域网接口时返回空串。
func (stream *hostStream) GetLANCertificateFingerprint() string {
	stream.mutex.Lock()
	server := stream.lanAPI
	stream.mutex.Unlock()

	if server == nil {
		return ""
	}

	return server.GetCertificateFingerprint()
}

// WatchRemoteControl 在被控开关变化时重新判定转发与局域网接口的启停，阻塞到 ctx 取消，没有绑定开关来源时直接返回。
func (stream *hostStream) WatchRemoteControl(ctx context.Context) {
	stream.mutex.Lock()
	source := stream.remoteControl
	stream.mutex.Unlock()

	if source == nil {
		return
	}

	changes := source.WatchChanges(ctx)

	for range changes {
		stream.HandleRemoteControlChanged(ctx)
	}
}

// HandleRemoteControlChanged 复核被控开关与运行条件，显示器和编码能力变化也会触发。
func (stream *hostStream) HandleRemoteControlChanged(ctx context.Context) {
	if stream.permissionState == nil && !stream.isRemoteControlAllowed() {
		stream.endActiveSessionForDisabled()
	}

	stream.reconcileForwarding(ctx)
}

// endActiveSessionForDisabled 以被控开关关闭为原因结束当前会话，没有会话时不做任何事，失败只记录日志。
func (stream *hostStream) endActiveSessionForDisabled() {
	stream.mutex.Lock()
	sessions := stream.sessions
	stream.mutex.Unlock()

	if sessions == nil {
		return
	}

	activeSession, hasActive := sessions.GetActive()

	if !hasActive {
		return
	}

	ender, isEnder := sessions.(sessionEnder)

	if !isEnder {
		stream.logger.Warn("会话来源不支持按原因结束，被控开关关闭后会话仍在进行", "sessionID", activeSession.ID)

		return
	}

	err := ender.EndWithReason(activeSession.ID, session.EndReasonRemoteControlDisabled)

	if err != nil && !errors.Is(err, session.ErrSessionNotFound) {
		stream.logger.Warn("被控开关关闭后结束会话失败", "sessionID", activeSession.ID, "error", err)

		return
	}

	stream.logger.Info("被控开关已关闭，已结束当前会话", "sessionID", activeSession.ID)
}

// isRemoteControlAllowed 返回被控开关是否开启，未绑定开关来源时返回 true。
func (stream *hostStream) isRemoteControlAllowed() bool {
	isAllowed, _ := stream.getRemoteControlState()

	return isAllowed
}

func (stream *hostStream) getRemoteControlState() (bool, uint64) {
	stream.mutex.Lock()
	source := stream.remoteControl
	stream.mutex.Unlock()

	if source == nil {
		return true, 0
	}

	return source.GetRemoteControlState()
}

// reconcileForwarding 按被控开关与 tailnet 登录状态启停局域网接口、局域网转发与 tailnet 转发。
// 开关关闭时全部关闭，不在任何网卡上监听接口端口与 Sunshine 标准端口。
func (stream *hostStream) reconcileForwarding(ctx context.Context) {
	stream.reconcileMutex.Lock()
	defer stream.reconcileMutex.Unlock()

	if stream.permissionState != nil {
		stream.reconcileMacSunshine(ctx)

		return
	}

	stream.reconcileLANAPILocked(ctx)
	stream.reconcileSunshineForwardingLocked(ctx)
}

// reconcileLANAPI 按被控开关与 tailnet 登录状态启停局域网接口。
func (stream *hostStream) reconcileLANAPI(ctx context.Context) {
	stream.reconcileMutex.Lock()
	defer stream.reconcileMutex.Unlock()

	stream.reconcileLANAPILocked(ctx)
}

// reconcileLANAPILocked 判定局域网接口是否监听，判定规则与局域网转发一致，调用方须持有 reconcileMutex。
func (stream *hostStream) reconcileLANAPILocked(ctx context.Context) {
	stream.mutex.Lock()
	server := stream.lanAPI
	stream.mutex.Unlock()

	if server == nil {
		return
	}

	if !stream.isRemoteControlAllowed() || (stream.permissionState != nil && !stream.permissionState.wasHostReady) {
		server.Stop()

		return
	}

	status, hasStatus := stream.queryTailnetStatus(ctx)

	if !hasStatus {
		return
	}

	if shouldForwardOnLAN(status, stream.node != nil, stream.isLANForwardingEnabled()) {
		server.Start(ctx)
	} else if isLoggedIn(status, stream.node != nil) {
		server.Stop()
	}
}

// reconcileSunshineForwardingLocked 按被控开关与登录状态启停 Sunshine、局域网转发与 tailnet 转发。
// 开关关闭时停止转发与 Sunshine，开关开启时先恢复被挂起的 Sunshine，Sunshine 没有运行时不转发。
func (stream *hostStream) reconcileSunshineForwardingLocked(ctx context.Context) {
	if !stream.isRemoteControlAllowed() {
		stream.stopForwarding()
		stream.stopLANForwarding()
		stream.suspendSunshine()

		return
	}

	stream.resumeSunshine(ctx)

	stream.startSunshineForwarding(ctx)
}

func (stream *hostStream) startSunshineForwarding(ctx context.Context) {
	stream.mutex.Lock()
	isRunning := stream.isRunning
	actualSet := stream.actualSet
	stream.mutex.Unlock()

	if !isRunning {
		return
	}

	status, hasStatus := stream.queryTailnetStatus(ctx)

	if !hasStatus {
		return
	}

	if shouldForwardOnLAN(status, stream.node != nil, stream.isLANForwardingEnabled()) {
		stream.startLANForwarding(actualSet)
	} else if isLoggedIn(status, stream.node != nil) {
		stream.stopLANForwarding()
	}

	stream.startTailnetForwarding(status, actualSet)
}

// suspendSunshine 停止运行中的 Sunshine 并保留实例，等被控开关重新开启时再启动，没有运行时不做任何事，失败只记录日志。
func (stream *hostStream) suspendSunshine() {
	stream.mutex.Lock()
	instance := stream.instance
	isRunning := stream.isRunning

	if isRunning && instance != nil {
		stream.suspended = instance
	}

	stream.instance = nil
	stream.isRunning = false
	stream.mutex.Unlock()

	if !isRunning || instance == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), sunshineStopTimeout)
	defer cancel()

	if err := instance.Stop(ctx); err != nil {
		stream.logger.Error("被控开关关闭后停止 Sunshine 失败", "error", err)

		return
	}

	stream.logger.Info("被控开关已关闭，已停止 Sunshine")
}

// resumeSunshine 在被控开关开启后启动被挂起的 Sunshine，没有挂起的实例时不做任何事，启动失败时保留实例，下一次判定再重试。
func (stream *hostStream) resumeSunshine(ctx context.Context) {
	stream.mutex.Lock()
	instance := stream.suspended
	stream.mutex.Unlock()

	if instance == nil {
		return
	}

	if stream.startInstance(ctx, instance) {
		stream.logger.Info("被控开关已开启，已启动 Sunshine")
	}
}

// queryTailnetStatus 读取 tailnet 状态，节点不支持转发时返回未登录状态，读取失败时返回 false。
func (stream *hostStream) queryTailnetStatus(ctx context.Context) (tailnet.NodeStatus, bool) {
	if stream.node == nil {
		return tailnet.NodeStatus{State: tailnet.LoginStateNeedsLogin}, true
	}

	status, err := stream.node.GetStatus(ctx)

	if err != nil {
		stream.logger.Warn("读取 tailnet 状态失败，暂不调整端口转发", "error", err)

		return tailnet.NodeStatus{}, false
	}

	return status, true
}

// isLoggedIn 判断 tailnet 是否已登录，只有明确要求登录时才算未登录，启动中的过渡状态不改变转发。
func isLoggedIn(status tailnet.NodeStatus, hasNode bool) bool {
	return hasNode && status.State != tailnet.LoginStateNeedsLogin && status.State != tailnet.LoginStateUnknown && status.State != tailnet.LoginStateStarting
}

// shouldForwardOnLAN 判断是否应在局域网地址上转发：未登录时一律转发，已登录时取决于允许局域网连接码连接的设置。
func shouldForwardOnLAN(status tailnet.NodeStatus, hasNode bool, isLANAllowed bool) bool {
	if !hasNode || status.State == tailnet.LoginStateNeedsLogin {
		return true
	}

	return isLANAllowed
}

// startLANForwarding 在本机全部网卡上转发 Sunshine 标准端口，已在转发时跳过，失败只记录告警。
func (stream *hostStream) startLANForwarding(actualSet ports.PortSet) {
	stream.mutex.Lock()
	isForwarding := stream.lanForward != nil
	stream.mutex.Unlock()

	if isForwarding {
		return
	}

	forwarding, err := stream.openLANForwarding(actualSet)

	if err != nil {
		stream.logger.Warn("启动被控端局域网端口转发失败，连接码直连不可用", "error", err)

		return
	}

	stream.mutex.Lock()
	stream.lanForward = forwarding
	stream.mutex.Unlock()

	stream.logger.Info("被控端局域网端口转发已启动")
}

// stopLANForwarding 关闭局域网转发，没有转发时不做任何事。
func (stream *hostStream) stopLANForwarding() {
	stream.mutex.Lock()
	lanForward := stream.lanForward
	stream.lanForward = nil
	stream.mutex.Unlock()

	if lanForward == nil {
		return
	}

	if err := lanForward.Close(); err != nil {
		stream.logger.Error("停止被控端局域网端口转发失败", "error", err)

		return
	}

	stream.logger.Info("被控端局域网端口转发已停止")
}

// stopLANAPI 关闭局域网接口监听，没有绑定或没有监听时不做任何事。
func (stream *hostStream) stopLANAPI() {
	stream.mutex.Lock()
	server := stream.lanAPI
	stream.mutex.Unlock()

	if server != nil {
		server.Stop()
	}
}

// stopForwarding 关闭 tailnet 转发，没有转发时不做任何事。
func (stream *hostStream) stopForwarding() {
	stream.mutex.Lock()
	forwarding := stream.forwarding
	stream.forwarding = nil
	stream.mutex.Unlock()

	if forwarding == nil {
		return
	}

	if err := forwarding.Close(); err != nil {
		stream.logger.Error("停止被控端端口转发失败", "error", err)

		return
	}

	stream.logger.Info("被控端端口转发已停止")
}

// openLANForwarding 开始局域网转发，Options 提供了启动函数时用它。
func (stream *hostStream) openLANForwarding(actualSet ports.PortSet) (io.Closer, error) {
	if stream.options.StartLANForwarding != nil {
		return stream.options.StartLANForwarding(actualSet)
	}

	forwarder, err := ports.StartLANForwarding(actualSet, ports.ForwardOptions{Logger: stream.logger.With("forwarder", forwarderNameHostLAN)})

	if err != nil {
		return nil, err
	}

	return forwarder, nil
}

// createInstance 按选项创建 Sunshine 实例，Options 提供了创建函数时用它。
func (stream *hostStream) createInstance() (SunshineInstance, error) {
	sunshineOptions := sunshine.Options{
		BinaryPath:     stream.options.SunshineBinaryPath,
		ConfigDir:      stream.options.SunshineConfigDir,
		ConfigFile:     stream.options.SunshineConfigFile,
		ServiceControl: stream.options.SunshineServiceControl,
		RuntimeUser:    stream.options.SunshineRuntimeUser,
	}

	if stream.options.NewSunshine != nil {
		return stream.options.NewSunshine(sunshineOptions)
	}

	return newManagerInstance(sunshineOptions)
}

// HandleTailnetEvent 在 tailnet 状态变化后重新判定转发的启停。
func (stream *hostStream) HandleTailnetEvent(ctx context.Context) {
	stream.reconcileForwarding(ctx)
}

// startTailnetForwarding 在 tailnet 进入 Running 且有 IPv4 地址后开始转发，已在转发时跳过。
func (stream *hostStream) startTailnetForwarding(status tailnet.NodeStatus, actualSet ports.PortSet) {
	stream.mutex.Lock()
	isForwarding := stream.forwarding != nil
	stream.mutex.Unlock()

	if isForwarding || stream.node == nil {
		return
	}

	address, hasAddress := findIPv4Address(status)

	if status.State != tailnet.LoginStateRunning || !hasAddress {
		return
	}

	forwarding, err := stream.startForwarding(ports.HostForwardConfig{
		Tailnet:        stream.node,
		TailnetAddress: address,
		ActualSet:      actualSet,
		Options:        ports.ForwardOptions{Logger: stream.logger.With("forwarder", forwarderNameHostTailnet)},
	})

	if err != nil {
		stream.logger.Error("启动被控端端口转发失败", "error", err)

		return
	}

	stream.mutex.Lock()
	stream.forwarding = forwarding
	stream.mutex.Unlock()

	stream.logger.Info("被控端端口转发已启动", "tailnetAddress", address.String())
}

// startForwarding 开始转发，Options 提供了启动函数时用它。
func (stream *hostStream) startForwarding(config ports.HostForwardConfig) (io.Closer, error) {
	if stream.options.StartHostForwarding != nil {
		return stream.options.StartHostForwarding(config)
	}

	forwarder, err := ports.StartHostForwarding(config)

	if err != nil {
		return nil, err
	}

	return forwarder, nil
}

// findIPv4Address 返回状态里的第一个 IPv4 地址。
func findIPv4Address(status tailnet.NodeStatus) (netip.Addr, bool) {
	for _, address := range status.TailscaleIPs {
		if address.Is4() {
			return address, true
		}
	}

	return netip.Addr{}, false
}

// HandleSessionReplaced 在同设备重连替换旧会话时，把旧连接码会话新增的配对并入新会话，由新会话结束时取消。
func (stream *hostStream) HandleSessionReplaced(replacedSession session.Session, openedSession session.Session) {
	stream.mutex.Lock()
	tracker := stream.pairings
	stream.mutex.Unlock()

	if tracker == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), closeStreamTimeout)
	defer cancel()

	tracker.transferSessionPairings(ctx, replacedSession, openedSession.ID)
}

// HandleSessionEnd 在会话结束后记录转发流量汇总、关闭 Sunshine 的会话防窥开关并请求关闭串流，连接码与固定密码建立的会话还取消该会话新增的配对，失败只记录日志。
// 同账号会话保留配对，连接码会话取消配对后必须重新经 RequestSession 校验并配对才能再次串流。
func (stream *hostStream) HandleSessionEnd(endedSession session.Session) {
	stream.logForwardingTrafficSummary()

	client, err := stream.newSunshineClient()

	if err != nil {
		stream.logger.Warn("会话已结束但 Sunshine 不可用，无法关闭串流", "sessionID", endedSession.ID, "error", err)

		return
	}

	stream.clearSessionPrivacy(client, endedSession)
	stream.closeStreaming(client, endedSession)
	stream.unpairSessionClient(client, endedSession)
}

// logForwardingTrafficSummary 记录 tailnet 与局域网转发自上次汇总以来的流量，被控端转发跨会话常驻，按会话结束切分统计。
func (stream *hostStream) logForwardingTrafficSummary() {
	stream.mutex.Lock()
	forwardings := []io.Closer{
		stream.forwarding,
		stream.lanForward,
	}
	stream.mutex.Unlock()

	for _, forwarding := range forwardings {
		summarizer, isSummarizer := forwarding.(trafficSummarizer)

		if !isSummarizer {
			continue
		}

		summarizer.LogTrafficSummary(summaryReasonSessionEnd)
	}
}

// closeStreaming 请求 Sunshine 关闭串流，失败只记录日志。
func (stream *hostStream) closeStreaming(client SunshineAPI, endedSession session.Session) {
	ctx, cancel := context.WithTimeout(context.Background(), closeStreamTimeout)
	defer cancel()

	if err := client.CloseApp(ctx); err != nil {
		stream.logger.Warn("关闭 Sunshine 串流失败", "sessionID", endedSession.ID, "error", err)

		return
	}

	stream.logger.Info("会话已结束，已关闭 Sunshine 串流", "sessionID", endedSession.ID)
}

// unpairSessionClient 取消该会话提交 PIN 后新增的配对，只对连接码与固定密码会话生效，失败只记录日志。
// 按配对编号取消而不是按客户端名，避免误取消同名的其他已配对设备。
func (stream *hostStream) unpairSessionClient(client SunshineAPI, endedSession session.Session) {
	stream.mutex.Lock()
	tracker := stream.pairings
	stream.mutex.Unlock()

	if tracker == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), closeStreamTimeout)
	defer cancel()

	pairedUUIDs, carriedUUIDs := tracker.takeSessionPairings(ctx, endedSession.ID, strings.TrimSpace(endedSession.ClientName))
	revokedUUIDs := carriedUUIDs

	if endedSession.IsPairingRevocable {
		revokedUUIDs = append(revokedUUIDs, pairedUUIDs...)
	}

	if len(revokedUUIDs) == 0 {
		return
	}

	if err := stream.revocations.Add(revokedUUIDs...); err != nil {
		stream.logger.Warn("保存待取消配对记录失败", "sessionID", endedSession.ID, "error", err)
	}

	for _, pairedUUID := range revokedUUIDs {
		if err := client.UnpairClient(ctx, pairedUUID); err != nil {
			stream.logger.Warn("取消客户端配对失败，记录保留到下次启动或退出时重试", "sessionID", endedSession.ID, "error", err)

			continue
		}

		stream.logger.Info("会话已结束，已取消客户端配对", "sessionID", endedSession.ID)

		if err := stream.revocations.Remove(pairedUUID); err != nil {
			stream.logger.Warn("删除待取消配对记录失败", "sessionID", endedSession.ID, "error", err)
		}
	}
}

// revokeLeftoverPairings 取消已登记的临时配对，全部记录移除时返回 true。
func (stream *hostStream) revokeLeftoverPairings(ctx context.Context, instance SunshineInstance) bool {
	if stream.revocations == nil {
		return true
	}

	pending := stream.revocations.List()
	if len(pending) == 0 {
		return true
	}

	client, err := instance.NewClient()
	if err != nil {
		stream.logger.Warn("Sunshine 不可用，无法取消残留的连接码配对", "error", err)

		return false
	}

	ctx, cancel := context.WithTimeout(ctx, revokePairingsTimeout)
	defer cancel()

	pairedClients, listErr := client.ListClients(ctx)
	if listErr != nil {
		stream.logger.Warn("查询已配对客户端失败，直接按记录取消残留的连接码配对", "error", listErr)
	}

	pairedUUIDs := buildPairedUUIDSet(pairedClients)

	for _, storedUUID := range pending {
		_, isPaired := pairedUUIDs[storedUUID]
		if listErr == nil && !isPaired {
			stream.removeRevocation(storedUUID)

			continue
		}

		if err := client.UnpairClient(ctx, storedUUID); err != nil {
			stream.logger.Warn("取消残留的连接码配对失败，记录保留到下次重试", "error", err)

			continue
		}

		stream.logger.Info("已取消残留的连接码配对")
		stream.removeRevocation(storedUUID)
	}

	return len(stream.revocations.List()) == 0
}

// removeRevocation 删除一条待取消配对记录，失败只记录日志。
func (stream *hostStream) removeRevocation(revokedUUID string) {
	if err := stream.revocations.Remove(revokedUUID); err != nil {
		stream.logger.Warn("删除待取消配对记录失败", "error", err)
	}
}

// newSunshineClient 获取访问当前 Sunshine 的客户端，Sunshine 没有运行时返回错误。
func (stream *hostStream) newSunshineClient() (SunshineAPI, error) {
	stream.mutex.Lock()
	instance := stream.instance
	stream.mutex.Unlock()

	if instance == nil {
		return nil, errSunshineNotRunning
	}

	return instance.NewClient()
}

// GetSunshineActualBase 返回运行中 Sunshine 的实际基准端口，没有运行时第二个返回值为 false。
func (stream *hostStream) GetSunshineActualBase() (int, bool) {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	if !stream.isRunning || stream.actualSet.Base == 0 {
		return 0, false
	}

	return stream.actualSet.Base, true
}

// GetCertificateFingerprint 返回 Sunshine 证书 DER 的 SHA-256，小写十六进制且没有分隔符。
func (stream *hostStream) GetCertificateFingerprint() (string, error) {
	stream.mutex.Lock()
	instance := stream.instance
	stream.mutex.Unlock()

	if instance == nil {
		return "", errSunshineNotRunning
	}

	content, err := os.ReadFile(instance.GetCertFile())

	if err != nil {
		return "", fmt.Errorf("读取 Sunshine 证书失败: %w", err)
	}

	for {
		var block *pem.Block

		block, content = pem.Decode(content)

		if block == nil {
			return "", errors.New("证书文件没有 CERTIFICATE 块")
		}

		if block.Type == "CERTIFICATE" {
			digest := sha256.Sum256(block.Bytes)

			return hex.EncodeToString(digest[:]), nil
		}
	}
}

// Stop 在固定预算内关闭接入并核验 Sunshine 退出。
func (stream *hostStream) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), sunshineStopTimeout)
	defer cancel()

	return stream.StopWithContext(ctx)
}

// StopWithContext 让退出协调传入包含锁等待的停止预算。
func (stream *hostStream) StopWithContext(ctx context.Context) error {
	lockWait := time.NewTicker(50 * time.Millisecond)
	defer lockWait.Stop()

	for !stream.reconcileMutex.TryLock() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-lockWait.C:
		}
	}

	defer stream.reconcileMutex.Unlock()

	if err := ctx.Err(); err != nil {
		return err
	}

	if stream.permissionState != nil {
		stream.permissionState.isStopping = true

		return stream.stopPermissionInstance(ctx)
	}

	stream.mutex.Lock()
	instance := stream.instance
	isRunning := stream.isRunning
	stream.mutex.Unlock()

	if isRunning && instance != nil {
		stream.revokeLeftoverPairings(ctx, instance)
	}

	stream.stopForwarding()
	stream.stopLANForwarding()
	stream.stopLANAPI()

	if !isRunning || instance == nil {
		if stream.options.stopInstalledSunshine != nil {
			return stream.options.stopInstalledSunshine(ctx)
		}

		return nil
	}

	if err := instance.Stop(ctx); err != nil {
		return err
	}

	stream.mutex.Lock()
	stream.instance = nil
	stream.isRunning = false
	stream.suspended = nil
	stream.mutex.Unlock()

	return nil
}
