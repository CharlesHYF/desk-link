// SessionService 的服务端实现，校验申请条件、签发会话令牌并转交会话内操作
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package remoteapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/pairing"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// pairingPinLength 是 Sunshine 要求的配对 PIN 位数。
const pairingPinLength = 4

// incompatibleVersionMessage 是旧版控制端提交明文凭据或协议版本不符时的文案。
const incompatibleVersionMessage = "双方 DeskLink 版本不兼容，请把本机 DeskLink 升级到最新版本后再连接"

// sessionService 实现 SessionService，可选依赖为 nil 时对应接口返回未实现。
type sessionService struct {
	sessions         *session.Manager
	settings         RemoteControlSettings
	credentials      CredentialVerifier
	pairing          PairingSubmitter
	certificate      CertificateSource
	sunshinePorts    SunshinePortSource
	logger           *slog.Logger
	operator         SessionOperator
	canAcceptSession func(context.Context) bool
}

// GetDeviceIdentity 返回本机设备 ID、凭据协议版本与被控开关，凭据校验器未接入时返回未实现。
func (service *sessionService) GetDeviceIdentity(_ context.Context, _ *connect.Request[desklinkv1.GetDeviceIdentityRequest]) (*connect.Response[desklinkv1.GetDeviceIdentityResponse], error) {
	if service.credentials == nil {
		return nil, newUnimplementedError("设备 ID")
	}

	return connect.NewResponse(&desklinkv1.GetDeviceIdentityResponse{
		DeviceCode:             service.credentials.GetDeviceCode(),
		AuthProtocolVersion:    authproof.ProtocolVersion,
		IsRemoteControlAllowed: service.settings.IsRemoteControlAllowed(),
	}), nil
}

// CreateAuthChallenge 为来源创建一次性质询，被控开关关闭、来源锁定或协议版本不符时拒绝。
func (service *sessionService) CreateAuthChallenge(ctx context.Context, request *connect.Request[desklinkv1.CreateAuthChallengeRequest]) (*connect.Response[desklinkv1.CreateAuthChallengeResponse], error) {
	if service.credentials == nil {
		return nil, newUnimplementedError("验证码与固定密码认证")
	}

	if request.Msg.GetAuthProtocolVersion() != authproof.ProtocolVersion {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New(incompatibleVersionMessage))
	}

	if !service.settings.IsRemoteControlAllowed() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("对方没有开启允许被远程控制"))
	}

	challenge, err := service.credentials.CreateChallenge(getCaller(ctx).RemoteAddr, request.Msg.GetClientId())

	if err != nil {
		return nil, convertCredentialError(err)
	}

	response := &desklinkv1.CreateAuthChallengeResponse{
		ChallengeId:         challenge.ChallengeID,
		Nonce:               challenge.Nonce,
		ChallengeSalt:       challenge.Salt,
		HostDeviceCode:      challenge.HostDeviceCode,
		VerificationMode:    challenge.Mode,
		AuthProtocolVersion: authproof.ProtocolVersion,
		ExpiresInSeconds:    uint32(challenge.ExpiresIn.Seconds()),
	}

	if challenge.PasswordKDF != nil {
		response.PasswordKdf = &desklinkv1.PasswordKdfParams{
			Salt:        challenge.PasswordKDF.Salt,
			MemoryKib:   challenge.PasswordKDF.MemoryKiB,
			Iterations:  challenge.PasswordKDF.Iterations,
			Parallelism: uint32(challenge.PasswordKDF.Parallelism),
			KeyLength:   challenge.PasswordKDF.KeyLength,
		}
	}

	return connect.NewResponse(response), nil
}

// RequestSession 校验申请并建立会话，每次有效申请无论成败都记录一条被控侧连接记录。
func (service *sessionService) RequestSession(ctx context.Context, request *connect.Request[desklinkv1.RequestSessionRequest]) (*connect.Response[desklinkv1.RequestSessionResponse], error) {
	startedAt := time.Now()
	response, opened, matchedMethod, err := service.openSession(ctx, request.Msg)

	service.recordAttempt(ctx, request.Msg, matchedMethod, startedAt, opened, err)

	if err != nil {
		return nil, err
	}

	return connect.NewResponse(response), nil
}

