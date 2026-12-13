// 控制端连接服务，向被控端申请会话、准备回环转发、转交配对 PIN 并维护会话心跳
// 创建日期：2026-12-05
// 修改日期：2026-12-12

// Package connection 实现控制端本机的 ConnectionService，是唯一同时持有 tsnet 节点与回环转发的编排入口。
package connection

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// defaultPairingTimeout 是配对等待上限：被控端排队最长 30 秒加 30 秒配对锁，再留 10 秒余量。
const defaultPairingTimeout = 70 * time.Second

// defaultRemoteTimeout 是心跳、结束会话与拨号探测的单次超时。
const defaultRemoteTimeout = 10 * time.Second

// defaultDisplaySwitchTimeout 是申请会话与切换显示器的单次超时：被控端停止 10 秒、启动 30 秒、回滚启动 30 秒，再留 10 秒余量。
const defaultDisplaySwitchTimeout = 80 * time.Second

// ErrInvalidOptions 表示创建连接服务的依赖缺失。
var ErrInvalidOptions = errors.New("连接服务配置无效")

// errPeerSunshinePortUnknown 表示对端没有返回 Sunshine 实际端口，对端串流服务没有运行或版本过旧。
var errPeerSunshinePortUnknown = errors.New("对方电脑的串流服务没有运行，请确认对方已开启允许被远程控制，并把 DeskLink 更新到最新版本")

// errLoopbackPortsInUse 表示本机回环地址上对端实际端口已被占用。
var errLoopbackPortsInUse = errors.New("本机正在连接另一台使用相同端口的电脑，请先断开后再连接")

// PeerDirectory 是连接服务用到的 tailnet 能力，*tailnet.Node 已满足。
type PeerDirectory interface {
	FindPeer(ctx context.Context, deviceID string) (tailnet.PeerInfo, error)
	GetStatus(ctx context.Context) (tailnet.NodeStatus, error)
	Dial(ctx context.Context, network string, address string) (net.Conn, error)
}

// LoopbackForwarder 是连接服务用到的回环转发能力，*ports.LoopbackManager 已满足。
type LoopbackForwarder interface {
	Open(deviceID string, remoteAddress netip.Addr, remoteActualBase int) (ports.LoopbackForward, error)
	Close(deviceID string)
}

// ConnectionRecorder 保存控制侧的连接记录，由 records.Store 实现，未接入时不记录。
type ConnectionRecorder interface {
	Append(record records.Record) (string, error)
	Finish(recordID string, endedAt time.Time, reason desklinkv1.ConnectionEndReason) error
}

// PeerLinkSource 返回最近一次的对端链路快照，用于判定连接记录的链路类型，由 tailnet.LinkMonitor 实现。
type PeerLinkSource interface {
	GetLinks() []tailnet.PeerLink
}

// Options 是连接服务的依赖与可调参数。
type Options struct {
	Peers    PeerDirectory
	Loopback LoopbackForwarder
	// DirectLoopback 是按 IP 直连非 tailnet 地址时使用的回环转发，nil 时与 Loopback 相同。
	DirectLoopback LoopbackForwarder
	// StatePath 是设备记录 JSON 文件路径，为空时只在内存中保存。
	StatePath string
	// NewSessionClient 按对端地址与用户核对过的证书指纹创建 SessionService 客户端，nil 时经 Peers.Dial 访问对端的 RemoteAPIPort。
	NewSessionClient func(peer netip.Addr, fingerprint string) desklinkv1connect.SessionServiceClient
	// NewHostInfoClient 按对端地址创建 HostInfoService 客户端，只走 tailnet，nil 时经 Peers.Dial 访问对端的 RemoteAPIPort。
	NewHostInfoClient func(peer netip.Addr) desklinkv1connect.HostInfoServiceClient
	// NewClipboardClient 按对端地址与用户核对过的证书指纹创建 ClipboardService 客户端，nil 时 tailnet 地址经 Peers.Dial 走明文 HTTP/2，其余地址走指纹固定的 HTTPS。
	NewClipboardClient func(peer netip.Addr, fingerprint string) desklinkv1connect.ClipboardServiceClient
	// NewFileClient 按对端地址与用户核对过的证书指纹创建 FileService 客户端，nil 时的传输选择与 NewClipboardClient 相同。
	NewFileClient func(peer netip.Addr, fingerprint string) desklinkv1connect.FileServiceClient
	// PairingTimeout 是 PairDevice 的等待上限，0 取 70 秒。
	PairingTimeout time.Duration
	Logger         *slog.Logger
	// Recorder 保存控制侧连接记录，为 nil 时不记录。
	Recorder ConnectionRecorder
	// Links 提供对端链路快照，为 nil 时经 tailnet 的连接记录链路为未知。
	Links PeerLinkSource
	// Resolver 按 9 位设备 ID 查找被控端，nil 时同时在同一 tailnet 与局域网内查找。
	Resolver DeviceResolver
}

