// 设备连接、取消、结束会话与连接事件推送的单元测试
// 创建日期：2026-12-06
// 修改日期：2026-12-12

package deskservice

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/connector"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/moonlight"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// testDeviceName 是测试用的对端设备名。
const testDeviceName = "家里 NUC"

// fakeConnection 是可编排的假 ConnectionService 客户端。
type fakeConnection struct {
	mutex         sync.Mutex
	connectFunc   func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error)
	pairFunc      func(ctx context.Context) error
	endError      error
	endCalls      int
	endSessionIDs []string
	forgetCalls   int
	connectCalls  int
	requests      []*desklinkv1.ConnectDeviceRequest
}

func (fake *fakeConnection) ConnectDevice(ctx context.Context, request *connect.Request[desklinkv1.ConnectDeviceRequest]) (*connect.Response[desklinkv1.ConnectDeviceResponse], error) {
	fake.mutex.Lock()
	fake.connectCalls++
	fake.requests = append(fake.requests, request.Msg)
	fake.mutex.Unlock()

	if fake.connectFunc != nil {
		response, err := fake.connectFunc(ctx)

		if err != nil {
			return nil, err
		}

		return connect.NewResponse(response), nil
	}

	return connect.NewResponse(newConnectResponse(false)), nil
}

func (fake *fakeConnection) PairDevice(ctx context.Context, request *connect.Request[desklinkv1.PairDeviceRequest]) (*connect.Response[desklinkv1.PairDeviceResponse], error) {
	if fake.pairFunc != nil {
		if err := fake.pairFunc(ctx); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.PairDeviceResponse{}), nil
}

func (fake *fakeConnection) EndConnection(ctx context.Context, request *connect.Request[desklinkv1.EndConnectionRequest]) (*connect.Response[desklinkv1.EndConnectionResponse], error) {
	fake.mutex.Lock()
	fake.endCalls++
	fake.endSessionIDs = append(fake.endSessionIDs, request.Msg.GetSessionId())
	fake.mutex.Unlock()

	if fake.endError != nil {
		return nil, fake.endError
	}

	return connect.NewResponse(&desklinkv1.EndConnectionResponse{}), nil
}

func (fake *fakeConnection) ForgetPairing(ctx context.Context, request *connect.Request[desklinkv1.ForgetPairingRequest]) (*connect.Response[desklinkv1.ForgetPairingResponse], error) {
	fake.mutex.Lock()
	fake.forgetCalls++
	fake.mutex.Unlock()

	return connect.NewResponse(&desklinkv1.ForgetPairingResponse{}), nil
}

// getRequests 返回收到的全部 ConnectDevice 请求。
func (fake *fakeConnection) getRequests() []*desklinkv1.ConnectDeviceRequest {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]*desklinkv1.ConnectDeviceRequest(nil), fake.requests...)
}

func (fake *fakeConnection) getEndCalls() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.endCalls
}

func (fake *fakeConnection) getEndSessionIDs() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]string(nil), fake.endSessionIDs...)
}

// newConnectResponse 返回 ConnectDevice 的成功响应，isPaired 为 false 时包含配对步骤。
func newConnectResponse(isPaired bool) *desklinkv1.ConnectDeviceResponse {
	return &desklinkv1.ConnectDeviceResponse{
		DeviceName:       "办公室电脑",
		MoonlightAddress: "127.0.0.1:47984",
		PairingPin:       "1234",
		IsPaired:         isPaired,
	}
}

// fakeRunner 是假 Moonlight 启动器。
type fakeRunner struct {
	mutex       sync.Mutex
	pairError   error
	streamError error
	handles     []*fakeHandle
	streamArgs  [][]string
	plainStarts int
}

func (fake *fakeRunner) Pair(ctx context.Context, address string, pin string) error {
	return fake.pairError
}

func (fake *fakeRunner) Stream(ctx context.Context, address string, appName string) (connector.StreamHandle, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if fake.streamError != nil {
		return nil, fake.streamError
	}

	fake.plainStarts++
	handle := newFakeHandle()
	fake.handles = append(fake.handles, handle)

	return handle, nil
}

// StreamWithArgs 记录追加的串流参数，使假启动器同时满足 connector.QualityRunner。
func (fake *fakeRunner) StreamWithArgs(ctx context.Context, address string, appName string, extraArgs []string) (connector.StreamHandle, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if fake.streamError != nil {
		return nil, fake.streamError
	}

	fake.streamArgs = append(fake.streamArgs, append([]string(nil), extraArgs...))
	handle := newFakeHandle()
	fake.handles = append(fake.handles, handle)

	return handle, nil
}

// getStreamArgs 返回每次带参数串流收到的参数。
func (fake *fakeRunner) getStreamArgs() [][]string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([][]string(nil), fake.streamArgs...)
}