// openSession 执行申请会话的全部校验与建立步骤，成功时同时返回新会话；第三个返回值是凭据实际匹配的认证方式，没有匹配时为 UNSPECIFIED。
func (service *sessionService) openSession(ctx context.Context, message *desklinkv1.RequestSessionRequest) (*desklinkv1.RequestSessionResponse, *session.Session, desklinkv1.AuthMethod, error) {
	unspecified := desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED
	clientName := strings.TrimSpace(message.GetClientName())

	if clientName == "" {
		return nil, nil, unspecified, connect.NewError(connect.CodeInvalidArgument, errors.New("client_name 不能为空"))
	}

	matchedMethod, err := service.verifyRequester(ctx, message)

	if err != nil {
		return nil, nil, unspecified, err
	}

	response, opened, err := service.createSession(ctx, message, clientName)

	return response, opened, matchedMethod, err
}

// createSession 在申请人通过核验后预检可连接、切换显示器并创建会话。
func (service *sessionService) createSession(ctx context.Context, message *desklinkv1.RequestSessionRequest, clientName string) (*desklinkv1.RequestSessionResponse, *session.Session, error) {

	peerHost := parsePeerHost(getCaller(ctx).RemoteAddr)

	if err := service.checkConnectable(ctx, message.GetClientId(), peerHost); err != nil {
		return nil, nil, err
	}

	if err := service.applyRequestedDisplay(ctx, message.GetDisplayId()); err != nil {
		return nil, nil, err
	}

	if err := service.checkCaptureAvailability(ctx); err != nil {
		return nil, nil, err
	}

	opened, err := service.sessions.Open(message.GetClientId(), clientName, peerHost)

	if errors.Is(err, session.ErrSessionActive) {
		active, _ := service.sessions.GetActive()

		return nil, nil, newSessionBusyError(active.ClientName)
	}

	if err != nil {
		return nil, nil, connect.NewError(connect.CodeInternal, err)
	}

	if isCredentialMethod(message.GetAuthMethod()) {
		service.sessions.MarkPairingRevocable(opened.ID)
	}

	// 在返回响应前记录已有待配对请求，控制端收到响应后才会启动 Moonlight 配对。
	if service.pairing != nil {
		service.pairing.RecordExistingPairings(ctx, opened.ID)
	}

	return &desklinkv1.RequestSessionResponse{
		SessionId:              opened.ID,
		SessionToken:           opened.Token,
		SunshineBasePort:       ports.StandardBase,
		CertificateFingerprint: service.getCertificateFingerprint(),
		SunshineActualBasePort: service.getSunshineActualBase(),
	}, &opened, nil
}

// getSunshineActualBase 读取本机 Sunshine 实际基准端口，未接入或没有运行时返回 0。
func (service *sessionService) getSunshineActualBase() uint32 {
	if service.sunshinePorts == nil {
		return 0
	}

	base, isRunning := service.sunshinePorts.GetSunshineActualBase()

	if !isRunning {
		return 0
	}

	return uint32(base)
}

func (service *sessionService) SubmitPairingPin(ctx context.Context, request *connect.Request[desklinkv1.SubmitPairingPinRequest]) (*connect.Response[desklinkv1.SubmitPairingPinResponse], error) {
	message := request.Msg

	if err := requireOwnSession(ctx, message.GetSessionId()); err != nil {
		return nil, err
	}

	if !isValidPairingPin(message.GetPin()) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("pin 必须是 4 位数字"))
	}

	clientName := strings.TrimSpace(message.GetClientName())

	if clientName == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("client_name 不能为空"))
	}

	if service.pairing == nil {
		return nil, newUnimplementedError("自动配对")
	}

	// 连接码与固定密码会话结束时按会话客户端名取消配对，配对名必须与之一致，不采用请求里的名称。
	if info := getCaller(ctx); info.Session != nil && info.Session.IsPairingRevocable {
		clientName = info.Session.ClientName
	}

	if err := service.pairing.SubmitPairingPin(ctx, message.GetSessionId(), message.GetPin(), clientName, strings.TrimSpace(message.GetClientUniqueId())); err != nil {
		return nil, convertPairingError(err)
	}

	return connect.NewResponse(&desklinkv1.SubmitPairingPinResponse{}), nil
}

