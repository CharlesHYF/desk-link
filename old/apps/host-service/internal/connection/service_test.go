// 连接服务的连接、配对、结束与忘记配对行为测试
// 创建日期：2026-12-05
// 修改日期：2026-12-11

package connection

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

const pairedState = `{"devices":{"nodeABC":{"is_paired":true}}}`

var fourDigitPattern = regexp.MustCompile(`^[0-9]{4}$`)

func TestNewServiceRejectsMissingDependencies(t *testing.T) {
	_, err := NewService(Options{})

	require.ErrorIs(t, err, ErrInvalidOptions)

	_, err = NewService(Options{Peers: newFakePeers()})

	require.ErrorIs(t, err, ErrInvalidOptions)
}

func TestNewServiceCoversSunshineRestartWorstCase(t *testing.T) {
	service, err := NewService(Options{Peers: newFakePeers(), Loopback: &fakeLoopback{recorder: &eventRecorder{}}})

	require.NoError(t, err)
	t.Cleanup(func() {
		service.Close(context.Background())
	})

	sunshineWorstCase := (10 + 30 + 30) * time.Second

	require.Equal(t, 80*time.Second, service.displaySwitchTimeout)
	require.GreaterOrEqual(t, service.displaySwitchTimeout, sunshineWorstCase)
	require.Equal(t, 10*time.Second, service.remoteTimeout)
}

func TestConnectDeviceWaitsLongerThanRemoteTimeoutForSlowRequestSession(t *testing.T) {
	displayIDs := []string{"", "2"}

	for _, displayID := range displayIDs {
		t.Run("display_id="+displayID, func(t *testing.T) {
			testHarness := newHarness(t)
			testHarness.service.remoteTimeout = 100 * time.Millisecond
			testHarness.service.displaySwitchTimeout = 5 * time.Second
			testHarness.remote.setRequestFunc(func(ctx context.Context) error {
				time.Sleep(400 * time.Millisecond)

				return ctx.Err()
			})

			response, err := testHarness.service.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{
				DeviceId:      testDeviceID,
				DisplayId:     displayID,
				QualityPreset: desklinkv1.QualityPreset_QUALITY_PRESET_BALANCED,
			}))

			require.NoError(t, err)
			require.Equal(t, "session-1", response.Msg.GetSessionId())
			require.Equal(t, displayID, testHarness.remote.getRequestMessages()[0].GetDisplayId())
		})
	}
}

func TestConnectDeviceReportsPeerOfflineWhenRequestSessionExceedsDisplaySwitchTimeout(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.service.remoteTimeout = 100 * time.Millisecond
	testHarness.service.displaySwitchTimeout = 200 * time.Millisecond
	testHarness.remote.setRequestFunc(func(ctx context.Context) error {
		<-ctx.Done()

		return ctx.Err()
	})

	_, err := testHarness.connectDevice(testDeviceID)

	require.Error(t, err)
	require.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
}

func TestConnectDeviceRejectsEmptyDeviceID(t *testing.T) {
	testHarness := newHarness(t)

	_, err := testHarness.connectDevice("  ")

	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	require.Equal(t, 0, testHarness.recorder.count("remote-request"))
}

func TestConnectDeviceReturnsLoopbackAddressAndPin(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.remote.fingerprint = "AA:BB"

	response := testHarness.mustConnect(t)

	require.Equal(t, "session-1", response.GetSessionId())
	require.Equal(t, "[::1]:"+strconv.Itoa(testRemoteActualBase), response.GetMoonlightAddress())
	require.Equal(t, uint32(testRemoteActualBase), response.GetLoopbackBasePort())
	require.False(t, response.GetIsLoopbackReused())
	require.False(t, response.GetIsPaired())
	require.Regexp(t, fourDigitPattern, response.GetPairingPin())
	require.Equal(t, testPeerName, response.GetDeviceName())
	require.Equal(t, "AA:BB", response.GetCertificateFingerprint())

	message := testHarness.remote.getRequestMessages()[0]

	require.Equal(t, testLocalID, message.GetClientId())
	require.Equal(t, testLocalName, message.GetClientName())
	require.Equal(t, desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, message.GetAuthMethod())
	require.Equal(t, desklinkv1.QualityPreset_QUALITY_PRESET_BALANCED, message.GetQualityPreset())
	require.Equal(t, testPeerAddress, testHarness.loopback.getOpenedArgs()[0])
	require.False(t, testHarness.service.store.getRecord(testDeviceID).IsPaired)
}

