// 连接编排流程的单元测试，使用假 ConnectionService 与假 Moonlight 启动器
// 创建日期：2026-12-05
// 修改日期：2026-12-13

package connector

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/moonlight"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// 编译期核验假客户端完整实现 ConnectionServiceClient，接口新增方法时在此处报错。
var _ desklinkv1connect.ConnectionServiceClient = (*fakeClient)(nil)

// testWait 是等待异步结果的上限，只在测试失败时才会耗尽。
const testWait = 2 * time.Second

// testDeviceID 是测试用的对端设备 ID。
const testDeviceID = "node-b"

// fakeClient 是可编排的假 ConnectionService 客户端。
type fakeClient struct {
	mutex           sync.Mutex
	connectResponse *desklinkv1.ConnectDeviceResponse
	connectError    error
	connectFunc     func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error)
	connectRequests []*desklinkv1.ConnectDeviceRequest
	pairFunc        func(ctx context.Context) error
	endError        error
	pairCallCount   int
	pairDeviceIDs   []string
	pairUniqueIDs   []string
	endCallCount    int
	endDeviceIDs    []string
	forgetError     error
	forgetCallCount int
	forgetDeviceIDs []string

	// peerHostInfoResponse 与 peerHostInfoError 控制 GetPeerHostInfo 的返回，两者都为空时返回空快照。
	peerHostInfoResponse *desklinkv1.GetPeerHostInfoResponse
	peerHostInfoError    error

	// forgetCanceledCount 记录收到时 ctx 已取消的 ForgetPairing 调用次数。
	forgetCanceledCount int
}

func (fake *fakeClient) ConnectDevice(ctx context.Context, request *connect.Request[desklinkv1.ConnectDeviceRequest]) (*connect.Response[desklinkv1.ConnectDeviceResponse], error) {
	fake.mutex.Lock()
	fake.connectRequests = append(fake.connectRequests, request.Msg)
	fake.mutex.Unlock()

	if fake.connectFunc != nil {
		response, err := fake.connectFunc(ctx)

		if err != nil {
			return nil, err
		}

		return connect.NewResponse(response), nil
	}

	if fake.connectError != nil {
		return nil, fake.connectError
	}

	return connect.NewResponse(fake.connectResponse), nil
}

func (fake *fakeClient) PairDevice(ctx context.Context, request *connect.Request[desklinkv1.PairDeviceRequest]) (*connect.Response[desklinkv1.PairDeviceResponse], error) {
	fake.mutex.Lock()
	fake.pairCallCount++
	fake.pairDeviceIDs = append(fake.pairDeviceIDs, request.Msg.GetDeviceId())
	fake.pairUniqueIDs = append(fake.pairUniqueIDs, request.Msg.GetClientUniqueId())
	fake.mutex.Unlock()

	if fake.pairFunc != nil {
		if err := fake.pairFunc(ctx); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.PairDeviceResponse{}), nil
}

func (fake *fakeClient) EndConnection(ctx context.Context, request *connect.Request[desklinkv1.EndConnectionRequest]) (*connect.Response[desklinkv1.EndConnectionResponse], error) {
	fake.mutex.Lock()
	fake.endCallCount++
	fake.endDeviceIDs = append(fake.endDeviceIDs, request.Msg.GetDeviceId())
	fake.mutex.Unlock()

	if fake.endError != nil {
		return nil, fake.endError
	}

	return connect.NewResponse(&desklinkv1.EndConnectionResponse{}), nil
}

func (fake *fakeClient) ForgetPairing(ctx context.Context, request *connect.Request[desklinkv1.ForgetPairingRequest]) (*connect.Response[desklinkv1.ForgetPairingResponse], error) {
	fake.mutex.Lock()
	fake.forgetCallCount++
	fake.forgetDeviceIDs = append(fake.forgetDeviceIDs, request.Msg.GetDeviceId())
	fake.mutex.Unlock()

	if ctxError := ctx.Err(); ctxError != nil {
		fake.mutex.Lock()
		fake.forgetCanceledCount++
		fake.mutex.Unlock()

		return nil, ctxError
	}

	if fake.forgetError != nil {
		return nil, fake.forgetError
	}

	return connect.NewResponse(&desklinkv1.ForgetPairingResponse{}), nil
}

func (fake *fakeClient) GetPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.GetPeerHostInfoRequest]) (*connect.Response[desklinkv1.GetPeerHostInfoResponse], error) {
	if fake.peerHostInfoError != nil {
		return nil, fake.peerHostInfoError
	}

	if fake.peerHostInfoResponse != nil {
		return connect.NewResponse(fake.peerHostInfoResponse), nil
	}

	return connect.NewResponse(&desklinkv1.GetPeerHostInfoResponse{}), nil
}

func (fake *fakeClient) WatchPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.WatchPeerHostInfoRequest]) (*connect.ServerStreamForClient[desklinkv1.WatchPeerHostInfoResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("测试替身未实现 WatchPeerHostInfo"))
}

func (fake *fakeClient) SwitchPeerDisplay(ctx context.Context, request *connect.Request[desklinkv1.SwitchPeerDisplayRequest]) (*connect.Response[desklinkv1.SwitchPeerDisplayResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("测试替身未实现 SwitchPeerDisplay"))
}

func (fake *fakeClient) getEndCallCount() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.endCallCount
}

func (fake *fakeClient) getForgetCallCount() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.forgetCallCount
}

func (fake *fakeClient) getForgetCanceledCount() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.forgetCanceledCount
}

func (fake *fakeClient) getForgetDeviceIDs() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]string(nil), fake.forgetDeviceIDs...)
}

func (fake *fakeClient) getPairCallCount() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.pairCallCount
}

// fakeRunner 是可编排的假 Moonlight 启动器。
type fakeRunner struct {
	mutex          sync.Mutex
	pairFunc       func(ctx context.Context) error
	streamError    error
	handle         *fakeHandle
	pairCalls      []string
	streamCalls    []string
	pairCallCount  int
	streamCallSeen bool

	// streamArgs 记录每次 StreamWithArgs 收到的参数，queuedHandles 非空时依次作为返回的进程。
	streamArgs    [][]string
	queuedHandles []*fakeHandle
}

func (fake *fakeRunner) Pair(ctx context.Context, address string, pin string) error {
	fake.mutex.Lock()
	fake.pairCallCount++
	fake.pairCalls = append(fake.pairCalls, address+"|"+pin)
	fake.mutex.Unlock()

	if fake.pairFunc != nil {
		return fake.pairFunc(ctx)
	}

	return nil
}

func (fake *fakeRunner) Stream(ctx context.Context, address string, appName string) (StreamHandle, error) {
	fake.mutex.Lock()
	fake.streamCallSeen = true
	fake.streamCalls = append(fake.streamCalls, address+"|"+appName)
	fake.mutex.Unlock()

	if fake.streamError != nil {
		return nil, fake.streamError
	}

	return fake.handle, nil
}

func (fake *fakeRunner) StreamWithArgs(ctx context.Context, address string, appName string, extraArgs []string) (StreamHandle, error) {
	fake.mutex.Lock()
	fake.streamCallSeen = true
	fake.streamCalls = append(fake.streamCalls, address+"|"+appName)
	fake.streamArgs = append(fake.streamArgs, append([]string(nil), extraArgs...))

	var queued *fakeHandle

	if len(fake.queuedHandles) > 0 {
		queued = fake.queuedHandles[0]
		fake.queuedHandles = fake.queuedHandles[1:]
	}

	fake.mutex.Unlock()

	if fake.streamError != nil {
		return nil, fake.streamError
	}

	if queued != nil {
		return queued, nil
	}

	return fake.handle, nil
}

func (fake *fakeRunner) getStreamCallSeen() bool {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.streamCallSeen
}

// fakeHandle 是假串流进程，Stop 或 exit 都会让 Wait 返回。
type fakeHandle struct {
	exited        chan struct{}
	exitOnce      sync.Once
	stopCallCount int
	mutex         sync.Mutex
	waitError     error
}

func newFakeHandle() *fakeHandle {
	return &fakeHandle{exited: make(chan struct{})}
}

func (handle *fakeHandle) exit() {
	handle.exitOnce.Do(func() { close(handle.exited) })
}

func (handle *fakeHandle) Wait() error {
	<-handle.exited

	return handle.waitError
}

func (handle *fakeHandle) Stop() error {
	handle.mutex.Lock()
	handle.stopCallCount++
	handle.mutex.Unlock()
	handle.exit()

	return nil
}

func (handle *fakeHandle) getStopCallCount() int {
	handle.mutex.Lock()
	defer handle.mutex.Unlock()

	return handle.stopCallCount
}

