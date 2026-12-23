// 画质 Wails 服务，向界面提供画质可选项、选择保存、显示器切换与被控端变化推送
// 创建日期：2026-12-07
// 修改日期：2026-12-10

// Package streaming 汇总控制端画质：计算可选项、保存选择、监视被控端变化并在中继时降档。
package streaming

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/capability"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/connector"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// optionsEventName 是被控端变化后推送画质可选项的事件名。
const optionsEventName = "quality:options"

// exitCheckTimeout 是 Moonlight 退出后读取被控端最新信息的时长上限，重连期限本身只有 5 秒。
const exitCheckTimeout = 3 * time.Second

// ErrLocalServiceUnavailable 表示读不到发现文件或连不上本机 desk-link 服务。
var ErrLocalServiceUnavailable = errors.New("无法连接本机 DeskLink 服务")

// ErrPeerOffline 表示对端设备不在线。
var ErrPeerOffline = errors.New("对方设备不在线")

// ErrDeviceIDRequired 表示请求缺少设备编号。
var ErrDeviceIDRequired = errors.New("缺少设备编号")

// ErrPrivacyDisplayInSession 表示会话中不能通过切换显示器进入防窥虚拟显示器。
var ErrPrivacyDisplayInSession = errors.New("会话中无法切换到虚拟显示器，请使用防窥开关")

// Emitter 向界面推送事件，与 application.App 的事件接口一致。
type Emitter interface {
	Emit(name string, data ...any) bool
}

// HostInfoStream 是 WatchPeerHostInfo 的服务端流，真实实现为 connect.ServerStreamForClient。
type HostInfoStream interface {
	// Receive 阻塞到下一条消息，流结束或出错时返回 false。
	Receive() bool
	// Msg 返回最近一次 Receive 收到的消息。
	Msg() *desklinkv1.WatchPeerHostInfoResponse
	// Err 返回流结束的原因，正常结束为 nil。
	Err() error
	// Close 关闭流。
	Close() error
}

// PeerClient 是 ConnectionService 中读取被控端信息与切换显示器的部分，测试中用替身实现。
type PeerClient interface {
	GetPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.GetPeerHostInfoRequest]) (*connect.Response[desklinkv1.GetPeerHostInfoResponse], error)
	WatchPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.WatchPeerHostInfoRequest]) (HostInfoStream, error)
	SwitchPeerDisplay(ctx context.Context, request *connect.Request[desklinkv1.SwitchPeerDisplayRequest]) (*connect.Response[desklinkv1.SwitchPeerDisplayResponse], error)
}

// LinkClient 是 LocalService 中读取对端链路的部分，测试中用替身实现。
type LinkClient interface {
	ListPeerLinks(ctx context.Context, request *connect.Request[desklinkv1.ListPeerLinksRequest]) (*connect.Response[desklinkv1.ListPeerLinksResponse], error)
}

// Clients 是一次调用用到的两个本地接口客户端。
type Clients struct {
	Peer  PeerClient
	Links LinkClient
}

// ClientSource 返回本地接口客户端，读不到发现文件时返回 ErrLocalServiceUnavailable。
type ClientSource func() (Clients, error)

// CapabilityGetter 读取控制端能力。
type CapabilityGetter func(ctx context.Context) (quality.ControllerCapability, error)

// peerAdapter 把生成的 ConnectionServiceClient 适配为 PeerClient。
type peerAdapter struct {
	desklinkv1connect.ConnectionServiceClient
}

// WatchPeerHostInfo 调用真实客户端并把服务端流作为 HostInfoStream 返回。
func (adapter peerAdapter) WatchPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.WatchPeerHostInfoRequest]) (HostInfoStream, error) {
	stream, err := adapter.ConnectionServiceClient.WatchPeerHostInfo(ctx, request)

	if err != nil {
		return nil, err
	}

	return stream, nil
}

// NewPeerClient 把 ConnectionServiceClient 适配为 PeerClient。
func NewPeerClient(client desklinkv1connect.ConnectionServiceClient) PeerClient {
	return peerAdapter{ConnectionServiceClient: client}
}

// NewDefaultClientSource 每次调用都读取数据目录下的 local-api.json 并创建客户端，令牌变化后无需重启。
func NewDefaultClientSource() ClientSource {
	return func() (Clients, error) {
		dataDir, err := deskservice.GetDataDir()

		if err != nil {
			return Clients{}, ErrLocalServiceUnavailable
		}

		discovery, err := localapi.ReadDiscovery(filepath.Join(dataDir, localapi.DiscoveryFileName))

		if err != nil {
			return Clients{}, ErrLocalServiceUnavailable
		}

		return Clients{
			Peer:  NewPeerClient(localapi.NewConnectionClient(nil, discovery)),
			Links: localapi.NewClient(nil, discovery),
		}, nil
	}
}