func TestConnectDeviceReportsPeerOffline(t *testing.T) {
	testCases := []struct {
		name  string
		setup func(testHarness *harness)
	}{
		{
			name: "找不到对端",
			setup: func(testHarness *harness) {
				testHarness.peers.findError = errors.New("找不到对应的 tailnet 节点")
			},
		},
		{
			name: "对端离线",
			setup: func(testHarness *harness) {
				testHarness.peers.peer.IsOnline = false
			},
		},
		{
			name: "对端没有 IPv4 地址",
			setup: func(testHarness *harness) {
				testHarness.peers.peer.Address = netip.Addr{}
			},
		},
		{
			name: "拨号失败",
			setup: func(testHarness *harness) {
				testHarness.peers.setDialError(errors.New("dial tcp: i/o timeout"))
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			testHarness := newHarness(t)
			testCase.setup(testHarness)

			_, err := testHarness.connectDevice(testDeviceID)

			requireFailure(t, err, connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE)
			require.Equal(t, 0, testHarness.recorder.count("remote-request"))
			require.Equal(t, 0, testHarness.recorder.count("loopback-open"))
		})
	}
}

func TestConnectDeviceProbesRemoteApiPort(t *testing.T) {
	testHarness := newHarness(t)

	testHarness.mustConnect(t)

	require.Equal(t, []string{"tcp 100.64.0.2:" + strconv.Itoa(ports.RemoteAPIPort)}, testHarness.peers.getDialRecord())
}

func TestConnectDeviceRejectsLocalNodeWithoutIdentity(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.peers.status.DeviceID = ""

	_, err := testHarness.connectDevice(testDeviceID)

	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))

	testHarness.peers.statusErr = errors.New("tailnet 节点未启动")
	_, err = testHarness.connectDevice(testDeviceID)

	require.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
	require.Nil(t, getConnectFailure(t, err))
}

func TestConnectDeviceMapsRemoteErrors(t *testing.T) {
	busyError := connect.NewError(connect.CodeAborted, errors.New("对方正在被 office-pc 控制"))
	busyDetail, detailErr := connect.NewErrorDetail(&desklinkv1.SessionBusyDetail{ActiveClientName: "office-pc"})

	require.NoError(t, detailErr)

	busyError.AddDetail(busyDetail)

	testCases := []struct {
		name         string
		remoteError  error
		expectedCode connect.Code
		reason       desklinkv1.ConnectFailureReason
		busyName     string
	}{
		{
			name:         "未开启被控开关",
			remoteError:  connect.NewError(connect.CodeFailedPrecondition, errors.New("disabled")),
			expectedCode: connect.CodeFailedPrecondition,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED,
		},
		{
			name:         "账号不一致",
			remoteError:  connect.NewError(connect.CodePermissionDenied, errors.New("mismatch")),
			expectedCode: connect.CodePermissionDenied,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH,
		},
		{
			name:         "被控端忙",
			remoteError:  busyError,
			expectedCode: connect.CodeAborted,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY,
			busyName:     "office-pc",
		},
		{
			name:         "被控端不可用",
			remoteError:  connect.NewError(connect.CodeUnavailable, errors.New("down")),
			expectedCode: connect.CodeUnavailable,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			testHarness := newHarness(t)
			testHarness.remote.setRequestFunc(func(_ context.Context) error {
				return testCase.remoteError
			})

			_, err := testHarness.connectDevice(testDeviceID)

			failure := requireFailure(t, err, testCase.expectedCode, testCase.reason)

			require.Equal(t, testCase.busyName, failure.GetBusyClientName())
			require.Equal(t, 0, testHarness.recorder.count("loopback-open"))
		})
	}
}

func TestConnectDeviceMapsUnexpectedRemoteErrorToInternal(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.remote.setRequestFunc(func(_ context.Context) error {
		return connect.NewError(connect.CodeNotFound, errors.New("boom"))
	})

	_, err := testHarness.connectDevice(testDeviceID)

	require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	require.Nil(t, getConnectFailure(t, err))
}