// newUnpairedClient 创建尚未配对的假服务端，返回设备名为 办公室电脑。
func newUnpairedClient() *fakeClient {
	return &fakeClient{connectResponse: &desklinkv1.ConnectDeviceResponse{
		MoonlightAddress: "127.0.0.1:47984",
		IsPaired:         false,
		PairingPin:       "4821",
		DeviceName:       "办公室电脑",
	}}
}

// newPairedClient 创建已配对的假服务端。
func newPairedClient() *fakeClient {
	return &fakeClient{connectResponse: &desklinkv1.ConnectDeviceResponse{
		MoonlightAddress: "127.0.0.1:47984",
		IsPaired:         true,
		DeviceName:       "办公室电脑",
	}}
}

// recordStages 返回记录上报步骤的函数与读取结果的函数。
func recordStages() (ProgressReporter, func() []Stage) {
	var mutex sync.Mutex
	var stages []Stage

	report := func(stage Stage) {
		mutex.Lock()
		defer mutex.Unlock()

		stages = append(stages, stage)
	}
	read := func() []Stage {
		mutex.Lock()
		defer mutex.Unlock()

		return append([]Stage(nil), stages...)
	}

	return report, read
}

// newFailure 创建带 ConnectFailure 详情的 connect 错误。
func newFailure(t *testing.T, code connect.Code, reason desklinkv1.ConnectFailureReason, busyClientName string) error {
	t.Helper()

	connectErr := connect.NewError(code, errors.New("服务端错误"))
	detail, err := connect.NewErrorDetail(&desklinkv1.ConnectFailure{
		Reason:         reason,
		BusyClientName: busyClientName,
	})
	require.NoError(t, err)
	connectErr.AddDetail(detail)

	return connectErr
}

func TestConnectReportsFourStagesInOrderWhenUnpaired(t *testing.T) {
	client := newUnpairedClient()
	runner := &fakeRunner{handle: newFakeHandle()}
	report, readStages := recordStages()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", report)

	require.NoError(t, err)
	assert.Equal(t, []Stage{StageCheckNetwork, StageVerifyIdentity, StagePairing, StageStartStream}, readStages())
	assert.Equal(t, []string{"127.0.0.1:47984|4821"}, runner.pairCalls)
	assert.Equal(t, []string{"127.0.0.1:47984|Desktop"}, runner.streamCalls)
	assert.Equal(t, 1, client.getPairCallCount())
	assert.Equal(t, 0, client.getEndCallCount())
	assert.Equal(t, "办公室电脑", active.DeviceName())
	assert.Equal(t, testDeviceID, active.DeviceID())
}

func TestConnectSkipsPairingWhenAlreadyPaired(t *testing.T) {
	client := newPairedClient()
	runner := &fakeRunner{handle: newFakeHandle()}
	report, readStages := recordStages()

	_, err := New(client, runner).Connect(context.Background(), testDeviceID, "", report)

	require.NoError(t, err)
	assert.Equal(t, []Stage{StageCheckNetwork, StageVerifyIdentity, StageStartStream}, readStages())
	assert.Zero(t, runner.pairCallCount)
	assert.Zero(t, client.getPairCallCount())
	assert.Zero(t, client.getForgetCallCount())
}

// preparingRunner 是会核对 Moonlight 已保存主机的假启动器。
type preparingRunner struct {
	fakeRunner
	isHostPaired bool
	prepareError error
	// events 按顺序记录核对、配对与串流调用，用来检查核对发生在配对之前。
	events []string
}

func (runner *preparingRunner) PrepareHost(ctx context.Context, address string) (bool, error) {
	runner.mutex.Lock()
	runner.events = append(runner.events, "prepare|"+address)
	runner.mutex.Unlock()

	return runner.isHostPaired, runner.prepareError
}

func (runner *preparingRunner) Pair(ctx context.Context, address string, pin string) error {
	runner.mutex.Lock()
	runner.events = append(runner.events, "pair|"+address)
	runner.mutex.Unlock()

	return runner.fakeRunner.Pair(ctx, address, pin)
}

func TestConnectRepairsWhenMoonlightHasNoPairingForHost(t *testing.T) {
	responses := []*desklinkv1.ConnectDeviceResponse{
		{
			MoonlightAddress: "127.0.0.1:44989",
			IsPaired:         true,
			DeviceName:       "办公室电脑",
		},

		{
			MoonlightAddress: "127.0.0.1:44989",
			IsPaired:         false,
			PairingPin:       "4821",
			DeviceName:       "办公室电脑",
		},
	}
	client := &fakeClient{}
	client.connectFunc = func(ctx context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
		client.mutex.Lock()
		defer client.mutex.Unlock()

		response := responses[0]
		responses = responses[1:]

		return response, nil
	}
	runner := &preparingRunner{fakeRunner: fakeRunner{handle: newFakeHandle()}}

	_, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.NoError(t, err)
	assert.Len(t, client.connectRequests, 2, "被控端记录已配对但 Moonlight 没有该主机的配对，必须重新申请会话并配对")
	assert.Equal(t, []string{testDeviceID}, client.getForgetDeviceIDs())
	assert.Equal(t, 1, client.getEndCallCount())
	assert.Equal(t, []string{"127.0.0.1:44989|4821"}, runner.pairCalls)
	assert.True(t, runner.getStreamCallSeen())
}

func TestConnectChecksMoonlightHostBeforePairing(t *testing.T) {
	runner := &preparingRunner{fakeRunner: fakeRunner{handle: newFakeHandle()}}

	_, err := New(newUnpairedClient(), runner).Connect(context.Background(), testDeviceID, "", nil)

	require.NoError(t, err)
	assert.Equal(t, []string{"prepare|127.0.0.1:47984", "pair|127.0.0.1:47984"}, runner.events)
}

func TestConnectStreamsWhenMoonlightHostCheckFails(t *testing.T) {
	client := newPairedClient()
	runner := &preparingRunner{fakeRunner: fakeRunner{handle: newFakeHandle()}, prepareError: errors.New("读取 serverinfo 失败")}

	_, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.NoError(t, err)
	assert.Zero(t, client.getForgetCallCount())
	assert.True(t, runner.getStreamCallSeen())
}

func TestConnectAcceptsNilReporter(t *testing.T) {
	_, err := New(newPairedClient(), &fakeRunner{handle: newFakeHandle()}).Connect(context.Background(), testDeviceID, "", nil)

	assert.NoError(t, err)
}

func TestConnectCancelsPairDeviceAndEndsConnectionWhenMoonlightPairFails(t *testing.T) {
	client := newUnpairedClient()
	pairDeviceCanceled := make(chan struct{})
	client.pairFunc = func(ctx context.Context) error {
		<-ctx.Done()
		close(pairDeviceCanceled)

		return ctx.Err()
	}
	runner := &fakeRunner{
		handle: newFakeHandle(),
		pairFunc: func(ctx context.Context) error {
			return moonlight.ErrPairFailed
		},
	}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.Nil(t, active)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StagePairing, connectError.Stage)
	assert.Equal(t, ReasonPairingFailed, connectError.Reason)
	assert.ErrorIs(t, err, moonlight.ErrPairFailed)

	select {
	case <-pairDeviceCanceled:
	case <-time.After(testWait):
		t.Fatal("PairDevice 没有被取消")
	}

	assert.Equal(t, 1, client.getEndCallCount())
	assert.Equal(t, []string{testDeviceID}, client.endDeviceIDs)
	assert.False(t, runner.getStreamCallSeen())
}

func TestConnectCancelsMoonlightPairAndEndsConnectionWhenPairDeviceFails(t *testing.T) {
	client := newUnpairedClient()
	client.pairFunc = func(ctx context.Context) error {
		return newFailure(t, connect.CodeDeadlineExceeded, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PAIRING_TIMEOUT, "")
	}
	moonlightPairCanceled := make(chan struct{})
	runner := &fakeRunner{
		handle: newFakeHandle(),
		pairFunc: func(ctx context.Context) error {
			<-ctx.Done()
			close(moonlightPairCanceled)

			return ctx.Err()
		},
	}

	_, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, ReasonPairingTimeout, connectError.Reason)
	assert.Equal(t, "自动配对超时，请重试；多次失败可导出诊断信息", connectError.Message)

	select {
	case <-moonlightPairCanceled:
	case <-time.After(testWait):
		t.Fatal("Moonlight 配对没有被取消")
	}

	assert.Equal(t, 1, client.getEndCallCount())
	assert.False(t, runner.getStreamCallSeen())
}

