// 控制端直连非 tailnet 地址时传输加密与证书固定的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package connection

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

const (
	tlsTestPassword     = "SecretFixedPass123"
	tlsTestSessionToken = "session-token-secret-456"
)

// capturedConn 记录 TLS 之下读到的全部原始字节。
type capturedConn struct {
	net.Conn
	capture *wireCapture
}

// Read 读取数据并把原始字节追加到抓包缓冲。
func (conn *capturedConn) Read(buffer []byte) (int, error) {
	count, err := conn.Conn.Read(buffer)

	conn.capture.append(buffer[:count])

	return count, err
}

// wireCapture 是线程安全的抓包缓冲。
type wireCapture struct {
	mutex sync.Mutex
	bytes bytes.Buffer
}

// append 追加原始字节。
func (capture *wireCapture) append(content []byte) {
	capture.mutex.Lock()
	defer capture.mutex.Unlock()

	capture.bytes.Write(content)
}

// contains 判断抓到的字节里是否出现指定内容。
func (capture *wireCapture) contains(content string) bool {
	capture.mutex.Lock()
	defer capture.mutex.Unlock()

	return bytes.Contains(capture.bytes.Bytes(), []byte(content))
}

// capturedListener 包装监听器，让每个连接都被抓包。
type capturedListener struct {
	net.Listener
	capture *wireCapture
}

// Accept 接受连接并包装为抓包连接。
func (listener *capturedListener) Accept() (net.Conn, error) {
	conn, err := listener.Listener.Accept()

	if err != nil {
		return nil, err
	}

	return &capturedConn{Conn: conn, capture: listener.capture}, nil
}

// recordingSessionHandler 记录收到的凭据与会话令牌。
type recordingSessionHandler struct {
	desklinkv1connect.UnimplementedSessionServiceHandler

	mutex       sync.Mutex
	credentials []string
	tokens      []string
}

// RequestSession 记录凭据并返回固定令牌。
func (handler *recordingSessionHandler) RequestSession(_ context.Context, request *connect.Request[desklinkv1.RequestSessionRequest]) (*connect.Response[desklinkv1.RequestSessionResponse], error) {
	handler.mutex.Lock()
	handler.credentials = append(handler.credentials, request.Msg.GetCredential())
	handler.mutex.Unlock()

	return connect.NewResponse(&desklinkv1.RequestSessionResponse{
		SessionId:    "session-1",
		SessionToken: tlsTestSessionToken,
	}), nil
}

// Heartbeat 记录会话令牌。
func (handler *recordingSessionHandler) Heartbeat(_ context.Context, request *connect.Request[desklinkv1.HeartbeatRequest]) (*connect.Response[desklinkv1.HeartbeatResponse], error) {
	handler.mutex.Lock()
	handler.tokens = append(handler.tokens, request.Header().Get(remoteapi.SessionTokenHeader))
	handler.mutex.Unlock()

	return connect.NewResponse(&desklinkv1.HeartbeatResponse{}), nil
}

// startTLSSessionServer 在指定监听器上启动 TLS 会话服务，返回服务与抓包缓冲，address 为空时监听回环随机端口。
func startTLSSessionServer(t *testing.T, address string, handler *recordingSessionHandler) (*httptest.Server, *wireCapture) {
	t.Helper()

	if address == "" {
		address = "127.0.0.1:0"
	}

	inner, err := net.Listen("tcp", address)

	require.NoError(t, err)

	capture := &wireCapture{}
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewSessionServiceHandler(handler))
	server := httptest.NewUnstartedServer(mux)
	server.Listener = &capturedListener{Listener: inner, capture: capture}
	server.EnableHTTP2 = true
	server.TLS = &tls.Config{Certificates: []tls.Certificate{newSelfSignedCertificate(t)}}
	server.StartTLS()
	t.Cleanup(server.Close)

	return server, capture
}

// newSelfSignedCertificate 生成一张新的自签名证书，每次调用指纹都不同。
func newSelfSignedCertificate(t *testing.T) tls.Certificate {
	t.Helper()

	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	require.NoError(t, err)

	serialNumber, err := rand.Int(rand.Reader, big.NewInt(1<<62))

	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: serialNumber,
		Subject:      pkix.Name{CommonName: "desklink-test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	rawCertificate, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)

	require.NoError(t, err)

	return tls.Certificate{
		Certificate: [][]byte{rawCertificate},
		PrivateKey:  privateKey,
	}
}

// parseServerPort 返回测试服务的端口。
func parseServerPort(t *testing.T, server *httptest.Server) int {
	t.Helper()

	_, portText, err := net.SplitHostPort(server.Listener.Addr().String())

	require.NoError(t, err)

	port, err := strconv.Atoi(portText)

	require.NoError(t, err)

	return port
}

func TestDefaultSessionClientEncryptsDirectCredential(t *testing.T) {
	handler := &recordingSessionHandler{}
	server, capture := startTLSSessionServer(t, "", handler)
	newClient, closeIdle := newDefaultSessionClient(nil, parseServerPort(t, server))
	defer closeIdle()

	client := newClient(netip.MustParseAddr("127.0.0.1"))
	response, err := client.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD,
		Credential: tlsTestPassword,
	}))

	require.NoError(t, err)
	assert.Equal(t, tlsTestSessionToken, response.Msg.GetSessionToken())

	heartbeat := connect.NewRequest(&desklinkv1.HeartbeatRequest{SessionId: "session-1"})
	heartbeat.Header().Set(remoteapi.SessionTokenHeader, response.Msg.GetSessionToken())
	_, err = client.Heartbeat(context.Background(), heartbeat)

	require.NoError(t, err)

	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	assert.Equal(t, []string{tlsTestPassword}, handler.credentials, "被控端应收到明文凭据")
	assert.Equal(t, []string{tlsTestSessionToken}, handler.tokens, "被控端应收到会话令牌")
	assert.False(t, capture.contains(tlsTestPassword), "线路上不应出现固定密码明文")
	assert.False(t, capture.contains(tlsTestSessionToken), "线路上不应出现会话令牌明文")
}