func (service *sessionService) SwitchDisplay(ctx context.Context, request *connect.Request[desklinkv1.SwitchDisplayRequest]) (*connect.Response[desklinkv1.SwitchDisplayResponse], error) {
	message := request.Msg

	if err := requireOwnSession(ctx, message.GetSessionId()); err != nil {
		return nil, err
	}

	if strings.TrimSpace(message.GetDisplayId()) == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("display_id 不能为空"))
	}

	if service.operator == nil {
		return nil, newUnimplementedError("切换显示器")
	}

	if err := service.operator.SwitchDisplay(ctx, message.GetDisplayId()); err != nil {
		return nil, convertDisplayError(err)
	}

	return connect.NewResponse(&desklinkv1.SwitchDisplayResponse{}), nil
}

func (service *sessionService) SetPrivacyMode(ctx context.Context, request *connect.Request[desklinkv1.SetPrivacyModeRequest]) (*connect.Response[desklinkv1.SetPrivacyModeResponse], error) {
	message := request.Msg

	if err := requireOwnSession(ctx, message.GetSessionId()); err != nil {
		return nil, err
	}

	if service.operator == nil {
		return nil, newUnimplementedError("防窥模式")
	}

	if err := service.operator.SetPrivacyMode(ctx, message.GetIsEnabled()); err != nil {
		if errors.Is(err, hostinfo.ErrPrivacyModeUnimplemented) {
			return nil, newUnimplementedError("防窥模式")
		}

		return nil, connect.NewError(connect.CodeUnavailable, fmt.Errorf("设置防窥模式失败: %w", err))
	}

	return connect.NewResponse(&desklinkv1.SetPrivacyModeResponse{}), nil
}

func (service *sessionService) EndSession(ctx context.Context, request *connect.Request[desklinkv1.EndSessionRequest]) (*connect.Response[desklinkv1.EndSessionResponse], error) {
	sessionID := request.Msg.GetSessionId()

	if err := requireOwnSession(ctx, sessionID); err != nil {
		return nil, err
	}

	if err := service.sessions.EndWithReason(sessionID, session.EndReasonControllerEnded); err != nil {
		return nil, connect.NewError(connect.CodeNotFound, err)
	}

	return connect.NewResponse(&desklinkv1.EndSessionResponse{}), nil
}

func (service *sessionService) Heartbeat(ctx context.Context, request *connect.Request[desklinkv1.HeartbeatRequest]) (*connect.Response[desklinkv1.HeartbeatResponse], error) {
	if err := requireOwnSession(ctx, request.Msg.GetSessionId()); err != nil {
		return nil, err
	}

	return connect.NewResponse(&desklinkv1.HeartbeatResponse{
		LeaseSeconds: uint32(service.sessions.GetLeaseDuration().Seconds()),
	}), nil
}