func TestConnectRequiresBothPairingSidesToSucceed(t *testing.T) {
	client := newUnpairedClient()
	releasePairDevice := make(chan struct{})
	client.pairFunc = func(ctx context.Context) error {
		<-releasePairDevice

		return nil
	}
	runner := &fakeRunner{handle: newFakeHandle()}

	connected := make(chan error, 1)

	go func() {
		_, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)
		connected <- err
	}()

	select {
	case unexpected := <-connected:
		t.Fatalf("PairDevice 未完成时不应继续串流: %v", unexpected)
	case <-time.After(100 * time.Millisecond):
	}

	assert.False(t, runner.getStreamCallSeen())

	close(releasePairDevice)

	select {
	case err := <-connected:
		assert.NoError(t, err)
	case <-time.After(testWait):
		t.Fatal("两侧都完成后 Connect 没有返回")
	}
}

func TestConnectReturnsPairingTimeoutWhenDeadlineExceeded(t *testing.T) {
	client := newUnpairedClient()
	client.pairFunc = func(ctx context.Context) error {
		<-ctx.Done()

		return ctx.Err()
	}
	runner := &fakeRunner{
		handle: newFakeHandle(),
		pairFunc: func(ctx context.Context) error {
			<-ctx.Done()

			return ctx.Err()
		},
	}
	deskConnector := New(client, runner)
	deskConnector.pairingTimeout = 100 * time.Millisecond

	_, err := deskConnector.Connect(context.Background(), testDeviceID, "", nil)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StagePairing, connectError.Stage)
	assert.Equal(t, ReasonPairingTimeout, connectError.Reason)
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestPairingTimeoutDefaultIsSeventySeconds(t *testing.T) {
	deskConnector := New(newPairedClient(), &fakeRunner{})

	assert.Equal(t, 70*time.Second, deskConnector.pairingTimeout)
}

func TestConnectMapsConnectDeviceFailuresToMessages(t *testing.T) {
	tests := []struct {
		name        string
		reason      desklinkv1.ConnectFailureReason
		busyName    string
		wantStage   Stage
		wantReason  Reason
		wantMessage string
	}{
		{"对端不在线", desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", StageCheckNetwork, ReasonPeerOffline, "node-b 已离线"},
		{"对端关闭被控", desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED, "", StageVerifyIdentity, ReasonRemoteControlDisabled, "node-b 没有开启'允许被远程控制'"},
		{"账号不一致", desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_ACCOUNT_MISMATCH, "", StageVerifyIdentity, ReasonAccountMismatch, "node-b 不属于当前账号，请改用连接码连接"},
		{"对端正被控", desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, "客厅电脑", StageVerifyIdentity, ReasonPeerBusy, "node-b 正在被 客厅电脑 控制"},
		{"对端缺权限", desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_PERMISSION_MISSING, "", StageVerifyIdentity, ReasonPeerPermissionMissing, "node-b 尚未授予屏幕录制或辅助功能权限，请在那台电脑上打开 DeskLink 完成授权"},
		{"配对超时", desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PAIRING_TIMEOUT, "", StagePairing, ReasonPairingTimeout, "自动配对超时，请重试；多次失败可导出诊断信息"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			client := &fakeClient{connectError: newFailure(t, connect.CodeFailedPrecondition, testCase.reason, testCase.busyName)}

			active, err := New(client, &fakeRunner{}).Connect(context.Background(), testDeviceID, "", nil)

			require.Nil(t, active)

			var connectError *ConnectError
			require.ErrorAs(t, err, &connectError)
			assert.Equal(t, testCase.wantStage, connectError.Stage)
			assert.Equal(t, testCase.wantReason, connectError.Reason)
			assert.Equal(t, testCase.wantMessage, connectError.Message)
			assert.Equal(t, testCase.wantMessage, err.Error())
			assert.Equal(t, 1, client.getEndCallCount())
		})
	}
}

func TestConnectFailureMessageUsesRequestedDeviceName(t *testing.T) {
	client := &fakeClient{connectError: newFailure(t, connect.CodeFailedPrecondition, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "")}

	_, err := New(client, &fakeRunner{}).Connect(context.Background(), testDeviceID, "家里 NUC", nil)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, "家里 NUC 已离线", connectError.Message)
	assert.Equal(t, []string{testDeviceID}, client.endDeviceIDs, "清理会话仍使用设备 ID")
}

func TestConnectFailureMessageFallsBackToDeviceIDWhenNameEmpty(t *testing.T) {
	client := &fakeClient{connectError: newFailure(t, connect.CodeFailedPrecondition, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "")}

	_, err := New(client, &fakeRunner{}).Connect(context.Background(), testDeviceID, "", nil)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, "node-b 已离线", connectError.Message)
}

func TestConnectActiveConnectionPrefersResponseDeviceName(t *testing.T) {
	client := newPairedClient()
	runner := &fakeRunner{handle: newFakeHandle()}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "家里 NUC", nil)

	require.NoError(t, err)
	assert.Equal(t, "办公室电脑", active.DeviceName(), "响应带设备名时以响应为准")
}

func TestConnectActiveConnectionFallsBackToRequestedDeviceName(t *testing.T) {
	client := &fakeClient{connectResponse: &desklinkv1.ConnectDeviceResponse{
		MoonlightAddress: "127.0.0.1:47984",
		IsPaired:         true,
	}}
	runner := &fakeRunner{handle: newFakeHandle()}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "家里 NUC", nil)

	require.NoError(t, err)
	assert.Equal(t, "家里 NUC", active.DeviceName(), "响应没有设备名时使用传入的设备名")
}

func TestConnectReturnsLaunchFailedMessageWhenStreamFails(t *testing.T) {
	client := newPairedClient()
	runner := &fakeRunner{streamError: moonlight.ErrStreamLaunchFailed}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.Nil(t, active)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StageStartStream, connectError.Stage)
	assert.Equal(t, ReasonMoonlightLaunchFailed, connectError.Reason)
	assert.Equal(t, "画面组件启动失败，请重新安装 DeskLink 或导出诊断信息", connectError.Message)
	assert.ErrorIs(t, err, moonlight.ErrStreamLaunchFailed)
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestConnectShowsPreflightMessageWhenStreamUnavailable(t *testing.T) {
	client := newPairedClient()
	failure := &moonlight.StreamFailure{Message: "对方电脑正在串流应用 Steam Big Picture，请在对方电脑上结束后重试"}
	runner := &fakeRunner{streamError: failure}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.Nil(t, active)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StageStartStream, connectError.Stage)
	assert.Equal(t, ReasonStreamFailed, connectError.Reason)
	assert.Equal(t, failure.Message, connectError.Message)
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestActiveConnectionWaitReturnsStreamFailureMessage(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	handle.waitError = &moonlight.StreamFailure{Message: "网络状况不佳，画面无法连续传输，连接已中断；可降低画质后重试"}
	runner := &fakeRunner{handle: handle}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.NoError(t, err)
	handle.exit()

	waitError := active.Wait()

	require.Error(t, waitError)
	assert.Equal(t, "网络状况不佳，画面无法连续传输，连接已中断；可降低画质后重试", waitError.Error(), "会话结束事件直接显示该文案")
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestConnectUsesDeviceNameFromResponseWhenPairDeviceFails(t *testing.T) {
	client := newUnpairedClient()
	client.pairFunc = func(ctx context.Context) error {
		return newFailure(t, connect.CodeAborted, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, "客厅电脑")
	}
	runner := &fakeRunner{
		handle: newFakeHandle(),
		pairFunc: func(ctx context.Context) error {
			<-ctx.Done()

			return ctx.Err()
		},
	}

	_, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, "办公室电脑 正在被 客厅电脑 控制", connectError.Message)
}

func TestConnectUsesDeviceIDWhenResponseHasNoDeviceName(t *testing.T) {
	client := newUnpairedClient()
	client.connectResponse.DeviceName = ""
	runner := &fakeRunner{handle: newFakeHandle(), pairFunc: func(ctx context.Context) error {
		<-ctx.Done()

		return ctx.Err()
	}}
	client.pairFunc = func(ctx context.Context) error {
		return newFailure(t, connect.CodeFailedPrecondition, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED, "")
	}

	_, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, "node-b 没有开启'允许被远程控制'", connectError.Message)
}

