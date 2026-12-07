// 控制端访问被控端 SessionService 的客户端构造与远端错误映射
// 创建日期：2026-12-05
// 修改日期：2026-12-07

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
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// remoteIdleConnTimeout 是经 tailnet 复用的空闲连接保留时间。
const remoteIdleConnTimeout = 90 * time.Second

// newDefaultSessionClient 创建经 peers.Dial 访问 http://<peer>:RemoteAPIPort 的客户端工厂，并返回释放空闲连接的函数。
func newDefaultSessionClient(peers PeerDirectory) (func(peer netip.Addr) desklinkv1connect.SessionServiceClient, func()) {
	directDialer := &net.Dialer{}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network string, address string) (net.Conn, error) {
			if isTailnetAddress(address) {
				return peers.Dial(ctx, network, address)
			}

			return directDialer.DialContext(ctx, network, address)
		},
		IdleConnTimeout: remoteIdleConnTimeout,
	}
	httpClient := &http.Client{Transport: transport}

	newClient := func(peer netip.Addr) desklinkv1connect.SessionServiceClient {
		baseURL := "http://" + net.JoinHostPort(peer.String(), strconv.Itoa(ports.RemoteAPIPort))

		return desklinkv1connect.NewSessionServiceClient(httpClient, baseURL)
	}

	return newClient, transport.CloseIdleConnections
}

// tailnetPrefixes 是 Tailscale 分配给设备的 IPv4 与 IPv6 地址段，落在其中的地址必须经 tailnet 拨号。
var tailnetPrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("fd7a:115c:a1e0::/48"),
}

// isTailnetAddress 判断 host:port 的主机部分是否为 tailnet 地址，无法解析时按 tailnet 地址处理以保持原有拨号方式。
func isTailnetAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)

	if err != nil {
		return true
	}

	parsed, err := netip.ParseAddr(host)

	if err != nil {
		return true
	}

	for _, prefix := range tailnetPrefixes {
		if prefix.Contains(parsed.Unmap()) {
			return true
		}
	}

	return false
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

// mapCodeSessionError 把用连接码直连时 RequestSession 的失败映射为带原因的 connect 错误，凭据类失败保留被控端文案。
func mapCodeSessionError(err error) error {
	var remoteError *connect.Error

	if !errors.As(err, &remoteError) {
		return newConnectFailureError(connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", err)
	}

	switch remoteError.Code() {
	case connect.CodeFailedPrecondition:
		return newConnectFailureError(connect.CodeFailedPrecondition, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED, "", err)
	case connect.CodeAborted:
		return newConnectFailureError(connect.CodeAborted, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, getBusyClientName(remoteError), err)
	case connect.CodeUnauthenticated, connect.CodeResourceExhausted, connect.CodePermissionDenied, connect.CodeDeadlineExceeded:
		return newConnectFailureError(remoteError.Code(), desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED, "", errors.New(remoteError.Message()))
	case connect.CodeUnavailable:
		return newConnectFailureError(connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", err)
	default:
		return connect.NewError(connect.CodeInternal, err)
	}
}