func TestConnectDeviceReportsPeerOfflineWhenRemoteUnreachable(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.server.Close()

	_, err := testHarness.connectDevice(testDeviceID)

	requireFailure(t, err, connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE)
}

func TestConnectDeviceEndsRemoteSessionWhenLoopbackFails(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.loopback.openError = ports.ErrNoFreePortSet

	_, err := testHarness.connectDevice(testDeviceID)

	require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	require.Nil(t, getConnectFailure(t, err))
	require.Equal(t, []string{"session-1"}, testHarness.remote.getEndSessionIDs())
	require.Equal(t, []string{testPeerSecret + "-1"}, testHarness.remote.getEndTokens())
	require.Nil(t, testHarness.service.getConnection(testDeviceID))
}

func TestConnectDeviceDoesNotReturnPinWhenPaired(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.writeState(t, pairedState)

	response := testHarness.mustConnect(t)

	require.True(t, response.GetIsPaired())
	require.Empty(t, response.GetPairingPin())
	require.Equal(t, []int{testRemoteActualBase}, testHarness.loopback.getOpenedBases())
}

func TestConnectDeviceKeepsPairedWhenPeerActualPortChanges(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.writeState(t, pairedState)
	testHarness.remote.actualBase = 42089

	response := testHarness.mustConnect(t)

	require.True(t, response.GetIsPaired())
	require.Empty(t, response.GetPairingPin())
	require.Equal(t, "[::1]:42089", response.GetMoonlightAddress())
	require.Equal(t, []int{42089}, testHarness.loopback.getOpenedBases())
	require.JSONEq(t, `{"devices":{"nodeABC":{"is_paired":true}}}`, testHarness.readState(t))
}

func TestConnectDeviceFailsWhenPeerReturnsNoActualPort(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.remote.isActualBaseMissing = true

	_, err := testHarness.connectDevice(testDeviceID)

	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	require.ErrorContains(t, err, "串流服务没有运行")
	require.Empty(t, testHarness.loopback.getOpenedBases())
	require.Equal(t, []string{"session-1"}, testHarness.remote.getEndSessionIDs())
	require.Nil(t, testHarness.service.getConnection(testDeviceID))
}

func TestConnectDeviceFailsWhenLoopbackPortsInUse(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.loopback.openError = fmt.Errorf("开启回环转发失败 41989: %w", ports.ErrLoopbackPortsInUse)

	_, err := testHarness.connectDevice(testDeviceID)

	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	require.ErrorContains(t, err, "相同端口")
	require.Equal(t, []string{"session-1"}, testHarness.remote.getEndSessionIDs())
}

func TestConnectDeviceReplacesExistingConnectionAfterCleaningOldOne(t *testing.T) {
	testHarness := newHarness(t)

	testHarness.mustConnect(t)

	response, err := testHarness.connectDevice(testDeviceID)

	require.NoError(t, err)
	require.Equal(t, "session-2", response.GetSessionId())
	require.Equal(t, []string{"session-1"}, testHarness.remote.getEndSessionIDs())

	events := testHarness.recorder.snapshot()
	endIndex := testHarness.recorder.indexOf("remote-end")
	closeIndex := testHarness.recorder.indexOf("loopback-close")
	secondRequestIndex := -1

	for index, event := range events {
		if event == "remote-request" && index > endIndex {
			secondRequestIndex = index

			break
		}
	}

	require.GreaterOrEqual(t, endIndex, 0)
	require.Greater(t, closeIndex, endIndex)
	require.Greater(t, secondRequestIndex, closeIndex)
	require.Equal(t, []int{testRemoteActualBase, testRemoteActualBase}, testHarness.loopback.getOpenedBases())
	require.Equal(t, "session-2", testHarness.service.getConnection(testDeviceID).sessionID)
}