func TestConnectReturnsUnknownReasonWhenErrorHasNoDetail(t *testing.T) {
	client := &fakeClient{connectError: connect.NewError(connect.CodeUnavailable, errors.New("tailnet 未启动"))}

	_, err := New(client, &fakeRunner{}).Connect(context.Background(), testDeviceID, "", nil)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, ReasonUnknown, connectError.Reason)
	assert.Equal(t, StageCheckNetwork, connectError.Stage)
	assert.Equal(t, "node-b 连接失败，请重试；多次失败可导出诊断信息", connectError.Message)
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestConnectReturnsCancelErrorWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	client := &fakeClient{
		connectFunc: func(callCtx context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
			cancel()
			<-callCtx.Done()

			return nil, callCtx.Err()
		},
	}

	_, err := New(client, &fakeRunner{}).Connect(ctx, testDeviceID, "", nil)

	require.ErrorIs(t, err, context.Canceled)

	var connectError *ConnectError
	assert.False(t, errors.As(err, &connectError))
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestWaitEndsConnectionAfterMoonlightExits(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	active, err := New(client, &fakeRunner{handle: handle}).Connect(context.Background(), testDeviceID, "", nil)
	require.NoError(t, err)

	waited := make(chan error, 1)

	go func() {
		waited <- active.Wait()
	}()

	select {
	case unexpected := <-waited:
		t.Fatalf("Moonlight 未退出时 Wait 不应返回: %v", unexpected)
	case <-time.After(100 * time.Millisecond):
	}

	assert.Equal(t, 0, client.getEndCallCount())

	handle.exit()

	select {
	case waitErr := <-waited:
		assert.NoError(t, waitErr)
	case <-time.After(testWait):
		t.Fatal("Moonlight 退出后 Wait 没有返回")
	}

	assert.Equal(t, 1, client.getEndCallCount())
	assert.Equal(t, []string{testDeviceID}, client.endDeviceIDs)
}

func TestWaitReturnsProcessAndEndConnectionErrors(t *testing.T) {
	client := newPairedClient()
	client.endError = connect.NewError(connect.CodeInternal, errors.New("清理失败"))
	handle := newFakeHandle()
	handle.waitError = errors.New("exit status 3")
	handle.exit()
	active, err := New(client, &fakeRunner{handle: handle}).Connect(context.Background(), testDeviceID, "", nil)
	require.NoError(t, err)

	waitErr := active.Wait()

	require.Error(t, waitErr)
	assert.Contains(t, waitErr.Error(), "exit status 3")
	assert.Contains(t, waitErr.Error(), "结束连接失败")
}

func TestStopTerminatesMoonlightAndEndsConnectionOnce(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	active, err := New(client, &fakeRunner{handle: handle}).Connect(context.Background(), testDeviceID, "", nil)
	require.NoError(t, err)

	require.NoError(t, active.Stop())
	require.NoError(t, active.Stop())

	assert.Equal(t, 2, handle.getStopCallCount())
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestWaitAndStopTogetherEndConnectionOnce(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	active, err := New(client, &fakeRunner{handle: handle}).Connect(context.Background(), testDeviceID, "", nil)
	require.NoError(t, err)

	waited := make(chan error, 1)

	go func() {
		waited <- active.Wait()
	}()

	require.NoError(t, active.Stop())

	select {
	case waitErr := <-waited:
		assert.NoError(t, waitErr)
	case <-time.After(testWait):
		t.Fatal("Stop 之后 Wait 没有返回")
	}

	assert.Equal(t, 1, client.getEndCallCount())
}

func TestMoonlightRunnerReturnsNilHandleWhenStreamFails(t *testing.T) {
	launcher := moonlight.NewLauncher(moonlight.Options{
		BinaryPath: filepath.Join(t.TempDir(), "missing"),
		ConfigDir:  t.TempDir(),
	})

	handle, err := NewMoonlightRunner(launcher).Stream(context.Background(), "127.0.0.1:47984", moonlight.DefaultAppName)

	require.ErrorIs(t, err, moonlight.ErrStreamLaunchFailed)
	assert.True(t, handle == nil)
}

func TestMoonlightRunnerPairReturnsLaunchFailedWhenBinaryMissing(t *testing.T) {
	launcher := moonlight.NewLauncher(moonlight.Options{
		BinaryPath: filepath.Join(t.TempDir(), "missing"),
		ConfigDir:  t.TempDir(),
	})

	err := NewMoonlightRunner(launcher).Pair(context.Background(), "127.0.0.1:47989", "4821")

	require.ErrorIs(t, err, moonlight.ErrStreamLaunchFailed)
	assert.NotContains(t, err.Error(), "4821")
}

func TestConnectEndsConnectionWhenMoonlightConfigDirUnavailable(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	launcher := moonlight.NewLauncher(moonlight.Options{
		BinaryPath: filepath.Join(t.TempDir(), "missing"),
		ConfigDir:  filepath.Join(blocker, "moonlight"),
	})
	client := newPairedClient()
	stages, getStages := recordStages()

	active, err := New(client, NewMoonlightRunner(launcher)).Connect(context.Background(), testDeviceID, "", stages)

	require.Nil(t, active)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StageStartStream, connectError.Stage)
	assert.Equal(t, ReasonUnknown, connectError.Reason)
	assert.NotErrorIs(t, err, moonlight.ErrStreamLaunchFailed)
	assert.Equal(t, []Stage{StageCheckNetwork, StageVerifyIdentity, StageStartStream}, getStages())
	assert.Equal(t, 1, client.getEndCallCount())
	assert.Equal(t, []string{testDeviceID}, client.endDeviceIDs)
}

func TestStageStringsMatchProgressNames(t *testing.T) {
	assert.Equal(t, "检查网络", StageCheckNetwork.String())
	assert.Equal(t, "验证身份", StageVerifyIdentity.String())
	assert.Equal(t, "配对", StagePairing.String())
	assert.Equal(t, "启动画面", StageStartStream.String())
}

func TestConnectEndsConnectionWhenMoonlightPairSucceedsButPairDeviceFails(t *testing.T) {
	client := newUnpairedClient()
	moonlightPaired := make(chan struct{})
	client.pairFunc = func(ctx context.Context) error {
		<-moonlightPaired

		return newFailure(t, connect.CodeDeadlineExceeded, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PAIRING_TIMEOUT, "")
	}
	runner := &fakeRunner{
		handle: newFakeHandle(),
		pairFunc: func(ctx context.Context) error {
			close(moonlightPaired)

			return nil
		},
	}
	report, readStages := recordStages()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", report)

	require.Nil(t, active)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StagePairing, connectError.Stage)
	assert.Equal(t, ReasonPairingTimeout, connectError.Reason)
	assert.Equal(t, []Stage{StageCheckNetwork, StageVerifyIdentity, StagePairing}, readStages())
	assert.False(t, runner.getStreamCallSeen())
	assert.Equal(t, 1, client.getPairCallCount())
	assert.Equal(t, 1, client.getEndCallCount())
	assert.Equal(t, []string{testDeviceID}, client.endDeviceIDs)
}

func TestConnectEndsConnectionWhenPairDeviceSucceedsButMoonlightPairFails(t *testing.T) {
	client := newUnpairedClient()
	pairDeviceDone := make(chan struct{})
	client.pairFunc = func(ctx context.Context) error {
		close(pairDeviceDone)

		return nil
	}
	runner := &fakeRunner{
		handle: newFakeHandle(),
		pairFunc: func(ctx context.Context) error {
			<-pairDeviceDone

			return moonlight.ErrPairFailed
		},
	}
	report, readStages := recordStages()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", report)

	require.Nil(t, active)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StagePairing, connectError.Stage)
	assert.Equal(t, ReasonPairingFailed, connectError.Reason)
	assert.ErrorIs(t, err, moonlight.ErrPairFailed)
	assert.Equal(t, []Stage{StageCheckNetwork, StageVerifyIdentity, StagePairing}, readStages())
	assert.False(t, runner.getStreamCallSeen())
	assert.Equal(t, 1, client.getEndCallCount())
	assert.Equal(t, 1, client.getForgetCallCount())
}

func TestConnectForgetsPairingWhenPairDeviceSucceedsButMoonlightPairFails(t *testing.T) {
	client := newUnpairedClient()
	pairDeviceDone := make(chan struct{})
	client.pairFunc = func(ctx context.Context) error {
		close(pairDeviceDone)

		return nil
	}
	runner := &fakeRunner{
		handle: newFakeHandle(),
		pairFunc: func(ctx context.Context) error {
			<-pairDeviceDone

			return moonlight.ErrPairFailed
		},
	}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.Nil(t, active)
	require.Error(t, err)
	assert.Equal(t, 1, client.getForgetCallCount())
	assert.Equal(t, []string{testDeviceID}, client.getForgetDeviceIDs())
	assert.Equal(t, 1, client.getEndCallCount())
	assert.False(t, runner.getStreamCallSeen())
}

