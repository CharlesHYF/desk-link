// 控制端连接服务，向被控端申请会话、准备回环转发、转交配对 PIN 并维护会话心跳
// 创建日期：2026-12-05
// 修改日期：2026-12-08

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

// PeerDirectory 是连接服务用到的 tailnet 能力，*tailnet.Node 已满足。
type PeerDirectory interface {
	FindPeer(ctx context.Context, deviceID string) (tailnet.PeerInfo, error)
	GetStatus(ctx context.Context) (tailnet.NodeStatus, error)
	Dial(ctx context.Context, network string, address string) (net.Conn, error)
}

// LoopbackForwarder 是连接服务用到的回环转发能力，*ports.LoopbackManager 已满足。
type LoopbackForwarder interface {
	Open(deviceID string, remoteAddress netip.Addr, previousBase int) (ports.LoopbackForward, error)
	Close(deviceID string)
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
}

// connection 是与一台被控端的进行中连接。
type connection struct {
	deviceID     string
	peerAddress  netip.Addr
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
	// pin 只在尚未配对时有值，由 Service.mutex 保护。
	pin string
}

// releaseReason 表示连接被清理的原因，决定是否通知被控端与等待心跳协程。
type releaseReason int

const (
	releaseByCaller releaseReason = iota
	releaseByHeartbeat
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
		logger:               logger,
		baseContext:          baseContext,
		cancelBase:           cancelBase,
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

// ConnectDevice 申请被控端会话、开启回环转发，尚未配对时生成 PIN。
func (service *Service) ConnectDevice(ctx context.Context, request *connect.Request[desklinkv1.ConnectDeviceRequest]) (*connect.Response[desklinkv1.ConnectDeviceResponse], error) {
	if strings.TrimSpace(request.Msg.GetPeerAddress()) != "" {
		return service.connectByAddress(ctx, request.Msg)
	}

	deviceID := strings.TrimSpace(request.Msg.GetDeviceId())

	if deviceID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("device_id 不能为空"))
	}

	if service.getIsClosed() {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("连接服务已关闭"))
	}

	unlock := service.lockDevice(deviceID)
	defer unlock()

	peer, err := service.getReachablePeer(ctx, deviceID)

	if err != nil {
		return nil, err
	}

	localStatus, err := service.peers.GetStatus(ctx)

	if err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, fmt.Errorf("读取本机状态失败: %w", err))
	}

	if localStatus.DeviceID == "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("本机尚未登录 tailnet"))
	}

	service.endExistingConnection(ctx, deviceID)

	client := service.newSessionClient(peer.Address, "")
	sessionResponse, err := service.requestSession(ctx, client, localStatus, request.Msg.GetQualityPreset(), strings.TrimSpace(request.Msg.GetDisplayId()))

	if connect.CodeOf(err) == connect.CodeInvalidArgument {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}

	if err != nil {
		return nil, mapRequestSessionError(err)
	}

	record := service.store.getRecord(deviceID)
	forward, err := service.loopback.Open(deviceID, peer.Address, record.LoopbackBase)

	if err != nil {
		service.endRemoteSession(ctx, client, sessionResponse)

		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("开启回环转发失败: %w", err))
	}

	pin, err := service.preparePin(record)

	if err != nil {
		service.endRemoteSession(ctx, client, sessionResponse)
		service.loopback.Close(deviceID)

		return nil, connect.NewError(connect.CodeInternal, err)
	}

	service.saveLoopbackBase(deviceID, forward.PortSet.Base)
	service.startConnection(deviceID, peer.Address, localStatus.Hostname, client, service.loopback, sessionResponse, pin)

	return connect.NewResponse(&desklinkv1.ConnectDeviceResponse{
		SessionId:              sessionResponse.GetSessionId(),
		MoonlightAddress:       net.JoinHostPort(ports.LoopbackHost, strconv.Itoa(forward.PortSet.Base)),
		LoopbackBasePort:       uint32(forward.PortSet.Base),
		IsLoopbackReused:       forward.IsReused,
		IsPaired:               record.IsPaired,
		PairingPin:             pin,
		DeviceName:             peer.Name,
		CertificateFingerprint: sessionResponse.GetCertificateFingerprint(),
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

	if err := service.submitPairingPin(ctx, conn, pin); err != nil {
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

	service.endExistingConnection(ctx, deviceID)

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

// saveLoopbackBase 在回环基准端口变化时更新记录，端口变化不清除配对状态。
func (service *Service) saveLoopbackBase(deviceID string, base int) {
	if service.store.getRecord(deviceID).LoopbackBase == base {
		return
	}

	if err := service.store.updateRecord(deviceID, func(record *deviceRecord) {
		record.LoopbackBase = base
	}); err != nil {
		service.logger.Warn("保存回环基准端口失败", "device_id", deviceID, "error", err)
	}
}

// startConnection 登记连接并启动心跳协程，非 tailnet 地址的会话记录握手通过的已核对指纹。
func (service *Service) startConnection(deviceID string, peerAddress netip.Addr, clientName string, client desklinkv1connect.SessionServiceClient, loopback LoopbackForwarder, session *desklinkv1.RequestSessionResponse, pin string) {
	connectionContext, cancel := context.WithCancel(service.baseContext)
	peerFingerprint := ""

	// 直连握手只接受设备记录里的指纹，保存发生在登记之前，写盘失败时内存记录也已更新。
	if !isTailnetAddress(net.JoinHostPort(peerAddress.String(), "0")) {
		peerFingerprint = service.store.getRecord(deviceID).PeerFingerprint
	}

	conn := &connection{
		deviceID:        deviceID,
		peerAddress:     peerAddress,
		clientName:      clientName,
		sessionID:       session.GetSessionId(),
		sessionToken:    session.GetSessionToken(),
		peerFingerprint: peerFingerprint,
		client:          client,
		loopback:        loopback,
		context:         connectionContext,
		cancel:          cancel,
		heartbeatDone:   make(chan struct{}),
		pin:             pin,
	}

	service.mutex.Lock()
	service.connections[deviceID] = conn
	service.mutex.Unlock()

	service.publishSessionEvent(SessionEstablished, conn)

	go service.runHeartbeat(conn)
}

// submitPairingPin 在 PairingTimeout 内把 PIN 提交给被控端，连接结束时中止等待。
func (service *Service) submitPairingPin(ctx context.Context, conn *connection, pin string) error {
	pairContext, cancel := context.WithTimeout(ctx, service.pairingTimeout)
	defer cancel()

	stopWatching := context.AfterFunc(conn.context, cancel)
	defer stopWatching()

	request := connect.NewRequest(&desklinkv1.SubmitPairingPinRequest{
		SessionId:  conn.sessionID,
		Pin:        pin,
		ClientName: conn.clientName,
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

// releaseConnection 停止心跳并移除连接，主动结束时还会通知被控端，仍是当前连接时才关闭回环转发。
func (service *Service) releaseConnection(ctx context.Context, conn *connection, reason releaseReason) {
	conn.cancel()

	service.mutex.Lock()
	isCurrent := service.connections[conn.deviceID] == conn

	if isCurrent {
		delete(service.connections, conn.deviceID)
	}

	service.mutex.Unlock()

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
