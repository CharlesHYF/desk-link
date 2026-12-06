// LocalService 中连接码相关接口的实现，把连接码管理器暴露给桌面界面
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package localservice

import (
	"context"
	"errors"
	"net"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connectcode"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// ConnectCodeController 是本地接口依赖的连接码管理能力，由 connectcode.Manager 实现。
type ConnectCodeController interface {
	GetInfo() connectcode.Info
	RefreshCode() (string, error)
	SetFixedPassword(password string) error
	ClearFixedPassword() error
	SetConfirmRequired(isRequired bool) error
	Resume()
	WatchRequests(ctx context.Context) <-chan connectcode.ConfirmEvent
	RespondRequest(requestID string, isAllowed bool) error
}

// WithConnectCodes 接入连接码管理器，未接入时连接码相关接口返回 Unimplemented。
func (service *Service) WithConnectCodes(codes ConnectCodeController) *Service {
	service.codes = codes

	return service
}

func (service *Service) GetConnectCodeInfo(_ context.Context, _ *connect.Request[desklinkv1.GetConnectCodeInfoRequest]) (*connect.Response[desklinkv1.GetConnectCodeInfoResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	info := service.codes.GetInfo()

	return connect.NewResponse(&desklinkv1.GetConnectCodeInfoResponse{
		TemporaryCode:     info.TemporaryCode,
		HasFixedPassword:  info.HasFixedPassword,
		IsConfirmRequired: info.IsConfirmRequired,
		IsSuspended:       info.IsSuspended,
		LanIps:            listLanIPs(),
	}), nil
}

func (service *Service) RefreshConnectCode(_ context.Context, _ *connect.Request[desklinkv1.RefreshConnectCodeRequest]) (*connect.Response[desklinkv1.RefreshConnectCodeResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	code, err := service.codes.RefreshCode()

	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&desklinkv1.RefreshConnectCodeResponse{TemporaryCode: code}), nil
}

func (service *Service) SetFixedPassword(_ context.Context, request *connect.Request[desklinkv1.SetFixedPasswordRequest]) (*connect.Response[desklinkv1.SetFixedPasswordResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	err := service.codes.SetFixedPassword(request.Msg.GetPassword())

	if errors.Is(err, connectcode.ErrInvalidPassword) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}

	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&desklinkv1.SetFixedPasswordResponse{}), nil
}

func (service *Service) ClearFixedPassword(_ context.Context, _ *connect.Request[desklinkv1.ClearFixedPasswordRequest]) (*connect.Response[desklinkv1.ClearFixedPasswordResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	if err := service.codes.ClearFixedPassword(); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&desklinkv1.ClearFixedPasswordResponse{}), nil
}

func (service *Service) SetConnectConfirmRequired(_ context.Context, request *connect.Request[desklinkv1.SetConnectConfirmRequiredRequest]) (*connect.Response[desklinkv1.SetConnectConfirmRequiredResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	if err := service.codes.SetConfirmRequired(request.Msg.GetIsRequired()); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&desklinkv1.SetConnectConfirmRequiredResponse{}), nil
}

func (service *Service) ResumeConnectCode(_ context.Context, _ *connect.Request[desklinkv1.ResumeConnectCodeRequest]) (*connect.Response[desklinkv1.ResumeConnectCodeResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	service.codes.Resume()

	return connect.NewResponse(&desklinkv1.ResumeConnectCodeResponse{}), nil
}

// WatchConnectRequests 转发本机确认请求与连接码状态变化事件直到调用方取消或事件流结束。
func (service *Service) WatchConnectRequests(ctx context.Context, _ *connect.Request[desklinkv1.WatchConnectRequestsRequest], stream *connect.ServerStream[desklinkv1.WatchConnectRequestsResponse]) error {
	if service.codes == nil {
		return newConnectCodeUnimplemented()
	}

	events := service.codes.WatchRequests(ctx)

	for {
		select {
		case event, isOpen := <-events:
			if !isOpen {
				return nil
			}

			sendErr := stream.Send(&desklinkv1.WatchConnectRequestsResponse{
				RequestId:       event.RequestID,
				SourceHost:      event.SourceHost,
				ExpiresAtUnixMs: event.ExpiresAt.UnixMilli(),
				IsResolved:      event.IsResolved,
				IsStateChanged:  event.IsStateChanged,
			})

			if sendErr != nil {
				return sendErr
			}
		case <-ctx.Done():
			return nil
		}
	}
}

func (service *Service) RespondConnectRequest(_ context.Context, request *connect.Request[desklinkv1.RespondConnectRequestRequest]) (*connect.Response[desklinkv1.RespondConnectRequestResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	err := service.codes.RespondRequest(request.Msg.GetRequestId(), request.Msg.GetIsAllowed())

	if errors.Is(err, connectcode.ErrUnknownRequest) {
		return nil, connect.NewError(connect.CodeNotFound, err)
	}

	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&desklinkv1.RespondConnectRequestResponse{}), nil
}

// newConnectCodeUnimplemented 创建连接码管理器未接入的错误。
func newConnectCodeUnimplemented() error {
	return connect.NewError(connect.CodeUnimplemented, errors.New("连接码功能尚未启用"))
}

// listLanIPs 获取本机网卡上的局域网 IP，跳过回环、链路本地与 tailnet 的 CGNAT 网段，读取失败时返回空列表。
func listLanIPs() []string {
	addresses, err := net.InterfaceAddrs()

	if err != nil {
		return nil
	}

	var lanIPs []string

	for _, address := range addresses {
		network, isNetwork := address.(*net.IPNet)

		if !isNetwork {
			continue
		}

		if isExcludedLanIP(network.IP) {
			continue
		}

		lanIPs = append(lanIPs, network.IP.String())
	}

	return lanIPs
}

// tailnetRange 是 Tailscale 使用的 CGNAT 网段，不属于局域网地址。
var tailnetRange = &net.IPNet{
	IP:   net.IPv4(100, 64, 0, 0),
	Mask: net.CIDRMask(10, 32),
}

// isExcludedLanIP 判断地址是否不应作为局域网 IP 展示。
func isExcludedLanIP(address net.IP) bool {
	if address.IsLoopback() || address.IsLinkLocalUnicast() || address.IsUnspecified() {
		return true
	}

	return tailnetRange.Contains(address)
}
