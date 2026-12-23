// 控制端按设备 ID 或 IP 用临时验证码或固定密码的挑战-响应直连被控端，不依赖 tailnet 登录
// 创建日期：2026-12-07
// 修改日期：2026-12-12

package connection

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// codeFormatMessage 是只允许临时验证码时输入不符合验证码格式的提示。
const codeFormatMessage = "验证码是 8 位字母和数字，请核对后重新输入"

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

// codeTarget 是凭据直连的目标：记录键、对端地址与期望的被控端设备 ID。
type codeTarget struct {
	deviceID string
	peer     netip.Addr
	// expectedDeviceCode 非空时要求质询里的设备 ID 与之一致，按 IP 直连时为空。
	expectedDeviceCode string
}

// connectByDeviceCode 按 9 位设备 ID 查找对端后用挑战-响应申请会话，本机记录键为设备 ID。
func (service *Service) connectByDeviceCode(ctx context.Context, message *desklinkv1.ConnectDeviceRequest, attempt *connectAttempt) (*connect.Response[desklinkv1.ConnectDeviceResponse], error) {
	deviceCode, isValid := authproof.NormalizeDeviceCode(message.GetPeerDeviceCode())

	if !isValid {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("peer_device_code 必须是 9 位数字且首位不为 0"))
	}

	if err := service.validateCredentialRequest(message); err != nil {
		return nil, err
	}

	attempt.begin(getCredentialMethod(message.GetCredential()), authproof.FormatDeviceCode(deviceCode), netip.Addr{}, false)

	unlock := service.lockDevice(deviceCode)
	defer unlock()

	resolved, err := service.resolver.ResolveDevice(ctx, deviceCode)

	if err != nil {
		return nil, service.mapResolveError(ctx, deviceCode, err)
	}

	attempt.peerAddress = resolved.Address
	attempt.isLAN = !isTailnetAddress(net.JoinHostPort(resolved.Address.String(), "0"))

	if !resolved.IsRemoteControlAllowed {
		return nil, newConnectFailureError(connect.CodeFailedPrecondition, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED, "", errors.New("对方没有开启允许被远程控制"))
	}

	if !resolved.IsReachable {
		return nil, newConnectFailureError(connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", errors.New("对方的局域网接口没有监听"))
	}

	response, err := service.connectWithCredential(ctx, message, attempt, codeTarget{
		deviceID:           deviceCode,
		peer:               resolved.Address,
		expectedDeviceCode: deviceCode,
	})

	if err != nil {
		return nil, err
	}

	service.saveLastAddress(deviceCode, resolved.Address)

	return response, nil
}

// connectByAddress 用临时验证码或固定密码的挑战-响应向指定 IP 申请会话，本机记录键为 IP。
func (service *Service) connectByAddress(ctx context.Context, message *desklinkv1.ConnectDeviceRequest, attempt *connectAttempt) (*connect.Response[desklinkv1.ConnectDeviceResponse], error) {
	peer, err := netip.ParseAddr(strings.TrimSpace(message.GetPeerAddress()))

	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("peer_address 不是有效的 IP 地址"))
	}

	peer = peer.Unmap()

	if err := service.validateCredentialRequest(message); err != nil {
		return nil, err
	}

	deviceID := peer.String()

	attempt.begin(getCredentialMethod(message.GetCredential()), records.ResolvePeerName("", deviceID), peer, !isTailnetAddress(net.JoinHostPort(deviceID, "0")))

	unlock := service.lockDevice(deviceID)
	defer unlock()

	return service.connectWithCredential(ctx, message, attempt, codeTarget{
		deviceID: deviceID,
		peer:     peer,
	})
}