func TestEndConnectionRetryDoesNotEndReplacementSession(t *testing.T) {
	testHarness := newHarness(t)
	first := testHarness.mustConnect(t)
	request := &desklinkv1.EndConnectionRequest{DeviceId: testDeviceID, SessionId: first.GetSessionId()}
	_, handler := desklinkv1connect.NewConnectionServiceHandler(testHarness.service)
	var hasDroppedResponse atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == desklinkv1connect.ConnectionServiceEndConnectionProcedure && !hasDroppedResponse.Swap(true) {
			handler.ServeHTTP(httptest.NewRecorder(), request)
			connection, _, err := http.NewResponseController(writer).Hijack()
			if err != nil {
				writer.WriteHeader(http.StatusServiceUnavailable)

				return
			}

			_ = connection.Close()

			return
		}

		handler.ServeHTTP(writer, request)
	}))
	defer server.Close()

	client := desklinkv1connect.NewConnectionServiceClient(server.Client(), server.URL)
	_, err := client.EndConnection(context.Background(), connect.NewRequest(request))
	require.Error(t, err)
	require.True(t, hasDroppedResponse.Load())
	require.Nil(t, testHarness.service.getConnection(testDeviceID))

	replacement := testHarness.mustConnect(t)
	require.NotEqual(t, first.GetSessionId(), replacement.GetSessionId())

	_, err = client.EndConnection(context.Background(), connect.NewRequest(request))
	require.NoError(t, err)
	current := testHarness.service.getConnection(testDeviceID)
	require.NotNil(t, current)
	require.Equal(t, replacement.GetSessionId(), current.sessionID)
	require.Equal(t, []string{first.GetSessionId()}, testHarness.remote.getEndSessionIDs())
	require.True(t, first.GetCanEndBySessionId())
	require.True(t, replacement.GetCanEndBySessionId())

	require.NoError(t, testHarness.endConnection(testDeviceID))
	require.Nil(t, testHarness.service.getConnection(testDeviceID))
	require.Equal(t, []string{first.GetSessionId(), replacement.GetSessionId()}, testHarness.remote.getEndSessionIDs())
}

func TestPairDeviceRequiresConnection(t *testing.T) {
	testHarness := newHarness(t)

	err := testHarness.pairDevice(testDeviceID)

	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(testHarness.pairDevice("")))
}

func TestPairDeviceSubmitsPinAndSavesPairedState(t *testing.T) {
	testHarness := newHarness(t)
	response := testHarness.mustConnect(t)

	require.NoError(t, testHarness.pairDevice(testDeviceID))

	message := testHarness.remote.getPairingMessages()[0]

	require.Equal(t, "session-1", message.GetSessionId())
	require.Equal(t, response.GetPairingPin(), message.GetPin())
	require.Equal(t, testLocalName, message.GetClientName())
	require.Equal(t, []string{testPeerSecret + "-1"}, testHarness.remote.getPairingTokens())
	require.JSONEq(t, pairedState, testHarness.readState(t))
	require.Empty(t, testHarness.service.getPin(testHarness.service.getConnection(testDeviceID)))

	require.NoError(t, testHarness.pairDevice(testDeviceID))
	require.Equal(t, 1, testHarness.recorder.count("remote-pair"))

	reconnected := testHarness.mustConnect(t)

	require.True(t, reconnected.GetIsPaired())
	require.Empty(t, reconnected.GetPairingPin())
}

func TestPairDeviceForwardsClientUniqueID(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.mustConnect(t)

	_, err := testHarness.service.PairDevice(context.Background(), connect.NewRequest(&desklinkv1.PairDeviceRequest{DeviceId: testDeviceID, ClientUniqueId: "c10cd87664bb3d6c"}))

	require.NoError(t, err)
	require.Equal(t, "c10cd87664bb3d6c", testHarness.remote.getPairingMessages()[0].GetClientUniqueId())
}

func TestPairDeviceReturnsSuccessWithoutRemoteCallWhenPaired(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.writeState(t, pairedState)
	testHarness.mustConnect(t)

	require.NoError(t, testHarness.pairDevice(testDeviceID))
	require.Equal(t, 0, testHarness.recorder.count("remote-pair"))
}

