// LocalTransferService 的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package localtransfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connection"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/filerecv"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

const (
	waitTimeout      = 2 * time.Second
	testDeviceID     = "device-1"
	testSessionID    = "session-1"
	testSessionToken = "token-1"
	testTransferID   = "transfer-1"
)

// fakeFileHandler 是假的被控端 FileService，记录收到的调用。
type fakeFileHandler struct {
	desklinkv1connect.UnimplementedFileServiceHandler

	mutex          sync.Mutex
	prepareTokens  []string
	prepareRequest *desklinkv1.PrepareUploadRequest
	prepareError   error
	uploadTokens   []string
	uploadInfo     *desklinkv1.FileInfo
	uploadChunks   [][]byte
	uploadError    error
	savedPath      string
	canceled       chan struct{}
	firstChunk     chan struct{}
}

func newFakeFileHandler() *fakeFileHandler {
	return &fakeFileHandler{
		savedPath:  "/receive/a.txt",
		canceled:   make(chan struct{}, 1),
		firstChunk: make(chan struct{}, 1),
	}
}

func (handler *fakeFileHandler) PrepareUpload(_ context.Context, request *connect.Request[desklinkv1.PrepareUploadRequest]) (*connect.Response[desklinkv1.PrepareUploadResponse], error) {
	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	handler.prepareTokens = append(handler.prepareTokens, request.Header().Get(remoteapi.SessionTokenHeader))
	handler.prepareRequest = request.Msg

	if handler.prepareError != nil {
		return nil, handler.prepareError
	}

	return connect.NewResponse(&desklinkv1.PrepareUploadResponse{TransferId: testTransferID}), nil
}

func (handler *fakeFileHandler) Upload(ctx context.Context, stream *connect.ClientStream[desklinkv1.UploadRequest]) (*connect.Response[desklinkv1.UploadResponse], error) {
	handler.mutex.Lock()
	handler.uploadTokens = append(handler.uploadTokens, stream.RequestHeader().Get(remoteapi.SessionTokenHeader))
	uploadError := handler.uploadError
	handler.mutex.Unlock()

	if !stream.Receive() {
		return nil, stream.Err()
	}

	handler.mutex.Lock()
	handler.uploadInfo = stream.Msg().GetFileInfo()
	handler.mutex.Unlock()

	if uploadError != nil {
		return nil, uploadError
	}

	for stream.Receive() {
		handler.mutex.Lock()
		handler.uploadChunks = append(handler.uploadChunks, stream.Msg().GetChunk())
		handler.mutex.Unlock()

		select {
		case handler.firstChunk <- struct{}{}:
		default:
		}
	}

	if err := stream.Err(); err != nil {
		select {
		case handler.canceled <- struct{}{}:
		default:
		}

		return nil, err
	}

	if ctx.Err() != nil {
		handler.canceled <- struct{}{}

		return nil, ctx.Err()
	}

	return connect.NewResponse(&desklinkv1.UploadResponse{SavedPath: handler.savedPath}), nil
}

// fakeSessions 实现 SessionSource。
type fakeSessions struct {
	sessions map[string]connection.ActiveSession
	client   desklinkv1connect.FileServiceClient

	mutex        sync.Mutex
	lastSessions []connection.ActiveSession
}

func (sessions *fakeSessions) GetActiveSession(deviceID string) (connection.ActiveSession, bool) {
	session, isFound := sessions.sessions[deviceID]

	return session, isFound
}

func (sessions *fakeSessions) NewFileClient(session connection.ActiveSession) desklinkv1connect.FileServiceClient {
	sessions.mutex.Lock()
	defer sessions.mutex.Unlock()

	sessions.lastSessions = append(sessions.lastSessions, session)

	return sessions.client
}

func (sessions *fakeSessions) getLastSessions() []connection.ActiveSession {
	sessions.mutex.Lock()
	defer sessions.mutex.Unlock()

	return append([]connection.ActiveSession(nil), sessions.lastSessions...)
}

