// 读取本地接口发现文件并创建带令牌的客户端，令牌失效或连接被拒绝时重新读取并重试
// 创建日期：2026-12-06
// 修改日期：2026-12-12

package deskservice

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"sync"
	"syscall"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/clipboard"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/transfer"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// ErrServiceUnavailable 表示发现文件不存在或重试后仍连不上本机服务，消息直接显示给用户。
var ErrServiceUnavailable = errors.New("未连接到 DeskLink 后台服务，请确认服务已启动")

// NodeStateStream 是 WatchNodeState 的服务端流，真实实现为 connect.ServerStreamForClient。
type NodeStateStream interface {
	// Receive 阻塞到下一条消息，流结束或出错时返回 false。
	Receive() bool
	// Msg 返回最近一次 Receive 收到的消息。
	Msg() *desklinkv1.WatchNodeStateResponse
	// Err 返回流结束的原因，正常结束为 nil。
	Err() error
	// Close 关闭流。
	Close() error
}

// ActiveSessionStream 是 WatchActiveSession 的服务端流，真实实现为 connect.ServerStreamForClient。
type ActiveSessionStream interface {
	// Receive 阻塞到下一条消息，流结束或出错时返回 false。
	Receive() bool
	// Msg 返回最近一次 Receive 收到的消息。
	Msg() *desklinkv1.WatchActiveSessionResponse
	// Err 返回流结束的原因，正常结束为 nil。
	Err() error
	// Close 关闭流。
	Close() error
}

// ActiveSessionWatcher 是可订阅被控会话变化的客户端能力，LocalClient 的实现按需提供。
type ActiveSessionWatcher interface {
	WatchActiveSession(ctx context.Context, request *connect.Request[desklinkv1.WatchActiveSessionRequest]) (ActiveSessionStream, error)
}

// DiagnosticsExporter 是可导出诊断压缩包的客户端能力，LocalClient 的实现按需提供。
type DiagnosticsExporter interface {
	ExportDiagnostics(ctx context.Context, request *connect.Request[desklinkv1.ExportDiagnosticsRequest]) (*connect.Response[desklinkv1.ExportDiagnosticsResponse], error)
}

// LocalClient 是 LocalService 客户端，WatchNodeState 返回 NodeStateStream 以便测试替换。
type LocalClient interface {
	GetLocalStatus(ctx context.Context, request *connect.Request[desklinkv1.GetLocalStatusRequest]) (*connect.Response[desklinkv1.GetLocalStatusResponse], error)
	WatchNodeState(ctx context.Context, request *connect.Request[desklinkv1.WatchNodeStateRequest]) (NodeStateStream, error)
	Login(ctx context.Context, request *connect.Request[desklinkv1.LoginRequest]) (*connect.Response[desklinkv1.LoginResponse], error)
	Logout(ctx context.Context, request *connect.Request[desklinkv1.LogoutRequest]) (*connect.Response[desklinkv1.LogoutResponse], error)
	SetRemoteControlAllowed(ctx context.Context, request *connect.Request[desklinkv1.SetRemoteControlAllowedRequest]) (*connect.Response[desklinkv1.SetRemoteControlAllowedResponse], error)
	SetPrivacyModeEnabled(ctx context.Context, request *connect.Request[desklinkv1.SetPrivacyModeEnabledRequest]) (*connect.Response[desklinkv1.SetPrivacyModeEnabledResponse], error)
	EndActiveSession(ctx context.Context, request *connect.Request[desklinkv1.EndActiveSessionRequest]) (*connect.Response[desklinkv1.EndActiveSessionResponse], error)
	ListPeerLinks(ctx context.Context, request *connect.Request[desklinkv1.ListPeerLinksRequest]) (*connect.Response[desklinkv1.ListPeerLinksResponse], error)
}

// TransferClient 是 LocalTransferService 客户端，两个流式方法返回接口以便测试替换。
type TransferClient interface {
	SyncClipboard(ctx context.Context) (clipboard.LocalStream, error)
	PrepareFileUpload(ctx context.Context, request *connect.Request[desklinkv1.PrepareFileUploadRequest]) (*connect.Response[desklinkv1.PrepareFileUploadResponse], error)
	UploadFile(ctx context.Context) transfer.UploadStream
	GetReceiveDirectory(ctx context.Context, request *connect.Request[desklinkv1.GetReceiveDirectoryRequest]) (*connect.Response[desklinkv1.GetReceiveDirectoryResponse], error)
	SetReceiveDirectory(ctx context.Context, request *connect.Request[desklinkv1.SetReceiveDirectoryRequest]) (*connect.Response[desklinkv1.SetReceiveDirectoryResponse], error)
}

// Clients 是同一份发现信息创建出的服务客户端，Transfer 为空时文件传输与剪贴板同步不可用。
type Clients struct {
	Local      LocalClient
	Connection desklinkv1connect.ConnectionServiceClient
	Transfer   TransferClient
}

// localAdapter 把生成的 LocalServiceClient 适配为 LocalClient。
type localAdapter struct {
	desklinkv1connect.LocalServiceClient
}

// WatchNodeState 调用真实客户端并把服务端流作为 NodeStateStream 返回。
func (adapter localAdapter) WatchNodeState(ctx context.Context, request *connect.Request[desklinkv1.WatchNodeStateRequest]) (NodeStateStream, error) {
	stream, err := adapter.LocalServiceClient.WatchNodeState(ctx, request)

	if err != nil {
		return nil, err
	}

	return stream, nil
}

