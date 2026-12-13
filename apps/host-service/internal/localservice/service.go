// LocalService 的服务端实现，把本机节点、被控开关与防窥设置暴露给桌面界面
// 创建日期：2026-12-04
// 修改日期：2026-12-12

// Package localservice 实现桌面界面调用的本地接口，鉴权由 packages/core/localapi 的校验中间件完成。
package localservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// NodeController 是本地接口依赖的 tailnet 节点能力，由 tailnet.Node 实现。
type NodeController interface {
	GetStatus(ctx context.Context) (tailnet.NodeStatus, error)
	WatchState(ctx context.Context) (<-chan tailnet.StateEvent, error)
	Login(ctx context.Context) error
	Logout(ctx context.Context) error
}

// RemoteControlSwitch 读写被控开关，由 hostinfo.Provider 实现。
type RemoteControlSwitch interface {
	IsRemoteControlAllowed() bool
	SetRemoteControlAllowed(isAllowed bool) error
}

// PrivacyModeSwitch 读写被控时本机屏幕是否显示遮罩，由 hostinfo.Provider 实现。
type PrivacyModeSwitch interface {
	IsPrivacyModeEnabled() bool
	SetPrivacyModeEnabled(isEnabled bool) error
}

// ActiveSessionSource 返回、结束并订阅当前会话，由 session.Manager 实现。
type ActiveSessionSource interface {
	GetActive() (session.Session, bool)
	EndWithReason(sessionID string, reason session.EndReason) error
	Watch(ctx context.Context) <-chan session.ActiveState
}

// PeerLinkSource 返回最近一次的对端链路快照，由 tailnet.LinkMonitor 实现，为 nil 时返回空列表。
type PeerLinkSource interface {
	GetLinks() []tailnet.PeerLink
}

// runningPeerLinkSource 能返回节点运行后读取的链路快照，避免节点刚运行时返回运行前的空列表。
type runningPeerLinkSource interface {
	GetRunningLinks(ctx context.Context) ([]tailnet.PeerLink, error)
}

// Service 实现 LocalService。
type Service struct {
	node                      NodeController
	remote                    RemoteControlSwitch
	privacy                   PrivacyModeSwitch
	sessions                  ActiveSessionSource
	links                     PeerLinkSource
	codes                     ConnectCodeController
	getCertificateFingerprint func() string
	records                   RecordStore
	diagnostics               DiagnosticsExporter
	onLANConnectChanged       func()
	permissions               SunshinePermissionsController
}

// New 创建 LocalService，links 允许为 nil。
func New(node NodeController, remote RemoteControlSwitch, sessions ActiveSessionSource, links PeerLinkSource) *Service {
	return &Service{
		node:     node,
		remote:   remote,
		sessions: sessions,
		links:    links,
	}
}

// WithPrivacyMode 接入防窥设置，未接入时状态里的防窥开关为 false，设置接口返回未实现。
func (service *Service) WithPrivacyMode(privacy PrivacyModeSwitch) *Service {
	service.privacy = privacy

	return service
}

func (service *Service) GetLocalStatus(ctx context.Context, _ *connect.Request[desklinkv1.GetLocalStatusRequest]) (*connect.Response[desklinkv1.GetLocalStatusResponse], error) {
	status, err := service.node.GetStatus(ctx)

	if err != nil {
		return nil, convertNodeError(err)
	}

	response := &desklinkv1.GetLocalStatusResponse{
		Node:                   buildNodeStatus(status),
		IsRemoteControlAllowed: service.remote.IsRemoteControlAllowed(),
	}

	if service.privacy != nil {
		response.IsPrivacyModeEnabled = service.privacy.IsPrivacyModeEnabled()
	}

	active, hasActive := service.sessions.GetActive()

	if hasActive {
		response.HasActiveSession = true
		response.ActiveClientName = active.ClientName
	}

	return connect.NewResponse(response), nil
}