func TestPairDeviceReportsPairingTimeout(t *testing.T) {
	testCases := []struct {
		name        string
		pairingFunc func(ctx context.Context) error
	}{
		{
			name: "远端返回超时",
			pairingFunc: func(_ context.Context) error {
				return connect.NewError(connect.CodeDeadlineExceeded, errors.New("等待配对超时"))
			},
		},
		{
			name: "本地等待超时",
			pairingFunc: func(ctx context.Context) error {
				<-ctx.Done()

				return ctx.Err()
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			testHarness := newHarness(t)
			testHarness.service.pairingTimeout = 100 * time.Millisecond
			testHarness.remote.setPairingFunc(testCase.pairingFunc)
			testHarness.mustConnect(t)

			err := testHarness.pairDevice(testDeviceID)

			requireFailure(t, err, connect.CodeDeadlineExceeded, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PAIRING_TIMEOUT)
			require.False(t, testHarness.service.store.getRecord(testDeviceID).IsPaired)
			require.NotEmpty(t, testHarness.service.getPin(testHarness.service.getConnection(testDeviceID)))
		})
	}
}

func TestPairDeviceMapsOtherRemoteErrors(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.mustConnect(t)
	testHarness.remote.setPairingFunc(func(_ context.Context) error {
		return connect.NewError(connect.CodeUnavailable, errors.New("sunshine down"))
	})

	err := testHarness.pairDevice(testDeviceID)

	require.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))

	testHarness.remote.setPairingFunc(func(_ context.Context) error {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("bad pin"))
	})

	require.Equal(t, connect.CodeInternal, connect.CodeOf(testHarness.pairDevice(testDeviceID)))
}

func TestPairDeviceStopsWaitingWhenConnectionEnds(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.mustConnect(t)
	testHarness.remote.setPairingFunc(func(ctx context.Context) error {
		<-ctx.Done()

		return ctx.Err()
	})

	result := make(chan error, 1)

	go func() {
		result <- testHarness.pairDevice(testDeviceID)
	}()

	waitUntil(t, func() bool {
		return testHarness.recorder.count("remote-pair") == 1
	}, "PairDevice 应已提交请求")

	require.NoError(t, testHarness.endConnection(testDeviceID))

	select {
	case err := <-result:
		require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	case <-time.After(3 * time.Second):
		require.Fail(t, "连接结束后 PairDevice 应立即返回")
	}
}

func TestEndConnectionIsIdempotentAndReleasesResources(t *testing.T) {
	testHarness := newHarness(t)

	require.NoError(t, testHarness.endConnection("unknown-device"))
	require.Equal(t, 0, testHarness.recorder.count("remote-end"))
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(testHarness.endConnection("")))

	testHarness.mustConnect(t)

	require.NoError(t, testHarness.endConnection(testDeviceID))
	require.NoError(t, testHarness.endConnection(testDeviceID))
	require.Equal(t, []string{"session-1"}, testHarness.remote.getEndSessionIDs())
	require.Equal(t, []string{testPeerSecret + "-1"}, testHarness.remote.getEndTokens())
	require.Equal(t, []string{testDeviceID}, testHarness.loopback.getClosedDevices())

	heartbeatCount := testHarness.remote.getHeartbeatCount()

	time.Sleep(100 * time.Millisecond)

	require.Equal(t, heartbeatCount, testHarness.remote.getHeartbeatCount(), "结束连接后不应再发心跳")
}

func TestEndConnectionClosesLoopbackWhenRemoteEndFails(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.mustConnect(t)
	testHarness.remote.setEndFunc(func() error {
		return connect.NewError(connect.CodeUnavailable, errors.New("down"))
	})

	require.NoError(t, testHarness.endConnection(testDeviceID))
	require.Equal(t, []string{testDeviceID}, testHarness.loopback.getClosedDevices())
	require.Nil(t, testHarness.service.getConnection(testDeviceID))
}

func TestForgetPairingClearsPairedFlag(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.writeState(t, pairedState)

	require.NoError(t, testHarness.forgetPairing(testDeviceID))
	require.JSONEq(t, `{"devices":{"nodeABC":{"is_paired":false}}}`, testHarness.readState(t))

	response := testHarness.mustConnect(t)

	require.False(t, response.GetIsPaired())
	require.Regexp(t, fourDigitPattern, response.GetPairingPin())
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(testHarness.forgetPairing(" ")))
	require.NoError(t, testHarness.forgetPairing("never-seen"))
}

