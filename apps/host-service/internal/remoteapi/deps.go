// tailnet 接口依赖的外部能力接口与哨兵错误
// 创建日期：2026-12-04
// 修改日期：2026-12-08

// Package remoteapi 在被控端 tailnet 地址上提供 ConnectRPC 接口，并按 WhoIs 或会话令牌鉴权。
package remoteapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// ErrCredentialRejected 表示临时码或固定密码不正确。
var ErrCredentialRejected = errors.New("连接码或密码不正确")

// ErrCredentialLocked 表示来源因多次输错被锁定。
var ErrCredentialLocked = errors.New("尝试次数过多，已被锁定")

// ErrConnectDenied 表示被控端本机用户拒绝了连接请求。
var ErrConnectDenied = errors.New("对方拒绝了连接请求")

// ErrConnectTimeout 表示被控端本机用户没有在限时内响应连接请求。
var ErrConnectTimeout = errors.New("对方没有响应")

// AccountVerifier 核验连接来源是否与本机同一个 Tailscale 账号，由 tailnet.Node 实现。
type AccountVerifier interface {
	VerifySameAccount(ctx context.Context, remoteAddr string) (tailnet.PeerIdentity, error)
}

// HostInfoSource 提供设备信息快照与变化通知，由 hostinfo.Provider 实现。
type HostInfoSource interface {
	GetHostInfo(ctx context.Context) (*desklinkv1.HostInfo, error)
	WatchChanges(ctx context.Context) <-chan struct{}
}

// RemoteControlSettings 读取被控开关，由 hostinfo.Provider 实现。
type RemoteControlSettings interface {
	IsRemoteControlAllowed() bool
}

// CredentialVerifier 校验临时码与固定密码，未接入时对应认证方式返回未实现。
// 实现返回 ErrCredentialRejected 或 ErrCredentialLocked 表示拒绝。
type CredentialVerifier interface {
	// VerifyCredential 在凭据匹配后、等待本机确认前调用 checkConnectable，其返回的错误原样返回给调用方。
	VerifyCredential(ctx context.Context, method desklinkv1.AuthMethod, credential string, remoteAddr string, checkConnectable func() error) error
	// CompleteConnection 在会话建立成功后调用，临时码连接据此更换临时码。
	CompleteConnection(method desklinkv1.AuthMethod) error
}

// PairingSubmitter 把 PIN 与客户端名提交给本机 Sunshine，未接入时返回未实现。
type PairingSubmitter interface {
	// RecordExistingPairings 在申请会话时记录 Sunshine 里已有的待配对请求，失败时不返回错误。
	RecordExistingPairings(ctx context.Context, sessionID string)
	SubmitPairingPin(ctx context.Context, sessionID string, pin string, clientName string) error
}

// CertificateSource 提供本机 Sunshine 证书的指纹，未接入或读取失败时申请会话的响应不带指纹。
type CertificateSource interface {
	// GetCertificateFingerprint 返回证书 DER 的 SHA-256，小写十六进制且没有分隔符。
	GetCertificateFingerprint() (string, error)
}

// SessionOperator 执行会话中的切换显示器与防窥操作，未接入时返回未实现。
type SessionOperator interface {
	SwitchDisplay(ctx context.Context, displayID string) error
	SetPrivacyMode(ctx context.Context, isEnabled bool) error
}

// PrimaryDisplaySwitcher 是 SessionOperator 的可选扩展，申请会话未指定显示器时用于切回主屏。
type PrimaryDisplaySwitcher interface {
	SwitchToPrimaryDisplay(ctx context.Context) error
}

// ConnectionRecorder 保存被控侧的连接记录，由 records.Store 实现，未接入时不记录。
type ConnectionRecorder interface {
	Append(record records.Record) (string, error)
	Finish(recordID string, endedAt time.Time, reason desklinkv1.ConnectionEndReason) error
}

// PeerLinkSource 返回最近一次的对端链路快照，用于判定连接记录的链路类型，由 tailnet.LinkMonitor 实现。
type PeerLinkSource interface {
	GetLinks() []tailnet.PeerLink
}

// RecordingOptions 是被控侧连接记录的依赖，经 WithRecording 附加到处理器的请求上下文。
type RecordingOptions struct {
	// Recorder 保存被控侧连接记录，为 nil 时不记录。
	Recorder ConnectionRecorder
	// Links 提供对端链路快照，为 nil 时 tailnet 来源的记录链路为未知。
	Links PeerLinkSource
	// IsLANEntry 为 true 表示该处理器挂在局域网接口上，连接记录的链路固定为局域网。
	IsLANEntry bool
}

// recordingContextKey 是上下文中连接记录依赖的键。
type recordingContextKey struct{}

// WithRecording 返回在每个请求的上下文里附带连接记录依赖的处理器，不改变 Dependencies 的字段。
func WithRecording(handler http.Handler, options RecordingOptions) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx := context.WithValue(request.Context(), recordingContextKey{}, options)

		handler.ServeHTTP(writer, request.WithContext(ctx))
	})
}

// getRecording 读取上下文中的连接记录依赖，未附加时返回零值，即不记录。
func getRecording(ctx context.Context) RecordingOptions {
	options, _ := ctx.Value(recordingContextKey{}).(RecordingOptions)

	return options
}