// recordAttempt 记录一次申请：成功的记录标记为进行中并登记到会话，失败的记录带失败结果。
// 缺少设备名或认证方式无效的申请不是有效的连接尝试，不记录；记录失败只写日志，不影响申请结果。
func (service *sessionService) recordAttempt(ctx context.Context, message *desklinkv1.RequestSessionRequest, matchedMethod desklinkv1.AuthMethod, startedAt time.Time, opened *session.Session, requestErr error) {
	recording := getRecording(ctx)

	if recording.Recorder == nil {
		return
	}

	clientName := strings.TrimSpace(message.GetClientName())
	method := records.ConvertMethod(resolveRecordMethod(message, matchedMethod))

	if clientName == "" || method == desklinkv1.ConnectionMethod_CONNECTION_METHOD_UNSPECIFIED {
		return
	}

	peerHost := parsePeerHost(getCaller(ctx).RemoteAddr)
	link, regionName := resolveLink(recording, peerHost)
	record := records.Record{
		StartedAtUnixMs: startedAt.UnixMilli(),
		Direction:       desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED,
		PeerName:        records.ResolvePeerName(clientName, peerHost),
		Method:          method,
		Link:            link,
		RegionName:      regionName,
		Result:          convertRequestResult(requestErr),
	}

	if requestErr == nil {
		record.StartedAtUnixMs = time.Now().UnixMilli()
		record.IsInProgress = true
	}

	recordID, err := recording.Recorder.Append(record)

	if err != nil {
		service.logger.Warn("保存连接记录失败", "error", err)
	}

	if requestErr != nil || opened == nil || recordID == "" {
		return
	}

	if service.sessions.MarkRecord(opened.ID, recordID) {
		return
	}

	// 会话在登记记录前已经结束时，结束处理函数找不到记录编号，这里补全记录。
	if err := recording.Recorder.Finish(recordID, time.Now(), desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_HOST_LOCAL_ENDED); err != nil {
		service.logger.Warn("补全连接记录失败", "error", err)
	}
}

// resolveRecordMethod 返回连接记录的认证方式：挑战-响应匹配成功取实际方式，失败时只带固定密码校验值按固定密码，其余按临时验证码。
func resolveRecordMethod(message *desklinkv1.RequestSessionRequest, matchedMethod desklinkv1.AuthMethod) desklinkv1.AuthMethod {
	if message.GetAuthMethod() != desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE {
		return message.GetAuthMethod()
	}

	if matchedMethod != desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED {
		return matchedMethod
	}

	if len(message.GetCodeProof()) == 0 && len(message.GetPasswordProof()) > 0 {
		return desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD
	}

	return desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE
}

// resolveLink 返回申请来源的链路：局域网入口固定为局域网，tailnet 入口按链路快照判定，没有快照时为未知。
func resolveLink(recording RecordingOptions, peerHost string) (desklinkv1.ConnectionLink, string) {
	if recording.IsLANEntry {
		return desklinkv1.ConnectionLink_CONNECTION_LINK_LAN, ""
	}

	if recording.Links == nil {
		return desklinkv1.ConnectionLink_CONNECTION_LINK_UNSPECIFIED, ""
	}

	return records.FindPeerLink(recording.Links.GetLinks(), peerHost)
}

// convertRequestResult 把申请错误转换为连接记录的结果：凭据错误为密码错误，本机拒绝与账号不一致为被拒绝，确认超时为超时，输错过多为被锁定，其余为对方不可用。
func convertRequestResult(requestErr error) desklinkv1.ConnectionResult {
	if requestErr == nil {
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS
	}

	switch connect.CodeOf(requestErr) {
	case connect.CodeUnauthenticated:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_WRONG_PASSWORD
	case connect.CodePermissionDenied:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_REJECTED
	case connect.CodeDeadlineExceeded:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_TIMEOUT
	case connect.CodeResourceExhausted:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_LOCKED
	default:
		return desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE
	}
}

// applyRequestedDisplay 在建立会话前应用申请的显示器，为空时切到主屏，没有接入会话操作时跳过。
func (service *sessionService) applyRequestedDisplay(ctx context.Context, displayID string) error {
	if service.operator == nil {
		return nil
	}

	if strings.TrimSpace(displayID) != "" {
		if err := service.operator.SwitchDisplay(ctx, displayID); err != nil {
			return convertRequestDisplayError(err)
		}

		return nil
	}

	primarySwitcher, isPrimarySwitcher := service.operator.(PrimaryDisplaySwitcher)

	if !isPrimarySwitcher {
		return nil
	}

	if err := primarySwitcher.SwitchToPrimaryDisplay(ctx); err != nil {
		return connect.NewError(connect.CodeUnavailable, fmt.Errorf("切换到主屏失败: %w", err))
	}

	return nil
}