func TestCloseEndsAllConnectionsAndRejectsNewOnes(t *testing.T) {
	testHarness := newHarness(t)

	testHarness.mustConnect(t)

	_, err := testHarness.connectDevice("nodeXYZ")

	require.NoError(t, err)

	testHarness.service.Close(context.Background())

	require.Equal(t, 2, testHarness.recorder.count("remote-end"))
	require.Equal(t, 2, testHarness.recorder.count("loopback-close"))

	_, err = testHarness.connectDevice(testDeviceID)

	require.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
}

func TestConnectDeviceUsesTailnetDialWhenNoSessionClientGiven(t *testing.T) {
	recorder := &eventRecorder{}
	remote := &fakeRemote{recorder: recorder}
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewSessionServiceHandler(remote))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	peers := &redirectPeers{fakePeers: newFakePeers(), target: server.Listener.Addr().String()}
	service, err := NewService(Options{
		Peers:    peers,
		Loopback: &fakeLoopback{recorder: recorder},
	})

	require.NoError(t, err)

	t.Cleanup(func() {
		service.Close(context.Background())
	})

	response, err := service.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{DeviceId: testDeviceID}))

	require.NoError(t, err)
	require.Equal(t, "session-1", response.Msg.GetSessionId())

	expectedAddress := "100.64.0.2:" + strconv.Itoa(ports.RemoteAPIPort)

	require.Contains(t, peers.getDialRecord(), "tcp "+expectedAddress)
	require.Greater(t, countOccurrences(peers.getDialRecord(), "tcp "+expectedAddress), 1, "探测与 RPC 都应经 Dial")
}

func TestConcurrentConnectionsAcrossDevicesAreRaceFree(t *testing.T) {
	testHarness := newHarness(t)

	var group sync.WaitGroup

	for _, deviceID := range []string{"dev-a", "dev-b", "dev-c", "dev-a", "dev-b"} {
		group.Add(1)

		go func() {
			defer group.Done()

			_, _ = testHarness.connectDevice(deviceID)
			_ = testHarness.pairDevice(deviceID)
			_ = testHarness.forgetPairing(deviceID)
			_ = testHarness.endConnection(deviceID)
		}()
	}

	group.Wait()
}

// redirectPeers 把任意拨号地址重定向到测试服务器，同时保留拨号记录。
type redirectPeers struct {
	*fakePeers
	target string
}

func (peers *redirectPeers) Dial(ctx context.Context, network string, address string) (net.Conn, error) {
	peers.mutex.Lock()
	peers.dialRecord = append(peers.dialRecord, network+" "+address)
	peers.mutex.Unlock()

	var dialer net.Dialer

	return dialer.DialContext(ctx, network, peers.target)
}

func countOccurrences(items []string, expected string) int {
	total := 0

	for _, item := range items {
		if item == expected {
			total++
		}
	}

	return total
}

// listRecords 返回连接服务写入的全部连接记录，按开始时间倒序。
func (testHarness *harness) listRecords() []records.Record {
	return testHarness.records.List(records.Filter{}, 0)
}

func TestConnectDeviceSuccessRecordsControlRecordAndEndConnectionFinishesIt(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.links.links = []tailnet.PeerLink{{Address: testPeerAddress, LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindRelay, RegionName: "东京"}}}

	testHarness.mustConnect(t)

	inProgress := testHarness.listRecords()

	require.Len(t, inProgress, 1)
	require.True(t, inProgress[0].IsInProgress)
	require.Equal(t, desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROL, inProgress[0].Direction)
	require.Equal(t, testPeerName, inProgress[0].PeerName)
	require.Equal(t, desklinkv1.ConnectionMethod_CONNECTION_METHOD_SAME_ACCOUNT, inProgress[0].Method)
	require.Equal(t, desklinkv1.ConnectionLink_CONNECTION_LINK_RELAY, inProgress[0].Link)
	require.Equal(t, "东京", inProgress[0].RegionName)
	require.Equal(t, desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS, inProgress[0].Result)

	testHarness.clock.advance(90 * time.Second)

	require.NoError(t, testHarness.endConnection(testDeviceID))

	finished := testHarness.listRecords()

	require.Len(t, finished, 1)
	require.False(t, finished[0].IsInProgress)
	require.Equal(t, int64(90000), finished[0].DurationMs)
	require.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED, finished[0].EndReason)
}

