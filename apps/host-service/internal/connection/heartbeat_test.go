// 心跳间隔计算、请求内容与失败后自动清理连接的测试
// 创建日期：2026-12-05
// 修改日期：2026-12-08

package connection

import (
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

func TestGetHeartbeatIntervalUsesOneThirdOfLease(t *testing.T) {
	testCases := []struct {
		name         string
		leaseSeconds uint32
		fallback     time.Duration
		expected     time.Duration
	}{
		{name: "租约 30 秒", leaseSeconds: 30, fallback: 10 * time.Second, expected: 10 * time.Second},
		{name: "租约 60 秒", leaseSeconds: 60, fallback: 10 * time.Second, expected: 20 * time.Second},
		{name: "租约 1 秒", leaseSeconds: 1, fallback: 10 * time.Second, expected: time.Second / 3},
		{name: "租约未知沿用上次间隔", leaseSeconds: 0, fallback: 7 * time.Second, expected: 7 * time.Second},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.expected, getHeartbeatInterval(testCase.leaseSeconds, testCase.fallback))
		})
	}
}

func TestNewServiceUsesTenSecondInitialHeartbeatInterval(t *testing.T) {
	testHarness := newHarness(t)

	service, err := NewService(Options{Peers: testHarness.peers, Loopback: testHarness.loopback})

	require.NoError(t, err)
	require.Equal(t, 10*time.Second, service.heartbeatInterval)
	require.Equal(t, 70*time.Second, service.pairingTimeout)
}

func TestHeartbeatCarriesSessionIDAndToken(t *testing.T) {
	testHarness := newHarness(t)

	testHarness.mustConnect(t)

	waitUntil(t, func() bool {
		return testHarness.remote.getHeartbeatCount() >= 2
	}, "应持续发送心跳")

	testHarness.remote.mutex.Lock()
	defer testHarness.remote.mutex.Unlock()

	require.Equal(t, "session-1", testHarness.remote.heartbeatIDs[0])
	require.Equal(t, testPeerSecret+"-1", testHarness.remote.heartbeatTokens[0])
}

func TestHeartbeatCleansConnectionAfterConsecutiveFailures(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.remote.setHeartbeatFunc(func(_ int) error {
		return connect.NewError(connect.CodeUnavailable, errors.New("down"))
	})

	testHarness.mustConnect(t)

	waitUntil(t, func() bool {
		return testHarness.service.getConnection(testDeviceID) == nil
	}, "连续失败后应清理连接")

	require.Equal(t, maxHeartbeatFailures, testHarness.remote.getHeartbeatCount())
	require.Equal(t, []string{testDeviceID}, testHarness.loopback.getClosedDevices())
	require.Equal(t, 0, testHarness.recorder.count("remote-end"), "远端不可达时不再通知结束会话")
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(testHarness.pairDevice(testDeviceID)))
}

func TestHeartbeatCleansConnectionWhenRemoteDeniesSession(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.remote.setHeartbeatFunc(func(_ int) error {
		return connect.NewError(connect.CodePermissionDenied, errors.New("会话编号与令牌不匹配"))
	})

	testHarness.mustConnect(t)

	waitUntil(t, func() bool {
		return testHarness.service.getConnection(testDeviceID) == nil
	}, "被控端拒绝后应立即清理连接")

	require.Equal(t, 1, testHarness.remote.getHeartbeatCount())
	require.Equal(t, []string{testDeviceID}, testHarness.loopback.getClosedDevices())
}

func TestHeartbeatKeepsConnectionWhenFailuresAreNotConsecutive(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.remote.setHeartbeatFunc(func(count int) error {
		if count%3 == 0 {
			return nil
		}

		return connect.NewError(connect.CodeUnavailable, errors.New("flaky"))
	})

	testHarness.mustConnect(t)

	waitUntil(t, func() bool {
		return testHarness.remote.getHeartbeatCount() >= 9
	}, "应持续发送心跳")

	require.NotNil(t, testHarness.service.getConnection(testDeviceID))
	require.Empty(t, testHarness.loopback.getClosedDevices())
}

func TestHeartbeatCleanupKeepsReplacementConnectionLoopback(t *testing.T) {
	testHarness := newHarness(t)

	testHarness.mustConnect(t)

	oldConn := testHarness.service.getConnection(testDeviceID)

	testHarness.mustConnect(t)

	closedBefore := len(testHarness.loopback.getClosedDevices())

	testHarness.service.releaseConnection(t.Context(), oldConn, releaseByHeartbeat)

	require.Equal(t, closedBefore, len(testHarness.loopback.getClosedDevices()))
	require.NotNil(t, testHarness.service.getConnection(testDeviceID))
}

func TestHeartbeatFailureFinishesRecordAsNetworkLost(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.remote.setHeartbeatFunc(func(_ int) error {
		return connect.NewError(connect.CodeUnavailable, errors.New("down"))
	})

	testHarness.mustConnect(t)

	waitUntil(t, func() bool {
		return testHarness.service.getConnection(testDeviceID) == nil
	}, "连续失败后应清理连接")

	recorded := testHarness.listRecords()

	require.Len(t, recorded, 1)
	require.False(t, recorded[0].IsInProgress)
	require.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_NETWORK_LOST, recorded[0].EndReason)
}

func TestHeartbeatSessionGoneFinishesRecordAsHostLocalEnded(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.remote.setHeartbeatFunc(func(_ int) error {
		return connect.NewError(connect.CodePermissionDenied, errors.New("会话编号与令牌不匹配"))
	})

	testHarness.mustConnect(t)

	waitUntil(t, func() bool {
		return testHarness.service.getConnection(testDeviceID) == nil
	}, "被控端拒绝后应清理连接")

	recorded := testHarness.listRecords()

	require.Len(t, recorded, 1)
	require.False(t, recorded[0].IsInProgress)
	require.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_HOST_LOCAL_ENDED, recorded[0].EndReason)
}

func TestHeartbeatUnauthenticatedMeansSessionGoneAndFinishesRecordAsHostLocalEnded(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.remote.setHeartbeatFunc(func(_ int) error {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("需要有效的会话令牌"))
	})

	testHarness.mustConnect(t)

	waitUntil(t, func() bool {
		return testHarness.service.getConnection(testDeviceID) == nil
	}, "令牌失效后应立即清理连接")

	require.Equal(t, 1, testHarness.remote.getHeartbeatCount(), "令牌失效不需要累计 3 次失败")

	recorded := testHarness.listRecords()

	require.Len(t, recorded, 1)
	require.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_HOST_LOCAL_ENDED, recorded[0].EndReason)
}