func TestConnectForgetsPairingWhenContextCanceledDuringPairing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	client := newUnpairedClient()
	client.pairFunc = func(pairCtx context.Context) error {
		<-pairCtx.Done()

		return pairCtx.Err()
	}
	runner := &fakeRunner{
		handle: newFakeHandle(),
		pairFunc: func(pairCtx context.Context) error {
			cancel()
			<-pairCtx.Done()

			return pairCtx.Err()
		},
	}

	active, err := New(client, runner).Connect(ctx, testDeviceID, "", nil)

	require.Nil(t, active)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, client.getForgetCallCount())
	assert.Zero(t, client.getForgetCanceledCount())
	assert.Equal(t, []string{testDeviceID}, client.getForgetDeviceIDs())
	assert.Equal(t, 1, client.getEndCallCount())
	assert.False(t, runner.getStreamCallSeen())
}

func TestConnectKeepsPairingErrorWhenForgetPairingFails(t *testing.T) {
	client := newUnpairedClient()
	client.forgetError = errors.New("回滚失败")
	runner := &fakeRunner{
		handle: newFakeHandle(),
		pairFunc: func(ctx context.Context) error {
			return moonlight.ErrPairFailed
		},
	}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.Nil(t, active)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StagePairing, connectError.Stage)
	assert.Equal(t, ReasonPairingFailed, connectError.Reason)
	assert.ErrorIs(t, err, moonlight.ErrPairFailed)
	assert.NotContains(t, err.Error(), "回滚失败")
	assert.Equal(t, 1, client.getForgetCallCount())
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestConnectEndsConnectionWithoutRepairingWhenStreamFailsAfterPairing(t *testing.T) {
	client := newUnpairedClient()
	runner := &fakeRunner{streamError: moonlight.ErrStreamLaunchFailed}
	report, readStages := recordStages()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", report)

	require.Nil(t, active)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StageStartStream, connectError.Stage)
	assert.Equal(t, ReasonMoonlightLaunchFailed, connectError.Reason)
	assert.Equal(t, []Stage{StageCheckNetwork, StageVerifyIdentity, StagePairing, StageStartStream}, readStages())
	assert.Equal(t, 1, runner.pairCallCount)
	assert.Equal(t, 1, client.getPairCallCount())
	assert.Equal(t, 1, client.getEndCallCount())
	assert.Zero(t, client.getForgetCallCount())
}

func TestWaitEndsConnectionWhenMoonlightCrashesDuringStream(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	handle.waitError = errors.New("exit status 139")
	active, err := New(client, &fakeRunner{handle: handle}).Connect(context.Background(), testDeviceID, "", nil)
	require.NoError(t, err)

	waited := make(chan error, 1)

	go func() {
		waited <- active.Wait()
	}()

	assert.Equal(t, 0, client.getEndCallCount())

	handle.exit()

	select {
	case waitErr := <-waited:
		require.Error(t, waitErr)
		assert.Contains(t, waitErr.Error(), "exit status 139")
		assert.NotContains(t, waitErr.Error(), "结束连接失败")
	case <-time.After(testWait):
		t.Fatal("Moonlight 异常退出后 Wait 没有返回")
	}

	assert.Equal(t, 1, client.getEndCallCount())
	assert.Equal(t, []string{testDeviceID}, client.endDeviceIDs)
}

func TestStopAfterMoonlightCrashDoesNotEndConnectionAgain(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	handle.waitError = errors.New("exit status 139")
	active, err := New(client, &fakeRunner{handle: handle}).Connect(context.Background(), testDeviceID, "", nil)
	require.NoError(t, err)

	handle.exit()

	require.Error(t, active.Wait())
	require.NoError(t, active.Stop())

	assert.Equal(t, 1, client.getEndCallCount())
}

func TestWaitReportsEndConnectionErrorEvenWhenProcessExitedCleanly(t *testing.T) {
	client := newPairedClient()
	client.endError = connect.NewError(connect.CodeUnavailable, errors.New("服务不可用"))
	handle := newFakeHandle()
	handle.exit()
	active, err := New(client, &fakeRunner{handle: handle}).Connect(context.Background(), testDeviceID, "", nil)
	require.NoError(t, err)

	waitErr := active.Wait()

	require.Error(t, waitErr)
	assert.Contains(t, waitErr.Error(), "结束连接失败")
	assert.Equal(t, 1, client.getEndCallCount())

	// 清理失败后再次 Stop 返回同一个错误，不重复调用服务端
	stopErr := active.Stop()

	require.Error(t, stopErr)
	assert.Contains(t, stopErr.Error(), "结束连接失败")
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestConnectPassesQualityArgsAndDisplayID(t *testing.T) {
	client := newPairedClient()
	runner := &fakeRunner{handle: newFakeHandle()}
	selection := quality.Selection{
		Preset:      quality.PresetBalanced,
		Resolution:  quality.Resolution{Width: 2560, Height: 1440},
		FPS:         60,
		BitrateMbps: 30,
		Codec:       quality.CodecHEVC,
	}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(selection, "display-2"))

	require.NoError(t, err)
	assert.Equal(t, "display-2", client.connectRequests[0].GetDisplayId())
	assert.Equal(t, desklinkv1.QualityPreset_QUALITY_PRESET_BALANCED, client.connectRequests[0].GetQualityPreset())
	assert.Equal(t, [][]string{quality.BuildMoonlightArgs(selection)}, runner.streamArgs)
	assert.Equal(t, selection, active.Selection())
}

func TestConnectWithoutQualityKeepsPlainStream(t *testing.T) {
	client := newPairedClient()
	runner := &fakeRunner{handle: newFakeHandle()}

	_, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.NoError(t, err)
	assert.Empty(t, runner.streamArgs)
	assert.Equal(t, "", client.connectRequests[0].GetDisplayId())
}

func TestRestreamStopsOldProcessAndStartsNewWithoutPairing(t *testing.T) {
	client := newUnpairedClient()
	oldHandle := newFakeHandle()
	newHandle := newFakeHandle()
	runner := &fakeRunner{handle: oldHandle, queuedHandles: []*fakeHandle{oldHandle, newHandle}}
	hdSelection := quality.Selection{Preset: quality.PresetHD, Resolution: quality.Resolution{Width: 3840, Height: 2160}, FPS: 60, BitrateMbps: 50, Codec: quality.CodecAuto}
	smoothSelection := quality.Selection{Preset: quality.PresetSmooth, Resolution: quality.Resolution{Width: 1920, Height: 1080}, FPS: 60, BitrateMbps: 8, Codec: quality.CodecAuto}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(hdSelection, ""))
	require.NoError(t, err)

	waitResult := make(chan error, 1)

	go func() {
		waitResult <- active.Wait()
	}()

	require.NoError(t, active.Restream(context.Background(), smoothSelection))

	assert.Equal(t, 1, oldHandle.getStopCallCount())
	assert.Equal(t, 1, client.getPairCallCount())
	assert.Equal(t, 0, client.getEndCallCount())
	assert.Equal(t, [][]string{quality.BuildMoonlightArgs(hdSelection), quality.BuildMoonlightArgs(smoothSelection)}, runner.streamArgs)
	assert.Equal(t, []string{"127.0.0.1:47984|Desktop", "127.0.0.1:47984|Desktop"}, runner.streamCalls)
	assert.Equal(t, smoothSelection, active.Selection())

	select {
	case waitError := <-waitResult:
		t.Fatalf("重新串流期间 Wait 不应返回: %v", waitError)
	case <-time.After(100 * time.Millisecond):
	}

	require.NoError(t, active.Stop())

	select {
	case waitError := <-waitResult:
		assert.NoError(t, waitError)
	case <-time.After(testWait):
		t.Fatal("Stop 之后 Wait 没有返回")
	}

	assert.Equal(t, 1, newHandle.getStopCallCount())
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestRestreamFailureEndsConnection(t *testing.T) {
	client := newPairedClient()
	oldHandle := newFakeHandle()
	runner := &fakeRunner{handle: oldHandle}
	selection := quality.Selection{Preset: quality.PresetHD, Resolution: quality.Resolution{Width: 1920, Height: 1080}, FPS: 60, BitrateMbps: 20, Codec: quality.CodecAuto}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(selection, ""))
	require.NoError(t, err)

	waitResult := make(chan error, 1)

	go func() {
		waitResult <- active.Wait()
	}()

	runner.streamError = errors.New("启动失败")

	require.Error(t, active.Restream(context.Background(), selection))

	select {
	case waitError := <-waitResult:
		assert.NoError(t, waitError)
	case <-time.After(testWait):
		t.Fatal("重新串流失败后 Wait 没有返回")
	}

	assert.Equal(t, 1, client.getEndCallCount())
}

