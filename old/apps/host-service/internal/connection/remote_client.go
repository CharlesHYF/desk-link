// 控制端访问被控端 SessionService、ClipboardService 与 FileService 的客户端构造及远端错误映射
// 创建日期：2026-12-05
// 修改日期：2026-12-12

package connection

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// remoteIdleConnTimeout 是复用的空闲连接保留时间。
const remoteIdleConnTimeout = 90 * time.Second

// ErrDirectCertificateUnverified 表示直连对端的证书指纹没有经用户核对，凭据尚未发出。
var ErrDirectCertificateUnverified = errors.New("尚未核对对方电脑的证书指纹，凭据没有发送")

// ErrDirectCertificateMismatch 表示直连对端出示的证书与用户核对过的指纹不一致，可能被中间人劫持。
var ErrDirectCertificateMismatch = errors.New("对方出示的证书与已核对的指纹不一致，可能被中间人劫持，凭据没有发送")

// DirectCertificateError 是直连对端证书校验失败的结果，携带对端实际出示的证书指纹供界面核对。
type DirectCertificateError struct {
	// Cause 取 ErrDirectCertificateUnverified 或 ErrDirectCertificateMismatch。
	Cause error
	// Fingerprint 是对端实际出示证书的 SHA-256 指纹，大写十六进制。
	Fingerprint string
}

// Error 返回失败文案。
func (certificateError *DirectCertificateError) Error() string {
	return certificateError.Cause.Error()
}

// Unwrap 返回失败类别，供 errors.Is 判断。
func (certificateError *DirectCertificateError) Unwrap() error {
	return certificateError.Cause
}

// normalizeFingerprint 去掉分隔符与空白并转为大写，便于比较用户核对过的指纹。
func normalizeFingerprint(fingerprint string) string {
	var builder strings.Builder

	for _, character := range fingerprint {
		if character == ':' || character == '-' || unicode.IsSpace(character) {
			continue
		}

		builder.WriteRune(unicode.ToUpper(character))
	}

	return builder.String()
}

// isValidFingerprint 判断规范化后的指纹是否为 SHA-256 的 64 位十六进制。
func isValidFingerprint(normalized string) bool {
	if len(normalized) != sha256.Size*2 {
		return false
	}

	_, err := hex.DecodeString(normalized)

	return err == nil
}

// newDirectHTTPClient 创建直连对端的 HTTPS 客户端，对端自签名证书不走系统信任链，只接受指纹等于 expectedFingerprint 的证书。
// expectedFingerprint 为空时握手一律失败并返回对端指纹，保证凭据在用户核对前不会发出。
func newDirectHTTPClient(directDialer *net.Dialer, expectedFingerprint string) (*http.Client, *http.Transport) {
	transport := &http.Transport{
		DialContext: directDialer.DialContext,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			// 被控端使用自签名证书，信任关系由 VerifyPeerCertificate 的指纹比对承担。
			InsecureSkipVerify: true,
			VerifyPeerCertificate: func(rawCertificates [][]byte, _ [][]*x509.Certificate) error {
				return verifyPeerFingerprint(rawCertificates, expectedFingerprint)
			},
		},
		ForceAttemptHTTP2: true,
		IdleConnTimeout:   remoteIdleConnTimeout,
	}

	return &http.Client{Transport: transport}, transport
}

// verifyPeerFingerprint 比对对端证书指纹与用户核对过的指纹，不一致或尚未核对时返回带实际指纹的 DirectCertificateError。
func verifyPeerFingerprint(rawCertificates [][]byte, expectedFingerprint string) error {
	if len(rawCertificates) == 0 {
		return &DirectCertificateError{Cause: ErrDirectCertificateUnverified}
	}

	sum := sha256.Sum256(rawCertificates[0])
	actualFingerprint := strings.ToUpper(hex.EncodeToString(sum[:]))

	if expectedFingerprint == "" {
		return &DirectCertificateError{Cause: ErrDirectCertificateUnverified, Fingerprint: actualFingerprint}
	}

	if subtle.ConstantTimeCompare([]byte(expectedFingerprint), []byte(actualFingerprint)) != 1 {
		return &DirectCertificateError{Cause: ErrDirectCertificateMismatch, Fingerprint: actualFingerprint}
	}

	return nil
}

