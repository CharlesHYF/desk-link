// 活动会话查询与会话事件订阅的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package connection

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// receiveSessionEvent 等待订阅通道的下一个事件。
func receiveSessionEvent(t *testing.T, events <-chan SessionEvent) SessionEvent {
	t.Helper()

	select {
	case event, isOpen := <-events:
		require.True(t, isOpen, "订阅通道不应关闭")

		return event
	case <-time.After(3 * time.Second):
		t.Fatal("没有收到会话事件")
	}

	return SessionEvent{}
}

func TestGetActiveSessionReturnsTokenAfterConnectAndFalseAfterRelease(t *testing.T) {
	testHarness := newHarness(t)

	_, isFound := testHarness.service.GetActiveSession(testDeviceID)

	assert.False(t, isFound)

	response := testHarness.mustConnect(t)
	session, isFound := testHarness.service.GetActiveSession(testDeviceID)

	require.True(t, isFound)
	assert.Equal(t, testDeviceID, session.DeviceID)
	assert.Equal(t, response.GetSessionId(), session.SessionID)
	assert.Equal(t, testPeerSecret+"-1", session.SessionToken)
	assert.Equal(t, testPeerAddress, session.PeerAddress)

	require.NoError(t, testHarness.endConnection(testDeviceID))

	_, isFound = testHarness.service.GetActiveSession(testDeviceID)

	assert.False(t, isFound)
}

func TestWatchSessionsEmitsEstablishedAndReleasedEvents(t *testing.T) {
	testHarness := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())

	defer cancel()

	events := testHarness.service.WatchSessions(ctx)
	response := testHarness.mustConnect(t)
	established := receiveSessionEvent(t, events)

	assert.Equal(t, SessionEstablished, established.Kind)
	assert.Equal(t, response.GetSessionId(), established.Session.SessionID)
	assert.Equal(t, testPeerSecret+"-1", established.Session.SessionToken)
	assert.Equal(t, testPeerAddress, established.Session.PeerAddress)

	require.NoError(t, testHarness.endConnection(testDeviceID))

	released := receiveSessionEvent(t, events)

	assert.Equal(t, SessionReleased, released.Kind)
	assert.Equal(t, response.GetSessionId(), released.Session.SessionID)
}

func TestWatchSessionsEmitsReleasedWhenHeartbeatEndsSession(t *testing.T) {
	testHarness := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())

	defer cancel()

	events := testHarness.service.WatchSessions(ctx)

	testHarness.remote.setHeartbeatFunc(func(_ int) error {
		return connect.NewError(connect.CodePermissionDenied, assert.AnError)
	})
	testHarness.mustConnect(t)

	assert.Equal(t, SessionEstablished, receiveSessionEvent(t, events).Kind)
	assert.Equal(t, SessionReleased, receiveSessionEvent(t, events).Kind)
}

func TestWatchSessionsDeliversToEveryWatcherInOrder(t *testing.T) {
	testHarness := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())

	defer cancel()

	first := testHarness.service.WatchSessions(ctx)
	second := testHarness.service.WatchSessions(ctx)

	testHarness.mustConnect(t)
	require.NoError(t, testHarness.endConnection(testDeviceID))

	for _, events := range []<-chan SessionEvent{first, second} {
		assert.Equal(t, SessionEstablished, receiveSessionEvent(t, events).Kind)
		assert.Equal(t, SessionReleased, receiveSessionEvent(t, events).Kind)
	}
}

func TestWatchSessionsClosesChannelWhenContextCanceled(t *testing.T) {
	testHarness := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	events := testHarness.service.WatchSessions(ctx)

	cancel()

	require.Eventually(t, func() bool {
		select {
		case _, isOpen := <-events:
			return !isOpen
		default:
			return false
		}
	}, 3*time.Second, 5*time.Millisecond)

	testHarness.service.mutex.Lock()
	defer testHarness.service.mutex.Unlock()

	assert.Empty(t, testHarness.service.watchers)
}

func TestNewClipboardAndFileClientsUseInjectedFactories(t *testing.T) {
	recorder := &eventRecorder{}
	remote := &fakeRemote{recorder: recorder}
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewSessionServiceHandler(remote))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	var clipboardPeer, filePeer netip.Addr
	var clipboardFingerprint, fileFingerprint string

	service, err := NewService(Options{
		Peers:    newFakePeers(),
		Loopback: &fakeLoopback{recorder: recorder},
		NewClipboardClient: func(peer netip.Addr, fingerprint string) desklinkv1connect.ClipboardServiceClient {
			clipboardPeer = peer
			clipboardFingerprint = fingerprint

			return desklinkv1connect.NewClipboardServiceClient(server.Client(), server.URL)
		},
		NewFileClient: func(peer netip.Addr, fingerprint string) desklinkv1connect.FileServiceClient {
			filePeer = peer
			fileFingerprint = fingerprint

			return desklinkv1connect.NewFileServiceClient(server.Client(), server.URL)
		},
	})

	require.NoError(t, err)
	t.Cleanup(func() { service.Close(context.Background()) })

	session := ActiveSession{PeerAddress: testPeerAddress, PeerFingerprint: "AABBCCDD"}

	assert.NotNil(t, service.NewClipboardClient(session))
	assert.NotNil(t, service.NewFileClient(session))
	assert.Equal(t, testPeerAddress, clipboardPeer)
	assert.Equal(t, testPeerAddress, filePeer)
	assert.Equal(t, "AABBCCDD", clipboardFingerprint)
	assert.Equal(t, "AABBCCDD", fileFingerprint)
}

func TestDefaultStreamClientsDialPeerOverPlainHTTP2(t *testing.T) {
	peers := newFakePeers()
	newClipboardClient, newFileClient, closeIdle := newDefaultStreamClients(peers, ports.RemoteAPIPort)

	defer closeIdle()

	_, err := newFileClient(testPeerAddress, "").PrepareUpload(context.Background(), connect.NewRequest(&desklinkv1.PrepareUploadRequest{FileCount: 1}))

	require.Error(t, err)

	stream := newClipboardClient(testPeerAddress, "").Sync(context.Background())

	_ = stream.Send(nil)
	_, err = stream.Receive()

	require.Error(t, err)

	records := peers.getDialRecord()

	require.NotEmpty(t, records)
	assert.Equal(t, "tcp 100.64.0.2:47980", records[0])
}

func TestGetActiveSessionCarriesVerifiedFingerprintOnlyForDirectSession(t *testing.T) {
	handler := &recordingSessionHandler{}
	server, _ := startTLSSessionServer(t, "", handler)
	service := newTLSDirectService(t, filepath.Join(t.TempDir(), "connection.json"), parseServerPort(t, server))

	require.NoError(t, connectDirect(service, strings.ToLower(getServerFingerprint(server))))

	session, isFound := service.GetActiveSession("127.0.0.1")

	require.True(t, isFound)
	assert.Equal(t, getServerFingerprint(server), session.PeerFingerprint, "直连会话应记录规范化后的已核对指纹")

	testHarness := newHarness(t)

	testHarness.mustConnect(t)

	tailnetSession, isFound := testHarness.service.GetActiveSession(testDeviceID)

	require.True(t, isFound)
	assert.Empty(t, tailnetSession.PeerFingerprint, "tailnet 会话不携带证书指纹")
}
