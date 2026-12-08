// 本地接口发现文件、请求校验与客户端的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package localapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testToken 是测试用的访问令牌。
const testToken = "test-token-value"

// okHandler 是校验通过后到达的处理器。
var okHandler = http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
	writer.WriteHeader(http.StatusNoContent)
})

// newGuardRequest 构造一个默认合法的请求，各用例按需修改。
func newGuardRequest() *http.Request {
	request := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:50000/desklink.v1.LocalService/Login", nil)
	request.RemoteAddr = "127.0.0.1:41000"
	request.Header.Set("Authorization", "Bearer "+testToken)

	return request
}

func serveGuard(request *http.Request) int {
	recorder := httptest.NewRecorder()
	NewGuard(testToken, okHandler).ServeHTTP(recorder, request)

	return recorder.Code
}

func TestGenerateTokenIsRandomAndLongEnough(t *testing.T) {
	first, err := GenerateToken()
	require.NoError(t, err)
	second, err := GenerateToken()
	require.NoError(t, err)

	assert.Len(t, first, tokenByteLength*2)
	assert.NotEqual(t, first, second)
}

func TestWriteAndReadDiscoveryRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", DiscoveryFileName)

	require.NoError(t, WriteDiscovery(path, Discovery{Address: "127.0.0.1:50000", Token: testToken}))

	discovery, err := ReadDiscovery(path)
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:50000", discovery.Address)
	assert.Equal(t, testToken, discovery.Token)

	_, statErr := os.Stat(path + ".new")
	assert.True(t, os.IsNotExist(statErr), "不应遗留临时文件")
}

func TestWriteDiscoveryRestrictsFilePermission(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不使用 Unix 权限位")
	}

	path := filepath.Join(t.TempDir(), DiscoveryFileName)

	require.NoError(t, WriteDiscovery(path, Discovery{Address: "127.0.0.1:50000", Token: testToken}))

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestWriteDiscoveryWithAccessRejectsUnknownGroupWithoutLeavingFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不使用 Unix 属组")
	}

	path := filepath.Join(t.TempDir(), DiscoveryFileName)

	err := WriteDiscoveryWithAccess(path, Discovery{Address: "127.0.0.1:50000", Token: testToken}, DiscoveryAccess{GroupName: "no-such-group-desklink"})

	require.Error(t, err)

	_, statErr := os.Stat(path)
	assert.True(t, os.IsNotExist(statErr), "属组设置失败时不能留下发现文件")

	_, statErr = os.Stat(path + ".new")
	assert.True(t, os.IsNotExist(statErr), "属组设置失败时不能留下临时文件")
}

func TestWriteDiscoveryResetsLooseModeFromPreviousFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不使用 Unix 权限位")
	}

	path := filepath.Join(t.TempDir(), DiscoveryFileName)

	require.NoError(t, WriteDiscovery(path, Discovery{Address: "127.0.0.1:50000", Token: testToken}))
	require.NoError(t, os.Chmod(path, 0o666))
	require.NoError(t, WriteDiscovery(path, Discovery{Address: "127.0.0.1:50001", Token: "next-token"}))

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestWriteDiscoveryOverwritesPreviousToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), DiscoveryFileName)
	require.NoError(t, WriteDiscovery(path, Discovery{Address: "127.0.0.1:50000", Token: "old-token"}))

	require.NoError(t, WriteDiscovery(path, Discovery{Address: "127.0.0.1:50001", Token: "new-token"}))

	discovery, err := ReadDiscovery(path)
	require.NoError(t, err)
	assert.Equal(t, "new-token", discovery.Token)
}

func TestDiscoveryReadAndWriteSucceedWhileOtherSideIsBusy(t *testing.T) {
	path := filepath.Join(t.TempDir(), DiscoveryFileName)
	discovery := Discovery{Address: "127.0.0.1:44989", Token: testToken}
	require.NoError(t, WriteDiscovery(path, discovery))

	var isWriting atomic.Bool
	isWriting.Store(true)
	writeFailures := atomic.Int32{}
	writerDone := make(chan struct{})

	// Windows 上读取与改名覆盖同时发生时双方都可能被拒绝，并发读写用来复现这种冲突
	go func() {
		defer close(writerDone)

		for isWriting.Load() {
			if err := WriteDiscovery(path, discovery); err != nil {
				writeFailures.Add(1)
			}
		}
	}()

	for index := 0; index < 300; index++ {
		readDiscovery, err := ReadDiscovery(path)

		assert.NoError(t, err, "写入方替换文件时读取仍要成功")
		assert.Equal(t, discovery, readDiscovery)
	}

	isWriting.Store(false)
	<-writerDone

	assert.Zero(t, writeFailures.Load(), "读取方打开文件时写入仍要成功")
}

func TestDiscoveryRejectsIncompleteContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), DiscoveryFileName)

	assert.ErrorIs(t, WriteDiscovery(path, Discovery{Address: "127.0.0.1:50000"}), ErrInvalidDiscovery)
	assert.ErrorIs(t, WriteDiscovery(path, Discovery{Token: testToken}), ErrInvalidDiscovery)

	require.NoError(t, os.WriteFile(path, []byte("not json"), 0o600))
	_, err := ReadDiscovery(path)
	assert.ErrorIs(t, err, ErrInvalidDiscovery)

	require.NoError(t, os.WriteFile(path, []byte(`{"address":"127.0.0.1:1"}`), 0o600))
	_, err = ReadDiscovery(path)
	assert.ErrorIs(t, err, ErrInvalidDiscovery)

	_, err = ReadDiscovery(filepath.Join(t.TempDir(), "missing.json"))
	assert.Error(t, err)
}

func TestRemoveDiscoveryIgnoresMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), DiscoveryFileName)

	assert.NoError(t, RemoveDiscovery(path))

	require.NoError(t, WriteDiscovery(path, Discovery{Address: "127.0.0.1:50000", Token: testToken}))
	require.NoError(t, RemoveDiscovery(path))

	_, err := os.Stat(path)
	assert.True(t, os.IsNotExist(err))
}

func TestGuardAllowsValidRequest(t *testing.T) {
	assert.Equal(t, http.StatusNoContent, serveGuard(newGuardRequest()))
}

func TestGuardAllowsLocalhostAndIPv6Loopback(t *testing.T) {
	request := newGuardRequest()
	request.Host = "localhost:50000"
	assert.Equal(t, http.StatusNoContent, serveGuard(request))

	request = newGuardRequest()
	request.Host = "[::1]:50000"
	request.RemoteAddr = "[::1]:41000"
	assert.Equal(t, http.StatusNoContent, serveGuard(request))
}

func TestGuardRejectsNonLoopbackRemote(t *testing.T) {
	remotes := []string{"100.64.0.2:41000", "192.168.1.5:41000", "not-an-address"}

	for _, remote := range remotes {
		request := newGuardRequest()
		request.RemoteAddr = remote

		assert.Equal(t, http.StatusForbidden, serveGuard(request), remote)
	}
}

func TestGuardRejectsForeignHost(t *testing.T) {
	hosts := []string{"evil.example.com", "evil.example.com:50000", "192.168.1.5:50000"}

	for _, host := range hosts {
		request := newGuardRequest()
		request.Host = host

		assert.Equal(t, http.StatusForbidden, serveGuard(request), host)
	}
}

func TestGuardRejectsBrowserOrigin(t *testing.T) {
	request := newGuardRequest()
	request.Header.Set("Origin", "https://evil.example.com")

	assert.Equal(t, http.StatusForbidden, serveGuard(request))
}

func TestGuardRejectsMissingOrWrongToken(t *testing.T) {
	headers := []string{"", "Bearer ", "Bearer wrong", "Basic " + testToken, testToken, "Bearer " + testToken + "x"}

	for _, header := range headers {
		request := newGuardRequest()

		if header == "" {
			request.Header.Del("Authorization")
		} else {
			request.Header.Set("Authorization", header)
		}

		assert.Equal(t, http.StatusUnauthorized, serveGuard(request), header)
	}
}

func TestGuardRejectsEverythingWhenServerTokenIsEmpty(t *testing.T) {
	request := newGuardRequest()
	request.Header.Set("Authorization", "Bearer ")
	recorder := httptest.NewRecorder()

	NewGuard("", okHandler).ServeHTTP(recorder, request)

	assert.Equal(t, http.StatusUnauthorized, recorder.Code)
}

// statusService 是只实现 GetLocalStatus 的最小服务，用于端到端验证客户端令牌。
type statusService struct {
	desklinkv1connect.UnimplementedLocalServiceHandler
}