// directClientKey 标识一个直连客户端，指纹不同的客户端互不复用连接。
type directClientKey struct {
	peer        netip.Addr
	fingerprint string
}

// directClientEntry 是缓存的直连 HTTP 客户端及其传输层。
type directClientEntry struct {
	httpClient *http.Client
	transport  *http.Transport
}

// directClientPool 缓存直连客户端，同一对端与指纹复用同一个 HTTPS 传输层。
type directClientPool struct {
	mutex   sync.Mutex
	dialer  *net.Dialer
	clients map[directClientKey]directClientEntry
}

// newDirectClientPool 创建空的直连客户端池。
func newDirectClientPool() *directClientPool {
	return &directClientPool{
		dialer:  &net.Dialer{},
		clients: make(map[directClientKey]directClientEntry),
	}
}

// getClient 返回只信任 fingerprint 的直连 HTTP 客户端，不存在时创建并缓存。
func (pool *directClientPool) getClient(peer netip.Addr, fingerprint string) *http.Client {
	key := directClientKey{peer: peer, fingerprint: normalizeFingerprint(fingerprint)}

	pool.mutex.Lock()
	defer pool.mutex.Unlock()

	entry, hasEntry := pool.clients[key]

	if !hasEntry {
		httpClient, transport := newDirectHTTPClient(pool.dialer, key.fingerprint)
		entry = directClientEntry{httpClient: httpClient, transport: transport}
		pool.clients[key] = entry
	}

	return entry.httpClient
}

// closeIdle 释放全部直连传输层的空闲连接。
func (pool *directClientPool) closeIdle() {
	pool.mutex.Lock()
	defer pool.mutex.Unlock()

	for _, entry := range pool.clients {
		entry.transport.CloseIdleConnections()
	}
}

// newDefaultSessionClient 创建访问对端 SessionService 的客户端工厂，并返回释放空闲连接的函数。
func newDefaultSessionClient(peers PeerDirectory, remotePort int) (func(peer netip.Addr, fingerprint string) desklinkv1connect.SessionServiceClient, func()) {
	newSessionClient, _, closeIdle := newDefaultRemoteClients(peers, remotePort)

	return newSessionClient, closeIdle
}