// getPlainStarts 返回不带参数的串流启动次数。
func (fake *fakeRunner) getPlainStarts() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.plainStarts
}

// getHandle 返回第 index 个串流进程，不存在时返回 nil。
func (fake *fakeRunner) getHandle(index int) *fakeHandle {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if index >= len(fake.handles) {
		return nil
	}

	return fake.handles[index]
}

// fakeHandle 是假串流进程，exit 或 Stop 都会让 Wait 返回。
type fakeHandle struct {
	exited    chan struct{}
	exitOnce  sync.Once
	mutex     sync.Mutex
	waitError error
	stopCalls int
}

func newFakeHandle() *fakeHandle {
	return &fakeHandle{exited: make(chan struct{})}
}

func (handle *fakeHandle) Wait() error {
	<-handle.exited

	handle.mutex.Lock()
	defer handle.mutex.Unlock()

	return handle.waitError
}

func (handle *fakeHandle) Stop() error {
	handle.mutex.Lock()
	handle.stopCalls++
	handle.mutex.Unlock()

	handle.exitOnce.Do(func() { close(handle.exited) })

	return nil
}

// exit 模拟 Moonlight 自行退出，waitError 为退出错误。
func (handle *fakeHandle) exit(waitError error) {
	handle.mutex.Lock()
	handle.waitError = waitError
	handle.mutex.Unlock()

	handle.exitOnce.Do(func() { close(handle.exited) })
}

func (handle *fakeHandle) getStopCalls() int {
	handle.mutex.Lock()
	defer handle.mutex.Unlock()

	return handle.stopCalls
}

// newFailure 创建带 ConnectFailure 详情的 connect 错误。
func newFailure(t *testing.T, reason desklinkv1.ConnectFailureReason, busyClientName string) error {
	t.Helper()

	connectErr := connect.NewError(connect.CodeFailedPrecondition, errors.New("服务端错误"))
	detail, err := connect.NewErrorDetail(&desklinkv1.ConnectFailure{
		Reason:         reason,
		BusyClientName: busyClientName,
	})
	require.NoError(t, err)
	connectErr.AddDetail(detail)

	return connectErr
}

// waitForHandle 等待第 index 个串流进程出现。
func (fix *fixture) waitForHandle(t *testing.T, index int) *fakeHandle {
	t.Helper()

	require.Eventually(t, func() bool {
		return fix.runner.getHandle(index) != nil
	}, testWait, testPollInterval)

	return fix.runner.getHandle(index)
}

// waitForIdle 等待连接占用被释放，之后可以再次 ConnectDevice。
func (fix *fixture) waitForIdle(t *testing.T) {
	t.Helper()

	require.Eventually(t, func() bool {
		fix.service.mutex.Lock()
		defer fix.service.mutex.Unlock()

		return fix.service.attempt == nil
	}, testWait, testPollInterval)
}

// blockConnectUntilCancelled 让 ConnectDevice 一直阻塞到 ctx 取消，并通知已进入阻塞。
func (fix *fixture) blockConnectUntilCancelled(entered chan struct{}) {
	fix.connection.connectFunc = func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
		close(entered)
		<-ctx.Done()

		return nil, ctx.Err()
	}
}

func TestConnectDeviceEmitsProgressAndSuccess(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	assert.Equal(t, []any{
		ConnectProgressEvent{DeviceID: testDeviceID, Stage: "network"},
		ConnectProgressEvent{DeviceID: testDeviceID, Stage: "identity"},
		ConnectProgressEvent{DeviceID: testDeviceID, Stage: "pairing"},
		ConnectProgressEvent{DeviceID: testDeviceID, Stage: "streaming"},
	}, fix.emitter.getNamed(EventConnectProgress))
	assert.Equal(t, []any{
		ConnectFinishedEvent{DeviceID: testDeviceID, DeviceName: "办公室电脑", IsSuccess: true, Stage: "streaming"},
	}, fix.emitter.getNamed(EventConnectFinished))
	assert.Empty(t, fix.emitter.getNamed(EventSessionEnded), "会话未结束前不推送 session-ended")
}

func TestConnectDevicePairedSkipsPairingStage(t *testing.T) {
	fix := newFixture(t)
	fix.connection.connectFunc = func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
		return newConnectResponse(true), nil
	}

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	assert.Equal(t, []any{
		ConnectProgressEvent{DeviceID: testDeviceID, Stage: "network"},
		ConnectProgressEvent{DeviceID: testDeviceID, Stage: "identity"},
		ConnectProgressEvent{DeviceID: testDeviceID, Stage: "streaming"},
	}, fix.emitter.getNamed(EventConnectProgress))
}

