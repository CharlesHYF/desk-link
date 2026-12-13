// 解析连接失败原因并生成界面显示的失败文案
// 创建日期：2026-12-05
// 修改日期：2026-12-13

package connector

import (
	"errors"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/moonlight"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// Reason 是连接失败的原因。
type Reason int

const (
	// ReasonUnknown 表示没有可识别的失败详情。
	ReasonUnknown Reason = iota
	// ReasonPeerOffline 表示对端设备不在线。
	ReasonPeerOffline
	// ReasonRemoteControlDisabled 表示对端没有开启允许被远程控制。
	ReasonRemoteControlDisabled
	// ReasonAccountMismatch 表示两台设备不属于同一个账号。
	ReasonAccountMismatch
	// ReasonPeerBusy 表示对端正在被其他设备控制。
	ReasonPeerBusy
	// ReasonPeerPermissionMissing 表示对端缺少屏幕录制或辅助功能权限。
	ReasonPeerPermissionMissing
	// ReasonPairingTimeout 表示自动配对没有在时限内完成。
	ReasonPairingTimeout
	// ReasonPairingFailed 表示 Moonlight 或被控端明确拒绝了配对。
	ReasonPairingFailed
	// ReasonMoonlightLaunchFailed 表示 Moonlight 进程无法启动。
	ReasonMoonlightLaunchFailed
	// ReasonCredentialRejected 表示验证码或固定密码错误、已过期、被锁定、被对方拒绝或确认超时。
	ReasonCredentialRejected
	// ReasonCertificateUnverified 表示直连对端的证书指纹与已核对的不一致，校验值没有发出。
	ReasonCertificateUnverified
	// ReasonStreamFailed 表示串流前预检没有通过，或 Moonlight 日志出现了会话失败标记。
	ReasonStreamFailed
	// ReasonDeviceNotFound 表示局域网与 tailnet 内都找不到该设备 ID，且本机没有连通过。
	ReasonDeviceNotFound
	// ReasonIncompatibleVersion 表示对方 DeskLink 版本过旧，不支持挑战-响应校验。
	ReasonIncompatibleVersion
)

// ConnectError 是连接失败的结构化结果，Message 可直接显示给用户。
type ConnectError struct {
	// Stage 是失败发生的步骤。
	Stage Stage
	// Reason 是失败原因。
	Reason Reason
	// Message 是界面显示的失败文案。
	Message string
	// PeerCertificateFingerprint 仅在 Reason 为 ReasonCertificateUnverified 时有值，是对端实际出示的证书指纹。
	PeerCertificateFingerprint string
	// Cause 是底层错误，只用于诊断，不显示给用户。
	Cause error
}

// Error 返回失败文案。
func (connectError *ConnectError) Error() string {
	return connectError.Message
}

// Unwrap 返回底层错误，供 errors.Is 与 errors.As 使用。
func (connectError *ConnectError) Unwrap() error {
	return connectError.Cause
}

// BuildFailureMessage 按失败原因生成文案，deviceName 为空时调用方应传入设备 ID，busyClientName 只在对端正被控制时使用。
func BuildFailureMessage(reason Reason, deviceName string, busyClientName string) string {
	switch reason {
	case ReasonPeerOffline:
		return deviceName + " 已离线"
	case ReasonRemoteControlDisabled:
		return deviceName + " 没有开启'允许被远程控制'"
	case ReasonAccountMismatch:
		return deviceName + " 不属于当前账号，请改用设备 ID 和验证码连接"
	case ReasonPeerBusy:
		if busyClientName == "" {
			return deviceName + " 正在被其他设备控制"
		}

		return deviceName + " 正在被 " + busyClientName + " 控制"
	case ReasonPeerPermissionMissing:
		return deviceName + " 尚未授予屏幕录制或辅助功能权限，请在那台电脑上打开 DeskLink 完成授权"
	case ReasonPairingTimeout:
		return "自动配对超时，请重试；多次失败可导出诊断信息"
	case ReasonPairingFailed:
		return "自动配对失败，请重试；多次失败可导出诊断信息"
	case ReasonMoonlightLaunchFailed:
		return "画面组件启动失败，请重新安装 DeskLink 或导出诊断信息"
	case ReasonCredentialRejected:
		return "验证码或密码未通过校验，请确认后重试"
	case ReasonCertificateUnverified:
		return "对方电脑的证书与上次连接时不同，请确认对方重装过 DeskLink 后再连接"
	case ReasonDeviceNotFound:
		return "设备 ID " + deviceName + " 不存在，请核对后重新输入；如果确认无误，请让对方打开 DeskLink 并与你连到同一局域网"
	case ReasonIncompatibleVersion:
		return "对方的 DeskLink 版本过旧，请让对方升级到最新版本后再连接"
	default:
		return deviceName + " 连接失败，请重试；多次失败可导出诊断信息"
	}
}

// parseConnectFailure 从 connect 错误详情里取出 ConnectFailure，没有时返回 nil。
func parseConnectFailure(err error) *desklinkv1.ConnectFailure {
	var connectErr *connect.Error

	if !errors.As(err, &connectErr) {
		return nil
	}

	for _, detail := range connectErr.Details() {
		message, valueErr := detail.Value()

		if valueErr != nil {
			continue
		}

		failure, isFailure := message.(*desklinkv1.ConnectFailure)

		if isFailure {
			return failure
		}
	}

	return nil
}

// getRemoteMessage 返回 connect 错误携带的被控端文案，没有时返回 fallbackMessage。
func getRemoteMessage(err error, fallbackMessage string) string {
	var connectErr *connect.Error

	if errors.As(err, &connectErr) && connectErr.Message() != "" {
		return connectErr.Message()
	}

	return fallbackMessage
}

// convertReason 把接口的失败原因转换为本包的 Reason。
func convertReason(reason desklinkv1.ConnectFailureReason) Reason {
	switch reason {
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE:
		return ReasonPeerOffline
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED:
		return ReasonRemoteControlDisabled
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH:
		return ReasonAccountMismatch
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY:
		return ReasonPeerBusy
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_PERMISSION_MISSING:
		return ReasonPeerPermissionMissing
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PAIRING_TIMEOUT:
		return ReasonPairingTimeout
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED:
		return ReasonCredentialRejected
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CERTIFICATE_UNVERIFIED:
		return ReasonCertificateUnverified
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_DEVICE_NOT_FOUND:
		return ReasonDeviceNotFound
	case desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_INCOMPATIBLE_VERSION:
		return ReasonIncompatibleVersion
	default:
		return ReasonUnknown
	}
}

// getReasonStage 返回失败原因对应的步骤，没有对应关系时返回 fallbackStage。
func getReasonStage(reason Reason, fallbackStage Stage) Stage {
	switch reason {
	case ReasonPeerOffline, ReasonDeviceNotFound:
		return StageCheckNetwork
	case ReasonRemoteControlDisabled, ReasonAccountMismatch, ReasonPeerBusy, ReasonPeerPermissionMissing, ReasonCredentialRejected, ReasonCertificateUnverified, ReasonIncompatibleVersion:
		return StageVerifyIdentity
	case ReasonPairingTimeout, ReasonPairingFailed:
		return StagePairing
	case ReasonMoonlightLaunchFailed, ReasonStreamFailed:
		return StageStartStream
	default:
		return fallbackStage
	}
}

// newConnectError 把某一步的错误组装为 ConnectError，失败原因无法识别时步骤取 fallbackStage。
func newConnectError(fallbackStage Stage, deviceName string, cause error) *ConnectError {
	var existing *ConnectError

	if errors.As(cause, &existing) {
		return existing
	}

	reason := ReasonUnknown
	busyClientName := ""
	peerFingerprint := ""

	failure := parseConnectFailure(cause)

	if failure != nil {
		reason = convertReason(failure.GetReason())
		busyClientName = failure.GetBusyClientName()
		peerFingerprint = failure.GetPeerCertificateFingerprint()
	}

	if errors.Is(cause, moonlight.ErrStreamLaunchFailed) {
		reason = ReasonMoonlightLaunchFailed
	}

	if errors.Is(cause, moonlight.ErrPairFailed) {
		reason = ReasonPairingFailed
	}

	if errors.Is(cause, errPairingDeadline) {
		reason = ReasonPairingTimeout
	}

	message := BuildFailureMessage(reason, deviceName, busyClientName)
	var streamFailure *moonlight.StreamFailure

	// 预检与日志监视的文案已说明具体原因，直接显示。
	if errors.As(cause, &streamFailure) {
		reason = ReasonStreamFailed
		message = streamFailure.Message
	}

	if reason == ReasonCredentialRejected || reason == ReasonCertificateUnverified {
		message = getRemoteMessage(cause, message)
	}

	return &ConnectError{
		Stage:                      getReasonStage(reason, fallbackStage),
		Reason:                     reason,
		Message:                    message,
		PeerCertificateFingerprint: peerFingerprint,
		Cause:                      cause,
	}
}