// fakeClipboardHub 实现 ClipboardHub，阻塞到 ctx 取消。
type fakeClipboardHub struct {
	called chan struct{}
	err    error
}

func (hub *fakeClipboardHub) ServeLocal(ctx context.Context, _ func() (*desklinkv1.SyncClipboardRequest, error), _ func(*desklinkv1.SyncClipboardResponse) error) error {
	close(hub.called)

	if hub.err != nil {
		return hub.err
	}

	<-ctx.Done()

	return ctx.Err()
}

// memoryDirectoryStore 是内存实现的接收目录存储，不依赖进程身份与磁盘策略，落盘与策略由 filerecv 包测试覆盖。
type memoryDirectoryStore struct {
	mu   sync.Mutex
	path string
}

func (store *memoryDirectoryStore) Get() (string, error) {
	store.mu.Lock()
	defer store.mu.Unlock()

	return store.path, nil
}

func (store *memoryDirectoryStore) Set(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%q: %w", path, filerecv.ErrDirectoryNotAbsolute)
	}

	store.mu.Lock()
	defer store.mu.Unlock()

	store.path = filepath.Clean(path)

	return nil
}

// fixture 是一套装配好的本地传输服务、假对端与客户端。
type fixture struct {
	client    desklinkv1connect.LocalTransferServiceClient
	remote    *fakeFileHandler
	hub       *fakeClipboardHub
	directory *memoryDirectoryStore
	sessions  *fakeSessions
}

func newH2CServer(t *testing.T, handler http.Handler) (*httptest.Server, *http.Client) {
	t.Helper()

	serverProtocols := new(http.Protocols)
	serverProtocols.SetHTTP1(true)
	serverProtocols.SetUnencryptedHTTP2(true)

	server := httptest.NewUnstartedServer(handler)
	server.Config.Protocols = serverProtocols
	server.Start()
	t.Cleanup(server.Close)

	clientProtocols := new(http.Protocols)
	clientProtocols.SetUnencryptedHTTP2(true)

	return server, &http.Client{Transport: &http.Transport{Protocols: clientProtocols}}
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	remote := newFakeFileHandler()
	remoteMux := http.NewServeMux()
	remoteMux.Handle(desklinkv1connect.NewFileServiceHandler(remote))

	remoteServer, remoteClient := newH2CServer(t, remoteMux)
	sessions := &fakeSessions{
		sessions: map[string]connection.ActiveSession{
			testDeviceID: {
				DeviceID:     testDeviceID,
				PeerAddress:  netip.MustParseAddr("100.64.0.2"),
				SessionID:    testSessionID,
				SessionToken: testSessionToken,
			},
		},
		client: desklinkv1connect.NewFileServiceClient(remoteClient, remoteServer.URL),
	}
	hub := &fakeClipboardHub{called: make(chan struct{})}
	directory := &memoryDirectoryStore{}
	path, handler, err := NewHandler(Options{Sessions: sessions, Clipboard: hub, Directory: directory})

	require.NoError(t, err)

	localMux := http.NewServeMux()
	localMux.Handle(path, handler)

	localServer, localClient := newH2CServer(t, localMux)

	return &fixture{
		client:    desklinkv1connect.NewLocalTransferServiceClient(localClient, localServer.URL),
		remote:    remote,
		hub:       hub,
		directory: directory,
		sessions:  sessions,
	}
}

func header(deviceID string, relativePath string) *desklinkv1.UploadFileRequest {
	return &desklinkv1.UploadFileRequest{
		Payload: &desklinkv1.UploadFileRequest_Header{
			Header: &desklinkv1.UploadFileHeader{
				DeviceId: deviceID,
				FileInfo: &desklinkv1.FileInfo{RelativePath: relativePath, SizeBytes: 6, TransferId: testTransferID},
			},
		},
	}
}

func chunk(content string) *desklinkv1.UploadFileRequest {
	return &desklinkv1.UploadFileRequest{Payload: &desklinkv1.UploadFileRequest_Chunk{Chunk: []byte(content)}}
}