func TestConnectDeviceEmitsSessionEndedWhenMoonlightExits(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	fix.waitForHandle(t, 0).exit(nil)
	fix.emitter.waitForCount(t, EventSessionEnded, 1)

	assert.Equal(t, []any{SessionEndedEvent{DeviceID: testDeviceID}}, fix.emitter.getNamed(EventSessionEnded))
	assert.Equal(t, 1, fix.connection.getEndCalls(), "会话结束后清理服务端会话")

	fix.waitForIdle(t)
	assert.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName), "会话结束后可以再次连接")
}

func TestConnectDeviceSessionEndedCarriesExitError(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	fix.waitForHandle(t, 0).exit(errors.New("exit status 3"))
	fix.emitter.waitForCount(t, EventSessionEnded, 1)

	event, isEvent := fix.emitter.getNamed(EventSessionEnded)[0].(SessionEndedEvent)

	require.True(t, isEvent)
	assert.Equal(t, testDeviceID, event.DeviceID)
	assert.Contains(t, event.ErrorMessage, "exit status 3")
}

func TestConnectDeviceMapsConnectErrors(t *testing.T) {
	testCases := []struct {
		name            string
		reason          desklinkv1.ConnectFailureReason
		busyClient      string
		wantStage       string
		wantReason      string
		wantReasonValue connector.Reason
	}{
		{name: "对端离线", reason: desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, wantStage: "network", wantReason: "peer-offline", wantReasonValue: connector.ReasonPeerOffline},
		{name: "未开启被控", reason: desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED, wantStage: "identity", wantReason: "remote-control-disabled", wantReasonValue: connector.ReasonRemoteControlDisabled},
		{name: "账号不一致", reason: desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH, wantStage: "identity", wantReason: "account-mismatch", wantReasonValue: connector.ReasonAccountMismatch},
		{name: "对端忙", reason: desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, busyClient: "客厅电脑", wantStage: "identity", wantReason: "peer-busy", wantReasonValue: connector.ReasonPeerBusy},
		{name: "缺少权限", reason: desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_PERMISSION_MISSING, wantStage: "identity", wantReason: "peer-permission-missing", wantReasonValue: connector.ReasonPeerPermissionMissing},
		{name: "配对超时", reason: desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PAIRING_TIMEOUT, wantStage: "pairing", wantReason: "pairing-timeout", wantReasonValue: connector.ReasonPairingTimeout},
		{name: "未指定原因", reason: desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_UNSPECIFIED, wantStage: "network", wantReason: "unknown", wantReasonValue: connector.ReasonUnknown},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fix := newFixture(t)
			failure := newFailure(t, testCase.reason, testCase.busyClient)
			fix.connection.connectFunc = func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
				return nil, failure
			}

			require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
			fix.emitter.waitForCount(t, EventConnectFinished, 1)

			event, isEvent := fix.emitter.getNamed(EventConnectFinished)[0].(ConnectFinishedEvent)

			require.True(t, isEvent)
			assert.Equal(t, ConnectFinishedEvent{
				DeviceID:   testDeviceID,
				DeviceName: testDeviceName,
				IsSuccess:  false,
				Stage:      testCase.wantStage,
				Reason:     testCase.wantReason,
				Message:    connector.BuildFailureMessage(testCase.wantReasonValue, testDeviceName, testCase.busyClient),
			}, event)
			assert.NotContains(t, event.Message, testDeviceID)
			assert.Empty(t, fix.emitter.getNamed(EventSessionEnded))

			fix.waitForIdle(t)
		})
	}
}

func TestConnectDevicePeerOfflineMessageText(t *testing.T) {
	fix := newFixture(t)
	failure := newFailure(t, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "")
	fix.connection.connectFunc = func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
		return nil, failure
	}

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	event, isEvent := fix.emitter.getNamed(EventConnectFinished)[0].(ConnectFinishedEvent)

	require.True(t, isEvent)
	assert.Equal(t, "家里 NUC 已离线", event.Message)
	assert.Equal(t, testDeviceName, event.DeviceName)
}

func TestConnectDeviceEmptyDeviceNameFallsBackToDeviceID(t *testing.T) {
	fix := newFixture(t)
	failure := newFailure(t, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "")
	fix.connection.connectFunc = func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
		return nil, failure
	}

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, ""))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	event, isEvent := fix.emitter.getNamed(EventConnectFinished)[0].(ConnectFinishedEvent)

	require.True(t, isEvent)
	assert.Equal(t, "node-b 已离线", event.Message)
	assert.Equal(t, testDeviceID, event.DeviceName)
}

