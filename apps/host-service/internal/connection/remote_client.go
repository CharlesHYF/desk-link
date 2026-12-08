// 控制端访问被控端 SessionService、ClipboardService 与 FileService 的客户端构造及远端错误映射
// 创建日期：2026-12-05
// 修改日期：2026-12-08

package connection

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// remoteIdleConnTimeout 是经 tailnet 复用的空闲连接保留时间。
const remoteIdleConnTimeout = 90 * time.Second

// newDefaultSessionClient 创建经 peers.Dial 访问 http://<peer>:RemoteAPIPort 的客户端工厂，并返回释放空闲连接的函数。
func newDefaultSessionClient(peers PeerDirectory) (func(peer netip.Addr) desklinkv1connect.SessionServiceClient, func()) {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network string, address string) (net.Conn, error) {
			return peers.Dial(ctx, network, address)
		},
		IdleConnTimeout: remoteIdleConnTimeout,
	}
	httpClient := &http.Client{Transport: transport}

	newClient := func(peer netip.Addr) desklinkv1connect.SessionServiceClient {
		return desklinkv1connect.NewSessionServiceClient(httpClient, getRemoteBaseURL(peer))
	}

	return newClient, transport.CloseIdleConnections
}

// setSessionToken 把会话令牌写入请求头。
func setSessionToken[Message any](request *connect.Request[Message], sessionToken string) {
	request.Header().Set(remoteapi.SessionTokenHeader, sessionToken)
}

// newConnectFailureError 创建带 ConnectFailure 详情的 connect 错误。
func newConnectFailureError(code connect.Code, reason desklinkv1.ConnectFailureReason, busyClientName string, cause error) error {
	connectError := connect.NewError(code, cause)
	detail, err := connect.NewErrorDetail(&desklinkv1.ConnectFailure{
		Reason:         reason,
		BusyClientName: busyClientName,
	})

	if err != nil {
		return connectError
	}

	connectError.AddDetail(detail)

	return connectError
}

// mapRequestSessionError 把远端 RequestSession 的失败映射为带原因的 connect 错误。
func mapRequestSessionError(err error) error {
	var remoteError *connect.Error

	if !errors.As(err, &remoteError) {
		return newConnectFailureError(connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", err)
	}

	switch remoteError.Code() {
	case connect.CodeFailedPrecondition:
		return newConnectFailureError(connect.CodeFailedPrecondition, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED, "", err)
	case connect.CodePermissionDenied:
		return newConnectFailureError(connect.CodePermissionDenied, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH, "", err)
	case connect.CodeAborted:
		return newConnectFailureError(connect.CodeAborted, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, getBusyClientName(remoteError), err)
	case connect.CodeUnavailable, connect.CodeDeadlineExceeded:
		return newConnectFailureError(connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", err)
	default:
		return connect.NewError(connect.CodeInternal, err)
	}
}

// getBusyClientName 从远端错误详情取出占用被控端的控制端名称，没有详情时返回空串。
func getBusyClientName(remoteError *connect.Error) string {
	for _, detail := range remoteError.Details() {
		value, err := detail.Value()

		if err != nil {
			continue
		}

		busyDetail, isBusyDetail := value.(*desklinkv1.SessionBusyDetail)

		if isBusyDetail {
			return busyDetail.GetActiveClientName()
		}
	}

	return ""
}

// isPairingTimeoutError 判断提交配对 PIN 的失败是否为超时，远端返回 DeadlineExceeded 与本地超时都算。
func isPairingTimeoutError(err error) bool {
	return connect.CodeOf(err) == connect.CodeDeadlineExceeded || errors.Is(err, context.DeadlineExceeded)
}

// newDefaultStreamClients 创建经 peers.Dial 以明文 HTTP/2 访问对端的 ClipboardService 与 FileService 客户端工厂，并返回释放空闲连接的函数。
func newDefaultStreamClients(peers PeerDirectory) (func(peer netip.Addr) desklinkv1connect.ClipboardServiceClient, func(peer netip.Addr) desklinkv1connect.FileServiceClient, func()) {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)

	transport := &http.Transport{
		DialContext: func(ctx context.Context, network string, address string) (net.Conn, error) {
			return peers.Dial(ctx, network, address)
		},
		Protocols:       protocols,
		IdleConnTimeout: remoteIdleConnTimeout,
	}
	httpClient := &http.Client{Transport: transport}

	newClipboardClient := func(peer netip.Addr) desklinkv1connect.ClipboardServiceClient {
		return desklinkv1connect.NewClipboardServiceClient(httpClient, getRemoteBaseURL(peer), connect.WithReadMaxBytes(transferlimit.ClipboardReadMaxBytes))
	}
	newFileClient := func(peer netip.Addr) desklinkv1connect.FileServiceClient {
		return desklinkv1connect.NewFileServiceClient(httpClient, getRemoteBaseURL(peer), connect.WithReadMaxBytes(transferlimit.FileReadMaxBytes))
	}

	return newClipboardClient, newFileClient, transport.CloseIdleConnections
}

// getRemoteBaseURL 返回对端 tailnet 接口的明文 HTTP 地址。
func getRemoteBaseURL(peer netip.Addr) string {
	return "http://" + net.JoinHostPort(peer.String(), strconv.Itoa(ports.RemoteAPIPort))
}

// NewClipboardClient 按对端地址创建 ClipboardService 客户端，供剪贴板转发连接被控端。
func (service *Service) NewClipboardClient(peer netip.Addr) desklinkv1connect.ClipboardServiceClient {
	return service.newClipboardClient(peer)
}

// NewFileClient 按对端地址创建 FileService 客户端，供文件转发连接被控端。
func (service *Service) NewFileClient(peer netip.Addr) desklinkv1connect.FileServiceClient {
	return service.newFileClient(peer)
}
