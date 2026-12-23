// 控制端本地代理 GetPeerHostInfo、WatchPeerHostInfo 与 SwitchPeerDisplay 的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-10

package connection

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// peerWaitTimeout 是等待异步结果的上限。
const peerWaitTimeout = 3 * time.Second

// fakeHostInfoPeer 是假被控端 HostInfoService，记录收到的会话令牌。
type fakeHostInfoPeer struct {
	desklinkv1connect.UnimplementedHostInfoServiceHandler

	mutex    sync.Mutex
	snapshot *desklinkv1.HostInfo
	updates  chan *desklinkv1.HostInfo
	getErr   error
	tokens   []string
}

func (peer *fakeHostInfoPeer) GetHostInfo(_ context.Context, request *connect.Request[desklinkv1.GetHostInfoRequest]) (*connect.Response[desklinkv1.GetHostInfoResponse], error) {
	peer.mutex.Lock()
	defer peer.mutex.Unlock()

	peer.tokens = append(peer.tokens, request.Header().Get(remoteapi.SessionTokenHeader))

	if peer.getErr != nil {
		return nil, peer.getErr
	}

	return connect.NewResponse(&desklinkv1.GetHostInfoResponse{HostInfo: peer.snapshot}), nil
}

func (peer *fakeHostInfoPeer) WatchHostInfo(ctx context.Context, request *connect.Request[desklinkv1.WatchHostInfoRequest], stream *connect.ServerStream[desklinkv1.WatchHostInfoResponse]) error {
	peer.mutex.Lock()
	peer.tokens = append(peer.tokens, request.Header().Get(remoteapi.SessionTokenHeader))
	snapshot := peer.snapshot
	peer.mutex.Unlock()

	if err := stream.Send(&desklinkv1.WatchHostInfoResponse{HostInfo: snapshot}); err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case update, isOpen := <-peer.updates:
			if !isOpen {
				return nil
			}

			if err := stream.Send(&desklinkv1.WatchHostInfoResponse{HostInfo: update}); err != nil {
				return err
			}
		}
	}
}

func (peer *fakeHostInfoPeer) getTokens() []string {
	peer.mutex.Lock()
	defer peer.mutex.Unlock()

	return append([]string(nil), peer.tokens...)
}

// switchRemote 在假被控端 SessionService 上增加 SwitchDisplay 记录。
type switchRemote struct {
	*fakeRemote

	mutex    sync.Mutex
	messages []*desklinkv1.SwitchDisplayRequest
	tokens   []string
	result   error
	// delay 是 SwitchDisplay 返回前的处理耗时，模拟被控端重启 Sunshine。
	delay time.Duration
}

func (remote *switchRemote) SwitchDisplay(_ context.Context, request *connect.Request[desklinkv1.SwitchDisplayRequest]) (*connect.Response[desklinkv1.SwitchDisplayResponse], error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	if remote.delay > 0 {
		time.Sleep(remote.delay)
	}

	remote.messages = append(remote.messages, request.Msg)
	remote.tokens = append(remote.tokens, request.Header().Get(remoteapi.SessionTokenHeader))

	if remote.result != nil {
		return nil, remote.result
	}

	return connect.NewResponse(&desklinkv1.SwitchDisplayResponse{}), nil
}

// proxyEnv 是经 HTTP 暴露 ConnectionService 的测试环境。
type proxyEnv struct {
	harness *harness
	peer    *fakeHostInfoPeer
	remote  *switchRemote
	client  desklinkv1connect.ConnectionServiceClient

	closePeerServer func()
}