func TestConnectDeviceMapsMoonlightErrors(t *testing.T) {
	testCases := []struct {
		name        string
		pairError   error
		streamError error
		wantStage   string
		wantReason  string
	}{
		{name: "配对被拒绝", pairError: moonlight.ErrPairFailed, wantStage: "pairing", wantReason: "pairing-failed"},
		{name: "Moonlight 无法启动", streamError: moonlight.ErrStreamLaunchFailed, wantStage: "streaming", wantReason: "moonlight-launch-failed"},
		{name: "其他启动错误", streamError: errors.New("未知错误"), wantStage: "streaming", wantReason: "unknown"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fix := newFixture(t)
			fix.runner.pairError = testCase.pairError
			fix.runner.streamError = testCase.streamError
			fix.connection.connectFunc = func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
				return newConnectResponse(testCase.wantStage != "pairing"), nil
			}

			require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
			fix.emitter.waitForCount(t, EventConnectFinished, 1)

			event, isEvent := fix.emitter.getNamed(EventConnectFinished)[0].(ConnectFinishedEvent)

			require.True(t, isEvent)
			assert.False(t, event.IsSuccess)
			assert.Equal(t, testCase.wantStage, event.Stage)
			assert.Equal(t, testCase.wantReason, event.Reason)
			assert.NotEmpty(t, event.Message)
		})
	}
}

func TestConnectDeviceUnexpectedErrorUsesUnknownReason(t *testing.T) {
	fix := newFixture(t)
	fix.connection.connectFunc = func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
		return nil, errors.New("连接中断")
	}

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	event, isEvent := fix.emitter.getNamed(EventConnectFinished)[0].(ConnectFinishedEvent)

	require.True(t, isEvent)
	assert.Equal(t, "network", event.Stage)
	assert.Equal(t, "unknown", event.Reason)
	assert.Equal(t, "家里 NUC 连接失败，请重试；多次失败可导出诊断信息", event.Message)
}

func TestConnectDeviceRunnerCreationFailureEmitsLaunchFailed(t *testing.T) {
	fix := newFixture(t)
	fix.runnerError = errors.New("找不到 Moonlight")

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	event, isEvent := fix.emitter.getNamed(EventConnectFinished)[0].(ConnectFinishedEvent)

	require.True(t, isEvent)
	assert.False(t, event.IsSuccess)
	assert.Equal(t, "streaming", event.Stage)
	assert.Equal(t, "moonlight-launch-failed", event.Reason)
	assert.Equal(t, connector.BuildFailureMessage(connector.ReasonMoonlightLaunchFailed, testDeviceName, ""), event.Message)
	assert.Equal(t, testDeviceName, event.DeviceName)
	assert.Empty(t, fix.emitter.getNamed(EventConnectProgress))
}

func TestConnectDeviceRejectsEmptyDeviceID(t *testing.T) {
	fix := newFixture(t)

	err := fix.service.ConnectDevice("", testDeviceName)

	require.Error(t, err)
	assert.Equal(t, 0, fix.connection.connectCalls)
	assert.Empty(t, fix.emitter.getEvents())
}

func TestConnectDeviceWithoutDiscoveryReturnsUnavailable(t *testing.T) {
	fix := newFixture(t)
	fix.discoveryError = errors.New("文件不存在")

	err := fix.service.ConnectDevice(testDeviceID, testDeviceName)

	assert.Equal(t, ErrServiceUnavailable, err)
	assert.Equal(t, 0, fix.connection.connectCalls)

	fix.mutex.Lock()
	fix.discoveryError = nil
	fix.mutex.Unlock()

	assert.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName), "失败后没有残留占用")
}

func TestConnectDeviceSecondCallReturnsBusy(t *testing.T) {
	fix := newFixture(t)
	entered := make(chan struct{})
	fix.blockConnectUntilCancelled(entered)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	<-entered

	err := fix.service.ConnectDevice("node-c", testDeviceName)

	require.Error(t, err)
	assert.Equal(t, "已有连接正在进行", err.Error())
	assert.Equal(t, 1, fix.connection.connectCalls)
}

func TestConnectDeviceDuringSessionReturnsBusy(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	err := fix.service.ConnectDevice("node-c", testDeviceName)

	require.Error(t, err)
	assert.Equal(t, "已有连接正在进行", err.Error())
}

func TestConnectDeviceConcurrentCallsAllowExactlyOne(t *testing.T) {
	fix := newFixture(t)
	entered := make(chan struct{})
	fix.blockConnectUntilCancelled(entered)

	const callCount = 8

	results := make(chan error, callCount)

	for range callCount {
		go func() {
			results <- fix.service.ConnectDevice(testDeviceID, testDeviceName)
		}()
	}

	successCount := 0

	for range callCount {
		if err := <-results; err == nil {
			successCount++
		} else {
			assert.Equal(t, "已有连接正在进行", err.Error())
		}
	}

	assert.Equal(t, 1, successCount)
}