func TestNewHandlerRejectsMissingDependencies(t *testing.T) {
	_, _, err := NewHandler(Options{})

	require.ErrorIs(t, err, ErrInvalidOptions)
}

func TestPrepareFileUploadRequiresActiveSession(t *testing.T) {
	testFixture := newFixture(t)

	_, err := testFixture.client.PrepareFileUpload(context.Background(), connect.NewRequest(&desklinkv1.PrepareFileUploadRequest{DeviceId: "unknown", FileCount: 1}))

	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.Contains(t, err.Error(), "没有与该设备的会话")
}

func TestPrepareFileUploadForwardsWithSessionToken(t *testing.T) {
	testFixture := newFixture(t)

	response, err := testFixture.client.PrepareFileUpload(context.Background(), connect.NewRequest(&desklinkv1.PrepareFileUploadRequest{
		DeviceId:   testDeviceID,
		FileCount:  3,
		TotalBytes: 99,
	}))

	require.NoError(t, err)
	assert.Equal(t, testTransferID, response.Msg.GetTransferId())
	assert.Equal(t, []string{testSessionToken}, testFixture.remote.prepareTokens)
	assert.Equal(t, testSessionID, testFixture.remote.prepareRequest.GetSessionId())
	assert.Equal(t, uint32(3), testFixture.remote.prepareRequest.GetFileCount())
	assert.Equal(t, uint64(99), testFixture.remote.prepareRequest.GetTotalBytes())
}

func TestPrepareFileUploadPassesWholeSessionToClientFactory(t *testing.T) {
	testFixture := newFixture(t)
	session := testFixture.sessions.sessions[testDeviceID]
	session.PeerAddress = netip.MustParseAddr("192.168.1.8")
	session.PeerFingerprint = "AABBCCDD"
	testFixture.sessions.sessions[testDeviceID] = session

	_, err := testFixture.client.PrepareFileUpload(context.Background(), connect.NewRequest(&desklinkv1.PrepareFileUploadRequest{DeviceId: testDeviceID, FileCount: 1}))

	require.NoError(t, err)

	opened := testFixture.sessions.getLastSessions()

	require.NotEmpty(t, opened)
	assert.Equal(t, session, opened[0], "客户端工厂应收到包含地址与指纹的完整会话")
}

func TestPrepareFileUploadPassesThroughRemoteCode(t *testing.T) {
	codes := []connect.Code{connect.CodeResourceExhausted, connect.CodeInvalidArgument, connect.CodeFailedPrecondition, connect.CodeUnimplemented}

	for _, code := range codes {
		t.Run(code.String(), func(t *testing.T) {
			testFixture := newFixture(t)
			testFixture.remote.prepareError = connect.NewError(code, errors.New("远端拒绝"))

			_, err := testFixture.client.PrepareFileUpload(context.Background(), connect.NewRequest(&desklinkv1.PrepareFileUploadRequest{DeviceId: testDeviceID, FileCount: 1}))

			require.Error(t, err)
			assert.Equal(t, code, connect.CodeOf(err))
		})
	}
}

func TestPrepareFileUploadConvertsRemoteSessionEndedCode(t *testing.T) {
	codes := []connect.Code{connect.CodeUnauthenticated, connect.CodePermissionDenied}

	for _, code := range codes {
		t.Run(code.String(), func(t *testing.T) {
			testFixture := newFixture(t)
			testFixture.remote.prepareError = connect.NewError(code, errors.New("远端拒绝"))

			_, err := testFixture.client.PrepareFileUpload(context.Background(), connect.NewRequest(&desklinkv1.PrepareFileUploadRequest{DeviceId: testDeviceID, FileCount: 1}))

			require.Error(t, err)
			assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
			assert.Contains(t, err.Error(), "与对端的会话已结束或令牌失效")
		})
	}
}