// connection 是与一台被控端的进行中连接。
type connection struct {
	deviceID    string
	peerAddress netip.Addr
	// peerName 是写入连接路径的对端名称，与连接记录的 peer_name 一致。
	peerName     string
	clientName   string
	sessionID    string
	sessionToken string
	// peerFingerprint 是建立会话时用户核对过的对端证书指纹，tailnet 会话为空。
	peerFingerprint string
	client          desklinkv1connect.SessionServiceClient
	loopback        LoopbackForwarder
	context         context.Context
	cancel          context.CancelFunc
	// heartbeatDone 在心跳协程退出后关闭。
	heartbeatDone chan struct{}
	// pathWatchDone 在链路变化监视协程退出后关闭。
	pathWatchDone chan struct{}
	// netstackAtStart 是会话开始时 tsnet netstack 的 UDP 累计计数，hasNetstackAtStart 为 false 表示没有读到。
	netstackAtStart    tailnet.NetstackUDPStats
	hasNetstackAtStart bool
	// pin 只在尚未配对时有值，由 Service.mutex 保护。
	pin string
	// recordID 是该连接对应的连接记录编号，没有记录时为空。
	recordID string
}

// releaseReason 表示连接被清理的原因，决定是否通知被控端与等待心跳协程。
type releaseReason int

const (
	// releaseByCaller 表示本机调用结束连接。
	releaseByCaller releaseReason = iota
	// releaseByHeartbeat 表示心跳得知被控端会话已不存在。
	releaseByHeartbeat
	// releaseByHeartbeatFailure 表示心跳连续失败，判定网络中断。
	releaseByHeartbeatFailure
)

// Service 实现 desklinkv1connect.ConnectionServiceHandler。
type Service struct {
	peers                PeerDirectory
	loopback             LoopbackForwarder
	directLoopback       LoopbackForwarder
	store                *deviceStore
	newSessionClient     func(peer netip.Addr, fingerprint string) desklinkv1connect.SessionServiceClient
	newHostInfoClient    func(peer netip.Addr) desklinkv1connect.HostInfoServiceClient
	newClipboardClient   func(peer netip.Addr, fingerprint string) desklinkv1connect.ClipboardServiceClient
	newFileClient        func(peer netip.Addr, fingerprint string) desklinkv1connect.FileServiceClient
	closeIdle            func()
	pairingTimeout       time.Duration
	remoteTimeout        time.Duration
	displaySwitchTimeout time.Duration
	heartbeatInterval    time.Duration
	logger               *slog.Logger
	baseContext          context.Context
	cancelBase           context.CancelFunc
	recorder             ConnectionRecorder
	links                PeerLinkSource
	resolver             DeviceResolver
	now                  func() time.Time
	paths                pathHistory
	pathWatchInterval    time.Duration

	mutex       sync.Mutex
	isClosed    bool
	connections map[string]*connection
	deviceLocks map[string]*sync.Mutex
	watchers    map[*sessionWatcher]struct{}
}

var _ desklinkv1connect.ConnectionServiceHandler = (*Service)(nil)

