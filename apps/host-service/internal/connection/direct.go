// 控制端按 IP 与临时连接码或固定密码直连被控端，不依赖 tailnet 登录
// 创建日期：2026-12-07
// 修改日期：2026-12-10

package connection

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// codeConfirmTimeout 是连接码申请会话中本机确认的等待窗口，覆盖被控端 30 秒确认与网络往返，测试中可缩短。
var codeConfirmTimeout = 40 * time.Second

// getDirectClientIdentity 返回直连时上报给被控端的设备标识与名称，未登录 tailnet 时用电脑名生成标识。
func (service *Service) getDirectClientIdentity(ctx context.Context) (string, string) {
	hostname, err := os.Hostname()

	if err != nil || hostname == "" {
		hostname = "desklink-controller"
	}

	status, err := service.peers.GetStatus(ctx)

	if err == nil && status.DeviceID != "" {
		if status.Hostname != "" {
			hostname = status.Hostname
		}

		return status.DeviceID, hostname
	}

	return "desklink-" + hostname, hostname
}

// pickLoopback 按对端地址选择回环转发：tailnet 地址经 tailnet 拨号，其余地址直接拨号。
func (service *Service) pickLoopback(peer netip.Addr) LoopbackForwarder {
	if isTailnetAddress(net.JoinHostPort(peer.String(), "0")) {
		return service.loopback
	}

	return service.directLoopback
}

// connectByAddress 用临时连接码或固定密码向指定 IP 申请会话并开启回环转发，之后的配对、心跳与结束与同账号连接一致。
func (service *Service) connectByAddress(ctx context.Context, message *desklinkv1.ConnectDeviceRequest, attempt *connectAttempt) (*connect.Response[desklinkv1.ConnectDeviceResponse], error) {
	peer, err := netip.ParseAddr(strings.TrimSpace(message.GetPeerAddress()))

	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("peer_address 不是有效的 IP 地址"))
	}

	peer = peer.Unmap()
	method := message.GetAuthMethod()

	if method != desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE && method != desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("auth_method 只能是临时连接码或固定密码"))
	}

	if message.GetCredential() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("credential 不能为空"))
	}

	if service.getIsClosed() {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("连接服务已关闭"))
	}

	requestedFingerprint := normalizeFingerprint(message.GetPeerCertificateFingerprint())

	if requestedFingerprint != "" && !isValidFingerprint(requestedFingerprint) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("peer_certificate_fingerprint 不是有效的 SHA-256 指纹"))
	}

	deviceID := peer.String()

	attempt.begin(method, records.ResolvePeerName("", deviceID), peer, !isTailnetAddress(net.JoinHostPort(deviceID, "0")))

	unlock := service.lockDevice(deviceID)
	defer unlock()

	service.endExistingConnection(ctx, deviceID)

	expectedFingerprint := requestedFingerprint

	if expectedFingerprint == "" && !isTailnetAddress(net.JoinHostPort(peer.String(), "0")) {
		expectedFingerprint = service.store.getRecord(deviceID).PeerFingerprint
	}

	clientID, clientName := service.getDirectClientIdentity(ctx)
	client := service.newSessionClient(peer, expectedFingerprint)
	sessionResponse, err := service.requestCodeSession(ctx, client, clientID, clientName, method, message)

	// 首次连接没有保存过指纹时信任对方出示的证书，用该指纹重新握手后才发出凭据
	if trustedFingerprint := getFirstUseFingerprint(err, expectedFingerprint); trustedFingerprint != "" {
		expectedFingerprint = trustedFingerprint
		client = service.newSessionClient(peer, expectedFingerprint)
		sessionResponse, err = service.requestCodeSession(ctx, client, clientID, clientName, method, message)
	}

	if err != nil {
		var certificateError *DirectCertificateError

		if errors.As(err, &certificateError) {
			return nil, newCertificateFailureError(certificateError)
		}

		if connect.CodeOf(err) == connect.CodeInvalidArgument {
			return nil, connect.NewError(connect.CodeInvalidArgument, err)
		}

		return nil, mapCodeSessionError(err)
	}

	service.savePeerFingerprint(deviceID, expectedFingerprint)

	loopback := service.pickLoopback(peer)
	record := service.resetPairing(deviceID)
	forward, err := loopback.Open(deviceID, peer, record.LoopbackBase)

	if err != nil {
		service.endRemoteSession(ctx, client, sessionResponse)

		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("开启回环转发失败: %w", err))
	}

	pin, err := service.preparePin(record)

	if err != nil {
		service.endRemoteSession(ctx, client, sessionResponse)
		loopback.Close(deviceID)

		return nil, connect.NewError(connect.CodeInternal, err)
	}

	service.saveLoopbackBase(deviceID, forward.PortSet.Base)
	service.startConnection(deviceID, peer, clientName, client, loopback, sessionResponse, pin, attempt)

	return connect.NewResponse(&desklinkv1.ConnectDeviceResponse{
		SessionId:              sessionResponse.GetSessionId(),
		MoonlightAddress:       net.JoinHostPort(ports.LoopbackHost, strconv.Itoa(forward.PortSet.Base)),
		LoopbackBasePort:       uint32(forward.PortSet.Base),
		IsLoopbackReused:       forward.IsReused,
		IsPaired:               record.IsPaired,
		PairingPin:             pin,
		DeviceName:             deviceID,
		CertificateFingerprint: sessionResponse.GetCertificateFingerprint(),
		CanEndBySessionId:      true,
	}), nil
}