// validateCredentialRequest 校验凭据非空、服务未关闭与指纹格式。
func (service *Service) validateCredentialRequest(message *desklinkv1.ConnectDeviceRequest) error {
	if message.GetCredential() == "" {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("credential 不能为空"))
	}

	if service.getIsClosed() {
		return connect.NewError(connect.CodeUnavailable, errors.New("连接服务已关闭"))
	}

	requestedFingerprint := normalizeFingerprint(message.GetPeerCertificateFingerprint())

	if requestedFingerprint != "" && !isValidFingerprint(requestedFingerprint) {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("peer_certificate_fingerprint 不是有效的 SHA-256 指纹"))
	}

	return nil
}

// connectWithCredential 用挑战-响应申请会话并开启回环转发，之后的配对、心跳与结束与同账号连接一致，调用方须持有设备锁。
func (service *Service) connectWithCredential(ctx context.Context, message *desklinkv1.ConnectDeviceRequest, attempt *connectAttempt, target codeTarget) (*connect.Response[desklinkv1.ConnectDeviceResponse], error) {
	deviceID := target.deviceID
	peer := target.peer
	isTailnetPeer := isTailnetAddress(net.JoinHostPort(peer.String(), "0"))

	service.endExistingConnection(ctx, deviceID)

	expectedFingerprint := normalizeFingerprint(message.GetPeerCertificateFingerprint())

	if expectedFingerprint == "" && !isTailnetPeer {
		expectedFingerprint = service.store.getRecord(deviceID).PeerFingerprint
	}

	clientID, clientName := service.getDirectClientIdentity(ctx)
	request := codeSessionRequest{
		clientID:           clientID,
		clientName:         clientName,
		expectedDeviceCode: target.expectedDeviceCode,
		message:            message,
	}
	client := service.newSessionClient(peer, expectedFingerprint)
	sessionResponse, matchedMethod, err := service.requestCodeSession(ctx, client, request, getChannelBinding(isTailnetPeer, expectedFingerprint))

	// 首次连接没有保存过指纹时信任对方出示的证书，用该指纹重新握手后才发出校验值
	if trustedFingerprint := getFirstUseFingerprint(err, expectedFingerprint); trustedFingerprint != "" {
		expectedFingerprint = trustedFingerprint
		client = service.newSessionClient(peer, expectedFingerprint)
		sessionResponse, matchedMethod, err = service.requestCodeSession(ctx, client, request, getChannelBinding(isTailnetPeer, expectedFingerprint))
	}

	if matchedMethod != desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED {
		attempt.method = matchedMethod
	}

	if err != nil {
		var certificateError *DirectCertificateError

		if errors.As(err, &certificateError) {
			return nil, newCertificateFailureError(certificateError)
		}

		return nil, err
	}

	service.savePeerFingerprint(deviceID, expectedFingerprint)

	loopback := service.pickLoopback(peer)
	record := service.resetPairing(deviceID)
	forward, err := service.openLoopback(ctx, loopback, deviceID, peer, client, sessionResponse)

	if err != nil {
		return nil, err
	}

	pin, err := service.preparePin(record)

	if err != nil {
		service.endRemoteSession(ctx, client, sessionResponse)
		loopback.Close(deviceID)

		return nil, connect.NewError(connect.CodeInternal, err)
	}

	service.startConnection(deviceID, peer, clientName, client, loopback, sessionResponse, pin, attempt)

	return connect.NewResponse(&desklinkv1.ConnectDeviceResponse{
		SessionId:              sessionResponse.GetSessionId(),
		MoonlightAddress:       forward.MoonlightAddress(),
		LoopbackBasePort:       uint32(forward.PortSet.Base),
		IsLoopbackReused:       forward.IsReused,
		IsPaired:               record.IsPaired,
		PairingPin:             pin,
		DeviceName:             deviceID,
		CertificateFingerprint: sessionResponse.GetCertificateFingerprint(),
		CanEndBySessionId:      true,
	}), nil
}

// getChannelBinding 返回校验值绑定的通道标识：局域网为已核对的被控端证书指纹，tailnet 为空串。
func getChannelBinding(isTailnetPeer bool, fingerprint string) string {
	if isTailnetPeer {
		return ""
	}

	return fingerprint
}