func TestUploadFileConvertsRemoteSessionEndedCode(t *testing.T) {
	codes := []connect.Code{connect.CodeUnauthenticated, connect.CodePermissionDenied}

	for _, code := range codes {
		t.Run(code.String(), func(t *testing.T) {
			testFixture := newFixture(t)
			testFixture.remote.uploadError = connect.NewError(code, errors.New("远端拒绝"))
			stream := testFixture.client.UploadFile(context.Background())

			_ = stream.Send(header(testDeviceID, "a.txt"))
			_ = stream.Send(chunk("abc"))

			_, err := stream.CloseAndReceive()

			require.Error(t, err)
			assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
			assert.Contains(t, err.Error(), "与对端的会话已结束或令牌失效")
		})
	}
}

func TestUploadFileForwardsChunksAndReturnsSavedPath(t *testing.T) {
	testFixture := newFixture(t)
	stream := testFixture.client.UploadFile(context.Background())

	require.NoError(t, stream.Send(header(testDeviceID, "a.txt")))
	require.NoError(t, stream.Send(chunk("abc")))
	require.NoError(t, stream.Send(chunk("def")))

	response, err := stream.CloseAndReceive()

	require.NoError(t, err)
	assert.Equal(t, "/receive/a.txt", response.Msg.GetSavedPath())
	assert.Equal(t, []string{testSessionToken}, testFixture.remote.uploadTokens)
	assert.Equal(t, "a.txt", testFixture.remote.uploadInfo.GetRelativePath())
	assert.Equal(t, testTransferID, testFixture.remote.uploadInfo.GetTransferId())
	assert.Equal(t, [][]byte{[]byte("abc"), []byte("def")}, testFixture.remote.uploadChunks)
}