func TestCancelConnectEmitsCancelledAndReleases(t *testing.T) {
	fix := newFixture(t)
	entered := make(chan struct{})
	fix.blockConnectUntilCancelled(entered)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	<-entered

	require.NoError(t, fix.service.CancelConnect())

	assert.Equal(t, []any{ConnectFinishedEvent{
		DeviceID:   testDeviceID,
		DeviceName: testDeviceName,
		Stage:      "network",
		Reason:     "cancelled",
		Message:    "连接已取消",
	}}, fix.emitter.getNamed(EventConnectFinished))

	fix.waitForIdle(t)
	time.Sleep(20 * time.Millisecond)

	assert.Len(t, fix.emitter.getNamed(EventConnectFinished), 1, "取消后不再重复推送失败事件")
	assert.Equal(t, 1, fix.connection.getEndCalls(), "取消后清理服务端会话")

	fix.connection.connectFunc = nil

	assert.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName), "取消后可以再次连接")
}

func TestCancelConnectWithoutConnectionReturnsNil(t *testing.T) {
	fix := newFixture(t)

	assert.NoError(t, fix.service.CancelConnect())
	assert.Empty(t, fix.emitter.getEvents())
}

func TestCancelConnectTwiceEmitsOnce(t *testing.T) {
	fix := newFixture(t)
	entered := make(chan struct{})
	fix.blockConnectUntilCancelled(entered)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	<-entered

	require.NoError(t, fix.service.CancelConnect())
	require.NoError(t, fix.service.CancelConnect())

	assert.Len(t, fix.emitter.getNamed(EventConnectFinished), 1)
}

func TestCancelConnectDuringSessionDoesNothing(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	require.NoError(t, fix.service.CancelConnect())

	handle := fix.waitForHandle(t, 0)

	assert.Equal(t, 0, handle.getStopCalls())
	assert.Len(t, fix.emitter.getNamed(EventConnectFinished), 1)
}

func TestEndConnectionStopsSessionAndEmitsSessionEnded(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	handle := fix.waitForHandle(t, 0)

	require.NoError(t, fix.service.EndConnection())
	fix.emitter.waitForCount(t, EventSessionEnded, 1)

	assert.Equal(t, 1, handle.getStopCalls())
	assert.Equal(t, []any{SessionEndedEvent{DeviceID: testDeviceID}}, fix.emitter.getNamed(EventSessionEnded))
	assert.Equal(t, 1, fix.connection.getEndCalls())
}

func TestEndConnectionWithoutSessionReturnsNil(t *testing.T) {
	fix := newFixture(t)

	assert.NoError(t, fix.service.EndConnection())
}

func TestEndConnectionWhileConnectingReturnsNil(t *testing.T) {
	fix := newFixture(t)
	entered := make(chan struct{})
	fix.blockConnectUntilCancelled(entered)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	<-entered

	assert.NoError(t, fix.service.EndConnection())
	assert.Empty(t, fix.emitter.getNamed(EventConnectFinished))
}

func TestEndConnectionReturnsCleanupError(t *testing.T) {
	fix := newFixture(t)
	fix.connection.endError = connect.NewError(connect.CodeInternal, errors.New("清理失败"))

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)
	fix.waitForHandle(t, 0)

	assert.Error(t, fix.service.EndConnection())
}

func TestServiceShutdownEndsSessionWithoutEvents(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	handle := fix.waitForHandle(t, 0)

	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	require.NoError(t, PrepareQuit(ctx, fix.service, false))

	assert.Equal(t, 1, handle.getStopCalls())
	assert.Empty(t, fix.emitter.getNamed(EventSessionEnded), "关闭后不再推送")
	assert.Equal(t, 1, fix.connection.getEndCalls())
}

func TestServiceShutdownCancelsConnectingWithoutEvents(t *testing.T) {
	fix := newFixture(t)
	entered := make(chan struct{})
	fix.blockConnectUntilCancelled(entered)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	<-entered

	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	require.NoError(t, PrepareQuit(ctx, fix.service, false))

	assert.Empty(t, fix.emitter.getNamed(EventConnectFinished))
	assert.Equal(t, 1, fix.connection.getEndCalls())
}

// watchRecord 是一次 WatchSession 调用的入参与退出状态。
type watchRecord struct {
	deviceID string
	session  *connector.ActiveConnection
	plan     ConnectQuality
}

// fakeSessionQuality 是假 SessionQuality，WatchSession 阻塞到 ctx 取消。
type fakeSessionQuality struct {
	plan       ConnectQuality
	buildError error

	mutex         sync.Mutex
	buildDevices  []string
	watches       []watchRecord
	watchStarted  chan struct{}
	isWatchExited atomic.Bool
	isCtxCanceled atomic.Bool
}