// WatchActiveSession 调用真实客户端并把服务端流作为 ActiveSessionStream 返回。
func (adapter localAdapter) WatchActiveSession(ctx context.Context, request *connect.Request[desklinkv1.WatchActiveSessionRequest]) (ActiveSessionStream, error) {
	stream, err := adapter.LocalServiceClient.WatchActiveSession(ctx, request)

	if err != nil {
		return nil, err
	}

	return stream, nil
}

// transferAdapter 把生成的 LocalTransferServiceClient 适配为 TransferClient。
type transferAdapter struct {
	desklinkv1connect.LocalTransferServiceClient
}

// uploadStreamAdapter 把 connect 的客户端流适配为 transfer.UploadStream。
type uploadStreamAdapter struct {
	stream *connect.ClientStreamForClient[desklinkv1.UploadFileRequest, desklinkv1.UploadFileResponse]
}

// SyncClipboard 创建双向流并作为 clipboard.LocalStream 返回。
func (adapter transferAdapter) SyncClipboard(ctx context.Context) (clipboard.LocalStream, error) {
	return adapter.LocalTransferServiceClient.SyncClipboard(ctx), nil
}

// UploadFile 创建客户端流并作为 transfer.UploadStream 返回。
func (adapter transferAdapter) UploadFile(ctx context.Context) transfer.UploadStream {
	return uploadStreamAdapter{stream: adapter.LocalTransferServiceClient.UploadFile(ctx)}
}

func (adapter uploadStreamAdapter) Send(request *desklinkv1.UploadFileRequest) error {
	return adapter.stream.Send(request)
}

func (adapter uploadStreamAdapter) CloseAndReceive() (*desklinkv1.UploadFileResponse, error) {
	response, err := adapter.stream.CloseAndReceive()

	if err != nil {
		return nil, err
	}

	return response.Msg, nil
}

// transferHTTPClient 是所有本地传输客户端共用的明文 HTTP/2 客户端，双向流需要 HTTP/2。
var transferHTTPClient = localapi.NewH2CHTTPClient()

// ReadDiscoveryFunc 读取本地接口发现信息。
type ReadDiscoveryFunc func() (localapi.Discovery, error)

// NewClientsFunc 按发现信息创建客户端。
type NewClientsFunc func(discovery localapi.Discovery) Clients

// clientProvider 缓存客户端，重新读取发现文件时整体替换。
type clientProvider struct {
	mutex         sync.Mutex
	readDiscovery ReadDiscoveryFunc
	newClients    NewClientsFunc
	current       *Clients
}

// readDefaultDiscovery 读取数据目录下的 local-api.json。
func readDefaultDiscovery() (localapi.Discovery, error) {
	dataDir, err := GetDataDir()

	if err != nil {
		return localapi.Discovery{}, err
	}

	return localapi.ReadDiscovery(filepath.Join(dataDir, localapi.DiscoveryFileName))
}

// newDefaultClients 用 localapi 的默认 HTTP 客户端创建真实客户端。
func newDefaultClients(discovery localapi.Discovery) Clients {
	return Clients{
		Local:      localAdapter{LocalServiceClient: localapi.NewClient(nil, discovery)},
		Connection: localapi.NewConnectionClient(nil, discovery),
		Transfer:   transferAdapter{LocalTransferServiceClient: localapi.NewTransferClient(transferHTTPClient, discovery)},
	}
}

// get 返回缓存的客户端，首次调用时读取发现文件，读取失败返回 ErrServiceUnavailable。
func (provider *clientProvider) get() (Clients, error) {
	provider.mutex.Lock()
	defer provider.mutex.Unlock()

	if provider.current != nil {
		return *provider.current, nil
	}

	return provider.loadLocked()
}

// reload 重新读取发现文件并替换缓存的客户端，读取失败返回 ErrServiceUnavailable。
func (provider *clientProvider) reload() (Clients, error) {
	provider.mutex.Lock()
	defer provider.mutex.Unlock()

	return provider.loadLocked()
}

// loadLocked 读取发现文件并创建客户端，调用方必须持有 mutex。
func (provider *clientProvider) loadLocked() (Clients, error) {
	discovery, err := provider.readDiscovery()

	if err != nil {
		provider.current = nil

		return Clients{}, ErrServiceUnavailable
	}

	clients := provider.newClients(discovery)
	provider.current = &clients

	return clients, nil
}

// isRetryable 判断错误是否表示令牌失效或拨号连不上服务，此时需要重新读取发现文件。
// 服务已响应的 Unavailable(如节点未启动)不重试；Windows 的 ECONNREFUSED 与 Errno 不等价，故以拨号失败判断。
func isRetryable(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, syscall.ECONNREFUSED) {
		return true
	}

	var opError *net.OpError

	if errors.As(err, &opError) && opError.Op == "dial" {
		return true
	}

	return connect.CodeOf(err) == connect.CodeUnauthenticated
}

// callWithRetry 用缓存的客户端调用一元方法，遇到可重试错误时重新读取发现文件再调用一次。
// 重试后仍是可重试错误时返回 ErrServiceUnavailable，其余错误原样返回。
func callWithRetry[Result any](provider *clientProvider, call func(clients Clients) (Result, error)) (Result, error) {
	var zero Result

	clients, err := provider.get()

	if err != nil {
		return zero, err
	}

	result, err := call(clients)

	if err == nil || !isRetryable(err) {
		return result, err
	}

	clients, err = provider.reload()

	if err != nil {
		return zero, err
	}

	result, err = call(clients)

	if err != nil && isRetryable(err) {
		return zero, ErrServiceUnavailable
	}

	return result, err
}