// NewService 创建连接服务，Peers 与 Loopback 不能为空。
func NewService(options Options) (*Service, error) {
	if options.Peers == nil || options.Loopback == nil {
		return nil, fmt.Errorf("创建连接服务失败: %w", ErrInvalidOptions)
	}

	logger := options.Logger

	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	pairingTimeout := options.PairingTimeout

	if pairingTimeout <= 0 {
		pairingTimeout = defaultPairingTimeout
	}

	newSessionClient := options.NewSessionClient
	newHostInfoClient := options.NewHostInfoClient
	closeIdle := func() {}

	if newSessionClient == nil || newHostInfoClient == nil {
		defaultSessionClient, defaultHostInfoClient, closeDefaultIdle := newDefaultRemoteClients(options.Peers, ports.RemoteAPIPort)
		closeIdle = closeDefaultIdle

		if newSessionClient == nil {
			newSessionClient = defaultSessionClient
		}

		if newHostInfoClient == nil {
			newHostInfoClient = defaultHostInfoClient
		}
	}

	directLoopback := options.DirectLoopback

	if directLoopback == nil {
		directLoopback = options.Loopback
	}

	newClipboardClient := options.NewClipboardClient
	newFileClient := options.NewFileClient

	if newClipboardClient == nil || newFileClient == nil {
		defaultClipboardClient, defaultFileClient, closeStreamIdle := newDefaultStreamClients(options.Peers, ports.RemoteAPIPort)

		if newClipboardClient == nil {
			newClipboardClient = defaultClipboardClient
		}

		if newFileClient == nil {
			newFileClient = defaultFileClient
		}

		previousCloseIdle := closeIdle
		closeIdle = func() {
			previousCloseIdle()
			closeStreamIdle()
		}
	}

	resolver := options.Resolver

	if resolver == nil {
		resolver = newDefaultDeviceResolver(options.Peers, newSessionClient)
	}

	baseContext, cancelBase := context.WithCancel(context.Background())

	return &Service{
		peers:                options.Peers,
		loopback:             options.Loopback,
		directLoopback:       directLoopback,
		store:                newDeviceStore(options.StatePath, logger),
		newSessionClient:     newSessionClient,
		newHostInfoClient:    newHostInfoClient,
		newClipboardClient:   newClipboardClient,
		newFileClient:        newFileClient,
		closeIdle:            closeIdle,
		pairingTimeout:       pairingTimeout,
		remoteTimeout:        defaultRemoteTimeout,
		displaySwitchTimeout: defaultDisplaySwitchTimeout,
		heartbeatInterval:    defaultHeartbeatInterval,
		pathWatchInterval:    defaultPathWatchInterval,
		logger:               logger,
		baseContext:          baseContext,
		cancelBase:           cancelBase,
		recorder:             options.Recorder,
		links:                options.Links,
		resolver:             resolver,
		now:                  time.Now,
		connections:          make(map[string]*connection),
		deviceLocks:          make(map[string]*sync.Mutex),
		watchers:             make(map[*sessionWatcher]struct{}),
	}, nil
}

// Close 结束全部连接并拒绝后续连接，供 daemon 退出时调用。
func (service *Service) Close(ctx context.Context) {
	service.mutex.Lock()
	service.isClosed = true
	active := make([]*connection, 0, len(service.connections))

	for _, conn := range service.connections {
		active = append(active, conn)
	}

	service.mutex.Unlock()

	for _, conn := range active {
		service.releaseConnection(ctx, conn, releaseByCaller)
	}

	service.cancelBase()
	service.closeIdle()
}

// ConnectDevice 申请被控端会话、开启回环转发，尚未配对时生成 PIN，每次发起无论成败都记录一条控制侧连接记录与连接路径。
func (service *Service) ConnectDevice(ctx context.Context, request *connect.Request[desklinkv1.ConnectDeviceRequest]) (*connect.Response[desklinkv1.ConnectDeviceResponse], error) {
	attempt := &connectAttempt{startedAt: service.now()}

	var response *connect.Response[desklinkv1.ConnectDeviceResponse]
	var err error

	if strings.TrimSpace(request.Msg.GetPeerDeviceCode()) != "" {
		response, err = service.connectByDeviceCode(ctx, request.Msg, attempt)
	} else if strings.TrimSpace(request.Msg.GetPeerAddress()) != "" {
		response, err = service.connectByAddress(ctx, request.Msg, attempt)
	} else {
		response, err = service.connectByDevice(ctx, request.Msg, attempt)
	}

	if err != nil {
		service.recordFailedAttempt(attempt, err)
		service.recordAttemptPath(attempt, err)

		return nil, err
	}

	service.recordAttemptPath(attempt, nil)

	return response, nil
}