// ResolveParams 是一次画质计算的入参。
type ResolveParams struct {
	DeviceID      string
	DisplayID     string
	IsPrivacyMode bool
	Selection     quality.Selection
	IsRelay       bool
}

// ResolveResult 是一次画质计算的结果。
type ResolveResult struct {
	Host       *desklinkv1.HostInfo
	Controller quality.ControllerCapability
	Options    quality.Options
}

// Resolver 读取被控端能力、链路与控制端能力并调用 quality.Compute，Wails 服务、中继降档与命令行共用。
type Resolver struct {
	clients    ClientSource
	capability CapabilityGetter
}

// NewResolver 创建解析器，两个依赖为空时使用真实实现。
func NewResolver(clients ClientSource, capabilityGetter CapabilityGetter) *Resolver {
	if clients == nil {
		clients = NewDefaultClientSource()
	}

	if capabilityGetter == nil {
		capabilityGetter = capability.GetControllerCapability
	}

	return &Resolver{clients: clients, capability: capabilityGetter}
}

// GetHostInfo 经本地接口读取被控端设备信息快照。
func (resolver *Resolver) GetHostInfo(ctx context.Context, deviceID string) (*desklinkv1.HostInfo, error) {
	clients, err := resolver.clients()

	if err != nil {
		return nil, err
	}

	response, err := clients.Peer.GetPeerHostInfo(ctx, connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{DeviceId: deviceID}))

	if err != nil {
		return nil, convertRPCError("读取被控端信息", err)
	}

	return response.Msg.GetHostInfo(), nil
}

// GetSessionHostInfo 先核验与该设备的会话仍然有效，再读取被控端设备信息快照，会话已结束时返回错误。
func (resolver *Resolver) GetSessionHostInfo(ctx context.Context, deviceID string) (*desklinkv1.HostInfo, error) {
	clients, err := resolver.clients()

	if err != nil {
		return nil, err
	}

	response, err := clients.Peer.GetPeerHostInfo(ctx, connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{
		DeviceId:             deviceID,
		RequireActiveSession: true,
	}))

	if err != nil {
		return nil, convertRPCError("读取被控端信息", err)
	}

	return response.Msg.GetHostInfo(), nil
}

// GetLinkKind 经本地接口读取对端链路类型，列表里没有该设备时返回未指定。
func (resolver *Resolver) GetLinkKind(ctx context.Context, deviceID string) (desklinkv1.LinkKind, error) {
	clients, err := resolver.clients()

	if err != nil {
		return desklinkv1.LinkKind_LINK_KIND_UNSPECIFIED, err
	}

	response, err := clients.Links.ListPeerLinks(ctx, connect.NewRequest(&desklinkv1.ListPeerLinksRequest{}))

	if err != nil {
		return desklinkv1.LinkKind_LINK_KIND_UNSPECIFIED, convertRPCError("读取设备链路", err)
	}

	for _, link := range response.Msg.GetPeerLinks() {
		if link.GetDeviceId() == deviceID {
			return link.GetKind(), nil
		}
	}

	return desklinkv1.LinkKind_LINK_KIND_UNSPECIFIED, nil
}

// IsRelayKind 判断链路类型是否经过中继。
func IsRelayKind(kind desklinkv1.LinkKind) bool {
	return kind == desklinkv1.LinkKind_LINK_KIND_RELAY || kind == desklinkv1.LinkKind_LINK_KIND_PEER_RELAY
}

// Resolve 读取被控端信息后计算画质可选项。
func (resolver *Resolver) Resolve(ctx context.Context, params ResolveParams) (ResolveResult, error) {
	host, err := resolver.GetHostInfo(ctx, params.DeviceID)

	if err != nil {
		return ResolveResult{}, err
	}

	return resolver.ResolveWithHost(ctx, host, params)
}

// ResolveWithHost 用已有的被控端快照计算画质可选项，显示器编号为 virtual-privacy 时按防窥虚拟显示器计算。
func (resolver *Resolver) ResolveWithHost(ctx context.Context, host *desklinkv1.HostInfo, params ResolveParams) (ResolveResult, error) {
	controller, err := resolver.capability(ctx)

	if err != nil {
		return ResolveResult{}, fmt.Errorf("读取本机显示能力失败: %w", err)
	}

	displayID := params.DisplayID
	isPrivacyMode := params.IsPrivacyMode

	if displayID == virtualDisplayID {
		displayID = ""
		isPrivacyMode = true
	}

	options, err := quality.Compute(quality.Input{
		Host:          host,
		DisplayID:     displayID,
		Controller:    controller,
		IsPrivacyMode: isPrivacyMode,
		IsRelay:       params.IsRelay,
		Selection:     params.Selection,
	})

	if err != nil {
		return ResolveResult{}, fmt.Errorf("计算画质可选项失败: %w", err)
	}

	return ResolveResult{Host: host, Controller: controller, Options: options}, nil
}