func (service statusService) GetLocalStatus(_ context.Context, _ *connect.Request[desklinkv1.GetLocalStatusRequest]) (*connect.Response[desklinkv1.GetLocalStatusResponse], error) {
	return connect.NewResponse(&desklinkv1.GetLocalStatusResponse{IsRemoteControlAllowed: true}), nil
}

func TestClientCarriesTokenToGuardedServer(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(statusService{}))
	server := httptest.NewServer(NewGuard(testToken, mux))
	t.Cleanup(server.Close)

	address := server.Listener.Addr().String()
	client := NewClient(nil, Discovery{Address: address, Token: testToken})

	response, err := client.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	require.NoError(t, err)
	assert.True(t, response.Msg.GetIsRemoteControlAllowed())

	wrongClient := NewClient(nil, Discovery{Address: address, Token: "wrong"})
	_, err = wrongClient.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestClientCarriesTokenOnStreamingCalls(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(statusService{}))
	server := httptest.NewServer(NewGuard(testToken, mux))
	t.Cleanup(server.Close)

	address := server.Listener.Addr().String()

	wrongClient := NewClient(nil, Discovery{Address: address, Token: "wrong"})
	stream, err := wrongClient.WatchNodeState(context.Background(), connect.NewRequest(&desklinkv1.WatchNodeStateRequest{}))
	require.NoError(t, err)
	assert.False(t, stream.Receive())
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(stream.Err()))

	client := NewClient(nil, Discovery{Address: address, Token: testToken})
	stream, err = client.WatchNodeState(context.Background(), connect.NewRequest(&desklinkv1.WatchNodeStateRequest{}))
	require.NoError(t, err)
	assert.False(t, stream.Receive())
	assert.Equal(t, connect.CodeUnimplemented, connect.CodeOf(stream.Err()))
}

// endConnectionService 是只实现 EndConnection 的最小服务，用于端到端验证连接客户端令牌。
type endConnectionService struct {
	desklinkv1connect.UnimplementedConnectionServiceHandler
}

func (service endConnectionService) EndConnection(_ context.Context, _ *connect.Request[desklinkv1.EndConnectionRequest]) (*connect.Response[desklinkv1.EndConnectionResponse], error) {
	return connect.NewResponse(&desklinkv1.EndConnectionResponse{}), nil
}

func TestConnectionClientCarriesTokenToGuardedServer(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewConnectionServiceHandler(endConnectionService{}))
	server := httptest.NewServer(NewGuard(testToken, mux))
	t.Cleanup(server.Close)

	address := server.Listener.Addr().String()
	client := NewConnectionClient(nil, Discovery{Address: address, Token: testToken})

	_, err := client.EndConnection(context.Background(), connect.NewRequest(&desklinkv1.EndConnectionRequest{DeviceId: "nOffice1CNTRL"}))
	require.NoError(t, err)

	wrongClient := NewConnectionClient(nil, Discovery{Address: address, Token: "wrong"})
	_, err = wrongClient.EndConnection(context.Background(), connect.NewRequest(&desklinkv1.EndConnectionRequest{DeviceId: "nOffice1CNTRL"}))
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	emptyTokenClient := NewConnectionClient(nil, Discovery{Address: address})
	_, err = emptyTokenClient.EndConnection(context.Background(), connect.NewRequest(&desklinkv1.EndConnectionRequest{DeviceId: "nOffice1CNTRL"}))
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestConnectionClientRawRequestWithoutTokenIsRejectedWith401(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewConnectionServiceHandler(endConnectionService{}))
	server := httptest.NewServer(NewGuard(testToken, mux))
	t.Cleanup(server.Close)

	request, err := http.NewRequest(http.MethodPost, server.URL+desklinkv1connect.ConnectionServiceEndConnectionProcedure, strings.NewReader("{}"))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })

	assert.Equal(t, http.StatusUnauthorized, response.StatusCode)
}

func TestConnectionClientKeepsCustomHTTPClient(t *testing.T) {
	var receivedAuthorization string

	handler := http.NewServeMux()
	handler.Handle(desklinkv1connect.NewConnectionServiceHandler(endConnectionService{}))
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		receivedAuthorization = request.Header.Get("Authorization")
		handler.ServeHTTP(writer, request)
	}))
	t.Cleanup(server.Close)

	client := NewConnectionClient(server.Client(), Discovery{Address: server.Listener.Addr().String(), Token: testToken})

	_, err := client.EndConnection(context.Background(), connect.NewRequest(&desklinkv1.EndConnectionRequest{DeviceId: "nOffice1CNTRL"}))

	require.NoError(t, err)
	assert.Equal(t, "Bearer "+testToken, receivedAuthorization)
}