// connectByDevice 以同账号方式按设备 ID 经 tailnet 连接被控端。
func (service *Service) connectByDevice(ctx context.Context, message *desklinkv1.ConnectDeviceRequest, attempt *connectAttempt) (*connect.Response[desklinkv1.ConnectDeviceResponse], error) {
	deviceID := strings.TrimSpace(message.GetDeviceId())

	if deviceID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("device_id 不能为空"))
	}

	if service.getIsClosed() {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("连接服务已关闭"))
	}

	attempt.begin(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, records.ResolvePeerName("", deviceID), netip.Addr{}, false)

	unlock := service.lockDevice(deviceID)
	defer unlock()

	peer, err := service.getReachablePeer(ctx, deviceID)

	if err != nil {
		return nil, err
	}

	attempt.peerName = records.ResolvePeerName(peer.Name, deviceID)
	attempt.peerAddress = peer.Address

	localStatus, err := service.peers.GetStatus(ctx)

	if err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, fmt.Errorf("读取本机状态失败: %w", err))
	}

	if localStatus.DeviceID == "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("本机尚未登录 tailnet"))
	}

	service.endExistingConnection(ctx, deviceID)

	client := service.newSessionClient(peer.Address, "")
	sessionResponse, err := service.requestSession(ctx, client, localStatus, message.GetQualityPreset(), strings.TrimSpace(message.GetDisplayId()))

	if connect.CodeOf(err) == connect.CodeInvalidArgument {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}

	if err != nil {
		return nil, mapRequestSessionError(err)
	}

	record := service.store.getRecord(deviceID)
	forward, err := service.openLoopback(ctx, service.loopback, deviceID, peer.Address, client, sessionResponse)

	if err != nil {
		return nil, err
	}

	pin, err := service.preparePin(record)

	if err != nil {
		service.endRemoteSession(ctx, client, sessionResponse)
		service.loopback.Close(deviceID)

		return nil, connect.NewError(connect.CodeInternal, err)
	}

	service.startConnection(deviceID, peer.Address, localStatus.Hostname, client, service.loopback, sessionResponse, pin, attempt)

	return connect.NewResponse(&desklinkv1.ConnectDeviceResponse{
		SessionId:              sessionResponse.GetSessionId(),
		MoonlightAddress:       forward.MoonlightAddress(),
		LoopbackBasePort:       uint32(forward.PortSet.Base),
		IsLoopbackReused:       forward.IsReused,
		IsPaired:               record.IsPaired,
		PairingPin:             pin,
		DeviceName:             peer.Name,
		CertificateFingerprint: sessionResponse.GetCertificateFingerprint(),
		CanEndBySessionId:      true,
	}), nil
}

// PairDevice 把连接时生成的 PIN 交给被控端，成功后记录该设备已配对。
func (service *Service) PairDevice(ctx context.Context, request *connect.Request[desklinkv1.PairDeviceRequest]) (*connect.Response[desklinkv1.PairDeviceResponse], error) {
	deviceID := strings.TrimSpace(request.Msg.GetDeviceId())

	if deviceID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("device_id 不能为空"))
	}

	conn := service.getConnection(deviceID)

	if conn == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("该设备没有进行中的连接"))
	}

	if service.store.getRecord(deviceID).IsPaired {
		return connect.NewResponse(&desklinkv1.PairDeviceResponse{}), nil
	}

	pin := service.getPin(conn)

	if pin == "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("没有可用的配对 PIN，请重新连接"))
	}

	if err := service.submitPairingPin(ctx, conn, pin, strings.TrimSpace(request.Msg.GetClientUniqueId())); err != nil {
		return nil, err
	}

	if err := service.store.updateRecord(deviceID, func(record *deviceRecord) {
		record.IsPaired = true
	}); err != nil {
		service.logger.Warn("保存配对状态失败", "device_id", deviceID, "error", err)
	}

	service.clearPin(conn)

	return connect.NewResponse(&desklinkv1.PairDeviceResponse{}), nil
}