// ResolveForConnect 发起连接前算出生效选择，链路为中继时直接使用流畅档，读取链路失败按直连处理。
func (resolver *Resolver) ResolveForConnect(ctx context.Context, deviceID string, displayID string, preset quality.Preset, logger *slog.Logger) (ResolveResult, bool, error) {
	kind, err := resolver.GetLinkKind(ctx, deviceID)

	if err != nil && logger != nil {
		logger.Warn("读取设备链路失败，按直连处理", "deviceId", deviceID, "error", err)
	}

	isRelay := err == nil && IsRelayKind(kind)
	result, err := resolver.Resolve(ctx, ResolveParams{
		DeviceID:  deviceID,
		DisplayID: displayID,
		Selection: quality.Selection{Preset: preset},
		IsRelay:   isRelay,
	})

	return result, isRelay, err
}

// convertRPCError 把本地接口错误转换为中文错误，action 描述失败的动作。
func convertRPCError(action string, err error) error {
	if errors.Is(err, ErrLocalServiceUnavailable) || errors.Is(err, ErrPeerOffline) {
		return err
	}

	if isDialFailure(err) {
		return ErrLocalServiceUnavailable
	}

	var connectErr *connect.Error

	if errors.As(err, &connectErr) {
		for _, detail := range connectErr.Details() {
			message, valueErr := detail.Value()

			if valueErr != nil {
				continue
			}

			failure, isFailure := message.(*desklinkv1.ConnectFailure)

			if isFailure && failure.GetReason() == desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE {
				return ErrPeerOffline
			}
		}
	}

	return fmt.Errorf("%s失败: %w", action, err)
}

// isDialFailure 判断错误是否表示拨号连不上本机服务。
func isDialFailure(err error) bool {
	if errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}

	var opError *net.OpError

	return errors.As(err, &opError) && opError.Op == "dial"
}

// Options 是画质服务的外部依赖，Store 必填，其余为空时使用真实实现。
type Options struct {
	Emitter    Emitter
	Clients    ClientSource
	Capability CapabilityGetter
	Store      *Store
	Sessions   *SessionRegistry
	Relay      *RelayMonitor
	Logger     *slog.Logger
}

// deviceState 是一台设备在内存中的选择状态与订阅状态。
type deviceState struct {
	displayID     string
	isPrivacyMode bool
	isWatching    bool
	watchToken    uint64
	cancelWatch   context.CancelFunc
}

// Service 是绑定到界面的画质服务。
type Service struct {
	resolver     *Resolver
	clients      ClientSource
	emitter      Emitter
	store        *Store
	sessions     *SessionRegistry
	relay        *RelayMonitor
	logger       *slog.Logger
	lifecycleCtx context.Context
	cancelAll    context.CancelFunc
	tasks        sync.WaitGroup
	mutex        sync.Mutex
	devices      map[string]*deviceState
	tokenCounter uint64
}

// 编译期断言 Service 实现界面连接流程使用的画质接口。
var _ deskservice.SessionQuality = (*Service)(nil)

// NewService 创建画质服务。
func NewService(options Options) *Service {
	clients := options.Clients

	if clients == nil {
		clients = NewDefaultClientSource()
	}

	logger := options.Logger

	if logger == nil {
		logger = slog.Default()
	}

	sessions := options.Sessions

	if sessions == nil {
		sessions = NewSessionRegistry()
	}

	lifecycleCtx, cancelAll := context.WithCancel(context.Background())

	return &Service{
		resolver:     NewResolver(clients, options.Capability),
		clients:      clients,
		emitter:      options.Emitter,
		store:        options.Store,
		sessions:     sessions,
		relay:        options.Relay,
		logger:       logger,
		lifecycleCtx: lifecycleCtx,
		cancelAll:    cancelAll,
		devices:      map[string]*deviceState{},
	}
}

// ServiceShutdown 取消被控端订阅，无需在原生线程等待。
func (service *Service) ServiceShutdown() error {
	service.cancelAll()

	return nil
}

// PrepareQuit 取消被控端订阅并在后台等待其释放资源。
func PrepareQuit(service *Service) {
	service.cancelAll()
	service.tasks.Wait()
}