// newProxyEnv 装配假对端 HostInfoService、带 SwitchDisplay 的会话服务，以及指向本服务的客户端。
func newProxyEnv(t *testing.T) *proxyEnv {
	t.Helper()

	testHarness := newHarness(t)
	peer := &fakeHostInfoPeer{
		snapshot: &desklinkv1.HostInfo{DeviceName: "home-pc", ActiveDisplayId: "1"},
		updates:  make(chan *desklinkv1.HostInfo, 4),
	}
	remote := &switchRemote{fakeRemote: testHarness.remote}

	peerMux := http.NewServeMux()
	peerMux.Handle(desklinkv1connect.NewHostInfoServiceHandler(peer))
	peerMux.Handle(desklinkv1connect.NewSessionServiceHandler(remote))
	peerServer := httptest.NewServer(peerMux)
	t.Cleanup(peerServer.Close)

	testHarness.service.newHostInfoClient = func(_ netip.Addr) desklinkv1connect.HostInfoServiceClient {
		return desklinkv1connect.NewHostInfoServiceClient(peerServer.Client(), peerServer.URL)
	}
	testHarness.service.newSessionClient = func(_ netip.Addr, _ string) desklinkv1connect.SessionServiceClient {
		return desklinkv1connect.NewSessionServiceClient(peerServer.Client(), peerServer.URL)
	}

	localMux := http.NewServeMux()
	localMux.Handle(desklinkv1connect.NewConnectionServiceHandler(testHarness.service))
	localServer := httptest.NewServer(localMux)
	t.Cleanup(localServer.Close)

	return &proxyEnv{
		harness: testHarness,
		peer:    peer,
		remote:  remote,
		client:  desklinkv1connect.NewConnectionServiceClient(localServer.Client(), localServer.URL),

		closePeerServer: peerServer.Close,
	}
}

func TestGetPeerHostInfoReturnsPeerSnapshotWithoutTokenWhenNotConnected(t *testing.T) {
	env := newProxyEnv(t)

	response, err := env.client.GetPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{DeviceId: testDeviceID}))

	require.NoError(t, err)
	assert.Equal(t, "home-pc", response.Msg.GetHostInfo().GetDeviceName())
	assert.Equal(t, "1", response.Msg.GetHostInfo().GetActiveDisplayId())
	assert.Equal(t, []string{""}, env.peer.getTokens())
}

func TestGetPeerHostInfoAttachesSessionTokenWhenConnected(t *testing.T) {
	env := newProxyEnv(t)
	env.harness.mustConnect(t)

	_, err := env.client.GetPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{DeviceId: testDeviceID}))

	require.NoError(t, err)
	tokens := env.peer.getTokens()
	require.Len(t, tokens, 1)
	assert.True(t, strings.HasPrefix(tokens[0], testPeerSecret), "应附带会话令牌")
}

func TestGetPeerHostInfoRequiringSessionFailsWithoutConnection(t *testing.T) {
	env := newProxyEnv(t)

	_, err := env.client.GetPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{
		DeviceId:             testDeviceID,
		RequireActiveSession: true,
	}))

	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
}

func TestGetPeerHostInfoRequiringSessionReportsHostEndedSession(t *testing.T) {
	env := newProxyEnv(t)
	env.harness.mustConnect(t)
	env.harness.remote.setHeartbeatFunc(func(_ int) error {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("会话不存在"))
	})

	_, err := env.client.GetPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{
		DeviceId:             testDeviceID,
		RequireActiveSession: true,
	}))

	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err), "被控端结束会话后不能返回改报主屏的设备信息")
	assert.Nil(t, env.harness.service.getConnection(testDeviceID), "会话已结束时释放连接")
}

func TestGetPeerHostInfoRequiringSessionReturnsSnapshotWhileSessionAlive(t *testing.T) {
	env := newProxyEnv(t)
	env.harness.mustConnect(t)

	response, err := env.client.GetPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{
		DeviceId:             testDeviceID,
		RequireActiveSession: true,
	}))

	require.NoError(t, err)
	assert.Equal(t, "home-pc", response.Msg.GetHostInfo().GetDeviceName())
}