// checkConnectable 检查被控开关与会话占用，凭据匹配后、弹出本机确认前先调用，避免确认后才发现无法连接。
func (service *sessionService) checkConnectable(ctx context.Context, clientID string, peerHost string) error {
	if !service.settings.IsRemoteControlAllowed() {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("对方没有开启允许被远程控制"))
	}

	if err := service.checkCaptureAvailability(ctx); err != nil {
		return err
	}

	if err := service.sessions.CheckOpenable(clientID, peerHost); err != nil {
		active, _ := service.sessions.GetActive()

		return newSessionBusyError(active.ClientName)
	}

	return nil
}

func (service *sessionService) checkCaptureAvailability(ctx context.Context) error {
	if service.canAcceptSession != nil && !service.canAcceptSession(ctx) {
		return connect.NewError(connect.CodeUnavailable, errors.New("被控端的屏幕采集与输入权限尚未就绪"))
	}

	return nil
}

// convertDisplayError 把切换显示器错误转换为 Connect 错误：显示器不存在为 NotFound，其余为 Unavailable。
func convertDisplayError(err error) error {
	wrapped := fmt.Errorf("切换显示器失败: %w", err)

	if errors.Is(err, hostinfo.ErrDisplayNotFound) {
		return connect.NewError(connect.CodeNotFound, wrapped)
	}

	return connect.NewError(connect.CodeUnavailable, wrapped)
}

// convertRequestDisplayError 把申请会话时的显示器错误转换为 Connect 错误：显示器不存在为 InvalidArgument，其余为 Unavailable。
func convertRequestDisplayError(err error) error {
	wrapped := fmt.Errorf("切换显示器失败: %w", err)

	if errors.Is(err, hostinfo.ErrDisplayNotFound) {
		return connect.NewError(connect.CodeInvalidArgument, wrapped)
	}

	return connect.NewError(connect.CodeUnavailable, wrapped)
}

// isCredentialMethod 判断认证方式是否为验证码或固定密码，这类会话结束时取消新增的配对。
func isCredentialMethod(method desklinkv1.AuthMethod) bool {
	return method == desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE || method == desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD ||
		method == desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE
}

// getCertificateFingerprint 返回 Sunshine 证书指纹，未接入或读取失败时返回空串并记录日志。
func (service *sessionService) getCertificateFingerprint() string {
	if service.certificate == nil {
		return ""
	}

	fingerprint, err := service.certificate.GetCertificateFingerprint()

	if err != nil {
		service.logger.Warn("读取 Sunshine 证书指纹失败", "error", err)

		return ""
	}

	return fingerprint
}

// newSessionBusyError 创建会话被占用的 Aborted 错误，并附带占用方名称详情。
func newSessionBusyError(activeClientName string) error {
	busyError := connect.NewError(connect.CodeAborted, fmt.Errorf("对方正在被 %s 控制", activeClientName))
	detail, err := connect.NewErrorDetail(&desklinkv1.SessionBusyDetail{ActiveClientName: activeClientName})

	if err == nil {
		busyError.AddDetail(detail)
	}

	return busyError
}

// convertPairingError 把配对提交错误转换为 Connect 错误：超时为 DeadlineExceeded，参数不合法为 InvalidArgument，其余为 Unavailable。
func convertPairingError(err error) error {
	wrapped := fmt.Errorf("提交配对 PIN 失败: %w", err)

	switch {
	case errors.Is(err, pairing.ErrPairingTimeout):
		return connect.NewError(connect.CodeDeadlineExceeded, wrapped)
	case errors.Is(err, pairing.ErrInvalidPairingRequest):
		return connect.NewError(connect.CodeInvalidArgument, wrapped)
	default:
		return connect.NewError(connect.CodeUnavailable, wrapped)
	}
}

// parsePeerHost 从 host:port 形式的来源地址取出主机部分，无法解析时原样返回。
func parsePeerHost(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)

	if err != nil {
		return remoteAddr
	}

	return host
}