// GetQualityOptions 读取被控端能力并计算画质可选项，同时开始订阅该设备的被控端变化。
// 之后被控端每次变化都会重新计算并推送 quality:options 事件。
func (service *Service) GetQualityOptions(ctx context.Context, request QualityOptionsRequest) (QualityOptionsResponse, error) {
	if request.DeviceID == "" {
		return QualityOptionsResponse{}, ErrDeviceIDRequired
	}

	displayID, isPrivacyMode := service.updateDeviceState(request.DeviceID, request.DisplayID, request.IsPrivacyMode)

	host, err := service.resolver.GetHostInfo(ctx, request.DeviceID)

	if err != nil {
		return QualityOptionsResponse{}, err
	}

	response, err := service.buildResponse(ctx, request.DeviceID, host, displayID, isPrivacyMode)

	if err != nil {
		return QualityOptionsResponse{}, err
	}

	service.startWatching(request.DeviceID)

	return response, nil
}

// StopWatchingHostInfo 取消该设备的被控端订阅，没有订阅时也成功。
func (service *Service) StopWatchingHostInfo(request DeviceRequest) error {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	state, isFound := service.devices[request.DeviceID]

	if !isFound || !state.isWatching {
		return nil
	}

	state.cancelWatch()
	state.isWatching = false

	return nil
}

// SaveQualitySelection 保存设备的画质选择并返回重新计算的结果，档位不合法返回错误。
func (service *Service) SaveQualitySelection(ctx context.Context, request SaveQualitySelectionRequest) (QualityOptionsResponse, error) {
	if request.DeviceID == "" {
		return QualityOptionsResponse{}, ErrDeviceIDRequired
	}

	if request.Preset != string(quality.PresetCustom) && !IsSupportedPreset(request.Preset) {
		return QualityOptionsResponse{}, ErrUnsupportedPreset
	}

	setting := DeviceSetting{Preset: request.Preset, DisplayID: request.DisplayID}

	if request.Preset == string(quality.PresetCustom) {
		setting.Custom = &CustomSetting{
			Width:       request.Width,
			Height:      request.Height,
			FPS:         request.FPS,
			BitrateMbps: request.BitrateMbps,
			Codec:       request.Codec,
			IsHDR:       request.IsHDR,
		}
	}

	if err := service.store.SaveDevice(request.DeviceID, setting); err != nil {
		return QualityOptionsResponse{}, err
	}

	displayID, isPrivacyMode := service.updateDeviceState(request.DeviceID, request.DisplayID, request.IsPrivacyMode)
	host, err := service.resolver.GetHostInfo(ctx, request.DeviceID)

	if err != nil {
		return QualityOptionsResponse{}, err
	}

	if err := service.applySelectionToSession(ctx, host, request.DeviceID, buildSelectionFromSetting(setting)); err != nil {
		return QualityOptionsResponse{}, err
	}

	return service.buildResponse(ctx, request.DeviceID, host, displayID, isPrivacyMode)
}

// applySelectionToSession 把保存的档位应用到活动会话，没有会话时只保存，下次连接生效。
// 链路为中继时只更新恢复目标不升档，直连时结果与当前不同则重新串流，重新串流失败返回错误。
func (service *Service) applySelectionToSession(ctx context.Context, host *desklinkv1.HostInfo, deviceID string, requested quality.Selection) error {
	state, hasSession := service.sessions.Get(deviceID)

	if !hasSession || state.Session == nil {
		return nil
	}

	kind, err := service.resolver.GetLinkKind(ctx, deviceID)

	if err != nil {
		service.logger.Warn("读取设备链路失败，按直连处理", "deviceId", deviceID, "error", err)
	}

	isRelay := err == nil && IsRelayKind(kind)
	result, err := service.resolver.ResolveWithHost(ctx, host, ResolveParams{
		DeviceID:      deviceID,
		DisplayID:     state.DisplayID,
		IsPrivacyMode: state.IsPrivacyMode,
		Selection:     requested,
		IsRelay:       isRelay,
	})

	if err != nil {
		return err
	}

	if isRelay {
		state.PreviousSelection = requested
		state.IsDowngraded = requested.Preset != quality.PresetSmooth
	}

	if result.Options.Selection != state.Selection {
		if err := state.Session.Restream(ctx, result.Options.Selection); err != nil {
			return fmt.Errorf("按新档位重新串流失败: %w", err)
		}

		state.Selection = result.Options.Selection
	}

	if !isRelay {
		state.IsDowngraded = false
		state.PreviousSelection = quality.Selection{}
	}

	service.sessions.Set(deviceID, state)

	return nil
}

// GetDefaultPreset 返回默认档位，没有保存时为 balanced。
func (service *Service) GetDefaultPreset() (string, error) {
	return service.store.GetDefaultPreset(), nil
}