func TestPeerHostInfoRejectsEmptyDeviceID(t *testing.T) {
	env := newProxyEnv(t)

	_, err := env.client.GetPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{DeviceId: " "}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	watchStream, err := env.client.WatchPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.WatchPeerHostInfoRequest{}))
	require.NoError(t, err)
	assert.False(t, watchStream.Receive())
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(watchStream.Err()))

	_, err = env.client.SwitchPeerDisplay(context.Background(), connect.NewRequest(&desklinkv1.SwitchPeerDisplayRequest{DisplayId: "2"}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestPeerHostInfoReportsPeerOfflineWhenPeerUnreachable(t *testing.T) {
	env := newProxyEnv(t)
	env.harness.peers.peer.IsOnline = false

	_, err := env.client.GetPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{DeviceId: testDeviceID}))

	requireFailure(t, err, connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE)

	watchStream, err := env.client.WatchPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.WatchPeerHostInfoRequest{DeviceId: testDeviceID}))
	require.NoError(t, err)
	assert.False(t, watchStream.Receive())
	requireFailure(t, watchStream.Err(), connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE)
}

func TestPeerHostInfoReportsPeerOfflineWhenNetworkFailsAfterProbe(t *testing.T) {
	env := newProxyEnv(t)
	env.harness.mustConnect(t)
	env.closePeerServer()

	_, err := env.client.GetPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{DeviceId: testDeviceID}))
	requireFailure(t, err, connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE)

	watchStream, err := env.client.WatchPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.WatchPeerHostInfoRequest{DeviceId: testDeviceID}))
	require.NoError(t, err)
	assert.False(t, watchStream.Receive())
	requireFailure(t, watchStream.Err(), connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE)

	_, err = env.client.SwitchPeerDisplay(context.Background(), connect.NewRequest(&desklinkv1.SwitchPeerDisplayRequest{DeviceId: testDeviceID, DisplayId: "2"}))
	requireFailure(t, err, connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE)
}

func TestGetPeerHostInfoPassesThroughPeerErrorCode(t *testing.T) {
	env := newProxyEnv(t)
	env.peer.getErr = connect.NewError(connect.CodePermissionDenied, assert.AnError)

	_, err := env.client.GetPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetPeerHostInfoRequest{DeviceId: testDeviceID}))

	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}

func TestWatchPeerHostInfoForwardsSnapshotAndUpdates(t *testing.T) {
	env := newProxyEnv(t)

	watchStream, err := env.client.WatchPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.WatchPeerHostInfoRequest{DeviceId: testDeviceID}))
	require.NoError(t, err)

	require.True(t, watchStream.Receive())
	assert.Equal(t, "1", watchStream.Msg().GetHostInfo().GetActiveDisplayId())

	env.peer.updates <- &desklinkv1.HostInfo{DeviceName: "home-pc", ActiveDisplayId: "2"}

	require.True(t, watchStream.Receive())
	assert.Equal(t, "2", watchStream.Msg().GetHostInfo().GetActiveDisplayId())

	require.NoError(t, watchStream.Close())
}

func TestWatchPeerHostInfoEndsWhenCallerCancels(t *testing.T) {
	env := newProxyEnv(t)
	ctx, cancel := context.WithCancel(context.Background())

	watchStream, err := env.client.WatchPeerHostInfo(ctx, connect.NewRequest(&desklinkv1.WatchPeerHostInfoRequest{DeviceId: testDeviceID}))
	require.NoError(t, err)
	require.True(t, watchStream.Receive())

	cancel()

	finished := make(chan bool, 1)

	go func() {
		finished <- watchStream.Receive()
	}()

	select {
	case hasMessage := <-finished:
		assert.False(t, hasMessage)
	case <-time.After(peerWaitTimeout):
		t.Fatal("调用方取消后流应结束")
	}
}

func TestWatchPeerHostInfoEndsWhenPeerStreamEnds(t *testing.T) {
	env := newProxyEnv(t)

	watchStream, err := env.client.WatchPeerHostInfo(context.Background(), connect.NewRequest(&desklinkv1.WatchPeerHostInfoRequest{DeviceId: testDeviceID}))
	require.NoError(t, err)
	require.True(t, watchStream.Receive())

	close(env.peer.updates)

	finished := make(chan bool, 1)

	go func() {
		finished <- watchStream.Receive()
	}()

	select {
	case hasMessage := <-finished:
		assert.False(t, hasMessage)
		require.NoError(t, watchStream.Err())
	case <-time.After(peerWaitTimeout):
		t.Fatal("对端流结束后本地流应结束")
	}
}

