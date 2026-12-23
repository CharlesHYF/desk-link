// tailnet 接口依赖的外部能力接口与哨兵错误
// 创建日期：2026-12-04
// 修改日期：2026-12-12

// Package remoteapi 在被控端 tailnet 地址上提供 ConnectRPC 接口，并按 WhoIs 或会话令牌鉴权。
package remoteapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// ErrCredentialRejected 表示临时验证码或固定密码不正确、已过期，或质询已失效。
var ErrCredentialRejected = errors.New("验证码或密码不正确")

// ErrCredentialLocked 表示来源因多次输错被锁定。
var ErrCredentialLocked = errors.New("尝试次数过多，已被锁定")

// ErrUploadInvalid 表示上传请求不合法，包括文件数量、路径与实收字节与声明不符。
var ErrUploadInvalid = errors.New("上传请求无效")

// ErrInsufficientSpace 表示接收目录所在磁盘剩余空间不足。
var ErrInsufficientSpace = errors.New("磁盘剩余空间不足")

// ErrReceiveDirectoryNotSet 表示被控端尚未设置文件接收目录。
var ErrReceiveDirectoryNotSet = errors.New("被控端尚未设置文件接收目录")

// ErrTransferNotFound 表示传输标识不存在、已过期或不属于当前会话。
var ErrTransferNotFound = errors.New("传输不存在或已过期")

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

// AuthChallenge 是一次挑战-响应的质询内容，由凭据校验器生成。
type AuthChallenge struct {
	ChallengeID    string
	Nonce          []byte
	Salt           []byte
	HostDeviceCode string
	Mode           desklinkv1.VerificationMode
	// PasswordKDF 只在验证方式允许固定密码且已设置固定密码时有值。
	PasswordKDF *authproof.KDFParams
	ExpiresIn   time.Duration
}

// CredentialRequest 是 RequestSession 中挑战-响应方式的校验输入。
type CredentialRequest struct {
	ChallengeID   string
	ClientID      string
	CodeProof     []byte
	PasswordProof []byte
	RemoteAddr    string
	// ChannelBinding 由处理器按入口注入：局域网入口为本机局域网证书指纹，tailnet 入口为空串。
	ChannelBinding string
}

// CredentialVerifier 生成质询并校验临时验证码与固定密码的挑战-响应，未接入时对应接口返回未实现。
// 实现返回 ErrCredentialRejected 或 ErrCredentialLocked 表示拒绝。
type CredentialVerifier interface {
	// GetDeviceCode 返回本机 9 位设备 ID。
	GetDeviceCode() string
	// CreateChallenge 为来源创建一次性质询，来源被锁定或质询过多时返回错误。
	CreateChallenge(remoteAddr string, clientID string) (AuthChallenge, error)
	// VerifyCredential 核验校验值，匹配后、等待本机确认前调用 checkConnectable，返回实际匹配的认证方式。
	VerifyCredential(ctx context.Context, request CredentialRequest, checkConnectable func() error) (desklinkv1.AuthMethod, error)
}

// PairingSubmitter 把 PIN 与客户端名提交给本机 Sunshine，未接入时返回未实现。
type PairingSubmitter interface {
	// RecordExistingPairings 在申请会话时记录 Sunshine 里已有的待配对请求，失败时不返回错误。
	RecordExistingPairings(ctx context.Context, sessionID string)
	SubmitPairingPin(ctx context.Context, sessionID string, pin string, clientName string, clientUniqueID string) error
}

// CertificateSource 提供本机 Sunshine 证书的指纹，未接入或读取失败时申请会话的响应不带指纹。
type CertificateSource interface {
	// GetCertificateFingerprint 返回证书 DER 的 SHA-256，小写十六进制且没有分隔符。
	GetCertificateFingerprint() (string, error)
}

// SunshinePortSource 提供本机 Sunshine 的实际基准端口，控制端按它在本机回环地址上监听同号端口。
type SunshinePortSource interface {
	// GetSunshineActualBase 返回运行中 Sunshine 的实际基准端口，没有运行时第二个返回值为 false。
	GetSunshineActualBase() (int, bool)
}

// SessionOperator 执行会话中的切换显示器与防窥操作，未接入时返回未实现。
type SessionOperator interface {
	SwitchDisplay(ctx context.Context, displayID string) error
	SetPrivacyMode(ctx context.Context, isEnabled bool) error
}

// FileReceiver 接收控制端上传的文件，由 filerecv.Receiver 实现，未接入时 FileService 返回未实现。
// 实现返回 ErrUploadInvalid、ErrInsufficientSpace、ErrReceiveDirectoryNotSet 或 ErrTransferNotFound 表示对应的拒绝原因。
type FileReceiver interface {
	// PrepareUpload 校验文件数量与磁盘剩余空间，通过后返回绑定到 sessionID 的 transfer_id。
	PrepareUpload(ctx context.Context, sessionID string, fileCount uint32, totalBytes uint64) (string, error)
	// ReceiveFile 接收一个文件并返回保存路径，nextChunk 读到流结束时返回 io.EOF。
	ReceiveFile(ctx context.Context, sessionID string, info *desklinkv1.FileInfo, nextChunk func() ([]byte, error)) (string, error)
}

// ClipboardRelay 在控制端剪贴板流与本机桌面端之间转发内容，ctx 取消时返回。
type ClipboardRelay interface {
	// ServeRemote 处理一个控制端的剪贴板流，receive 读到流结束时返回 io.EOF，send 向控制端发送内容。
	ServeRemote(ctx context.Context, receive func() (*desklinkv1.SyncRequest, error), send func(*desklinkv1.SyncResponse) error) error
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

// channelBindingContextKey 是上下文中通道绑定取值函数的键。
type channelBindingContextKey struct{}

// WithChannelBinding 返回在请求上下文里附带通道绑定取值函数的处理器，局域网入口用它注入本机证书指纹。
func WithChannelBinding(handler http.Handler, getBinding func() string) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx := context.WithValue(request.Context(), channelBindingContextKey{}, getBinding)

		handler.ServeHTTP(writer, request.WithContext(ctx))
	})
}

// getChannelBinding 读取请求入口的通道绑定，没有注入时为空串，即 tailnet 入口。
func getChannelBinding(ctx context.Context) string {
	getBinding, isFound := ctx.Value(channelBindingContextKey{}).(func() string)

	if !isFound || getBinding == nil {
		return ""
	}

	return getBinding()
}

// getRecording 读取上下文中的连接记录依赖，未附加时返回零值，即不记录。
func getRecording(ctx context.Context) RecordingOptions {
	options, _ := ctx.Value(recordingContextKey{}).(RecordingOptions)

	return options
}