// SetDefaultPreset 保存默认档位，只接受 hd、balanced、smooth。
func (service *Service) SetDefaultPreset(request DefaultPresetRequest) error {
	return service.store.SetDefaultPreset(request.Preset)
}

// SwitchDisplay 切换串流显示器并按新显示器重新计算。
// 有活动会话时经 SwitchPeerDisplay 通知被控端，无论画质选择是否变化都重新串流，没有会话时只记住该设备选中的显示器。
// 会话中选择虚拟显示器返回错误，防窥由被控端防窥开关负责。
func (service *Service) SwitchDisplay(ctx context.Context, request SwitchDisplayRequest) (QualityOptionsResponse, error) {
	if request.DeviceID == "" {
		return QualityOptionsResponse{}, ErrDeviceIDRequired
	}

	isVirtual := request.DisplayID == virtualDisplayID
	state, hasSession := service.sessions.Get(request.DeviceID)

	if hasSession && isVirtual {
		return QualityOptionsResponse{}, ErrPrivacyDisplayInSession
	}

	nextSelection := state.Selection

	if hasSession {
		selection, err := service.switchSessionDisplay(ctx, state, request)

		if err != nil {
			return QualityOptionsResponse{}, err
		}

		nextSelection = selection
	}

	if err := service.store.SetDeviceDisplay(request.DeviceID, request.DisplayID); err != nil {
		return QualityOptionsResponse{}, err
	}

	displayID, isPrivacyMode := service.updateDeviceState(request.DeviceID, request.DisplayID, isVirtual)
	host, err := service.resolver.GetHostInfo(ctx, request.DeviceID)

	if err != nil {
		return QualityOptionsResponse{}, err
	}

	if hasSession {
		service.applyDisplayToSession(request.DeviceID, displayID, nextSelection)
	}

	return service.buildResponse(ctx, request.DeviceID, host, displayID, isPrivacyMode)
}

// switchSessionDisplay 在活动会话中切换被控端显示器并按新显示器重新串流，返回切换后的画质选择。
// 先按目标显示器算出新选择，再由会话在停止 Moonlight 后调用 SwitchPeerDisplay，成功后用新选择重新串流，失败时用原选择恢复。
func (service *Service) switchSessionDisplay(ctx context.Context, state SessionState, request SwitchDisplayRequest) (quality.Selection, error) {
	clients, err := service.clients()

	if err != nil {
		return quality.Selection{}, err
	}

	var switchError error

	switchFn := func(switchCtx context.Context) error {
		_, err := clients.Peer.SwitchPeerDisplay(switchCtx, connect.NewRequest(&desklinkv1.SwitchPeerDisplayRequest{
			DeviceId:  request.DeviceID,
			DisplayId: request.DisplayID,
		}))

		if err != nil {
			switchError = convertRPCError("切换显示器", err)
		}

		return switchError
	}

	if state.Session == nil {
		return state.Selection, switchFn(ctx)
	}

	host, err := service.resolver.GetHostInfo(ctx, request.DeviceID)

	if err != nil {
		return quality.Selection{}, err
	}

	kind, err := service.resolver.GetLinkKind(ctx, request.DeviceID)

	if err != nil {
		service.logger.Warn("读取设备链路失败，按直连处理", "deviceId", request.DeviceID, "error", err)
	}

	result, err := service.resolver.ResolveWithHost(ctx, host, ResolveParams{
		DeviceID:  request.DeviceID,
		DisplayID: request.DisplayID,
		Selection: state.Selection,
		IsRelay:   err == nil && IsRelayKind(kind),
	})

	if err != nil {
		return quality.Selection{}, err
	}

	if err := state.Session.RestreamWithSwitch(ctx, result.Options.Selection, switchFn); err != nil {
		if switchError != nil {
			return quality.Selection{}, switchError
		}

		return quality.Selection{}, fmt.Errorf("切换显示器后重新串流失败: %w", err)
	}

	return result.Options.Selection, nil
}

// applyDisplayToSession 切换成功后把新显示器与实际使用的画质选择写入活动会话，保留会话原有的防窥标记。
func (service *Service) applyDisplayToSession(deviceID string, displayID string, selection quality.Selection) {
	state, hasSession := service.sessions.Get(deviceID)

	if !hasSession {
		return
	}

	state.DisplayID = displayID
	state.Selection = selection
	service.sessions.Set(deviceID, state)
}

// BuildConnectDisplayID 返回连接请求使用的显示器编号，请求为空时保持为空，请求的显示器不存在时取回退后的显示器。
func BuildConnectDisplayID(requestedDisplayID string, options quality.Options) string {
	if requestedDisplayID == "" {
		return ""
	}

	return options.Display.GetId()
}