func TestSwitchPeerDisplayRequiresActiveConnection(t *testing.T) {
	env := newProxyEnv(t)

	_, err := env.client.SwitchPeerDisplay(context.Background(), connect.NewRequest(&desklinkv1.SwitchPeerDisplayRequest{DeviceId: testDeviceID, DisplayId: "2"}))

	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	assert.Empty(t, env.remote.messages)
}

func TestSwitchPeerDisplayForwardsSessionAndToken(t *testing.T) {
	env := newProxyEnv(t)
	connected := env.harness.mustConnect(t)

	_, err := env.client.SwitchPeerDisplay(context.Background(), connect.NewRequest(&desklinkv1.SwitchPeerDisplayRequest{DeviceId: testDeviceID, DisplayId: "2"}))

	require.NoError(t, err)
	require.Len(t, env.remote.messages, 1)
	assert.Equal(t, "2", env.remote.messages[0].GetDisplayId())
	assert.Equal(t, connected.GetSessionId(), env.remote.messages[0].GetSessionId())
	require.Len(t, env.remote.tokens, 1)
	assert.True(t, strings.HasPrefix(env.remote.tokens[0], testPeerSecret), "应附带会话令牌")
}

func TestSwitchPeerDisplayPassesThroughPeerErrorCode(t *testing.T) {
	env := newProxyEnv(t)
	env.harness.mustConnect(t)
	env.remote.result = connect.NewError(connect.CodeNotFound, assert.AnError)

	_, err := env.client.SwitchPeerDisplay(context.Background(), connect.NewRequest(&desklinkv1.SwitchPeerDisplayRequest{DeviceId: testDeviceID, DisplayId: "9"}))

	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestSwitchPeerDisplayWaitsLongerThanRemoteTimeout(t *testing.T) {
	env := newProxyEnv(t)
	env.harness.service.remoteTimeout = 100 * time.Millisecond
	env.harness.service.displaySwitchTimeout = 5 * time.Second
	env.remote.delay = 400 * time.Millisecond
	env.harness.mustConnect(t)

	_, err := env.client.SwitchPeerDisplay(context.Background(), connect.NewRequest(&desklinkv1.SwitchPeerDisplayRequest{DeviceId: testDeviceID, DisplayId: "2"}))

	require.NoError(t, err)
	require.Len(t, env.remote.messages, 1)
	assert.Equal(t, "2", env.remote.messages[0].GetDisplayId())
}

func TestSwitchPeerDisplayTimesOutAfterDisplaySwitchTimeout(t *testing.T) {
	env := newProxyEnv(t)
	env.harness.service.remoteTimeout = 100 * time.Millisecond
	env.harness.service.displaySwitchTimeout = 200 * time.Millisecond
	env.remote.delay = 600 * time.Millisecond
	env.harness.mustConnect(t)

	_, err := env.client.SwitchPeerDisplay(context.Background(), connect.NewRequest(&desklinkv1.SwitchPeerDisplayRequest{DeviceId: testDeviceID, DisplayId: "2"}))

	assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
}

func TestConnectDeviceForwardsDisplayID(t *testing.T) {
	testHarness := newHarness(t)

	_, err := testHarness.service.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{
		DeviceId:  testDeviceID,
		DisplayId: "2",
	}))

	require.NoError(t, err)

	messages := testHarness.remote.getRequestMessages()
	require.Len(t, messages, 1)
	assert.Equal(t, "2", messages[0].GetDisplayId())
}

func TestConnectDeviceReportsInvalidArgumentWhenPeerRejectsDisplay(t *testing.T) {
	testHarness := newHarness(t)

	testHarness.remote.setRequestFunc(func(_ context.Context) error {
		return connect.NewError(connect.CodeInvalidArgument, assert.AnError)
	})

	_, err := testHarness.connectDevice(testDeviceID)

	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}