func TestRestreamAfterStopReturnsError(t *testing.T) {
	client := newPairedClient()
	runner := &fakeRunner{handle: newFakeHandle()}
	selection := quality.Selection{Preset: quality.PresetHD, Resolution: quality.Resolution{Width: 1920, Height: 1080}, FPS: 60, BitrateMbps: 20, Codec: quality.CodecAuto}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(selection, ""))
	require.NoError(t, err)
	require.NoError(t, active.Stop())

	assert.ErrorIs(t, active.Restream(context.Background(), selection), ErrConnectionStopped)
}

func TestRestreamAfterMoonlightExitedReturnsError(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	runner := &fakeRunner{handle: handle}
	selection := quality.Selection{Preset: quality.PresetSmooth, Resolution: quality.Resolution{Width: 1920, Height: 1080}, FPS: 60, BitrateMbps: 8, Codec: quality.CodecAuto}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(selection, ""))
	require.NoError(t, err)

	handle.exit()
	require.NoError(t, active.Wait())
	require.Equal(t, 1, client.getEndCallCount())

	assert.ErrorIs(t, active.Restream(context.Background(), selection), ErrConnectionStopped)
	assert.Len(t, runner.streamArgs, 1)
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestConnectWithQualityFailsWhenRunnerCannotAppendArgs(t *testing.T) {
	client := newPairedClient()
	runner := &plainRunner{}

	_, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(quality.Selection{Preset: quality.PresetHD}, ""))

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrQualityUnsupported)
}

// plainRunner 只实现 MoonlightRunner，不支持追加串流参数。
type plainRunner struct{}

func (runner *plainRunner) Pair(ctx context.Context, address string, pin string) error {
	return nil
}

func (runner *plainRunner) Stream(ctx context.Context, address string, appName string) (StreamHandle, error) {
	return newFakeHandle(), nil
}

// switchTestSelections 返回切换显示器测试使用的原画质与新画质。
func switchTestSelections() (quality.Selection, quality.Selection) {
	original := quality.Selection{Preset: quality.PresetHD, Resolution: quality.Resolution{Width: 3840, Height: 2160}, FPS: 60, BitrateMbps: 50, Codec: quality.CodecAuto}
	next := quality.Selection{Preset: quality.PresetBalanced, Resolution: quality.Resolution{Width: 1920, Height: 1080}, FPS: 60, BitrateMbps: 20, Codec: quality.CodecAuto}

	return original, next
}

// startWait 在后台调用 Wait 并返回结果通道。
func startWait(active *ActiveConnection) chan error {
	waitResult := make(chan error, 1)

	go func() {
		waitResult <- active.Wait()
	}()

	return waitResult
}

// assertWaitBlocked 断言 Wait 在一小段时间内没有返回。
func assertWaitBlocked(t *testing.T, waitResult chan error) {
	t.Helper()

	select {
	case waitError := <-waitResult:
		t.Fatalf("Wait 不应返回: %v", waitError)
	case <-time.After(100 * time.Millisecond):
	}
}

// assertWaitReturns 等待 Wait 返回并返回其错误。
func assertWaitReturns(t *testing.T, waitResult chan error) error {
	t.Helper()

	select {
	case waitError := <-waitResult:
		return waitError
	case <-time.After(testWait):
		t.Fatal("Wait 没有返回")

		return nil
	}
}

// getStreamArgs 返回 fakeRunner 已记录的启动参数。
func (fake *fakeRunner) getStreamArgs() [][]string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([][]string(nil), fake.streamArgs...)
}

// getIsEnded 返回连接是否已被标记结束。
func (active *ActiveConnection) getIsEnded() bool {
	active.stateMutex.Lock()
	defer active.stateMutex.Unlock()

	return active.isEnded
}