// newDefaultRemoteClients 创建会话与设备信息客户端工厂，两者共用同一个 tailnet 传输层，并返回释放空闲连接的函数。
// tailnet 地址经 peers.Dial 走明文 HTTP（链路已由 WireGuard 加密），会话客户端对其余地址走 HTTPS 且只信任指纹等于 fingerprint 的证书，设备信息客户端只走 tailnet。
func newDefaultRemoteClients(peers PeerDirectory, remotePort int) (func(peer netip.Addr, fingerprint string) desklinkv1connect.SessionServiceClient, func(peer netip.Addr) desklinkv1connect.HostInfoServiceClient, func()) {
	tailnetTransport := &http.Transport{
		DialContext: func(ctx context.Context, network string, address string) (net.Conn, error) {
			return peers.Dial(ctx, network, address)
		},
		IdleConnTimeout: remoteIdleConnTimeout,
	}
	tailnetClient := &http.Client{Transport: tailnetTransport}
	directPool := newDirectClientPool()
	remotePortText := strconv.Itoa(remotePort)

	newClient := func(peer netip.Addr, fingerprint string) desklinkv1connect.SessionServiceClient {
		address := net.JoinHostPort(peer.String(), remotePortText)

		if isTailnetAddress(address) {
			return desklinkv1connect.NewSessionServiceClient(tailnetClient, "http://"+address)
		}

		return desklinkv1connect.NewSessionServiceClient(directPool.getClient(peer, fingerprint), "https://"+address)
	}

	newHostInfoClient := func(peer netip.Addr) desklinkv1connect.HostInfoServiceClient {
		return desklinkv1connect.NewHostInfoServiceClient(tailnetClient, "http://"+net.JoinHostPort(peer.String(), remotePortText))
	}

	closeIdle := func() {
		tailnetTransport.CloseIdleConnections()
		directPool.closeIdle()
	}

	return newClient, newHostInfoClient, closeIdle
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

// newDefaultStreamClients 创建访问对端 ClipboardService 与 FileService 的客户端工厂，并返回释放空闲连接的函数。
// tailnet 地址经 peers.Dial 走明文 HTTP/2，其余地址走 HTTPS 且只信任指纹等于 fingerprint 的证书，规则与会话客户端一致。
func newDefaultStreamClients(peers PeerDirectory, remotePort int) (func(peer netip.Addr, fingerprint string) desklinkv1connect.ClipboardServiceClient, func(peer netip.Addr, fingerprint string) desklinkv1connect.FileServiceClient, func()) {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)

	tailnetTransport := &http.Transport{
		DialContext: func(ctx context.Context, network string, address string) (net.Conn, error) {
			return peers.Dial(ctx, network, address)
		},
		Protocols:       protocols,
		IdleConnTimeout: remoteIdleConnTimeout,
	}
	tailnetClient := &http.Client{Transport: tailnetTransport}
	directPool := newDirectClientPool()
	remotePortText := strconv.Itoa(remotePort)

	// pickTransport 按对端地址选择 tailnet 明文客户端或指纹固定的直连客户端，并返回对应的基础地址。
	pickTransport := func(peer netip.Addr, fingerprint string) (*http.Client, string) {
		address := net.JoinHostPort(peer.String(), remotePortText)

		if isTailnetAddress(address) {
			return tailnetClient, "http://" + address
		}

		return directPool.getClient(peer, fingerprint), "https://" + address
	}

	newClipboardClient := func(peer netip.Addr, fingerprint string) desklinkv1connect.ClipboardServiceClient {
		httpClient, baseURL := pickTransport(peer, fingerprint)

		return desklinkv1connect.NewClipboardServiceClient(httpClient, baseURL, connect.WithReadMaxBytes(transferlimit.ClipboardReadMaxBytes))
	}
	newFileClient := func(peer netip.Addr, fingerprint string) desklinkv1connect.FileServiceClient {
		httpClient, baseURL := pickTransport(peer, fingerprint)

		return desklinkv1connect.NewFileServiceClient(httpClient, baseURL, connect.WithReadMaxBytes(transferlimit.FileReadMaxBytes))
	}
	closeIdle := func() {
		tailnetTransport.CloseIdleConnections()
		directPool.closeIdle()
	}

	return newClipboardClient, newFileClient, closeIdle
}

// NewClipboardClient 按会话的对端地址与已核对指纹创建 ClipboardService 客户端，供剪贴板转发连接被控端。
func (service *Service) NewClipboardClient(session ActiveSession) desklinkv1connect.ClipboardServiceClient {
	return service.newClipboardClient(session.PeerAddress, session.PeerFingerprint)
}

// NewFileClient 按会话的对端地址与已核对指纹创建 FileService 客户端，供文件转发连接被控端。
func (service *Service) NewFileClient(session ActiveSession) desklinkv1connect.FileServiceClient {
	return service.newFileClient(session.PeerAddress, session.PeerFingerprint)
}

// mapCodeSessionError 把挑战-响应申请会话的失败映射为带原因的 connect 错误，凭据类失败保留被控端文案。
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
	case connect.CodeUnimplemented:
		return newIncompatibleVersionError(err)
	default:
		return connect.NewError(connect.CodeInternal, err)
	}
}

// mapChallengeError 把获取质询的失败映射为带原因的 connect 错误：对方没有该接口或拒绝协议版本时按版本不兼容。
func mapChallengeError(err error) error {
	var certificateError *DirectCertificateError

	if errors.As(err, &certificateError) {
		return err
	}

	var remoteError *connect.Error

	if errors.As(err, &remoteError) && (remoteError.Code() == connect.CodeUnimplemented || remoteError.Code() == connect.CodeInvalidArgument) {
		return newIncompatibleVersionError(err)
	}

	return mapCodeSessionError(err)
}

// newIncompatibleVersionError 创建对方 DeskLink 不支持挑战-响应的错误。
func newIncompatibleVersionError(cause error) error {
	return newConnectFailureError(connect.CodeFailedPrecondition, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_INCOMPATIBLE_VERSION, "", cause)
}