// getCredentialMethod 按输入格式推断记录用的认证方式：符合验证码格式按临时验证码，否则按固定密码。
func getCredentialMethod(credential string) desklinkv1.AuthMethod {
	if _, isCode := authproof.NormalizeCode(credential); isCode {
		return desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE
	}

	return desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD
}

// mapResolveError 把设备 ID 查找失败映射为带原因的错误：本机连接过该设备 ID 时按对方离线，否则按设备 ID 不存在。
func (service *Service) mapResolveError(ctx context.Context, deviceCode string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if !errors.Is(err, ErrDeviceUnresolved) {
		return connect.NewError(connect.CodeInternal, err)
	}

	if service.store.getRecord(deviceCode).LastAddress != "" {
		return newConnectFailureError(connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", err)
	}

	return newConnectFailureError(connect.CodeNotFound, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_DEVICE_NOT_FOUND, "", err)
}

// saveLastAddress 保存按设备 ID 连接成功时的对端地址，地址没有变化时跳过。
func (service *Service) saveLastAddress(deviceCode string, address netip.Addr) {
	if service.store.getRecord(deviceCode).LastAddress == address.String() {
		return
	}

	if err := service.store.updateRecord(deviceCode, func(stored *deviceRecord) {
		stored.LastAddress = address.String()
	}); err != nil {
		service.logger.Warn("保存对端地址失败", "device_id", deviceCode, "error", err)
	}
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

// codeSessionRequest 是挑战-响应申请会话的输入。
type codeSessionRequest struct {
	clientID           string
	clientName         string
	expectedDeviceCode string
	message            *desklinkv1.ConnectDeviceRequest
}

// requestCodeSession 先获取质询、核对版本与设备 ID、计算校验值，再申请会话；第二个返回值是按提交的校验值推断的认证方式。
func (service *Service) requestCodeSession(ctx context.Context, client desklinkv1connect.SessionServiceClient, request codeSessionRequest, channelBinding string) (*desklinkv1.RequestSessionResponse, desklinkv1.AuthMethod, error) {
	unspecified := desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED
	challenge, err := service.createAuthChallenge(ctx, client, request.clientID)

	if err != nil {
		return nil, unspecified, err
	}

	if request.expectedDeviceCode != "" && challenge.GetHostDeviceCode() != request.expectedDeviceCode {
		return nil, unspecified, newConnectFailureError(connect.CodeNotFound, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_DEVICE_NOT_FOUND, "", errors.New("对方返回的设备 ID 与输入不一致"))
	}

	proofs, err := buildCredentialProofs(challenge, request.message.GetCredential(), request.clientID, channelBinding)

	if err != nil {
		return nil, unspecified, err
	}

	// 被控端确认通过后才切换显示器并可能重启 Sunshine，所以确认窗口之后还要留出切换上限。
	callContext, cancel := context.WithTimeout(ctx, codeConfirmTimeout+service.displaySwitchTimeout)
	defer cancel()

	response, err := client.RequestSession(callContext, connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:      request.clientID,
		ClientName:    request.clientName,
		AuthMethod:    desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE,
		QualityPreset: request.message.GetQualityPreset(),
		DisplayId:     strings.TrimSpace(request.message.GetDisplayId()),
		ChallengeId:   challenge.GetChallengeId(),
		CodeProof:     proofs.codeProof,
		PasswordProof: proofs.passwordProof,
	}))

	if err != nil {
		if ctx.Err() != nil {
			return nil, proofs.method, ctx.Err()
		}

		var certificateError *DirectCertificateError

		if errors.As(err, &certificateError) {
			return nil, proofs.method, err
		}

		// 被控端拒绝所选显示器等参数时原样返回参数错误，界面据此提示重新选择
		if connect.CodeOf(err) == connect.CodeInvalidArgument {
			return nil, proofs.method, connect.NewError(connect.CodeInvalidArgument, err)
		}

		return nil, proofs.method, mapCodeSessionError(err)
	}

	return response.Msg, proofs.method, nil
}