func TestDefaultSessionClientRejectsChangedDirectCertificate(t *testing.T) {
	firstServer, _ := startTLSSessionServer(t, "", &recordingSessionHandler{})
	address := firstServer.Listener.Addr().String()
	newClient, closeIdle := newDefaultSessionClient(nil, parseServerPort(t, firstServer))
	defer closeIdle()

	client := newClient(netip.MustParseAddr("127.0.0.1"))
	_, err := client.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{Credential: tlsTestPassword}))

	require.NoError(t, err)

	firstServer.CloseClientConnections()
	firstServer.Close()

	secondHandler := &recordingSessionHandler{}
	startTLSSessionServer(t, address, secondHandler)

	_, err = newClient(netip.MustParseAddr("127.0.0.1")).RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{Credential: tlsTestPassword}))

	require.Error(t, err, "同一对端换了证书应拒绝连接")
	assert.ErrorIs(t, err, ErrDirectCertificateChanged)

	secondHandler.mutex.Lock()
	defer secondHandler.mutex.Unlock()

	assert.Empty(t, secondHandler.credentials, "证书不符时不应把凭据发给对端")
}

func TestDefaultSessionClientRefusesPlaintextServerOnDirectAddress(t *testing.T) {
	handler := &recordingSessionHandler{}
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewSessionServiceHandler(handler))
	server := httptest.NewServer(mux)
	defer server.Close()

	newClient, closeIdle := newDefaultSessionClient(nil, parseServerPort(t, server))
	defer closeIdle()

	_, err := newClient(netip.MustParseAddr("127.0.0.1")).RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{Credential: tlsTestPassword}))

	require.Error(t, err, "对端只提供明文接口时不应降级到明文发送凭据")

	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	assert.Empty(t, handler.credentials)
}

func TestDefaultSessionClientUsesTailnetDialerWithoutTLS(t *testing.T) {
	peers := &recordingDialPeers{}
	newClient, closeIdle := newDefaultSessionClient(peers, 47980)
	defer closeIdle()

	_, err := newClient(netip.MustParseAddr("100.64.0.9")).RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{Credential: "000000"}))

	require.Error(t, err)

	peers.mutex.Lock()
	defer peers.mutex.Unlock()

	assert.Equal(t, []string{"100.64.0.9:47980"}, peers.addresses, "tailnet 地址仍经 tailnet 拨号")
	assert.False(t, bytes.HasPrefix(peers.firstBytes, []byte{0x16, 0x03}), "tailnet 内部由 WireGuard 加密，不再叠加 TLS 握手")
}

// recordingDialPeers 是只记录拨号地址与首批字节的 PeerDirectory 假实现。
type recordingDialPeers struct {
	mutex      sync.Mutex
	addresses  []string
	firstBytes []byte
}

// FindPeer 不会被调用。
func (peers *recordingDialPeers) FindPeer(_ context.Context, _ string) (tailnet.PeerInfo, error) {
	return tailnet.PeerInfo{}, tailnet.ErrPeerNotFound
}

// GetStatus 不会被调用。
func (peers *recordingDialPeers) GetStatus(_ context.Context) (tailnet.NodeStatus, error) {
	return tailnet.NodeStatus{}, nil
}

// Dial 记录地址，读取对端写来的首批字节后关闭连接。
func (peers *recordingDialPeers) Dial(_ context.Context, _ string, address string) (net.Conn, error) {
	clientSide, serverSide := net.Pipe()

	peers.mutex.Lock()
	peers.addresses = append(peers.addresses, address)
	peers.mutex.Unlock()

	go func() {
		defer func() {
			_ = serverSide.Close()
		}()

		buffer := make([]byte, 16)
		count, _ := serverSide.Read(buffer)

		peers.mutex.Lock()
		peers.firstBytes = append(peers.firstBytes, buffer[:count]...)
		peers.mutex.Unlock()
	}()

	return clientSide, nil
}