// EndConnection 结束与设备的连接并释放回环转发，没有连接时直接成功。
func (service *Service) EndConnection(ctx context.Context, request *connect.Request[desklinkv1.EndConnectionRequest]) (*connect.Response[desklinkv1.EndConnectionResponse], error) {
	deviceID := strings.TrimSpace(request.Msg.GetDeviceId())

	if deviceID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("device_id 不能为空"))
	}

	unlock := service.lockDevice(deviceID)
	defer unlock()

	conn := service.getConnection(deviceID)
	sessionID := request.Msg.GetSessionId()
	if conn != nil && (sessionID == "" || conn.sessionID == sessionID) {
		service.releaseConnection(ctx, conn, releaseByCaller)
	}

	return connect.NewResponse(&desklinkv1.EndConnectionResponse{}), nil
}

// ForgetPairing 清除设备的已配对标记，保留回环端口记录。
func (service *Service) ForgetPairing(_ context.Context, request *connect.Request[desklinkv1.ForgetPairingRequest]) (*connect.Response[desklinkv1.ForgetPairingResponse], error) {
	deviceID := strings.TrimSpace(request.Msg.GetDeviceId())

	if deviceID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("device_id 不能为空"))
	}

	if err := service.store.updateRecord(deviceID, func(record *deviceRecord) {
		record.IsPaired = false
	}); err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("保存设备记录失败: %w", err))
	}

	return connect.NewResponse(&desklinkv1.ForgetPairingResponse{}), nil
}

// getReachablePeer 查找对端并探测能否经 tailnet 拨通，任一步失败都按设备不在线返回。
func (service *Service) getReachablePeer(ctx context.Context, deviceID string) (tailnet.PeerInfo, error) {
	peer, err := service.peers.FindPeer(ctx, deviceID)

	if err != nil {
		return tailnet.PeerInfo{}, newConnectFailureError(connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", fmt.Errorf("查找设备失败: %w", err))
	}

	if !peer.IsOnline || !peer.Address.IsValid() {
		return tailnet.PeerInfo{}, newConnectFailureError(connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", errors.New("设备不在线"))
	}

	probeContext, cancel := context.WithTimeout(ctx, service.remoteTimeout)
	defer cancel()

	address := net.JoinHostPort(peer.Address.String(), strconv.Itoa(ports.RemoteAPIPort))
	probeConn, err := service.peers.Dial(probeContext, "tcp", address)

	if err != nil {
		return tailnet.PeerInfo{}, newConnectFailureError(connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", fmt.Errorf("连接设备失败: %w", err))
	}

	if probeConn != nil {
		_ = probeConn.Close()
	}

	return peer, nil
}

// requestSession 以同账号方式向被控端申请会话，client_id 与 client_name 取本机设备 ID 与主机名，displayID 为空时由被控端用主屏。
func (service *Service) requestSession(ctx context.Context, client desklinkv1connect.SessionServiceClient, localStatus tailnet.NodeStatus, preset desklinkv1.QualityPreset, displayID string) (*desklinkv1.RequestSessionResponse, error) {
	// displayID 为空时被控端也会切回主屏并重启 Sunshine，所以同样使用显示器切换上限。
	callContext, cancel := context.WithTimeout(ctx, service.displaySwitchTimeout)
	defer cancel()

	response, err := client.RequestSession(callContext, connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:      localStatus.DeviceID,
		ClientName:    localStatus.Hostname,
		AuthMethod:    desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
		QualityPreset: preset,
		DisplayId:     displayID,
	}))

	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, err
	}

	return response.Msg, nil
}

// preparePin 只在设备尚未配对时生成 PIN。
func (service *Service) preparePin(record deviceRecord) (string, error) {
	if record.IsPaired {
		return "", nil
	}

	return generatePin()
}

// openLoopback 按对端 Sunshine 实际基准端口开启回环转发，失败时结束对端会话并返回 connect 错误。
// 对端没有返回实际端口（Sunshine 没有运行或对端版本过旧）时不开启转发。
func (service *Service) openLoopback(ctx context.Context, loopback LoopbackForwarder, deviceID string, peer netip.Addr, client desklinkv1connect.SessionServiceClient, session *desklinkv1.RequestSessionResponse) (ports.LoopbackForward, error) {
	remoteActualBase := int(session.GetSunshineActualBasePort())

	if remoteActualBase == 0 {
		service.endRemoteSession(ctx, client, session)

		return ports.LoopbackForward{}, connect.NewError(connect.CodeFailedPrecondition, errPeerSunshinePortUnknown)
	}

	forward, err := loopback.Open(deviceID, peer, remoteActualBase)

	if err == nil {
		return forward, nil
	}

	service.endRemoteSession(ctx, client, session)

	if errors.Is(err, ports.ErrLoopbackPortsInUse) {
		return ports.LoopbackForward{}, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("%w: %w", errLoopbackPortsInUse, err))
	}

	return ports.LoopbackForward{}, connect.NewError(connect.CodeInternal, fmt.Errorf("开启回环转发失败: %w", err))
}