// WatchNodeState 转发节点状态事件直到调用方取消或事件流结束。
func (service *Service) WatchNodeState(ctx context.Context, _ *connect.Request[desklinkv1.WatchNodeStateRequest], stream *connect.ServerStream[desklinkv1.WatchNodeStateResponse]) error {
	events, err := service.node.WatchState(ctx)

	if err != nil {
		return convertNodeError(err)
	}

	for {
		select {
		case event, isOpen := <-events:
			if !isOpen {
				return nil
			}

			sendErr := stream.Send(&desklinkv1.WatchNodeStateResponse{
				State:           convertLoginState(event.State),
				AuthUrl:         event.AuthURL,
				IsLoginFinished: event.IsLoginFinished,
				ErrorMessage:    event.ErrMessage,
			})

			if sendErr != nil {
				return sendErr
			}
		case <-ctx.Done():
			return nil
		}
	}
}

func (service *Service) Login(ctx context.Context, _ *connect.Request[desklinkv1.LoginRequest]) (*connect.Response[desklinkv1.LoginResponse], error) {
	if err := service.node.Login(ctx); err != nil {
		return nil, convertNodeError(err)
	}

	return connect.NewResponse(&desklinkv1.LoginResponse{}), nil
}

func (service *Service) Logout(ctx context.Context, _ *connect.Request[desklinkv1.LogoutRequest]) (*connect.Response[desklinkv1.LogoutResponse], error) {
	if err := service.node.Logout(ctx); err != nil {
		return nil, convertNodeError(err)
	}

	return connect.NewResponse(&desklinkv1.LogoutResponse{}), nil
}

func (service *Service) SetRemoteControlAllowed(_ context.Context, request *connect.Request[desklinkv1.SetRemoteControlAllowedRequest]) (*connect.Response[desklinkv1.SetRemoteControlAllowedResponse], error) {
	if err := service.remote.SetRemoteControlAllowed(request.Msg.GetIsAllowed()); err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("保存被控开关失败: %w", err))
	}

	return connect.NewResponse(&desklinkv1.SetRemoteControlAllowedResponse{}), nil
}

func (service *Service) SetPrivacyModeEnabled(_ context.Context, request *connect.Request[desklinkv1.SetPrivacyModeEnabledRequest]) (*connect.Response[desklinkv1.SetPrivacyModeEnabledResponse], error) {
	if service.privacy == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, errors.New("本机服务未接入防窥模式"))
	}

	if err := service.privacy.SetPrivacyModeEnabled(request.Msg.GetIsEnabled()); err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("保存防窥设置失败: %w", err))
	}

	return connect.NewResponse(&desklinkv1.SetPrivacyModeEnabledResponse{}), nil
}

func (service *Service) EndActiveSession(_ context.Context, _ *connect.Request[desklinkv1.EndActiveSessionRequest]) (*connect.Response[desklinkv1.EndActiveSessionResponse], error) {
	active, hasActive := service.sessions.GetActive()

	if !hasActive {
		return nil, connect.NewError(connect.CodeNotFound, session.ErrSessionNotFound)
	}

	if err := service.sessions.EndWithReason(active.ID, session.EndReasonHostLocalEnded); err != nil {
		return nil, connect.NewError(connect.CodeNotFound, err)
	}

	service.refreshCodeAfterLocalEnd()

	return connect.NewResponse(&desklinkv1.EndActiveSessionResponse{}), nil
}

// WatchActiveSession 先推送当前会话状态，之后在会话开始、结束、替换时推送，直到调用方取消或订阅结束。
func (service *Service) WatchActiveSession(ctx context.Context, _ *connect.Request[desklinkv1.WatchActiveSessionRequest], stream *connect.ServerStream[desklinkv1.WatchActiveSessionResponse]) error {
	states := service.sessions.Watch(ctx)

	for {
		select {
		case state, isOpen := <-states:
			if !isOpen {
				return nil
			}

			sendErr := stream.Send(&desklinkv1.WatchActiveSessionResponse{
				HasActiveSession: state.HasActive,
				ClientName:       state.Session.ClientName,
				SessionId:        state.Session.ID,
			})

			if sendErr != nil {
				return sendErr
			}
		case <-ctx.Done():
			return nil
		}
	}
}

// refreshCodeAfterLocalEnd 在本机断开会话后刷新临时连接码，刷新会经 WatchConnectRequests 通知界面，失败只记录日志。
func (service *Service) refreshCodeAfterLocalEnd() {
	if service.codes == nil {
		return
	}

	if _, err := service.codes.RefreshCode(); err != nil {
		slog.Warn("本机断开会话后刷新临时连接码失败", "error", err)
	}
}