// getFirstUseFingerprint 在没有期望指纹且握手因证书未核对失败时返回对方出示的指纹，其余情况返回空字符串。
func getFirstUseFingerprint(err error, expectedFingerprint string) string {
	var certificateError *DirectCertificateError

	if expectedFingerprint != "" || !errors.As(err, &certificateError) || !errors.Is(certificateError, ErrDirectCertificateUnverified) {
		return ""
	}

	return certificateError.Fingerprint
}

// savePeerFingerprint 保存已通过校验的对端证书指纹，下次直连同一 IP 时自动沿用，指纹为空或没有变化时跳过。
func (service *Service) savePeerFingerprint(deviceID string, fingerprint string) {
	if fingerprint == "" || service.store.getRecord(deviceID).PeerFingerprint == fingerprint {
		return
	}

	if err := service.store.updateRecord(deviceID, func(stored *deviceRecord) {
		stored.PeerFingerprint = fingerprint
	}); err != nil {
		service.logger.Warn("保存对端证书指纹失败", "device_id", deviceID, "error", err)
	}
}

// newCertificateFailureError 创建直连证书未核对或不一致的 connect 错误，详情携带对端实际指纹供界面核对。
func newCertificateFailureError(certificateError *DirectCertificateError) error {
	connectError := connect.NewError(connect.CodeFailedPrecondition, certificateError)
	detail, err := connect.NewErrorDetail(&desklinkv1.ConnectFailure{
		Reason:                     desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CERTIFICATE_UNVERIFIED,
		PeerCertificateFingerprint: certificateError.Fingerprint,
	})

	if err != nil {
		return connectError
	}

	connectError.AddDetail(detail)

	return connectError
}

// resetPairing 清除设备的已配对标记并返回最新记录，连接码会话结束时被控端会取消配对，每次直连都必须重新配对。
func (service *Service) resetPairing(deviceID string) deviceRecord {
	record := service.store.getRecord(deviceID)

	if !record.IsPaired {
		return record
	}

	if err := service.store.updateRecord(deviceID, func(stored *deviceRecord) {
		stored.IsPaired = false
	}); err != nil {
		service.logger.Warn("保存配对状态失败", "device_id", deviceID, "error", err)
	}

	return service.store.getRecord(deviceID)
}

// requestCodeSession 以连接码或固定密码向被控端申请会话，等待时间为本机确认窗口加显示器切换上限。
func (service *Service) requestCodeSession(ctx context.Context, client desklinkv1connect.SessionServiceClient, clientID string, clientName string, method desklinkv1.AuthMethod, message *desklinkv1.ConnectDeviceRequest) (*desklinkv1.RequestSessionResponse, error) {
	// 被控端确认通过后才切换显示器并可能重启 Sunshine，所以确认窗口之后还要留出切换上限。
	callContext, cancel := context.WithTimeout(ctx, codeConfirmTimeout+service.displaySwitchTimeout)
	defer cancel()

	response, err := client.RequestSession(callContext, connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:      clientID,
		ClientName:    clientName,
		AuthMethod:    method,
		Credential:    message.GetCredential(),
		QualityPreset: message.GetQualityPreset(),
		DisplayId:     strings.TrimSpace(message.GetDisplayId()),
	}))

	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, err
	}

	return response.Msg, nil
}