// startConnection 登记连接、记录成功的连接与会话开始时的 netstack 计数，非 tailnet 地址记录已核对指纹，并启动心跳与链路变化监视协程。
func (service *Service) startConnection(deviceID string, peerAddress netip.Addr, clientName string, client desklinkv1connect.SessionServiceClient, loopback LoopbackForwarder, session *desklinkv1.RequestSessionResponse, pin string, attempt *connectAttempt) {
	connectionContext, cancel := context.WithCancel(service.baseContext)
	peerFingerprint := ""

	// 直连握手只接受设备记录里的指纹，保存发生在登记之前，写盘失败时内存记录也已更新。
	if !isTailnetAddress(net.JoinHostPort(peerAddress.String(), "0")) {
		peerFingerprint = service.store.getRecord(deviceID).PeerFingerprint
	}

	conn := &connection{
		deviceID:        deviceID,
		peerAddress:     peerAddress,
		peerName:        attempt.peerName,
		clientName:      clientName,
		sessionID:       session.GetSessionId(),
		sessionToken:    session.GetSessionToken(),
		peerFingerprint: peerFingerprint,
		client:          client,
		loopback:        loopback,
		context:         connectionContext,
		cancel:          cancel,
		heartbeatDone:   make(chan struct{}),
		pathWatchDone:   make(chan struct{}),
		pin:             pin,
		recordID:        service.recordSucceededAttempt(attempt),
	}

	service.mutex.Lock()
	service.connections[deviceID] = conn
	service.mutex.Unlock()

	conn.netstackAtStart, conn.hasNetstackAtStart = service.readNetstackStats(conn.peerAddress)

	service.publishSessionEvent(SessionEstablished, conn)

	go service.runHeartbeat(conn)
	go service.watchPathChanges(conn, service.findLink(conn.peerAddress))
}

// submitPairingPin 在 PairingTimeout 内把 PIN 与控制端 Moonlight uniqueid 提交给被控端，连接结束时中止等待。
func (service *Service) submitPairingPin(ctx context.Context, conn *connection, pin string, clientUniqueID string) error {
	pairContext, cancel := context.WithTimeout(ctx, service.pairingTimeout)
	defer cancel()

	stopWatching := context.AfterFunc(conn.context, cancel)
	defer stopWatching()

	request := connect.NewRequest(&desklinkv1.SubmitPairingPinRequest{
		SessionId:      conn.sessionID,
		Pin:            pin,
		ClientName:     conn.clientName,
		ClientUniqueId: clientUniqueID,
	})
	setSessionToken(request, conn.sessionToken)

	_, err := conn.client.SubmitPairingPin(pairContext, request)

	if err == nil {
		return nil
	}

	if conn.context.Err() != nil {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("连接已结束"))
	}

	if ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return connect.NewError(connect.CodeCanceled, ctx.Err())
	}

	if isPairingTimeoutError(err) {
		return newConnectFailureError(connect.CodeDeadlineExceeded, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PAIRING_TIMEOUT, "", err)
	}

	if connect.CodeOf(err) == connect.CodeUnavailable {
		return connect.NewError(connect.CodeUnavailable, fmt.Errorf("提交配对 PIN 失败: %w", err))
	}

	return connect.NewError(connect.CodeInternal, fmt.Errorf("提交配对 PIN 失败: %w", err))
}

// endExistingConnection 清理设备已有的连接，没有时无副作用。
func (service *Service) endExistingConnection(ctx context.Context, deviceID string) {
	conn := service.getConnection(deviceID)

	if conn == nil {
		return
	}

	service.releaseConnection(ctx, conn, releaseByCaller)
}

