// tailnet 接口依赖的外部能力接口与哨兵错误
// 创建日期：2026-12-04
// 修改日期：2026-12-08

// Package remoteapi 在被控端 tailnet 地址上提供 ConnectRPC 接口，并按 WhoIs 或会话令牌鉴权。
package remoteapi

import (
	"context"
	"errors"

	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// ErrCredentialRejected 表示临时码或固定密码不正确。
var ErrCredentialRejected = errors.New("连接码或密码不正确")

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