func newFakeSessionQuality(plan ConnectQuality) *fakeSessionQuality {
	return &fakeSessionQuality{plan: plan, watchStarted: make(chan struct{}, 4)}
}

func (fake *fakeSessionQuality) BuildConnectQuality(ctx context.Context, deviceID string) (ConnectQuality, error) {
	fake.mutex.Lock()
	fake.buildDevices = append(fake.buildDevices, deviceID)
	fake.mutex.Unlock()

	if fake.buildError != nil {
		return ConnectQuality{}, fake.buildError
	}

	return fake.plan, nil
}

func (fake *fakeSessionQuality) WatchSession(ctx context.Context, deviceID string, session *connector.ActiveConnection, plan ConnectQuality) {
	fake.mutex.Lock()
	fake.watches = append(fake.watches, watchRecord{deviceID: deviceID, session: session, plan: plan})
	fake.mutex.Unlock()

	fake.watchStarted <- struct{}{}

	<-ctx.Done()

	fake.isCtxCanceled.Store(true)
	fake.isWatchExited.Store(true)
}

// getWatches 返回 WatchSession 的全部调用记录。
func (fake *fakeSessionQuality) getWatches() []watchRecord {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]watchRecord(nil), fake.watches...)
}

// orderEmitter 在推送 desk:session-ended 时记录当时 WatchSession 是否已返回。
type orderEmitter struct {
	inner                EventEmitter
	quality              *fakeSessionQuality
	isWatchExitedAtEnded atomic.Bool
}

func (emitter *orderEmitter) Emit(name string, data ...any) bool {
	if name == EventSessionEnded {
		emitter.isWatchExitedAtEnded.Store(emitter.quality.isWatchExited.Load())
	}

	return emitter.inner.Emit(name, data...)
}

// useQuality 给已创建的服务注入假 SessionQuality，必须在 ConnectDevice 之前调用。
func (fix *fixture) useQuality(quality SessionQuality) {
	fix.service.mutex.Lock()
	defer fix.service.mutex.Unlock()

	fix.service.quality = quality
}

// newSmoothPlan 返回流畅档、副显示器的连接画质计划。
func newSmoothPlan() ConnectQuality {
	return ConnectQuality{
		Selection: quality.Selection{Preset: quality.PresetSmooth, Resolution: quality.Resolution{Width: 1920, Height: 1080}, FPS: 60, BitrateMbps: 10, Codec: quality.CodecH264},
		Requested: quality.Selection{Preset: quality.PresetHD},
		DisplayID: "display-2",
		IsRelay:   true,
	}
}

func TestConnectDeviceAppliesQualityArgs(t *testing.T) {
	fix := newFixture(t)
	plan := newSmoothPlan()
	fix.useQuality(newFakeSessionQuality(plan))

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	requests := fix.connection.getRequests()

	require.Len(t, requests, 1)
	assert.Equal(t, "display-2", requests[0].GetDisplayId())
	assert.Equal(t, desklinkv1.QualityPreset_QUALITY_PRESET_SMOOTH, requests[0].GetQualityPreset())
	assert.Equal(t, [][]string{quality.BuildMoonlightArgs(plan.Selection)}, fix.runner.getStreamArgs())
	assert.Zero(t, fix.runner.getPlainStarts())
}

func TestConnectDeviceStartsSessionWatch(t *testing.T) {
	fix := newFixture(t)
	plan := newSmoothPlan()
	fakeQuality := newFakeSessionQuality(plan)
	ordered := &orderEmitter{inner: fix.emitter, quality: fakeQuality}
	fix.service.emitter = ordered
	fix.useQuality(fakeQuality)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)
	<-fakeQuality.watchStarted

	watches := fakeQuality.getWatches()

	require.Len(t, watches, 1)
	assert.Equal(t, testDeviceID, watches[0].deviceID)
	assert.NotNil(t, watches[0].session)
	assert.Equal(t, plan, watches[0].plan)
	assert.False(t, fakeQuality.isWatchExited.Load(), "会话期间 WatchSession 持续运行")

	fix.waitForHandle(t, 0).exit(nil)
	fix.emitter.waitForCount(t, EventSessionEnded, 1)

	assert.True(t, fakeQuality.isCtxCanceled.Load(), "Moonlight 退出后 watch ctx 已取消")
	assert.True(t, ordered.isWatchExitedAtEnded.Load(), "推送 session-ended 前 WatchSession 已返回")
}