func TestRestreamWithSwitchKeepsWaitBlockedAndStartsNewSelection(t *testing.T) {
	client := newPairedClient()
	oldHandle := newFakeHandle()
	newHandle := newFakeHandle()
	runner := &fakeRunner{handle: oldHandle, queuedHandles: []*fakeHandle{oldHandle, newHandle}}
	original, next := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	waitResult := startWait(active)
	entered := make(chan struct{})
	release := make(chan struct{})
	switchResult := make(chan error, 1)

	go func() {
		switchResult <- active.RestreamWithSwitch(context.Background(), next, func(ctx context.Context) error {
			close(entered)
			<-release

			return nil
		})
	}()

	select {
	case <-entered:
	case <-time.After(testWait):
		t.Fatal("switchFn 没有执行")
	}

	assert.Equal(t, 1, oldHandle.getStopCallCount(), "switchFn 执行前已停止旧 Moonlight")
	assertWaitBlocked(t, waitResult)
	assert.Equal(t, 0, client.getEndCallCount(), "旧进程退出后不能结束会话")
	assert.False(t, active.getIsEnded())
	assert.Len(t, runner.getStreamArgs(), 1, "switchFn 完成前不启动新进程")

	close(release)

	select {
	case switchError := <-switchResult:
		require.NoError(t, switchError)
	case <-time.After(testWait):
		t.Fatal("RestreamWithSwitch 没有返回")
	}

	assert.Equal(t, [][]string{quality.BuildMoonlightArgs(original), quality.BuildMoonlightArgs(next)}, runner.getStreamArgs())
	assert.Equal(t, next, active.Selection())
	assert.False(t, active.getIsEnded())
	assert.Equal(t, 0, client.getEndCallCount())
	assertWaitBlocked(t, waitResult)

	require.NoError(t, active.Stop())
	assert.NoError(t, assertWaitReturns(t, waitResult))
	assert.Equal(t, 1, newHandle.getStopCallCount())
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestRestreamWithSwitchFailureRestartsWithOriginalSelection(t *testing.T) {
	client := newPairedClient()
	oldHandle := newFakeHandle()
	newHandle := newFakeHandle()
	runner := &fakeRunner{handle: oldHandle, queuedHandles: []*fakeHandle{oldHandle, newHandle}}
	original, next := switchTestSelections()
	switchFailure := errors.New("被控端切换失败")

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	waitResult := startWait(active)

	err = active.RestreamWithSwitch(context.Background(), next, func(ctx context.Context) error {
		return switchFailure
	})

	assert.ErrorIs(t, err, switchFailure)
	assert.Equal(t, [][]string{quality.BuildMoonlightArgs(original), quality.BuildMoonlightArgs(original)}, runner.getStreamArgs())
	assert.Equal(t, original, active.Selection())
	assert.False(t, active.getIsEnded())
	assert.Equal(t, 0, client.getEndCallCount())
	assertWaitBlocked(t, waitResult)

	require.NoError(t, active.Stop())
	assert.NoError(t, assertWaitReturns(t, waitResult))
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestRestreamWithSwitchEndsConnectionWhenRestartFails(t *testing.T) {
	client := newPairedClient()
	oldHandle := newFakeHandle()
	runner := &fakeRunner{handle: oldHandle}
	original, next := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	waitResult := startWait(active)
	runner.streamError = errors.New("启动失败")

	err = active.RestreamWithSwitch(context.Background(), next, func(ctx context.Context) error {
		return nil
	})

	require.Error(t, err)
	assert.NoError(t, assertWaitReturns(t, waitResult))
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestRestreamWithSwitchAfterStopReturnsErrorWithoutSwitching(t *testing.T) {
	client := newPairedClient()
	runner := &fakeRunner{handle: newFakeHandle()}
	original, next := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)
	require.NoError(t, active.Stop())

	isSwitched := false
	err = active.RestreamWithSwitch(context.Background(), next, func(ctx context.Context) error {
		isSwitched = true

		return nil
	})

	assert.ErrorIs(t, err, ErrConnectionStopped)
	assert.False(t, isSwitched)
}

func TestWaitReconnectsWithCheckerSelectionWhenHostSwitchedDisplay(t *testing.T) {
	client := newPairedClient()
	firstHandle := newFakeHandle()
	secondHandle := newFakeHandle()
	runner := &fakeRunner{handle: firstHandle, queuedHandles: []*fakeHandle{firstHandle, secondHandle}}
	original, next := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	checkCount := 0
	active.SetExitChecker(func(ctx context.Context) (quality.Selection, bool) {
		checkCount++

		return next, true
	})

	waitResult := startWait(active)

	firstHandle.exit()

	require.Eventually(t, func() bool {
		return len(runner.getStreamArgs()) == 2
	}, testWait, time.Millisecond)

	assert.Equal(t, quality.BuildMoonlightArgs(next), runner.getStreamArgs()[1])
	assert.Equal(t, next, active.Selection())
	assert.Equal(t, 0, client.getEndCallCount())
	assert.Equal(t, 1, checkCount)
	assertWaitBlocked(t, waitResult)

	require.NoError(t, active.Stop())
	assert.NoError(t, assertWaitReturns(t, waitResult))
	assert.Equal(t, 1, secondHandle.getStopCallCount())
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestWaitEndsImmediatelyWhenCheckerReportsDisplayUnchanged(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	runner := &fakeRunner{handle: handle}
	original, _ := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	checkCount := 0
	active.SetExitChecker(func(ctx context.Context) (quality.Selection, bool) {
		checkCount++

		return quality.Selection{}, false
	})

	handle.exit()

	assert.NoError(t, assertWaitReturns(t, startWait(active)))
	assert.Equal(t, 1, checkCount)
	assert.Equal(t, 1, client.getEndCallCount())
	assert.Len(t, runner.getStreamArgs(), 1)
	assert.ErrorIs(t, active.Restream(context.Background(), original), ErrConnectionStopped)
}

func TestWaitEndsConnectionWhenReconnectFailsUntilDeadline(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	runner := &fakeRunner{handle: handle}
	original, next := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	active.SetReconnectPolicy(200*time.Millisecond, 20*time.Millisecond)
	active.SetExitChecker(func(ctx context.Context) (quality.Selection, bool) {
		return next, true
	})

	runner.streamError = errors.New("Sunshine 仍在启动")
	handle.exit()

	assert.NoError(t, assertWaitReturns(t, startWait(active)))
	assert.Equal(t, 1, client.getEndCallCount())
	assert.GreaterOrEqual(t, len(runner.getStreamArgs()), 3, "期限内至少重试一次")
	assert.True(t, active.getIsEnded())
}

// flakyRunner 前几次 StreamWithArgs 失败，之后返回队列里的进程。
type flakyRunner struct {
	*fakeRunner
	failureCount int
}

func (runner *flakyRunner) StreamWithArgs(ctx context.Context, address string, appName string, extraArgs []string) (StreamHandle, error) {
	runner.mutex.Lock()

	if runner.failureCount > 0 {
		runner.failureCount--
		runner.mutex.Unlock()

		return nil, errors.New("Sunshine 仍在启动")
	}

	runner.mutex.Unlock()

	return runner.fakeRunner.StreamWithArgs(ctx, address, appName, extraArgs)
}

func TestWaitRetriesReconnectWithinDeadlineUntilSunshineIsReady(t *testing.T) {
	client := newPairedClient()
	firstHandle := newFakeHandle()
	secondHandle := newFakeHandle()
	base := &fakeRunner{handle: firstHandle, queuedHandles: []*fakeHandle{firstHandle, secondHandle}}
	runner := &flakyRunner{fakeRunner: base}
	original, next := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	runner.failureCount = 2
	active.SetReconnectPolicy(2*time.Second, 10*time.Millisecond)
	active.SetExitChecker(func(ctx context.Context) (quality.Selection, bool) {
		return next, true
	})

	waitResult := startWait(active)

	firstHandle.exit()

	require.Eventually(t, func() bool {
		return len(base.getStreamArgs()) == 2
	}, testWait, time.Millisecond)

	assert.Equal(t, next, active.Selection())
	assert.Equal(t, 0, client.getEndCallCount())
	assertWaitBlocked(t, waitResult)

	require.NoError(t, active.Stop())
	assert.NoError(t, assertWaitReturns(t, waitResult))
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestStopDuringExitCheckDoesNotWaitForReconnectDeadline(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	runner := &fakeRunner{handle: handle}
	original, _ := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	entered := make(chan struct{})
	active.SetExitChecker(func(ctx context.Context) (quality.Selection, bool) {
		close(entered)
		<-ctx.Done()

		return quality.Selection{}, false
	})

	waitResult := startWait(active)

	handle.exit()

	select {
	case <-entered:
	case <-time.After(testWait):
		t.Fatal("退出检查钩子没有被调用")
	}

	stopResult := make(chan error, 1)

	go func() {
		stopResult <- active.Stop()
	}()

	select {
	case stopError := <-stopResult:
		assert.NoError(t, stopError)
	case <-time.After(testWait):
		t.Fatal("Stop 被重连阻塞")
	}

	assert.NoError(t, assertWaitReturns(t, waitResult))
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestLateExitCheckResultAfterStopStartsNoMoonlight(t *testing.T) {
	client := newPairedClient()
	firstHandle := newFakeHandle()
	secondHandle := newFakeHandle()
	runner := &fakeRunner{handle: firstHandle, queuedHandles: []*fakeHandle{firstHandle, secondHandle}}
	original, next := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	entered := make(chan struct{})
	active.SetExitChecker(func(ctx context.Context) (quality.Selection, bool) {
		close(entered)
		<-ctx.Done()

		return next, true
	})

	waitResult := startWait(active)

	firstHandle.exit()
	<-entered

	require.NoError(t, active.Stop())
	assert.NoError(t, assertWaitReturns(t, waitResult))
	assert.Len(t, runner.getStreamArgs(), 1, "主动断开后迟到的切换显示器结果不能再启动 Moonlight")
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestRestreamAfterStopRequestedStartsNoMoonlight(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	runner := &fakeRunner{handle: handle}
	original, next := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	active.cancelLifecycle()

	assert.ErrorIs(t, active.Restream(context.Background(), next), ErrConnectionStopped)
	assert.Len(t, runner.getStreamArgs(), 1, "已请求停止时切换画质不能再启动 Moonlight")
	require.NoError(t, active.Stop())
}

func TestWaitWithoutExitCheckerEndsImmediatelyAfterMoonlightExit(t *testing.T) {
	client := newPairedClient()
	handle := newFakeHandle()
	runner := &fakeRunner{handle: handle}
	original, _ := switchTestSelections()

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil, WithQuality(original, ""))
	require.NoError(t, err)

	handle.exit()

	assert.NoError(t, assertWaitReturns(t, startWait(active)))
	assert.Equal(t, 1, client.getEndCallCount())
}

func TestConnectByCodeSendsAddressMethodAndCredential(t *testing.T) {
	client := newUnpairedClient()
	runner := &fakeRunner{handle: newFakeHandle()}
	report, readStages := recordStages()

	active, err := New(client, runner).ConnectByCode(context.Background(), "192.168.1.41", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456", "", report)

	require.NoError(t, err)
	assert.Equal(t, "192.168.1.41", active.DeviceID())
	assert.Equal(t, []Stage{StageCheckNetwork, StageVerifyIdentity, StagePairing, StageStartStream}, readStages())

	require.Len(t, client.connectRequests, 1)
	request := client.connectRequests[0]
	assert.Equal(t, "192.168.1.41", request.GetPeerAddress())
	assert.Equal(t, "192.168.1.41", request.GetDeviceId())
	assert.Equal(t, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, request.GetAuthMethod())
	assert.Equal(t, "123456", request.GetCredential())
}

func TestConnectByCodeNormalizesAddressForAllLaterCalls(t *testing.T) {
	testCases := []struct {
		name  string
		typed string
		want  string
	}{
		{name: "IPv4 原样", typed: "192.168.1.41", want: "192.168.1.41"},
		{name: "IPv6 大写十六进制", typed: "2001:DB8::1", want: "2001:db8::1"},
		{name: "IPv6 未压缩", typed: "2001:db8:0:0:0:0:0:1", want: "2001:db8::1"},
		{name: "IPv4 映射 IPv6", typed: "::ffff:192.168.1.41", want: "192.168.1.41"},
		{name: "首尾空白", typed: "  2001:DB8::1 ", want: "2001:db8::1"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			client := newUnpairedClient()
			runner := &fakeRunner{handle: newFakeHandle()}

			active, err := New(client, runner).ConnectByCode(context.Background(), testCase.typed, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456", "", nil)

			require.NoError(t, err)
			assert.Equal(t, testCase.want, active.DeviceID())
			require.Len(t, client.connectRequests, 1)
			assert.Equal(t, testCase.want, client.connectRequests[0].GetPeerAddress())
			assert.Equal(t, testCase.want, client.connectRequests[0].GetDeviceId())
			assert.Equal(t, []string{testCase.want}, client.pairDeviceIDs)
		})
	}
}

func TestConnectByCodeAbortUsesNormalizedAddressWhenPairingFails(t *testing.T) {
	client := newUnpairedClient()
	client.pairFunc = func(ctx context.Context) error {
		return errors.New("配对失败")
	}

	active, err := New(client, &fakeRunner{}).ConnectByCode(context.Background(), "2001:DB8::1", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456", "", nil)

	require.Nil(t, active)
	require.Error(t, err)
	assert.Equal(t, []string{"2001:db8::1"}, client.pairDeviceIDs)
	assert.Equal(t, []string{"2001:db8::1"}, client.endDeviceIDs)
	assert.Equal(t, []string{"2001:db8::1"}, client.forgetDeviceIDs)
}

func TestConnectByCodeKeepsTypedAddressWhenNotParsable(t *testing.T) {
	client := &fakeClient{connectError: connect.NewError(connect.CodeInvalidArgument, errors.New("peer_address 不是有效的 IP 地址"))}

	_, err := New(client, &fakeRunner{}).ConnectByCode(context.Background(), "not-an-ip", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456", "", nil)

	require.Error(t, err)
	assert.Equal(t, []string{"not-an-ip"}, client.endDeviceIDs)
}

func TestConnectByCodeEndsConnectionByAddressWhenCredentialRejected(t *testing.T) {
	remoteError := connect.NewError(connect.CodeUnauthenticated, errors.New("连接码或密码不正确，还可以再试 4 次"))
	detail, err := connect.NewErrorDetail(&desklinkv1.ConnectFailure{
		Reason: desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED,
	})
	require.NoError(t, err)
	remoteError.AddDetail(detail)

	client := &fakeClient{connectError: remoteError}

	active, err := New(client, &fakeRunner{}).ConnectByCode(context.Background(), "192.168.1.41", desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, "wrong-pass1", "", nil)

	require.Nil(t, active)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StageVerifyIdentity, connectError.Stage)
	assert.Equal(t, ReasonCredentialRejected, connectError.Reason)
	assert.Equal(t, "连接码或密码不正确，还可以再试 4 次", connectError.Message)
	assert.Equal(t, []string{"192.168.1.41"}, client.endDeviceIDs)
}

func TestConnectByCodeForwardsVerifiedFingerprint(t *testing.T) {
	client := newUnpairedClient()
	fingerprint := strings.Repeat("AB", 32)

	_, err := New(client, &fakeRunner{handle: newFakeHandle()}).ConnectByCode(context.Background(), "192.168.1.41", desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, "secret-pass1", fingerprint, nil)

	require.NoError(t, err)
	require.Len(t, client.connectRequests, 1)
	assert.Equal(t, fingerprint, client.connectRequests[0].GetPeerCertificateFingerprint())
}

func TestConnectByCodeReportsUnverifiedCertificateWithPeerFingerprint(t *testing.T) {
	fingerprint := strings.Repeat("CD", 32)
	remoteError := connect.NewError(connect.CodeFailedPrecondition, errors.New("尚未核对对方电脑的证书指纹，凭据没有发送"))
	detail, err := connect.NewErrorDetail(&desklinkv1.ConnectFailure{
		Reason:                     desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CERTIFICATE_UNVERIFIED,
		PeerCertificateFingerprint: fingerprint,
	})
	require.NoError(t, err)
	remoteError.AddDetail(detail)

	client := &fakeClient{connectError: remoteError}

	_, err = New(client, &fakeRunner{}).ConnectByCode(context.Background(), "192.168.1.41", desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, "secret-pass1", "", nil)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StageVerifyIdentity, connectError.Stage)
	assert.Equal(t, ReasonCertificateUnverified, connectError.Reason)
	assert.Equal(t, fingerprint, connectError.PeerCertificateFingerprint)
	assert.Equal(t, "尚未核对对方电脑的证书指纹，凭据没有发送", connectError.Message)
}

func TestConnectByCodeUsesDefaultMessageWhenRemoteMessageIsEmpty(t *testing.T) {
	assert.Equal(t, "连接码或密码未通过校验，请确认后重试", BuildFailureMessage(ReasonCredentialRejected, "192.168.1.41", ""))
	assert.Equal(t, "fallback", getRemoteMessage(errors.New("普通错误"), "fallback"))
}

func TestConnectByCodeUsesPRDMessageWhenPeerUnreachable(t *testing.T) {
	client := &fakeClient{connectError: newFailure(t, connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "")}

	active, err := New(client, &fakeRunner{}).ConnectByCode(context.Background(), "192.168.1.41", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456", "", nil)

	require.Nil(t, active)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, StageCheckNetwork, connectError.Stage)
	assert.Equal(t, ReasonPeerOffline, connectError.Reason)
	assert.Equal(t, "连接不到 192.168.1.41。请确认对方电脑已打开 DeskLink，并且两台电脑在同一局域网", connectError.Message)
	assert.Equal(t, []string{"192.168.1.41"}, client.endDeviceIDs)
}

func TestConnectByCodeKeepsOtherFailureMessages(t *testing.T) {
	client := &fakeClient{connectError: newFailure(t, connect.CodeAborted, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_BUSY, "客厅电脑")}

	_, err := New(client, &fakeRunner{}).ConnectByCode(context.Background(), "192.168.1.41", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456", "", nil)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, "192.168.1.41 正在被 客厅电脑 控制", connectError.Message)
}

func TestConnectDeviceKeepsOfflineMessageForSameAccountDevice(t *testing.T) {
	client := &fakeClient{connectError: newFailure(t, connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "")}

	_, err := New(client, &fakeRunner{}).Connect(context.Background(), testDeviceID, "家里 NUC", nil)

	var connectError *ConnectError
	require.ErrorAs(t, err, &connectError)
	assert.Equal(t, "家里 NUC 已离线", connectError.Message)
}

func TestConnectByCodePassesQualityArgsAndDisplayID(t *testing.T) {
	client := newPairedClient()
	runner := &fakeRunner{handle: newFakeHandle()}
	selection := quality.Selection{
		Preset:      quality.PresetBalanced,
		Resolution:  quality.Resolution{Width: 2560, Height: 1440},
		FPS:         60,
		BitrateMbps: 30,
		Codec:       quality.CodecHEVC,
	}

	active, err := New(client, runner).ConnectByCode(context.Background(), "192.168.1.41", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456", "", nil, WithQuality(selection, "display-2"))

	require.NoError(t, err)
	require.Len(t, client.connectRequests, 1)

	request := client.connectRequests[0]

	assert.Equal(t, "display-2", request.GetDisplayId())
	assert.Equal(t, desklinkv1.QualityPreset_QUALITY_PRESET_BALANCED, request.GetQualityPreset())
	assert.Equal(t, "192.168.1.41", request.GetPeerAddress())
	assert.Equal(t, "123456", request.GetCredential())
	assert.Equal(t, [][]string{quality.BuildMoonlightArgs(selection)}, runner.streamArgs)
	assert.Equal(t, selection, active.Selection())
}

func TestConnectByCodeWithoutQualityKeepsPlainStream(t *testing.T) {
	client := newPairedClient()
	runner := &fakeRunner{handle: newFakeHandle()}

	_, err := New(client, runner).ConnectByCode(context.Background(), "192.168.1.41", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456", "", nil)

	require.NoError(t, err)
	assert.Empty(t, runner.streamArgs)
	assert.Empty(t, client.connectRequests[0].GetDisplayId())
	assert.Equal(t, desklinkv1.QualityPreset_QUALITY_PRESET_UNSPECIFIED, client.connectRequests[0].GetQualityPreset())
}

// identityRunner 是能提供 Moonlight 客户端 uniqueid 的假启动器。
type identityRunner struct {
	*fakeRunner
	uniqueID      string
	uniqueIDError error
}

func (runner *identityRunner) EnsureClientUniqueID() (string, error) {
	return runner.uniqueID, runner.uniqueIDError
}

func TestConnectSendsMoonlightUniqueIDWithPairDevice(t *testing.T) {
	client := newUnpairedClient()
	runner := &identityRunner{fakeRunner: &fakeRunner{handle: newFakeHandle()}, uniqueID: "c10cd87664bb3d6c"}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.NoError(t, err)
	require.NotNil(t, active)
	assert.Equal(t, []string{"c10cd87664bb3d6c"}, client.pairUniqueIDs)
}

func TestConnectPairsWithoutUniqueIDWhenMoonlightIdentityUnreadable(t *testing.T) {
	client := newUnpairedClient()
	runner := &identityRunner{fakeRunner: &fakeRunner{handle: newFakeHandle()}, uniqueIDError: errors.New("读取失败")}

	active, err := New(client, runner).Connect(context.Background(), testDeviceID, "", nil)

	require.NoError(t, err)
	require.NotNil(t, active)
	assert.Equal(t, []string{""}, client.pairUniqueIDs)
	assert.Equal(t, 1, runner.pairCallCount)
}