// BuildConnectQuality 算出界面发起连接用的画质计划，不修改内存设备状态。
// 显示器取内存状态，没有时取已保存的显示器，请求档位取已保存设置，链路读取失败按直连处理。
// 被控端未实现防窥，连接计划恒按物理显示器计算，不读取内存中的防窥标记。
func (service *Service) BuildConnectQuality(ctx context.Context, deviceID string) (deskservice.ConnectQuality, error) {
	if deviceID == "" {
		return deskservice.ConnectQuality{}, ErrDeviceIDRequired
	}

	// 连接码直连以 IP 作设备 ID，会话建立前本机服务按 tailnet 设备查不到对端信息
	if _, err := netip.ParseAddr(deviceID); err == nil {
		return deskservice.ConnectQuality{}, deskservice.ErrConnectQualityUnavailable
	}

	setting := service.store.GetDevice(deviceID)
	displayID, _ := service.getDeviceDisplay(deviceID, setting.DisplayID)

	// 被控端未实现防窥，虚拟显示器连接时只能取空并使用物理主屏。
	if displayID == virtualDisplayID {
		displayID = ""
	}

	requested := buildSelectionFromSetting(setting)
	kind, err := service.resolver.GetLinkKind(ctx, deviceID)

	if err != nil {
		service.logger.Warn("读取设备链路失败，按直连处理", "deviceId", deviceID, "error", err)
	}

	isRelay := err == nil && IsRelayKind(kind)
	result, err := service.resolver.Resolve(ctx, ResolveParams{
		DeviceID:  deviceID,
		DisplayID: displayID,
		Selection: requested,
		IsRelay:   isRelay,
	})

	if err != nil {
		return deskservice.ConnectQuality{}, err
	}

	return deskservice.ConnectQuality{
		Selection:       result.Options.Selection,
		Requested:       requested,
		DisplayID:       BuildConnectDisplayID(displayID, result.Options),
		StreamDisplayID: result.Options.Display.GetId(),
		IsPrivacyMode:   false,
		IsRelay:         isRelay,
	}, nil
}

// getSessionDisplayID 返回会话登记的显示器编号，优先取被控端实际串流的显示器，为空时回退连接用的显示器编号。
func getSessionDisplayID(plan deskservice.ConnectQuality) string {
	if plan.StreamDisplayID != "" {
		return plan.StreamDisplayID
	}

	return plan.DisplayID
}

// WatchSession 登记界面发起的会话并监视链路变化，阻塞到 ctx 取消，退出时删除会话登记。
// 没有注入中继监视时只登记会话，保证显示器切换与恢复档位能找到会话。
func (service *Service) WatchSession(ctx context.Context, deviceID string, session *connector.ActiveConnection, plan deskservice.ConnectQuality) {
	var watched Session

	if session != nil {
		watched = session

		session.SetExitChecker(func(checkCtx context.Context) (quality.Selection, bool) {
			return service.checkSessionExit(checkCtx, deviceID)
		})
	}

	sessionDisplayID := getSessionDisplayID(plan)

	if service.relay == nil {
		service.sessions.Set(deviceID, SessionState{
			Session:       watched,
			Selection:     plan.Selection,
			DisplayID:     sessionDisplayID,
			IsPrivacyMode: plan.IsPrivacyMode,
		})
		defer service.sessions.Remove(deviceID)

		<-ctx.Done()

		return
	}

	service.relay.Watch(ctx, WatchParams{
		DeviceID:      deviceID,
		Session:       watched,
		DisplayID:     sessionDisplayID,
		IsPrivacyMode: plan.IsPrivacyMode,
		Selection:     plan.Selection,
		Requested:     plan.Requested,
		IsRelay:       plan.IsRelay,
	})
}

