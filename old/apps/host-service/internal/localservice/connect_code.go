// LocalService 中设备 ID、验证码与固定密码相关接口的实现，把凭据管理器暴露给桌面界面
// 创建日期：2026-12-07
// 修改日期：2026-12-12

package localservice

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sort"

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
	SetVerificationMode(mode desklinkv1.VerificationMode) error
	SetConfirmRequired(isRequired bool) error
	IsLANConnectAllowed() bool
	SetLANConnectAllowed(isAllowed bool) error
	Resume()
	WatchRequests(ctx context.Context) <-chan connectcode.ConfirmEvent
	IsRequestPending(requestID string) bool
	RespondRequest(requestID string, isAllowed bool) error
}

// WithConnectCodes 接入连接码管理器，未接入时连接码相关接口返回 Unimplemented。
func (service *Service) WithConnectCodes(codes ConnectCodeController) *Service {
	service.codes = codes

	return service
}

// WithLANConnectChangeHandler 设置局域网连接码连接开关保存后的回调，被控端串流据此重新判定局域网接口与转发。
func (service *Service) WithLANConnectChangeHandler(handler func()) *Service {
	service.onLANConnectChanged = handler

	return service
}

// WithCertificateFingerprint 接入局域网接口证书指纹的读取函数，未接入时 GetConnectCodeInfo 返回空指纹。
func (service *Service) WithCertificateFingerprint(getFingerprint func() string) *Service {
	service.getCertificateFingerprint = getFingerprint

	return service
}

func (service *Service) GetConnectCodeInfo(_ context.Context, _ *connect.Request[desklinkv1.GetConnectCodeInfoRequest]) (*connect.Response[desklinkv1.GetConnectCodeInfoResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	info := service.codes.GetInfo()
	certificateFingerprint := ""

	if service.getCertificateFingerprint != nil {
		certificateFingerprint = service.getCertificateFingerprint()
	}

	return connect.NewResponse(&desklinkv1.GetConnectCodeInfoResponse{
		TemporaryCode:          info.TemporaryCode,
		DeviceCode:             info.DeviceCode,
		VerificationMode:       info.VerificationMode,
		HasFixedPassword:       info.HasFixedPassword,
		IsConfirmRequired:      info.IsConfirmRequired,
		IsSuspended:            info.IsSuspended,
		LanIps:                 listLanIPs(),
		CertificateFingerprint: certificateFingerprint,
		IsLanConnectAllowed:    info.IsLANConnectAllowed,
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

func (service *Service) SetVerificationMode(_ context.Context, request *connect.Request[desklinkv1.SetVerificationModeRequest]) (*connect.Response[desklinkv1.SetVerificationModeResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	err := service.codes.SetVerificationMode(request.Msg.GetMode())

	if errors.Is(err, connectcode.ErrInvalidVerificationMode) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}

	if errors.Is(err, connectcode.ErrPasswordRequired) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	}

	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	return connect.NewResponse(&desklinkv1.SetVerificationModeResponse{}), nil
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

func (service *Service) SetLANConnectAllowed(_ context.Context, request *connect.Request[desklinkv1.SetLANConnectAllowedRequest]) (*connect.Response[desklinkv1.SetLANConnectAllowedResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	if err := service.codes.SetLANConnectAllowed(request.Msg.GetIsAllowed()); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}

	if service.onLANConnectChanged != nil {
		service.onLANConnectChanged()
	}

	return connect.NewResponse(&desklinkv1.SetLANConnectAllowedResponse{}), nil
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

// VerifyConnectRequest 核验指定请求仍可接受本机答复。
func (service *Service) VerifyConnectRequest(_ context.Context, request *connect.Request[desklinkv1.VerifyConnectRequestRequest]) (*connect.Response[desklinkv1.VerifyConnectRequestResponse], error) {
	if service.codes == nil {
		return nil, newConnectCodeUnimplemented()
	}

	requestID := request.Msg.GetRequestId()
	if requestID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("缺少确认请求编号"))
	}

	return connect.NewResponse(&desklinkv1.VerifyConnectRequestResponse{
		IsPending: service.codes.IsRequestPending(requestID),
	}), nil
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

// listLanIPs 获取本机网卡上的局域网 IP，排除回环、链路本地与 Tailscale 网段，读取失败时返回空列表。
func listLanIPs() []string {
	addresses, err := net.InterfaceAddrs()

	if err != nil {
		return nil
	}

	var candidates []net.IP

	for _, address := range addresses {
		network, isNetwork := address.(*net.IPNet)

		if !isNetwork {
			continue
		}

		candidates = append(candidates, network.IP)
	}

	return sortLanIPs(candidates)
}

// sortLanIPs 过滤不适合展示的地址并去重，按私网 IPv4、其他 IPv4、IPv6 的优先级稳定排序，界面只取第一个。
func sortLanIPs(candidates []net.IP) []string {
	var kept []net.IP

	seen := make(map[string]bool)

	for _, candidate := range candidates {
		if isExcludedLanIP(candidate) {
			continue
		}

		text := candidate.String()

		if seen[text] {
			continue
		}

		seen[text] = true
		kept = append(kept, candidate)
	}

	sort.SliceStable(kept, func(left int, right int) bool {
		return rankLanIP(kept[left]) < rankLanIP(kept[right])
	})

	lanIPs := make([]string, 0, len(kept))

	for _, address := range kept {
		lanIPs = append(lanIPs, address.String())
	}

	return lanIPs
}

// 局域网地址排序优先级，数值越小越靠前。
const (
	rankPrivate192 = iota
	rankPrivate10
	rankPrivate172
	rankOtherIPv4
	rankUniqueLocalIPv6
	rankOtherIPv6
)

var (
	// 手动输入 IP 的场景以 IPv4 为主，私网网段按常见家庭与办公网络的普及程度排序。
	private192Range = netip.MustParsePrefix("192.168.0.0/16")
	private10Range  = netip.MustParsePrefix("10.0.0.0/8")
	private172Range = netip.MustParsePrefix("172.16.0.0/12")

	// uniqueLocalRange 是 IPv6 唯一本地地址网段。
	uniqueLocalRange = netip.MustParsePrefix("fc00::/7")

	// tailnetRanges 是 Tailscale 使用的 CGNAT 网段与 IPv6 ULA 网段，不属于局域网地址。
	tailnetRanges = []netip.Prefix{
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("fd7a:115c:a1e0::/48"),
	}
)

// rankLanIP 计算地址的排序优先级。
func rankLanIP(address net.IP) int {
	parsed, isValid := netip.AddrFromSlice(address)

	if !isValid {
		return rankOtherIPv6
	}

	parsed = parsed.Unmap()

	switch {
	case private192Range.Contains(parsed):
		return rankPrivate192
	case private10Range.Contains(parsed):
		return rankPrivate10
	case private172Range.Contains(parsed):
		return rankPrivate172
	case parsed.Is4():
		return rankOtherIPv4
	case uniqueLocalRange.Contains(parsed):
		return rankUniqueLocalIPv6
	}

	return rankOtherIPv6
}

// isExcludedLanIP 判断地址是否不应作为局域网 IP 展示。
func isExcludedLanIP(address net.IP) bool {
	if address.IsLoopback() || address.IsLinkLocalUnicast() || address.IsUnspecified() {
		return true
	}

	parsed, isValid := netip.AddrFromSlice(address)

	if !isValid {
		return true
	}

	parsed = parsed.Unmap()

	for _, tailnetRange := range tailnetRanges {
		if tailnetRange.Contains(parsed) {
			return true
		}
	}

	return false
}
