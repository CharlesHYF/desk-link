// 远端错误映射与默认 SessionService、ClipboardService、FileService 客户端的单元测试
// 创建日期：2026-12-05
// 修改日期：2026-12-08

package connection

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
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

// streamTestSessionToken 是剪贴板与文件直连测试使用的会话令牌。
const streamTestSessionToken = "stream-session-token-789"

// recordingStreamHandler 记录 ClipboardService 与 FileService 收到的请求次数与会话令牌。
type recordingStreamHandler struct {
	desklinkv1connect.UnimplementedClipboardServiceHandler
	desklinkv1connect.UnimplementedFileServiceHandler

	mutex           sync.Mutex
	clipboardTokens []string
	fileTokens      []string
}

// Sync 记录会话令牌，收到客户端第一条消息后回复一条空内容并结束流。
func (handler *recordingStreamHandler) Sync(_ context.Context, stream *connect.BidiStream[desklinkv1.SyncRequest, desklinkv1.SyncResponse]) error {
	handler.mutex.Lock()
	handler.clipboardTokens = append(handler.clipboardTokens, stream.RequestHeader().Get(remoteapi.SessionTokenHeader))
	handler.mutex.Unlock()

	if _, err := stream.Receive(); err != nil {
		return err
	}

	return stream.Send(&desklinkv1.SyncResponse{})
}

// PrepareUpload 记录会话令牌并返回固定的传输编号。
func (handler *recordingStreamHandler) PrepareUpload(_ context.Context, request *connect.Request[desklinkv1.PrepareUploadRequest]) (*connect.Response[desklinkv1.PrepareUploadResponse], error) {
	handler.mutex.Lock()
	handler.fileTokens = append(handler.fileTokens, request.Header().Get(remoteapi.SessionTokenHeader))
	handler.mutex.Unlock()

	return connect.NewResponse(&desklinkv1.PrepareUploadResponse{TransferId: "transfer-1"}), nil
}

// getRequestCount 返回被控端收到的剪贴板流与文件预检请求总数。
func (handler *recordingStreamHandler) getRequestCount() int {
	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	return len(handler.clipboardTokens) + len(handler.fileTokens)
}

// startTLSStreamServer 在回环随机端口启动挂载 ClipboardService 与 FileService 的 TLS 被控端，返回服务与当前连接数计数。
func startTLSStreamServer(t *testing.T, handler *recordingStreamHandler) (*httptest.Server, *atomic.Int64) {
	t.Helper()

	openConnections := &atomic.Int64{}
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewClipboardServiceHandler(handler))
	mux.Handle(desklinkv1connect.NewFileServiceHandler(handler))

	server := httptest.NewUnstartedServer(mux)
	server.EnableHTTP2 = true
	server.TLS = &tls.Config{Certificates: []tls.Certificate{newSelfSignedCertificate(t)}}
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			openConnections.Add(1)
		case http.StateClosed, http.StateHijacked:
			openConnections.Add(-1)
		}
	}
	server.StartTLS()
	t.Cleanup(server.Close)

	return server, openConnections
}

// newStreamDirectService 创建剪贴板与文件客户端走默认工厂的连接服务，端口指向测试被控端，返回服务与假 tailnet 拨号记录。
func newStreamDirectService(t *testing.T, port int) (*Service, *fakePeers) {
	t.Helper()

	peers := newFakePeers()
	newClipboardClient, newFileClient, closeIdle := newDefaultStreamClients(peers, port)
	service, err := NewService(Options{
		Peers:              peers,
		Loopback:           &fakeLoopback{recorder: &eventRecorder{}},
		NewClipboardClient: newClipboardClient,
		NewFileClient:      newFileClient,
	})

	require.NoError(t, err)

	t.Cleanup(func() {
		service.Close(context.Background())
		closeIdle()
	})

	return service, peers
}

// newDirectActiveSession 创建指向本机回环的直连会话，fingerprint 是用户核对过的指纹。
func newDirectActiveSession(fingerprint string) ActiveSession {
	return ActiveSession{
		DeviceID:        "127.0.0.1",
		PeerAddress:     netip.MustParseAddr("127.0.0.1"),
		SessionID:       "session-1",
		SessionToken:    streamTestSessionToken,
		PeerFingerprint: fingerprint,
	}
}