// checkSessionExit 在 Moonlight 自行退出时核验会话仍然有效并读取被控端最新信息，判断是否由被控端切换显示器引起。
// 被控端串流显示器与会话记录不同时，按新显示器重算画质并更新会话，返回 true 让连接重新启动 Moonlight。
// 只有画质计划构建失败的会话没有登记显示器，此时不判断，按会话结束处理。
func (service *Service) checkSessionExit(ctx context.Context, deviceID string) (quality.Selection, bool) {
	state, hasSession := service.sessions.Get(deviceID)

	if !hasSession || state.DisplayID == "" {
		return quality.Selection{}, false
	}

	checkCtx, cancel := context.WithTimeout(ctx, exitCheckTimeout)
	defer cancel()

	host, err := service.resolver.GetSessionHostInfo(checkCtx, deviceID)

	if err != nil {
		service.logger.Info("Moonlight 退出后会话已结束或被控端信息不可读，按会话结束处理", "deviceId", deviceID, "error", err)

		return quality.Selection{}, false
	}

	activeDisplayID := host.GetActiveDisplayId()

	if activeDisplayID == "" || (activeDisplayID == state.DisplayID && hasHostDisplay(host, state.DisplayID)) {
		return quality.Selection{}, false
	}

	kind, err := service.resolver.GetLinkKind(checkCtx, deviceID)

	if err != nil {
		service.logger.Warn("读取设备链路失败，按直连处理", "deviceId", deviceID, "error", err)
	}

	result, err := service.resolver.ResolveWithHost(checkCtx, host, ResolveParams{
		DeviceID:      deviceID,
		DisplayID:     activeDisplayID,
		IsPrivacyMode: state.IsPrivacyMode,
		Selection:     state.Selection,
		IsRelay:       err == nil && IsRelayKind(kind),
	})

	if err != nil {
		service.logger.Warn("被控端切换显示器后重算画质失败，按会话结束处理", "deviceId", deviceID, "error", err)

		return quality.Selection{}, false
	}

	service.logger.Info("被控端切换了串流显示器，重新启动 Moonlight", "deviceId", deviceID, "from", state.DisplayID, "to", activeDisplayID)
	service.applyDisplayToSession(deviceID, activeDisplayID, result.Options.Selection)

	return result.Options.Selection, true
}

// hasHostDisplay 判断被控端显示器列表里是否有该编号。
func hasHostDisplay(host *desklinkv1.HostInfo, displayID string) bool {
	for _, display := range host.GetDisplays() {
		if display.GetId() == displayID {
			return true
		}
	}

	return false
}

// RestorePreset 把因中继降档的会话恢复为原档位，链路仍为中继时返回错误。
func (service *Service) RestorePreset(ctx context.Context, request DeviceRequest) error {
	if request.DeviceID == "" {
		return ErrDeviceIDRequired
	}

	if service.relay == nil {
		return ErrNoActiveSession
	}

	return service.relay.Restore(ctx, request.DeviceID)
}

// updateDeviceState 更新设备在内存中的显示器与防窥状态并返回生效值，请求没有指定显示器时依次取内存与已保存的值。
func (service *Service) updateDeviceState(deviceID string, requestedDisplayID string, isPrivacyMode bool) (string, bool) {
	savedDisplayID := service.store.GetDevice(deviceID).DisplayID

	service.mutex.Lock()
	defer service.mutex.Unlock()

	state := service.getStateLocked(deviceID)

	switch {
	case requestedDisplayID != "":
		state.displayID = requestedDisplayID
	case state.displayID == "":
		state.displayID = savedDisplayID
	}

	state.isPrivacyMode = isPrivacyMode

	return state.displayID, state.isPrivacyMode
}

// getDeviceDisplay 只读返回设备的显示器与防窥状态，内存没有显示器时取 savedDisplayID，不创建内存状态。
func (service *Service) getDeviceDisplay(deviceID string, savedDisplayID string) (string, bool) {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	state, isFound := service.devices[deviceID]

	if !isFound {
		return savedDisplayID, false
	}

	if state.displayID == "" {
		return savedDisplayID, state.isPrivacyMode
	}

	return state.displayID, state.isPrivacyMode
}

// getStateLocked 返回设备状态，不存在时创建，调用方必须持有 mutex。
func (service *Service) getStateLocked(deviceID string) *deviceState {
	state, isFound := service.devices[deviceID]

	if !isFound {
		state = &deviceState{}
		service.devices[deviceID] = state
	}

	return state
}

// buildResponse 用已有被控端快照计算并转换响应，读取链路失败时按直连处理。
// 有活动会话时显示器、防窥标记与档位取会话状态，与实际串流一致。
// displayID 与 isPrivacyMode 只在没有会话时使用，档位取已保存设置。
func (service *Service) buildResponse(ctx context.Context, deviceID string, host *desklinkv1.HostInfo, displayID string, isPrivacyMode bool) (QualityOptionsResponse, error) {
	kind, err := service.resolver.GetLinkKind(ctx, deviceID)

	if err != nil {
		service.logger.Warn("读取设备链路失败，按直连处理", "deviceId", deviceID, "error", err)
	}

	selection := buildSelectionFromSetting(service.store.GetDevice(deviceID))
	state, hasSession := service.sessions.Get(deviceID)

	if hasSession {
		displayID = state.DisplayID
		isPrivacyMode = state.IsPrivacyMode
	}

	if hasSession && state.Selection.Preset != "" {
		selection = state.Selection
	}

	result, err := service.resolver.ResolveWithHost(ctx, host, ResolveParams{
		DeviceID:      deviceID,
		DisplayID:     displayID,
		IsPrivacyMode: isPrivacyMode,
		Selection:     selection,
		IsRelay:       err == nil && IsRelayKind(kind),
	})

	if err != nil {
		return QualityOptionsResponse{}, err
	}

	return buildQualityOptionsResponse(deviceID, host, result.Controller, result.Options), nil
}