// verifyRequester 按认证方式核验申请人：同账号看 WhoIs 结果，挑战-响应交给凭据校验器，旧版明文凭据按版本不兼容拒绝；返回凭据实际匹配的认证方式。
func (service *sessionService) verifyRequester(ctx context.Context, message *desklinkv1.RequestSessionRequest) (desklinkv1.AuthMethod, error) {
	unspecified := desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED

	switch message.GetAuthMethod() {
	case desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT:
		if getCaller(ctx).IsSameAccount {
			return desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, nil
		}

		return unspecified, connect.NewError(connect.CodePermissionDenied, errors.New("连接来源不是同一 Tailscale 账号"))
	case desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD:
		return unspecified, connect.NewError(connect.CodePermissionDenied, errors.New(incompatibleVersionMessage))
	case desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE:
		return service.verifyCredential(ctx, message)
	default:
		return unspecified, connect.NewError(connect.CodeInvalidArgument, errors.New("auth_method 取值无效"))
	}
}

// verifyCredential 用凭据校验器核验挑战-响应，未接入时返回未实现。
func (service *sessionService) verifyCredential(ctx context.Context, message *desklinkv1.RequestSessionRequest) (desklinkv1.AuthMethod, error) {
	unspecified := desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED

	if service.credentials == nil {
		return unspecified, newUnimplementedError("验证码与固定密码认证")
	}

	caller := getCaller(ctx)
	peerHost := parsePeerHost(caller.RemoteAddr)

	checkConnectable := func() error {
		return service.checkConnectable(ctx, message.GetClientId(), peerHost)
	}

	matchedMethod, err := service.credentials.VerifyCredential(ctx, CredentialRequest{
		ChallengeID:    message.GetChallengeId(),
		ClientID:       message.GetClientId(),
		CodeProof:      message.GetCodeProof(),
		PasswordProof:  message.GetPasswordProof(),
		RemoteAddr:     caller.RemoteAddr,
		ChannelBinding: getChannelBinding(ctx),
	}, checkConnectable)

	if err != nil {
		return unspecified, convertCredentialError(err)
	}

	return matchedMethod, nil
}

// convertCredentialError 把凭据校验器的错误转换为 Connect 错误：锁定为 ResourceExhausted，凭据错误为 Unauthenticated，本机拒绝与超时分别为 PermissionDenied 与 DeadlineExceeded。
func convertCredentialError(err error) error {
	var connectErr *connect.Error

	switch {
	case errors.As(err, &connectErr):
		return connectErr
	case errors.Is(err, ErrCredentialLocked):
		return connect.NewError(connect.CodeResourceExhausted, err)
	case errors.Is(err, ErrCredentialRejected):
		return connect.NewError(connect.CodeUnauthenticated, err)
	case errors.Is(err, ErrConnectDenied):
		return connect.NewError(connect.CodePermissionDenied, err)
	case errors.Is(err, ErrConnectTimeout):
		return connect.NewError(connect.CodeDeadlineExceeded, err)
	default:
		return connect.NewError(connect.CodeInternal, fmt.Errorf("校验凭据失败: %w", err))
	}
}

// requireOwnSession 要求请求体中的会话编号与令牌对应的会话一致。
func requireOwnSession(ctx context.Context, sessionID string) error {
	info := getCaller(ctx)

	if info.Session == nil || info.Session.ID != sessionID {
		return connect.NewError(connect.CodePermissionDenied, errors.New("会话编号与令牌不匹配"))
	}

	return nil
}

// isValidPairingPin 判断 PIN 是否为 4 位数字。
func isValidPairingPin(pin string) bool {
	if len(pin) != pairingPinLength {
		return false
	}

	for _, character := range pin {
		if character < '0' || character > '9' {
			return false
		}
	}

	return true
}

// newUnimplementedError 创建某项能力尚未接入的错误。
func newUnimplementedError(capability string) error {
	return connect.NewError(connect.CodeUnimplemented, fmt.Errorf("%s尚未实现", capability))
}