// transferService 是 LocalTransferService 的测试实现，回显收到的剪贴板内容并记录请求头。
type transferService struct {
	desklinkv1connect.UnimplementedLocalTransferServiceHandler

	receivedAuthorization chan string
}

func (service transferService) SyncClipboard(_ context.Context, stream *connect.BidiStream[desklinkv1.SyncClipboardRequest, desklinkv1.SyncClipboardResponse]) error {
	service.receivedAuthorization <- stream.RequestHeader().Get("Authorization")

	for {
		request, err := stream.Receive()
		if err != nil {
			return nil
		}

		sendErr := stream.Send(&desklinkv1.SyncClipboardResponse{
			Payload: &desklinkv1.SyncClipboardResponse_Content{
				Content: &desklinkv1.ClipboardContent{
					ContentType: request.GetContentType(),
					Content:     request.GetContent(),
				},
			},
		})
		if sendErr != nil {
			return sendErr
		}
	}
}

func (service transferService) GetReceiveDirectory(_ context.Context, request *connect.Request[desklinkv1.GetReceiveDirectoryRequest]) (*connect.Response[desklinkv1.GetReceiveDirectoryResponse], error) {
	service.receivedAuthorization <- request.Header().Get("Authorization")

	return connect.NewResponse(&desklinkv1.GetReceiveDirectoryResponse{Path: "/data/receive"}), nil
}

// startTransferServer 启动开启明文 HTTP/2 且带访问令牌校验的 LocalTransferService 测试服务。
func startTransferServer(t *testing.T) (string, chan string) {
	t.Helper()

	receivedAuthorization := make(chan string, 4)
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalTransferServiceHandler(transferService{receivedAuthorization: receivedAuthorization}))

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	server := httptest.NewUnstartedServer(NewGuard(testToken, mux))
	server.Config.Protocols = protocols
	server.Start()
	t.Cleanup(server.Close)

	return server.Listener.Addr().String(), receivedAuthorization
}

func TestTransferClientCarriesTokenOnUnaryCall(t *testing.T) {
	address, receivedAuthorization := startTransferServer(t)
	client := NewTransferClient(nil, Discovery{Address: address, Token: testToken})

	response, err := client.GetReceiveDirectory(context.Background(), connect.NewRequest(&desklinkv1.GetReceiveDirectoryRequest{}))
	require.NoError(t, err)
	assert.Equal(t, "/data/receive", response.Msg.GetPath())
	assert.Equal(t, "Bearer "+testToken, <-receivedAuthorization)
}

func TestTransferClientRejectsWrongToken(t *testing.T) {
	address, _ := startTransferServer(t)
	client := NewTransferClient(nil, Discovery{Address: address, Token: "wrong"})

	_, err := client.GetReceiveDirectory(context.Background(), connect.NewRequest(&desklinkv1.GetReceiveDirectoryRequest{}))

	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestTransferClientSyncClipboardBidirectionalStreamOverH2C(t *testing.T) {
	address, receivedAuthorization := startTransferServer(t)
	client := NewTransferClient(NewH2CHTTPClient(), Discovery{Address: address, Token: testToken})

	stream := client.SyncClipboard(context.Background())

	for _, text := range []string{"第一条", "second"} {
		require.NoError(t, stream.Send(&desklinkv1.SyncClipboardRequest{
			ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT,
			Content:     []byte(text),
		}))

		response, err := stream.Receive()
		require.NoError(t, err)
		assert.Equal(t, text, string(response.GetContent().GetContent()))
	}

	assert.Equal(t, "Bearer "+testToken, <-receivedAuthorization)
	require.NoError(t, stream.CloseRequest())
	require.NoError(t, stream.CloseResponse())
}

func TestTransferClientSyncClipboardWrongTokenFailsStream(t *testing.T) {
	address, _ := startTransferServer(t)
	client := NewTransferClient(NewH2CHTTPClient(), Discovery{Address: address, Token: "wrong"})

	stream := client.SyncClipboard(context.Background())
	_ = stream.Send(&desklinkv1.SyncClipboardRequest{})

	_, err := stream.Receive()

	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}