func (service *Service) ListPeerLinks(ctx context.Context, _ *connect.Request[desklinkv1.ListPeerLinksRequest]) (*connect.Response[desklinkv1.ListPeerLinksResponse], error) {
	response := &desklinkv1.ListPeerLinksResponse{}

	if service.links == nil {
		return connect.NewResponse(response), nil
	}

	for _, link := range service.getPeerLinks(ctx) {
		response.PeerLinks = append(response.PeerLinks, &desklinkv1.PeerLink{
			DeviceId:   link.DeviceID,
			Name:       link.Name,
			DnsName:    link.DNSName,
			Kind:       convertLinkKind(link.Kind),
			RegionName: link.RegionName,
			LatencyMs:  uint32(link.Latency.Milliseconds()),
		})
	}

	return connect.NewResponse(response), nil
}

// getPeerLinks 获取对端链路，来源支持按运行状态刷新时优先使用，刷新失败降级为最近一次快照。
func (service *Service) getPeerLinks(ctx context.Context) []tailnet.PeerLink {
	source, isRunningSource := service.links.(runningPeerLinkSource)

	if !isRunningSource {
		return service.links.GetLinks()
	}

	links, err := source.GetRunningLinks(ctx)

	if err != nil {
		slog.Warn("刷新对端链路失败，返回最近一次结果", "error", err)

		return service.links.GetLinks()
	}

	return links
}

// buildNodeStatus 把节点状态摘要转换为接口消息。
func buildNodeStatus(status tailnet.NodeStatus) *desklinkv1.NodeStatus {
	result := &desklinkv1.NodeStatus{
		State:            convertLoginState(status.State),
		AuthUrl:          status.AuthURL,
		DeviceId:         status.DeviceID,
		Hostname:         status.Hostname,
		DnsName:          status.DNSName,
		AccountLoginName: status.AccountLoginName,
		TailnetName:      status.TailnetName,
	}

	for _, address := range status.TailscaleIPs {
		result.TailscaleIps = append(result.TailscaleIps, address.String())
	}

	return result
}

// convertLoginState 把节点登录状态转换为接口枚举。
func convertLoginState(state tailnet.LoginState) desklinkv1.NodeState {
	switch state {
	case tailnet.LoginStateStarting:
		return desklinkv1.NodeState_NODE_STATE_STARTING
	case tailnet.LoginStateNeedsLogin:
		return desklinkv1.NodeState_NODE_STATE_NEEDS_LOGIN
	case tailnet.LoginStateNeedsMachineAuth:
		return desklinkv1.NodeState_NODE_STATE_NEEDS_MACHINE_AUTH
	case tailnet.LoginStateRunning:
		return desklinkv1.NodeState_NODE_STATE_RUNNING
	case tailnet.LoginStateStopped:
		return desklinkv1.NodeState_NODE_STATE_STOPPED
	default:
		return desklinkv1.NodeState_NODE_STATE_UNSPECIFIED
	}
}

// convertLinkKind 把链路类型转换为接口枚举，未知类型返回 UNSPECIFIED。
func convertLinkKind(kind tailnet.LinkKind) desklinkv1.LinkKind {
	switch kind {
	case tailnet.LinkKindDirect:
		return desklinkv1.LinkKind_LINK_KIND_DIRECT
	case tailnet.LinkKindRelay:
		return desklinkv1.LinkKind_LINK_KIND_RELAY
	case tailnet.LinkKindPeerRelay:
		return desklinkv1.LinkKind_LINK_KIND_PEER_RELAY
	case tailnet.LinkKindOffline:
		return desklinkv1.LinkKind_LINK_KIND_OFFLINE
	default:
		return desklinkv1.LinkKind_LINK_KIND_UNSPECIFIED
	}
}

// convertNodeError 把节点错误转换为 Connect 错误：节点未启动为 Unavailable，其余为 Internal。
func convertNodeError(err error) error {
	if errors.Is(err, tailnet.ErrNotStarted) {
		return connect.NewError(connect.CodeUnavailable, err)
	}

	return connect.NewError(connect.CodeInternal, fmt.Errorf("节点操作失败: %w", err))
}