// buildSelectionFromSetting 把保存的设置转换为请求的画质选择，自定义缺少参数时按均衡处理。
func buildSelectionFromSetting(setting DeviceSetting) quality.Selection {
	if setting.Preset == string(quality.PresetCustom) && setting.Custom != nil {
		return quality.Selection{
			Preset:      quality.PresetCustom,
			Resolution:  quality.Resolution{Width: setting.Custom.Width, Height: setting.Custom.Height},
			FPS:         setting.Custom.FPS,
			BitrateMbps: setting.Custom.BitrateMbps,
			Codec:       quality.Codec(setting.Custom.Codec),
			IsHDR:       setting.Custom.IsHDR,
		}
	}

	if !IsSupportedPreset(setting.Preset) {
		return quality.Selection{Preset: quality.PresetBalanced}
	}

	return quality.Selection{Preset: quality.Preset(setting.Preset)}
}

// startWatching 订阅该设备的被控端变化，同一设备只订阅一次，订阅失败只记录日志。
func (service *Service) startWatching(deviceID string) {
	service.mutex.Lock()
	state := service.getStateLocked(deviceID)

	if state.isWatching {
		service.mutex.Unlock()

		return
	}

	service.tokenCounter++
	token := service.tokenCounter
	watchCtx, cancel := context.WithCancel(service.lifecycleCtx)
	state.isWatching = true
	state.watchToken = token
	state.cancelWatch = cancel
	service.mutex.Unlock()

	stream, err := service.openStream(watchCtx, deviceID)

	if err != nil {
		service.logger.Warn("订阅被控端变化失败", "deviceId", deviceID, "error", err)
		service.finishWatching(deviceID, token)

		return
	}

	service.tasks.Add(1)

	go func() {
		defer service.tasks.Done()
		defer service.recoverTask("被控端订阅")

		service.runWatching(watchCtx, deviceID, stream)
		service.finishWatching(deviceID, token)
	}()
}

// openStream 打开 WatchPeerHostInfo 流。
func (service *Service) openStream(ctx context.Context, deviceID string) (HostInfoStream, error) {
	clients, err := service.clients()

	if err != nil {
		return nil, err
	}

	return clients.Peer.WatchPeerHostInfo(ctx, connect.NewRequest(&desklinkv1.WatchPeerHostInfoRequest{DeviceId: deviceID}))
}

// runWatching 逐条接收被控端快照，重新计算并推送 quality:options，流结束或 ctx 取消时退出。
func (service *Service) runWatching(ctx context.Context, deviceID string, stream HostInfoStream) {
	defer func() { _ = stream.Close() }()

	// ctx 取消时主动关闭流，避免 Receive 一直阻塞到对端推送下一条。
	stopClose := context.AfterFunc(ctx, func() { _ = stream.Close() })
	defer stopClose()

	for stream.Receive() {
		host := stream.Msg().GetHostInfo()

		service.mutex.Lock()
		state := service.getStateLocked(deviceID)
		displayID := state.displayID
		isPrivacyMode := state.isPrivacyMode
		service.mutex.Unlock()

		response, err := service.buildResponse(ctx, deviceID, host, displayID, isPrivacyMode)

		if err != nil {
			service.logger.Warn("重新计算画质可选项失败", "deviceId", deviceID, "error", err)

			continue
		}

		if service.emitter != nil {
			service.emitter.Emit(optionsEventName, response)
		}
	}

	if err := stream.Err(); err != nil && ctx.Err() == nil {
		service.logger.Warn("被控端订阅已断开", "deviceId", deviceID, "error", err)
	}
}

// finishWatching 订阅结束后清除订阅标记，只清除同一次订阅，让下次 GetQualityOptions 可以重新订阅。
func (service *Service) finishWatching(deviceID string, token uint64) {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	state, isFound := service.devices[deviceID]

	if isFound && state.watchToken == token && state.isWatching {
		state.cancelWatch()
		state.isWatching = false
	}
}

// recoverTask 捕获后台任务的 panic 并记录，避免拖垮整个进程。
func (service *Service) recoverTask(name string) {
	if recovered := recover(); recovered != nil {
		service.logger.Error("后台任务异常退出", "task", name, "panic", recovered)
	}
}