// releaseConnection 停止心跳与链路监视并移除连接、记录释放时的连接路径，主动结束时还会通知被控端，仍是当前连接时才关闭回环转发，最后记录本次会话的 netstack 计数增量。
func (service *Service) releaseConnection(ctx context.Context, conn *connection, reason releaseReason) {
	conn.cancel()

	service.mutex.Lock()
	isCurrent := service.connections[conn.deviceID] == conn

	if isCurrent {
		delete(service.connections, conn.deviceID)
	}

	service.mutex.Unlock()

	service.finishRecord(conn, reason)
	<-conn.pathWatchDone
	service.recordPath(service.describePath(PathStageReleased, conn.peerName, conn.peerAddress, isLANPeer(conn.peerAddress)), nil)

	if isCurrent {
		service.publishSessionEvent(SessionReleased, conn)
	}

	if reason == releaseByCaller {
		<-conn.heartbeatDone
		service.endRemoteSession(ctx, conn.client, &desklinkv1.RequestSessionResponse{
			SessionId:    conn.sessionID,
			SessionToken: conn.sessionToken,
		})
	}

	if isCurrent {
		conn.loopback.Close(conn.deviceID)
	}

	service.logNetstackStats(conn)
}

// endRemoteSession 尽力结束被控端会话，失败只记录日志。
func (service *Service) endRemoteSession(ctx context.Context, client desklinkv1connect.SessionServiceClient, session *desklinkv1.RequestSessionResponse) {
	callContext, cancel := context.WithTimeout(context.WithoutCancel(ctx), service.remoteTimeout)
	defer cancel()

	request := connect.NewRequest(&desklinkv1.EndSessionRequest{SessionId: session.GetSessionId()})
	setSessionToken(request, session.GetSessionToken())

	if _, err := client.EndSession(callContext, request); err != nil {
		service.logger.Warn("结束被控端会话失败", "session_id", session.GetSessionId(), "error", err)
	}
}

// getConnection 返回设备当前的连接，没有时返回 nil。
func (service *Service) getConnection(deviceID string) *connection {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	return service.connections[deviceID]
}

// getIsClosed 返回服务是否已关闭。
func (service *Service) getIsClosed() bool {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	return service.isClosed
}

// getPin 返回连接当前保存的 PIN。
func (service *Service) getPin(conn *connection) string {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	return conn.pin
}

// clearPin 清除连接保存的 PIN。
func (service *Service) clearPin(conn *connection) {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	conn.pin = ""
}

// lockDevice 获取设备级锁，串行化同一设备的连接与结束，返回解锁函数。
func (service *Service) lockDevice(deviceID string) func() {
	service.mutex.Lock()
	deviceLock := service.deviceLocks[deviceID]

	if deviceLock == nil {
		deviceLock = &sync.Mutex{}
		service.deviceLocks[deviceID] = deviceLock
	}

	service.mutex.Unlock()

	deviceLock.Lock()

	return deviceLock.Unlock
}

// connectAttempt 汇总一次连接发起写入连接记录所需的信息，参数校验通过后才算有效尝试。
type connectAttempt struct {
	startedAt   time.Time
	isStarted   bool
	method      desklinkv1.AuthMethod
	peerName    string
	peerAddress netip.Addr
	isLAN       bool
}

// begin 标记参数校验已通过，此后失败的发起才会写入连接记录。
func (attempt *connectAttempt) begin(method desklinkv1.AuthMethod, peerName string, peerAddress netip.Addr, isLAN bool) {
	attempt.isStarted = true
	attempt.method = method
	attempt.peerName = peerName
	attempt.peerAddress = peerAddress
	attempt.isLAN = isLAN
}

// buildRecord 按发起信息组装控制侧记录，链路：直连 IP 固定为局域网，tailnet 地址按链路快照判定。
func (service *Service) buildRecord(attempt *connectAttempt, result desklinkv1.ConnectionResult) records.Record {
	link := desklinkv1.ConnectionLink_CONNECTION_LINK_UNSPECIFIED
	regionName := ""

	if attempt.isLAN {
		link = desklinkv1.ConnectionLink_CONNECTION_LINK_LAN
	} else if service.links != nil && attempt.peerAddress.IsValid() {
		link, regionName = records.FindPeerLink(service.links.GetLinks(), attempt.peerAddress.String())
	}

	return records.Record{
		StartedAtUnixMs: attempt.startedAt.UnixMilli(),
		Direction:       desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROL,
		PeerName:        attempt.peerName,
		Method:          records.ConvertMethod(attempt.method),
		Link:            link,
		RegionName:      regionName,
		Result:          result,
	}
}