// callClipboardSync 经服务创建剪贴板客户端并发送一条消息，返回读取对端回复时的错误。
func callClipboardSync(service *Service, session ActiveSession) error {
	stream := service.NewClipboardClient(session).Sync(context.Background())
	stream.RequestHeader().Set(remoteapi.SessionTokenHeader, session.SessionToken)

	defer func() {
		_ = stream.CloseRequest()
		_ = stream.CloseResponse()
	}()

	if err := stream.Send(&desklinkv1.SyncRequest{Content: []byte("hello")}); err != nil {
		_, receiveErr := stream.Receive()

		if receiveErr != nil {
			return receiveErr
		}

		return err
	}

	_, err := stream.Receive()

	return err
}

// callFilePrepareUpload 经服务创建文件客户端并发起一次预检。
func callFilePrepareUpload(service *Service, session ActiveSession) error {
	request := connect.NewRequest(&desklinkv1.PrepareUploadRequest{FileCount: 1})
	setSessionToken(request, session.SessionToken)

	_, err := service.NewFileClient(session).PrepareUpload(context.Background(), request)

	return err
}

func TestMapRequestSessionErrorCoversEveryReason(t *testing.T) {
	testCases := []struct {
		name         string
		err          error
		expectedCode connect.Code
		reason       desklinkv1.ConnectFailureReason
		hasReason    bool
	}{
		{
			name:         "FailedPrecondition",
			err:          connect.NewError(connect.CodeFailedPrecondition, errors.New("x")),
			expectedCode: connect.CodeFailedPrecondition,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED,
			hasReason:    true,
		},
		{
			name:         "PermissionDenied",
			err:          connect.NewError(connect.CodePermissionDenied, errors.New("x")),
			expectedCode: connect.CodePermissionDenied,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH,
			hasReason:    true,
		},
		{
			name:         "Aborted 无详情",
			err:          connect.NewError(connect.CodeAborted, errors.New("x")),
			expectedCode: connect.CodeAborted,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY,
			hasReason:    true,
		},
		{
			name:         "Unavailable",
			err:          connect.NewError(connect.CodeUnavailable, errors.New("x")),
			expectedCode: connect.CodeUnavailable,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE,
			hasReason:    true,
		},
		{
			name:         "远端调用超时",
			err:          connect.NewError(connect.CodeDeadlineExceeded, context.DeadlineExceeded),
			expectedCode: connect.CodeUnavailable,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE,
			hasReason:    true,
		},
		{
			name:         "非 connect 网络错误",
			err:          fmt.Errorf("dial: %w", errors.New("connection refused")),
			expectedCode: connect.CodeUnavailable,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE,
			hasReason:    true,
		},
		{
			name:         "其余错误码",
			err:          connect.NewError(connect.CodeInvalidArgument, errors.New("x")),
			expectedCode: connect.CodeInternal,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			mapped := mapRequestSessionError(testCase.err)

			require.Equal(t, testCase.expectedCode, connect.CodeOf(mapped))

			failure := getConnectFailure(t, mapped)

			if !testCase.hasReason {
				require.Nil(t, failure)

				return
			}

			require.NotNil(t, failure)
			require.Equal(t, testCase.reason, failure.GetReason())
			require.Empty(t, failure.GetBusyClientName())
		})
	}
}

func TestMapRequestSessionErrorExtractsBusyClientName(t *testing.T) {
	remoteError := connect.NewError(connect.CodeAborted, errors.New("busy"))
	detail, err := connect.NewErrorDetail(&desklinkv1.SessionBusyDetail{ActiveClientName: "office-pc"})

	require.NoError(t, err)

	remoteError.AddDetail(detail)

	failure := getConnectFailure(t, mapRequestSessionError(remoteError))

	require.Equal(t, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, failure.GetReason())
	require.Equal(t, "office-pc", failure.GetBusyClientName())
}

func TestIsPairingTimeoutError(t *testing.T) {
	require.True(t, isPairingTimeoutError(connect.NewError(connect.CodeDeadlineExceeded, errors.New("x"))))
	require.True(t, isPairingTimeoutError(fmt.Errorf("wrap: %w", context.DeadlineExceeded)))
	require.False(t, isPairingTimeoutError(connect.NewError(connect.CodeUnavailable, errors.New("x"))))
	require.False(t, isPairingTimeoutError(errors.New("x")))
}

