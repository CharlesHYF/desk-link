// 控制端访问被控端 SessionService 的客户端构造与远端错误映射
// 创建日期：2026-12-05
// 修改日期：2026-12-07

package connection

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// remoteIdleConnTimeout 是复用的空闲连接保留时间。
const remoteIdleConnTimeout = 90 * time.Second

// ErrDirectCertificateChanged 表示直连对端出示的证书与本次运行里首次连接时不同，可能遭遇中间人。
var ErrDirectCertificateChanged = errors.New("对方证书与首次连接时不同，可能被中间人劫持，已拒绝发送凭据；确认网络可信后重启 DeskLink 再试")

// directPeerClient 是单个直连对端的 HTTP 客户端，首次握手时固定对端证书指纹。
type directPeerClient struct {
	httpClient *http.Client
	transport  *http.Transport

	mutex       sync.Mutex
	fingerprint [sha256.Size]byte
	isPinned    bool
}

// newDirectPeerClient 创建直连对端的 HTTPS 客户端，对端自签名证书不走系统信任链，改为首次使用时固定指纹。
func newDirectPeerClient(directDialer *net.Dialer) *directPeerClient {
	peerClient := &directPeerClient{}
	peerClient.transport = &http.Transport{
		DialContext: directDialer.DialContext,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			// 被控端使用自签名证书，信任关系由 verifyPinnedCertificate 的指纹固定承担。
			InsecureSkipVerify:    true,
			VerifyPeerCertificate: peerClient.verifyPinnedCertificate,
		},
		ForceAttemptHTTP2: true,
		IdleConnTimeout:   remoteIdleConnTimeout,
	}
	peerClient.httpClient = &http.Client{Transport: peerClient.transport}

	return peerClient
}

// verifyPinnedCertificate 首次握手记录对端证书指纹，之后的握手指纹不同时拒绝连接。
func (peerClient *directPeerClient) verifyPinnedCertificate(rawCertificates [][]byte, _ [][]*x509.Certificate) error {
	if len(rawCertificates) == 0 {
		return ErrDirectCertificateChanged
	}

	fingerprint := sha256.Sum256(rawCertificates[0])

	peerClient.mutex.Lock()
	defer peerClient.mutex.Unlock()

	if !peerClient.isPinned {
		peerClient.fingerprint = fingerprint
		peerClient.isPinned = true

		return nil
	}

	if peerClient.fingerprint != fingerprint {
		return ErrDirectCertificateChanged
	}

	return nil
}

// newDefaultSessionClient 创建访问对端 SessionService 的客户端工厂，并返回释放空闲连接的函数。
// tailnet 地址经 peers.Dial 走明文 HTTP（链路已由 WireGuard 加密），其余地址一律走 HTTPS 并固定对端证书。
func newDefaultSessionClient(peers PeerDirectory, remotePort int) (func(peer netip.Addr) desklinkv1connect.SessionServiceClient, func()) {
	directDialer := &net.Dialer{}
	tailnetTransport := &http.Transport{
		DialContext: func(ctx context.Context, network string, address string) (net.Conn, error) {
			return peers.Dial(ctx, network, address)
		},
		IdleConnTimeout: remoteIdleConnTimeout,
	}
	tailnetClient := &http.Client{Transport: tailnetTransport}

	var mutex sync.Mutex

	directClients := make(map[netip.Addr]*directPeerClient)
	remotePortText := strconv.Itoa(remotePort)

	newClient := func(peer netip.Addr) desklinkv1connect.SessionServiceClient {
		address := net.JoinHostPort(peer.String(), remotePortText)

		if isTailnetAddress(address) {
			return desklinkv1connect.NewSessionServiceClient(tailnetClient, "http://"+address)
		}

		mutex.Lock()
		defer mutex.Unlock()

		peerClient, hasClient := directClients[peer]

		if !hasClient {
			peerClient = newDirectPeerClient(directDialer)
			directClients[peer] = peerClient
		}

		return desklinkv1connect.NewSessionServiceClient(peerClient.httpClient, "https://"+address)
	}

	closeIdle := func() {
		tailnetTransport.CloseIdleConnections()

		mutex.Lock()
		defer mutex.Unlock()

		for _, peerClient := range directClients {
			peerClient.transport.CloseIdleConnections()
		}
	}

	return newClient, closeIdle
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