// recordSucceededAttempt 记录一次成功的发起并返回记录编号，成功记录标记为进行中，开始时间取会话建立时刻，没有接入记录器或保存失败时返回空串。
func (service *Service) recordSucceededAttempt(attempt *connectAttempt) string {
	if service.recorder == nil || attempt == nil || !attempt.isStarted {
		return ""
	}

	record := service.buildRecord(attempt, desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS)
	record.StartedAtUnixMs = service.now().UnixMilli()
	record.IsInProgress = true

	recordID, err := service.recorder.Append(record)

	if err != nil {
		service.logger.Warn("保存连接记录失败", "error", err)
	}

	return recordID
}

// recordFailedAttempt 记录一次失败的发起，参数校验阶段的失败不记录，保存失败只写日志。
func (service *Service) recordFailedAttempt(attempt *connectAttempt, failure error) {
	if service.recorder == nil || !attempt.isStarted {
		return
	}

	if _, err := service.recorder.Append(service.buildRecord(attempt, convertConnectResult(failure))); err != nil {
		service.logger.Warn("保存连接记录失败", "error", err)
	}
}

// finishRecord 在连接释放时补全记录的时长与断开原因，没有记录编号时跳过，保存失败只写日志。
func (service *Service) finishRecord(conn *connection, reason releaseReason) {
	if service.recorder == nil || conn.recordID == "" {
		return
	}

	if err := service.recorder.Finish(conn.recordID, service.now(), convertReleaseReason(reason)); err != nil {
		service.logger.Warn("补全连接记录失败", "device_id", conn.deviceID, "error", err)
	}
}

// convertReleaseReason 把连接释放原因转换为记录的断开原因：本机结束为控制端断开，心跳得知会话不存在为被控端本地断开，心跳失败为网络中断。
func convertReleaseReason(reason releaseReason) desklinkv1.ConnectionEndReason {
	switch reason {
	case releaseByHeartbeat:
		return desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_HOST_LOCAL_ENDED
	case releaseByHeartbeatFailure:
		return desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_NETWORK_LOST
	default:
		return desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED
	}
}

// convertConnectResult 把连接失败错误转换为记录结果：凭据类失败按被控端返回的错误码区分，账号不一致为被拒绝，配对超时为超时，其余为对方不可用。
func convertConnectResult(failure error) desklinkv1.ConnectionResult {
	switch getConnectFailureReason(failure) {
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_REJECTED
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PAIRING_TIMEOUT:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_TIMEOUT
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED:
		return convertCredentialResult(connect.CodeOf(failure))
	default:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE
	}
}

// convertCredentialResult 把凭据类失败的错误码转换为记录结果：未通过校验为密码错误，输错过多为被锁定，本机拒绝为被拒绝，确认超时为超时。
func convertCredentialResult(code connect.Code) desklinkv1.ConnectionResult {
	switch code {
	case connect.CodeUnauthenticated:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_WRONG_PASSWORD
	case connect.CodeResourceExhausted:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_LOCKED
	case connect.CodePermissionDenied:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_REJECTED
	case connect.CodeDeadlineExceeded:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_TIMEOUT
	default:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE
	}
}

// getConnectFailureReason 从错误详情取出连接失败原因，没有详情时返回 UNSPECIFIED。
func getConnectFailureReason(failure error) desklinkv1.ConnectFailureReason {
	var connectError *connect.Error

	if !errors.As(failure, &connectError) {
		return desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_UNSPECIFIED
	}

	for _, detail := range connectError.Details() {
		value, err := detail.Value()

		if err != nil {
			continue
		}

		connectFailure, isConnectFailure := value.(*desklinkv1.ConnectFailure)

		if isConnectFailure {
			return connectFailure.GetReason()
		}
	}

	return desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_UNSPECIFIED
}