func TestConnectDeviceFailureRecordsControlRecordWithMappedResult(t *testing.T) {
	testCases := []struct {
		name        string
		requestErr  error
		peerOffline bool
		wantResult  desklinkv1.ConnectionResult
	}{
		{"对端不在线", nil, true, desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE},
		{"被控开关关闭", connect.NewError(connect.CodeFailedPrecondition, errors.New("off")), false, desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE},
		{"账号不一致", connect.NewError(connect.CodePermissionDenied, errors.New("mismatch")), false, desklinkv1.ConnectionResult_CONNECTION_RESULT_REJECTED},
		{"对端忙", connect.NewError(connect.CodeAborted, errors.New("busy")), false, desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			testHarness := newHarness(t)

			if testCase.peerOffline {
				testHarness.peers.findError = errors.New("not found")
			}

			if testCase.requestErr != nil {
				testHarness.remote.setRequestFunc(func(_ context.Context) error { return testCase.requestErr })
			}

			_, err := testHarness.connectDevice(testDeviceID)
			require.Error(t, err)

			recorded := testHarness.listRecords()

			require.Len(t, recorded, 1)
			require.Equal(t, desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROL, recorded[0].Direction)
			require.Equal(t, testCase.wantResult, recorded[0].Result)
			require.False(t, recorded[0].IsInProgress)
			require.Zero(t, recorded[0].DurationMs)
		})
	}
}

func TestConnectDeviceInvalidArgumentIsNotRecorded(t *testing.T) {
	testHarness := newHarness(t)

	_, err := testHarness.connectDevice("  ")

	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	require.Empty(t, testHarness.listRecords())
}

func TestCloseFinishesInProgressRecordAsControllerEnded(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.mustConnect(t)
	testHarness.clock.advance(time.Second)

	testHarness.service.Close(context.Background())

	recorded := testHarness.listRecords()

	require.Len(t, recorded, 1)
	require.False(t, recorded[0].IsInProgress)
	require.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED, recorded[0].EndReason)
}

func TestConvertConnectResultMapsEveryFailureReason(t *testing.T) {
	testCases := []struct {
		name       string
		err        error
		wantResult desklinkv1.ConnectionResult
	}{
		{"账号不一致", newConnectFailureError(connect.CodePermissionDenied, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH, "", errors.New("x")), desklinkv1.ConnectionResult_CONNECTION_RESULT_REJECTED},
		{"配对超时", newConnectFailureError(connect.CodeDeadlineExceeded, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PAIRING_TIMEOUT, "", errors.New("x")), desklinkv1.ConnectionResult_CONNECTION_RESULT_TIMEOUT},
		{"凭据错误", newConnectFailureError(connect.CodeUnauthenticated, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED, "", errors.New("x")), desklinkv1.ConnectionResult_CONNECTION_RESULT_WRONG_PASSWORD},
		{"凭据被锁定", newConnectFailureError(connect.CodeResourceExhausted, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED, "", errors.New("x")), desklinkv1.ConnectionResult_CONNECTION_RESULT_LOCKED},
		{"本机拒绝", newConnectFailureError(connect.CodePermissionDenied, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED, "", errors.New("x")), desklinkv1.ConnectionResult_CONNECTION_RESULT_REJECTED},
		{"确认超时", newConnectFailureError(connect.CodeDeadlineExceeded, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED, "", errors.New("x")), desklinkv1.ConnectionResult_CONNECTION_RESULT_TIMEOUT},
		{"对端忙", newConnectFailureError(connect.CodeAborted, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, "x", errors.New("x")), desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE},
		{"证书未核对", newConnectFailureError(connect.CodeFailedPrecondition, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CERTIFICATE_UNVERIFIED, "", errors.New("x")), desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE},
		{"没有详情", connect.NewError(connect.CodeInternal, errors.New("x")), desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE},
		{"非 connect 错误", errors.New("plain"), desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.wantResult, convertConnectResult(testCase.err))
		})
	}
}