func TestConnectDeviceQualityBuildFailureStillConnects(t *testing.T) {
	fix := newFixture(t)
	fakeQuality := newFakeSessionQuality(ConnectQuality{})
	fakeQuality.buildError = errors.New("读取被控端信息失败")
	fix.useQuality(fakeQuality)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)
	<-fakeQuality.watchStarted

	finished, isFinished := fix.emitter.getNamed(EventConnectFinished)[0].(ConnectFinishedEvent)

	require.True(t, isFinished)
	assert.True(t, finished.IsSuccess)
	assert.Empty(t, fix.runner.getStreamArgs(), "构建失败时不传画质参数")
	assert.Equal(t, 1, fix.runner.getPlainStarts())

	requests := fix.connection.getRequests()

	require.Len(t, requests, 1)
	assert.Empty(t, requests[0].GetDisplayId())

	watches := fakeQuality.getWatches()

	require.Len(t, watches, 1)
	assert.Equal(t, ConnectQuality{}, watches[0].plan, "构建失败时 plan 为零值")
}

func TestConnectByDeviceCodeSendsRequestAndEmitsSuccess(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.ConnectByDeviceCode("541 995 352", "PC4WKYFT", ""))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	fix.connection.mutex.Lock()
	requests := append([]*desklinkv1.ConnectDeviceRequest(nil), fix.connection.requests...)
	fix.connection.mutex.Unlock()

	require.Len(t, requests, 1)
	assert.Equal(t, "541995352", requests[0].GetPeerDeviceCode())
	assert.Equal(t, "541995352", requests[0].GetDeviceId())
	assert.Equal(t, "PC4WKYFT", requests[0].GetCredential())
	assert.Equal(t, []any{
		ConnectFinishedEvent{DeviceID: "541995352", DeviceName: "办公室电脑", IsSuccess: true, Stage: "streaming"},
	}, fix.emitter.getNamed(EventConnectFinished))
}

func TestConnectByDeviceCodeRejectsInvalidArguments(t *testing.T) {
	fix := newFixture(t)

	require.Error(t, fix.service.ConnectByDeviceCode("", "PC4WKYFT", ""))
	require.Error(t, fix.service.ConnectByDeviceCode("54199535", "PC4WKYFT", ""))
	require.Error(t, fix.service.ConnectByDeviceCode("041995352", "PC4WKYFT", ""))
	require.Error(t, fix.service.ConnectByDeviceCode("54199535a", "PC4WKYFT", ""))
	require.Error(t, fix.service.ConnectByDeviceCode("541995352", "", ""))
	assert.Equal(t, 0, fix.connection.connectCalls)
}

func TestConnectByDeviceCodeReportsCredentialRejectedWithRemoteMessage(t *testing.T) {
	fix := newFixture(t)
	remoteError := connect.NewError(connect.CodeUnauthenticated, errors.New("验证码已过期，请向对方索取新的验证码"))
	detail, err := connect.NewErrorDetail(&desklinkv1.ConnectFailure{
		Reason: desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED,
	})
	require.NoError(t, err)
	remoteError.AddDetail(detail)

	fix.connection.connectFunc = func(_ context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
		return nil, remoteError
	}

	require.NoError(t, fix.service.ConnectByDeviceCode("541995352", "PC4WKYFT", ""))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	assert.Equal(t, []any{
		ConnectFinishedEvent{
			DeviceID:   "541995352",
			DeviceName: "541 995 352",
			Stage:      "identity",
			Reason:     "credential-rejected",
			Message:    "验证码已过期，请向对方索取新的验证码",
		},
	}, fix.emitter.getNamed(EventConnectFinished))
}

func TestConnectByDeviceCodeReportsCertificateUnverifiedWithFingerprint(t *testing.T) {
	fix := newFixture(t)
	fingerprint := strings.Repeat("CD", 32)
	remoteError := connect.NewError(connect.CodeFailedPrecondition, errors.New("对方电脑的证书与上次连接时不同"))
	detail, err := connect.NewErrorDetail(&desklinkv1.ConnectFailure{
		Reason:                     desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CERTIFICATE_UNVERIFIED,
		PeerCertificateFingerprint: fingerprint,
	})
	require.NoError(t, err)
	remoteError.AddDetail(detail)

	fix.connection.connectFunc = func(_ context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
		return nil, remoteError
	}

	require.NoError(t, fix.service.ConnectByDeviceCode("541995352", "secret-pass1", ""))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	assert.Equal(t, []any{
		ConnectFinishedEvent{
			DeviceID:                   "541995352",
			DeviceName:                 "541 995 352",
			Stage:                      "identity",
			Reason:                     "certificate-unverified",
			Message:                    "对方电脑的证书与上次连接时不同",
			PeerCertificateFingerprint: fingerprint,
		},
	}, fix.emitter.getNamed(EventConnectFinished))
}