// createAuthChallenge 向被控端获取质询，对方不支持挑战-响应或版本不符时返回版本不兼容。
func (service *Service) createAuthChallenge(ctx context.Context, client desklinkv1connect.SessionServiceClient, clientID string) (*desklinkv1.CreateAuthChallengeResponse, error) {
	callContext, cancel := context.WithTimeout(ctx, service.remoteTimeout)
	defer cancel()

	response, err := client.CreateAuthChallenge(callContext, connect.NewRequest(&desklinkv1.CreateAuthChallengeRequest{
		ClientId:            clientID,
		AuthProtocolVersion: authproof.ProtocolVersion,
	}))

	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, mapChallengeError(err)
	}

	if response.Msg.GetAuthProtocolVersion() != authproof.ProtocolVersion {
		return nil, newIncompatibleVersionError(fmt.Errorf("对方的凭据协议版本为 %d", response.Msg.GetAuthProtocolVersion()))
	}

	return response.Msg, nil
}

// credentialProofs 是提交给被控端的校验值与推断的认证方式。
type credentialProofs struct {
	codeProof     []byte
	passwordProof []byte
	method        desklinkv1.AuthMethod
}

// buildCredentialProofs 按验证方式计算校验值：输入符合验证码格式且允许验证码时计算验证码校验值，允许固定密码时计算固定密码校验值。
func buildCredentialProofs(challenge *desklinkv1.CreateAuthChallengeResponse, credential string, clientID string, channelBinding string) (credentialProofs, error) {
	transcript := authproof.Transcript{
		ChallengeID:    challenge.GetChallengeId(),
		Nonce:          challenge.GetNonce(),
		HostDeviceCode: challenge.GetHostDeviceCode(),
		ClientID:       clientID,
		ChannelBinding: channelBinding,
	}
	mode := challenge.GetVerificationMode()
	isCodeAllowed := mode == desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE || mode == desklinkv1.VerificationMode_VERIFICATION_MODE_ANY
	isPasswordAllowed := mode == desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD || mode == desklinkv1.VerificationMode_VERIFICATION_MODE_ANY
	proofs := credentialProofs{}

	if !isCodeAllowed && !isPasswordAllowed {
		return proofs, newIncompatibleVersionError(fmt.Errorf("对方的验证方式取值 %d 无法识别", mode))
	}

	if normalized, isCode := authproof.NormalizeCode(credential); isCode && isCodeAllowed {
		proofs.codeProof = authproof.ComputeCodeProof(authproof.DigestCode(normalized), challenge.GetChallengeSalt(), transcript)
		proofs.method = desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE
	}

	if isPasswordAllowed {
		kdf := challenge.GetPasswordKdf()

		if kdf == nil {
			return proofs, newIncompatibleVersionError(errors.New("对方没有提供固定密码参数"))
		}

		passwordHash, err := authproof.DerivePasswordHash(credential, authproof.KDFParams{
			Salt:        kdf.GetSalt(),
			MemoryKiB:   kdf.GetMemoryKib(),
			Iterations:  kdf.GetIterations(),
			Parallelism: uint8(min(kdf.GetParallelism(), 255)),
			KeyLength:   kdf.GetKeyLength(),
		})

		if err != nil {
			return proofs, newIncompatibleVersionError(err)
		}

		proofs.passwordProof = authproof.ComputePasswordProof(passwordHash, challenge.GetChallengeSalt(), transcript)

		if proofs.method == desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED {
			proofs.method = desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD
		}
	}

	if len(proofs.codeProof) == 0 && len(proofs.passwordProof) == 0 {
		return proofs, newConnectFailureError(connect.CodeUnauthenticated, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED, "", errors.New(codeFormatMessage))
	}

	return proofs, nil
}
