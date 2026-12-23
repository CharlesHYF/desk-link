// 控制角色剪贴板控制器的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package clipboardsync

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connection"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

const (
	testDeviceID     = "device-1"
	testSessionID    = "session-1"
	testSessionToken = "token-1"
	testMinBackoff   = 10 * time.Millisecond
)

// fakeClipboardHandler 是假的被控端 ClipboardService，记录令牌与收到的内容。
type fakeClipboardHandler struct {
	desklinkv1connect.UnimplementedClipboardServiceHandler

	mutex        sync.Mutex
	tokens       []string
	failuresLeft int
	received     chan *desklinkv1.SyncRequest
	outgoing     chan *desklinkv1.SyncResponse
	ended        chan struct{}
}

func newFakeClipboardHandler() *fakeClipboardHandler {
	return &fakeClipboardHandler{
		received: make(chan *desklinkv1.SyncRequest, 16),
		outgoing: make(chan *desklinkv1.SyncResponse, 16),
		ended:    make(chan struct{}, 16),
	}
}

func (handler *fakeClipboardHandler) Sync(ctx context.Context, stream *connect.BidiStream[desklinkv1.SyncRequest, desklinkv1.SyncResponse]) error {
	handler.mutex.Lock()
	handler.tokens = append(handler.tokens, stream.RequestHeader().Get(remoteapi.SessionTokenHeader))
	isFailing := handler.failuresLeft > 0

	if isFailing {
		handler.failuresLeft--
	}

	handler.mutex.Unlock()

	if isFailing {
		return connect.NewError(connect.CodeUnavailable, assert.AnError)
	}

	readerDone := make(chan struct{})

	go func() {
		defer close(readerDone)

		for {
			request, err := stream.Receive()

			if err != nil {
				return
			}

			handler.received <- request
		}
	}()

	defer func() { handler.ended <- struct{}{} }()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-readerDone:
			return nil
		case response := <-handler.outgoing:
			if err := stream.Send(response); err != nil {
				return err
			}
		}
	}
}

func (handler *fakeClipboardHandler) getTokens() []string {
	handler.mutex.Lock()
	defer handler.mutex.Unlock()

	return append([]string(nil), handler.tokens...)
}

// fakeSessions 实现 SessionSource，事件由测试写入。
type fakeSessions struct {
	events chan connection.SessionEvent
	client desklinkv1connect.ClipboardServiceClient

	mutex        sync.Mutex
	lastSessions []connection.ActiveSession
}