func TestConnectByDeviceCodeEmitsDistinctResolveReasons(t *testing.T) {
	testCases := []struct {
		reason     desklinkv1.ConnectFailureReason
		wantReason string
		message    string
	}{
		{desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_DEVICE_NOT_FOUND, reasonDeviceNotFound, "设备 ID 541 995 352 不存在，请核对后重新输入；如果确认无误，请让对方打开 DeskLink 并与你连到同一局域网"},
		{desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, reasonPeerOffline, "541 995 352 已离线"},
		{desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED, reasonRemoteControlDisabled, "541 995 352 没有开启'允许被远程控制'"},
		{desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_INCOMPATIBLE_VERSION, reasonIncompatibleVersion, "对方的 DeskLink 版本过旧，请让对方升级到最新版本后再连接"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.wantReason, func(t *testing.T) {
			fix := newFixture(t)
			failure := newFailure(t, testCase.reason, "")
			fix.connection.connectFunc = func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
				return nil, failure
			}

			require.NoError(t, fix.service.ConnectByDeviceCode("541995352", "PC4WKYFT", ""))
			fix.emitter.waitForCount(t, EventConnectFinished, 1)

			event, isEvent := fix.emitter.getNamed(EventConnectFinished)[0].(ConnectFinishedEvent)

			require.True(t, isEvent)
			assert.Equal(t, testCase.message, event.Message)
			assert.Equal(t, testCase.wantReason, event.Reason)
		})
	}
}

func TestConnectByDeviceCodeAppliesQualityArgsAndDisplay(t *testing.T) {
	fix := newFixture(t)
	plan := newSmoothPlan()
	fakeQuality := newFakeSessionQuality(plan)
	fix.useQuality(fakeQuality)

	require.NoError(t, fix.service.ConnectByDeviceCode("541995352", "PC4WKYFT", ""))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)
	<-fakeQuality.watchStarted

	requests := fix.connection.getRequests()

	require.Len(t, requests, 1)
	assert.Equal(t, "541995352", requests[0].GetPeerDeviceCode())
	assert.Equal(t, "PC4WKYFT", requests[0].GetCredential())
	assert.Equal(t, "display-2", requests[0].GetDisplayId())
	assert.Equal(t, desklinkv1.QualityPreset_QUALITY_PRESET_SMOOTH, requests[0].GetQualityPreset())
	assert.Equal(t, [][]string{quality.BuildMoonlightArgs(plan.Selection)}, fix.runner.getStreamArgs())
	assert.Zero(t, fix.runner.getPlainStarts())
	assert.Equal(t, []string{"541995352"}, fakeQuality.buildDevices)
}

func TestConnectByDeviceCodeQualityUnavailableLogsInfoInsteadOfWarn(t *testing.T) {
	fix := newFixture(t)
	fakeQuality := newFakeSessionQuality(ConnectQuality{})
	fakeQuality.buildError = ErrConnectQualityUnavailable
	fix.useQuality(fakeQuality)

	var logOutput bytes.Buffer

	fix.service.logger = slog.New(slog.NewTextHandler(&logOutput, nil))

	require.NoError(t, fix.service.ConnectByDeviceCode("541995352", "PC4WKYFT", ""))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)
	<-fakeQuality.watchStarted

	assert.Equal(t, 1, fix.runner.getPlainStarts())
	assert.NotContains(t, logOutput.String(), "level=WARN")
	assert.NotContains(t, logOutput.String(), "构建连接画质失败")
	assert.Equal(t, 1, strings.Count(logOutput.String(), "level=INFO msg=局域网直连按默认画质连接"))
}

func TestConnectByDeviceCodeQualityBuildFailureConnectsWithDefaultsAndWarnsOnce(t *testing.T) {
	fix := newFixture(t)
	fakeQuality := newFakeSessionQuality(ConnectQuality{})
	fakeQuality.buildError = errors.New("读取被控端信息失败")
	fix.useQuality(fakeQuality)

	var logOutput bytes.Buffer

	fix.service.logger = slog.New(slog.NewTextHandler(&logOutput, nil))

	require.NoError(t, fix.service.ConnectByDeviceCode("541995352", "PC4WKYFT", ""))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)
	<-fakeQuality.watchStarted

	finished, isFinished := fix.emitter.getNamed(EventConnectFinished)[0].(ConnectFinishedEvent)

	require.True(t, isFinished)
	assert.True(t, finished.IsSuccess)
	assert.Empty(t, fix.runner.getStreamArgs(), "构建失败时不传画质参数")
	assert.Equal(t, 1, fix.runner.getPlainStarts())

	requests := fix.connection.getRequests()

	require.Len(t, requests, 1)
	assert.Empty(t, requests[0].GetDisplayId())
	assert.Equal(t, 1, strings.Count(logOutput.String(), "构建连接画质失败"), "同一次连接只记录一次降级日志")
}