func TestDirectSessionClipboardAndFileReachPeerOverPinnedTLS(t *testing.T) {
	handler := &recordingStreamHandler{}
	server, _ := startTLSStreamServer(t, handler)
	service, peers := newStreamDirectService(t, parseServerPort(t, server))
	session := newDirectActiveSession(getServerFingerprint(server))

	require.NoError(t, callClipboardSync(service, session))
	require.NoError(t, callFilePrepareUpload(service, session))

	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	assert.Equal(t, []string{streamTestSessionToken}, handler.clipboardTokens, "被控端应收到剪贴板流的会话令牌")
	assert.Equal(t, []string{streamTestSessionToken}, handler.fileTokens, "被控端应收到文件预检的会话令牌")
	assert.Empty(t, peers.getDialRecord(), "非 tailnet 地址不应经 tailnet 拨号")
}

func TestDirectSessionClipboardAndFileRejectEmptyOrMismatchedFingerprint(t *testing.T) {
	testCases := []struct {
		name        string
		fingerprint string
		cause       error
	}{
		{name: "EmptyFingerprint", fingerprint: "", cause: ErrDirectCertificateUnverified},
		{name: "MismatchedFingerprint", fingerprint: strings.Repeat("AB", 32), cause: ErrDirectCertificateMismatch},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			handler := &recordingStreamHandler{}
			server, _ := startTLSStreamServer(t, handler)
			service, _ := newStreamDirectService(t, parseServerPort(t, server))
			session := newDirectActiveSession(testCase.fingerprint)

			clipboardErr := callClipboardSync(service, session)
			fileErr := callFilePrepareUpload(service, session)

			for _, err := range []error{clipboardErr, fileErr} {
				var certificateError *DirectCertificateError

				require.ErrorAs(t, err, &certificateError)
				assert.ErrorIs(t, err, testCase.cause)
				assert.Equal(t, getServerFingerprint(server), certificateError.Fingerprint)
			}

			assert.Zero(t, handler.getRequestCount(), "指纹校验失败时被控端不应收到请求")
		})
	}
}

func TestDirectClientPoolReusesClientByPeerAndNormalizedFingerprint(t *testing.T) {
	pool := newDirectClientPool()
	peer := netip.MustParseAddr("192.168.1.8")
	otherPeer := netip.MustParseAddr("192.168.1.9")
	fingerprint := strings.Repeat("AB", 32)

	first := pool.getClient(peer, fingerprint)

	assert.Same(t, first, pool.getClient(peer, strings.ToLower(fingerprint)), "同一对端与等价指纹应复用客户端")
	assert.NotSame(t, first, pool.getClient(peer, strings.Repeat("CD", 32)), "指纹不同不应复用")
	assert.NotSame(t, first, pool.getClient(otherPeer, fingerprint), "对端不同不应复用")

	pool.closeIdle()
}

func TestDefaultStreamClientsCloseIdleReleasesDirectConnections(t *testing.T) {
	server, openConnections := startTLSStreamServer(t, &recordingStreamHandler{})
	peers := newFakePeers()
	newClipboardClient, newFileClient, closeIdle := newDefaultStreamClients(peers, parseServerPort(t, server))
	_ = newClipboardClient
	session := newDirectActiveSession(getServerFingerprint(server))
	request := connect.NewRequest(&desklinkv1.PrepareUploadRequest{FileCount: 1})

	_, err := newFileClient(session.PeerAddress, session.PeerFingerprint).PrepareUpload(context.Background(), request)

	require.NoError(t, err)
	require.Equal(t, int64(1), openConnections.Load(), "调用后直连传输层应保留一条空闲连接")

	closeIdle()

	require.Eventually(t, func() bool {
		return openConnections.Load() == 0
	}, 3*time.Second, 10*time.Millisecond, "closeIdle 应释放直连传输层的空闲连接")
}

func TestDefaultStreamClientsKeepTailnetAddressOnPlainDial(t *testing.T) {
	peers := newFakePeers()
	peers.status = tailnet.NodeStatus{DeviceID: testLocalID, Hostname: testLocalName}
	newClipboardClient, newFileClient, closeIdle := newDefaultStreamClients(peers, 47980)

	defer closeIdle()

	_, err := newFileClient(testPeerAddress, strings.Repeat("AB", 32)).PrepareUpload(context.Background(), connect.NewRequest(&desklinkv1.PrepareUploadRequest{FileCount: 1}))

	require.Error(t, err)

	stream := newClipboardClient(testPeerAddress, "").Sync(context.Background())

	_ = stream.Send(nil)
	_, err = stream.Receive()

	require.Error(t, err)
	assert.Equal(t, []string{"tcp 100.64.0.2:47980", "tcp 100.64.0.2:47980"}, peers.getDialRecord()[:2], "tailnet 地址不论指纹都经 Peers.Dial 拨号")
}