func (sessions *fakeSessions) WatchSessions(ctx context.Context) <-chan connection.SessionEvent {
	out := make(chan connection.SessionEvent)

	go func() {
		defer close(out)

		for {
			select {
			case <-ctx.Done():
				return
			case event := <-sessions.events:
				select {
				case out <- event:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return out
}

func (sessions *fakeSessions) NewClipboardClient(session connection.ActiveSession) desklinkv1connect.ClipboardServiceClient {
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

// newControllerFixture 启动假被控端并创建控制器，返回处理器、会话源、中枢与控制器。
func newControllerFixture(t *testing.T, handler desklinkv1connect.ClipboardServiceHandler, wrap func(http.Handler) http.Handler) (*fakeSessions, *Hub, *Controller) {
	t.Helper()

	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewClipboardServiceHandler(handler))

	var root http.Handler = mux

	if wrap != nil {
		root = wrap(mux)
	}

	serverProtocols := new(http.Protocols)
	serverProtocols.SetHTTP1(true)
	serverProtocols.SetUnencryptedHTTP2(true)

	server := httptest.NewUnstartedServer(root)
	server.Config.Protocols = serverProtocols
	server.Start()
	t.Cleanup(server.Close)

	clientProtocols := new(http.Protocols)
	clientProtocols.SetUnencryptedHTTP2(true)

	httpClient := &http.Client{Transport: &http.Transport{Protocols: clientProtocols}}
	sessions := &fakeSessions{
		events: make(chan connection.SessionEvent, 8),
		client: desklinkv1connect.NewClipboardServiceClient(httpClient, server.URL),
	}
	hub := NewHub(nil)
	controller := NewController(ControllerOptions{
		Hub:        hub,
		Sessions:   sessions,
		MinBackoff: testMinBackoff,
		MaxBackoff: 4 * testMinBackoff,
	})

	controller.Start(context.Background())
	t.Cleanup(controller.Stop)

	return sessions, hub, controller
}

func testSession() connection.ActiveSession {
	return connection.ActiveSession{
		DeviceID:     testDeviceID,
		PeerAddress:  netip.MustParseAddr("100.64.0.2"),
		SessionID:    testSessionID,
		SessionToken: testSessionToken,
	}
}

func TestControllerPassesWholeSessionToClientFactory(t *testing.T) {
	handler := newFakeClipboardHandler()
	sessions, hub, _ := newControllerFixture(t, handler, nil)
	local := startLocal(t, hub)
	session := testSession()
	session.PeerAddress = netip.MustParseAddr("192.168.1.8")
	session.PeerFingerprint = "AABBCCDD"

	expectState(t, local, false)

	sessions.events <- connection.SessionEvent{Kind: connection.SessionEstablished, Session: session}

	expectState(t, local, true)
	waitTokenCount(t, handler, 1)

	opened := sessions.getLastSessions()

	require.NotEmpty(t, opened)
	assert.Equal(t, session, opened[0], "客户端工厂应收到包含地址与指纹的完整会话")
}

func TestControllerOpensSyncWithTokenAndForwardsBothWays(t *testing.T) {
	handler := newFakeClipboardHandler()
	sessions, hub, _ := newControllerFixture(t, handler, nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	sessions.events <- connection.SessionEvent{Kind: connection.SessionEstablished, Session: testSession()}

	expectState(t, local, true)
	waitTokenCount(t, handler, 1)
	assert.Equal(t, []string{testSessionToken}, handler.getTokens())

	local.requests <- textRequest("hello-peer")

	select {
	case request := <-handler.received:
		assert.Equal(t, "hello-peer", string(request.GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("对端没有收到本机内容")
	}

	handler.outgoing <- &desklinkv1.SyncResponse{ContentType: textType, Content: []byte("hello-local")}

	select {
	case response := <-local.responses:
		assert.Equal(t, "hello-local", string(response.GetContent().GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("本地端没有收到对端内容")
	}
}

func TestControllerClosesStreamWhenSessionReleased(t *testing.T) {
	handler := newFakeClipboardHandler()
	sessions, hub, _ := newControllerFixture(t, handler, nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	sessions.events <- connection.SessionEvent{Kind: connection.SessionEstablished, Session: testSession()}

	expectState(t, local, true)

	waitTokenCount(t, handler, 1)

	sessions.events <- connection.SessionEvent{Kind: connection.SessionReleased, Session: testSession()}

	expectState(t, local, false)

	select {
	case <-handler.ended:
	case <-time.After(waitTimeout):
		t.Fatal("会话释放后对端流没有关闭")
	}

	time.Sleep(10 * testMinBackoff)
	assert.Len(t, handler.getTokens(), 1, "会话释放后不应再重连")
}

func TestControllerRetriesAfterFailure(t *testing.T) {
	handler := newFakeClipboardHandler()
	handler.failuresLeft = 2
	sessions, hub, _ := newControllerFixture(t, handler, nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	sessions.events <- connection.SessionEvent{Kind: connection.SessionEstablished, Session: testSession()}

	waitTokenCount(t, handler, 3)

	local.requests <- textRequest("after-retry")

	select {
	case request := <-handler.received:
		assert.Equal(t, "after-retry", string(request.GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("重试成功后对端没有收到内容")
	}
}

func TestControllerStopsRetryWhenPeerIsUnimplemented(t *testing.T) {
	var mutex sync.Mutex
	requestCount := 0
	count := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			mutex.Lock()
			requestCount++
			mutex.Unlock()

			next.ServeHTTP(writer, request)
		})
	}
	sessions, _, _ := newControllerFixture(t, desklinkv1connect.UnimplementedClipboardServiceHandler{}, count)

	sessions.events <- connection.SessionEvent{Kind: connection.SessionEstablished, Session: testSession()}

	require.Eventually(t, func() bool {
		mutex.Lock()
		defer mutex.Unlock()

		return requestCount >= 1
	}, waitTimeout, 5*time.Millisecond)

	time.Sleep(20 * testMinBackoff)

	mutex.Lock()
	defer mutex.Unlock()

	assert.Equal(t, 1, requestCount, "对端未实现时不应重试")
}

func TestControllerDropsOversizedPeerContent(t *testing.T) {
	handler := newFakeClipboardHandler()
	sessions, hub, _ := newControllerFixture(t, handler, nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	sessions.events <- connection.SessionEvent{Kind: connection.SessionEstablished, Session: testSession()}

	expectState(t, local, true)

	handler.outgoing <- &desklinkv1.SyncResponse{ContentType: textType, Content: make([]byte, transferlimit.MaxClipboardTextBytes+1)}
	handler.outgoing <- &desklinkv1.SyncResponse{ContentType: textType, Content: []byte("small")}

	select {
	case response := <-local.responses:
		assert.Equal(t, "small", string(response.GetContent().GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("合法内容没有送达")
	}

	expectNoLocalMessage(t, local)
}

func TestControllerStopClosesStreamAndReturns(t *testing.T) {
	handler := newFakeClipboardHandler()
	sessions, hub, controller := newControllerFixture(t, handler, nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	sessions.events <- connection.SessionEvent{Kind: connection.SessionEstablished, Session: testSession()}

	expectState(t, local, true)
	waitTokenCount(t, handler, 1)

	done := make(chan struct{})

	go func() {
		controller.Stop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(waitTimeout):
		t.Fatal("Stop 没有返回")
	}

	select {
	case <-handler.ended:
	case <-time.After(waitTimeout):
		t.Fatal("Stop 后对端流没有关闭")
	}
}

// waitTokenCount 等待假被控端至少收到 expected 次 Sync 调用。
func waitTokenCount(t *testing.T, handler *fakeClipboardHandler, expected int) {
	t.Helper()

	require.Eventually(t, func() bool {
		return len(handler.getTokens()) >= expected
	}, waitTimeout, 5*time.Millisecond)
}