func TestUploadFileRejectsFirstMessageThatIsNotHeader(t *testing.T) {
	testFixture := newFixture(t)
	stream := testFixture.client.UploadFile(context.Background())

	_ = stream.Send(chunk("abc"))

	_, err := stream.CloseAndReceive()

	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestUploadFileRejectsEmptyStream(t *testing.T) {
	testFixture := newFixture(t)
	stream := testFixture.client.UploadFile(context.Background())

	_, err := stream.CloseAndReceive()

	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestUploadFileRequiresActiveSession(t *testing.T) {
	testFixture := newFixture(t)
	stream := testFixture.client.UploadFile(context.Background())

	_ = stream.Send(header("unknown", "a.txt"))

	_, err := stream.CloseAndReceive()

	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.Contains(t, err.Error(), "没有与该设备的会话")
}

func TestUploadFilePassesThroughRemoteCode(t *testing.T) {
	testFixture := newFixture(t)
	testFixture.remote.uploadError = connect.NewError(connect.CodeNotFound, errors.New("传输不存在"))
	stream := testFixture.client.UploadFile(context.Background())

	_ = stream.Send(header(testDeviceID, "a.txt"))
	_ = stream.Send(chunk("abc"))

	_, err := stream.CloseAndReceive()

	require.Error(t, err)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestUploadFileCancelsRemoteStreamWhenLocalCanceled(t *testing.T) {
	testFixture := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	stream := testFixture.client.UploadFile(ctx)

	require.NoError(t, stream.Send(header(testDeviceID, "a.txt")))
	require.NoError(t, stream.Send(chunk("abc")))

	select {
	case <-testFixture.remote.firstChunk:
	case <-time.After(waitTimeout):
		t.Fatal("对端没有收到首个分块")
	}

	cancel()

	select {
	case <-testFixture.remote.canceled:
	case <-time.After(waitTimeout):
		t.Fatal("本地取消后对端流没有被取消")
	}
}

func TestUploadFileCancelsRemoteStreamWhenInvalidChunkArrives(t *testing.T) {
	testFixture := newFixture(t)
	stream := testFixture.client.UploadFile(context.Background())

	require.NoError(t, stream.Send(header(testDeviceID, "a.txt")))
	require.NoError(t, stream.Send(chunk("abc")))

	select {
	case <-testFixture.remote.firstChunk:
	case <-time.After(waitTimeout):
		t.Fatal("对端没有收到首个分块")
	}

	require.NoError(t, stream.Send(header(testDeviceID, "b.txt")))

	_, err := stream.CloseAndReceive()

	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	select {
	case <-testFixture.remote.canceled:
	case <-time.After(waitTimeout):
		t.Fatal("本地流出错后对端流没有被取消")
	}
}

func TestSetReceiveDirectoryRejectsRelativeAndEmptyPath(t *testing.T) {
	testFixture := newFixture(t)

	for _, path := range []string{"", "relative/dir", "./dir"} {
		_, err := testFixture.client.SetReceiveDirectory(context.Background(), connect.NewRequest(&desklinkv1.SetReceiveDirectoryRequest{Path: path}))

		require.Error(t, err, path)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), path)
	}

	response, err := testFixture.client.GetReceiveDirectory(context.Background(), connect.NewRequest(&desklinkv1.GetReceiveDirectoryRequest{}))

	require.NoError(t, err)
	assert.Empty(t, response.Msg.GetPath())
}

// notAllowedDirectoryStore 是 Set 总是返回 ErrDirectoryNotAllowed 的接收目录存储。
type notAllowedDirectoryStore struct{}

func (notAllowedDirectoryStore) Get() (string, error) {
	return "", nil
}

func (notAllowedDirectoryStore) Set(path string) error {
	return fmt.Errorf("校验接收目录失败: %s: %w", path, filerecv.ErrDirectoryNotAllowed)
}

func TestSetReceiveDirectoryReturnsInvalidArgumentWhenNotAllowed(t *testing.T) {
	service := &Service{directory: notAllowedDirectoryStore{}}

	_, err := service.SetReceiveDirectory(context.Background(), connect.NewRequest(&desklinkv1.SetReceiveDirectoryRequest{Path: "/usr"}))

	require.Error(t, err)
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.ErrorIs(t, err, filerecv.ErrDirectoryNotAllowed)
}

func TestSetAndGetReceiveDirectory(t *testing.T) {
	testFixture := newFixture(t)
	target := filepath.Join(t.TempDir(), "incoming")

	_, err := testFixture.client.SetReceiveDirectory(context.Background(), connect.NewRequest(&desklinkv1.SetReceiveDirectoryRequest{Path: target}))

	require.NoError(t, err)

	response, err := testFixture.client.GetReceiveDirectory(context.Background(), connect.NewRequest(&desklinkv1.GetReceiveDirectoryRequest{}))

	require.NoError(t, err)
	assert.Equal(t, target, response.Msg.GetPath())

	stored, err := testFixture.directory.Get()

	require.NoError(t, err)
	assert.Equal(t, target, stored)
}

func TestReceiveDirectoryWithoutStoreReturnsFailedPrecondition(t *testing.T) {
	service := &Service{}

	_, getErr := service.GetReceiveDirectory(context.Background(), connect.NewRequest(&desklinkv1.GetReceiveDirectoryRequest{}))
	_, setErr := service.SetReceiveDirectory(context.Background(), connect.NewRequest(&desklinkv1.SetReceiveDirectoryRequest{Path: "/tmp/x"}))

	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(getErr))
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(setErr))
}

func TestSyncClipboardAttachesToHubUntilCanceled(t *testing.T) {
	testFixture := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	stream := testFixture.client.SyncClipboard(ctx)

	require.NoError(t, stream.Send(&desklinkv1.SyncClipboardRequest{ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, Content: []byte("x")}))

	select {
	case <-testFixture.hub.called:
	case <-time.After(waitTimeout):
		t.Fatal("没有挂到转发中枢")
	}

	cancel()

	_, err := stream.Receive()

	assert.Error(t, err)
	assert.NotErrorIs(t, err, io.EOF)
}

func TestSyncClipboardPassesThroughAbortedFromHub(t *testing.T) {
	testFixture := newFixture(t)
	testFixture.hub.err = connect.NewError(connect.CodeAborted, errors.New("被替换"))
	stream := testFixture.client.SyncClipboard(context.Background())

	require.NoError(t, stream.Send(&desklinkv1.SyncClipboardRequest{ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, Content: []byte("x")}))

	_, err := stream.Receive()

	require.Error(t, err)
	assert.Equal(t, connect.CodeAborted, connect.CodeOf(err))
}
