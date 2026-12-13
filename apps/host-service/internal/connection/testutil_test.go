// connection 包测试共用的假依赖、假被控端与测试装配
// 创建日期：2026-12-05
// 修改日期：2026-12-12

package connection

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

const (
	testDeviceID   = "nodeABC"
	testLocalID    = "nodeLOCAL"
	testLocalName  = "work-mac"
	testPeerName   = "home-pc"
	testPeerSecret = "token-1"
	// testRemoteActualBase 是假对端 Sunshine 的实际基准端口。
	testRemoteActualBase = 41989
	// testHostDeviceCode 是假被控端的 9 位设备 ID。
	testHostDeviceCode = "541995352"
	// testChallengeID 是假被控端发放的质询编号。
	testChallengeID = "challenge-1"
)

// 假被控端质询使用的随机数、盐与固定密码哈希参数。
var (
	testChallengeNonce = []byte("nonce-0123456789")
	testChallengeSalt  = []byte("salt-0123456789a")
	testPasswordKDF    = &desklinkv1.PasswordKdfParams{
		Salt:        []byte("password-salt-16"),
		MemoryKib:   19 * 1024,
		Iterations:  2,
		Parallelism: 1,
		KeyLength:   32,
	}
)

// testPeerAddress 是假对端的 tailnet 地址。
var testPeerAddress = netip.MustParseAddr("100.64.0.2")

// eventRecorder 按发生顺序记录各假依赖的调用，用于断言先后。
type eventRecorder struct {
	mutex  sync.Mutex
	events []string
}

func (recorder *eventRecorder) add(event string) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()

	recorder.events = append(recorder.events, event)
}

func (recorder *eventRecorder) snapshot() []string {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()

	return append([]string(nil), recorder.events...)
}

func (recorder *eventRecorder) indexOf(event string) int {
	for index, recorded := range recorder.snapshot() {
		if recorded == event {
			return index
		}
	}

	return -1
}

func (recorder *eventRecorder) count(event string) int {
	total := 0

	for _, recorded := range recorder.snapshot() {
		if recorded == event {
			total++
		}
	}

	return total
}

// fakePeers 实现 PeerDirectory。
type fakePeers struct {
	mutex      sync.Mutex
	peer       tailnet.PeerInfo
	findError  error
	status     tailnet.NodeStatus
	statusErr  error
	dialError  error
	dialRecord []string
}

func newFakePeers() *fakePeers {
	return &fakePeers{
		peer: tailnet.PeerInfo{
			DeviceID: testDeviceID,
			Name:     testPeerName,
			Address:  testPeerAddress,
			IsOnline: true,
		},
		status: tailnet.NodeStatus{
			DeviceID: testLocalID,
			Hostname: testLocalName,
		},
	}
}

func (peers *fakePeers) FindPeer(_ context.Context, deviceID string) (tailnet.PeerInfo, error) {
	peers.mutex.Lock()
	defer peers.mutex.Unlock()

	if peers.findError != nil {
		return tailnet.PeerInfo{}, peers.findError
	}

	peer := peers.peer
	peer.DeviceID = deviceID

	return peer, nil
}

func (peers *fakePeers) GetStatus(_ context.Context) (tailnet.NodeStatus, error) {
	peers.mutex.Lock()
	defer peers.mutex.Unlock()

	return peers.status, peers.statusErr
}

func (peers *fakePeers) Dial(_ context.Context, network string, address string) (net.Conn, error) {
	peers.mutex.Lock()
	defer peers.mutex.Unlock()

	peers.dialRecord = append(peers.dialRecord, network+" "+address)

	if peers.dialError != nil {
		return nil, peers.dialError
	}

	client, server := net.Pipe()
	_ = server.Close()

	return client, nil
}

func (peers *fakePeers) setDialError(err error) {
	peers.mutex.Lock()
	defer peers.mutex.Unlock()

	peers.dialError = err
}

func (peers *fakePeers) getDialRecord() []string {
	peers.mutex.Lock()
	defer peers.mutex.Unlock()

	return append([]string(nil), peers.dialRecord...)
}

// fakeLoopback 实现 LoopbackForwarder，按 nextBase 返回端口，nextBase 为 0 时沿用上次基准或默认基准。
type fakeLoopback struct {
	recorder     *eventRecorder
	mutex        sync.Mutex
	openError    error
	openedBases  []int
	openedArgs   []netip.Addr
	closedDevice []string
}

func (loopback *fakeLoopback) Open(deviceID string, remoteAddress netip.Addr, remoteActualBase int) (ports.LoopbackForward, error) {
	loopback.recorder.add("loopback-open")
	loopback.mutex.Lock()
	defer loopback.mutex.Unlock()

	loopback.openedBases = append(loopback.openedBases, remoteActualBase)
	loopback.openedArgs = append(loopback.openedArgs, remoteAddress)

	if loopback.openError != nil {
		return ports.LoopbackForward{}, loopback.openError
	}

	portSet, err := ports.DerivePortSet(remoteActualBase)

	if err != nil {
		return ports.LoopbackForward{}, err
	}

	return ports.LoopbackForward{
		DeviceID:      deviceID,
		RemoteAddress: remoteAddress,
		PortSet:       portSet,
	}, nil
}

func (loopback *fakeLoopback) Close(deviceID string) {
	loopback.recorder.add("loopback-close")
	loopback.mutex.Lock()
	defer loopback.mutex.Unlock()

	loopback.closedDevice = append(loopback.closedDevice, deviceID)
}

func (loopback *fakeLoopback) getClosedDevices() []string {
	loopback.mutex.Lock()
	defer loopback.mutex.Unlock()

	return append([]string(nil), loopback.closedDevice...)
}

func (loopback *fakeLoopback) getOpenedArgs() []netip.Addr {
	loopback.mutex.Lock()
	defer loopback.mutex.Unlock()

	return append([]netip.Addr(nil), loopback.openedArgs...)
}

func (loopback *fakeLoopback) getOpenedBases() []int {
	loopback.mutex.Lock()
	defer loopback.mutex.Unlock()

	return append([]int(nil), loopback.openedBases...)
}

// fakeRemote 是假被控端 SessionService，各方法的行为由 *Func 字段控制，为 nil 时返回成功。
type fakeRemote struct {
	desklinkv1connect.UnimplementedSessionServiceHandler
	recorder *eventRecorder

	mutex            sync.Mutex
	sessionCount     int
	requestMessages  []*desklinkv1.RequestSessionRequest
	pairingMessages  []*desklinkv1.SubmitPairingPinRequest
	pairingTokens    []string
	endSessionIDs    []string
	endTokens        []string
	heartbeatTokens  []string
	heartbeatIDs     []string
	requestFunc      func(ctx context.Context) error
	pairingFunc      func(ctx context.Context) error
	heartbeatFunc    func(count int) error
	endFunc          func() error
	leaseSeconds     uint32
	fingerprint      string
	heartbeatCounter int
	// actualBase 为 0 时返回 testRemoteActualBase，isActualBaseMissing 为 true 时返回 0。
	actualBase          uint32
	isActualBaseMissing bool
	// verificationMode 为 UNSPECIFIED 时按仅临时验证码返回。
	verificationMode desklinkv1.VerificationMode
	// hostDeviceCode 为空时返回 testHostDeviceCode。
	hostDeviceCode    string
	protocolVersion   uint32
	challengeErr      error
	challengeCount    int
	passwordKDF       *desklinkv1.PasswordKdfParams
	isKDFOverridden   bool
	challengeRequests []*desklinkv1.CreateAuthChallengeRequest
}

// CreateAuthChallenge 返回固定内容的质询，challengeErr 非空时返回该错误。
func (remote *fakeRemote) CreateAuthChallenge(_ context.Context, request *connect.Request[desklinkv1.CreateAuthChallengeRequest]) (*connect.Response[desklinkv1.CreateAuthChallengeResponse], error) {
	remote.recorder.add("remote-challenge")
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	remote.challengeCount++
	remote.challengeRequests = append(remote.challengeRequests, request.Msg)

	if remote.challengeErr != nil {
		return nil, remote.challengeErr
	}

	mode := remote.verificationMode

	if mode == desklinkv1.VerificationMode_VERIFICATION_MODE_UNSPECIFIED {
		mode = desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE
	}

	hostDeviceCode := remote.hostDeviceCode

	if hostDeviceCode == "" {
		hostDeviceCode = testHostDeviceCode
	}

	version := remote.protocolVersion

	if version == 0 {
		version = 2
	}

	response := &desklinkv1.CreateAuthChallengeResponse{
		ChallengeId:         testChallengeID,
		Nonce:               testChallengeNonce,
		ChallengeSalt:       testChallengeSalt,
		HostDeviceCode:      hostDeviceCode,
		VerificationMode:    mode,
		AuthProtocolVersion: version,
		ExpiresInSeconds:    60,
	}

	if mode != desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE {
		response.PasswordKdf = testPasswordKDF
	}

	if remote.isKDFOverridden {
		response.PasswordKdf = remote.passwordKDF
	}

	return connect.NewResponse(response), nil
}

// GetDeviceIdentity 返回假被控端的设备 ID。
func (remote *fakeRemote) GetDeviceIdentity(_ context.Context, _ *connect.Request[desklinkv1.GetDeviceIdentityRequest]) (*connect.Response[desklinkv1.GetDeviceIdentityResponse], error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	hostDeviceCode := remote.hostDeviceCode

	if hostDeviceCode == "" {
		hostDeviceCode = testHostDeviceCode
	}

	return connect.NewResponse(&desklinkv1.GetDeviceIdentityResponse{
		DeviceCode:             hostDeviceCode,
		AuthProtocolVersion:    2,
		IsRemoteControlAllowed: true,
	}), nil
}

// setVerificationMode 设置假被控端的验证方式。
func (remote *fakeRemote) setVerificationMode(mode desklinkv1.VerificationMode) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	remote.verificationMode = mode
}

// setChallengeError 设置获取质询返回的错误。
func (remote *fakeRemote) setChallengeError(err error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	remote.challengeErr = err
}

// fakeResolver 按预设表解析设备 ID，没有预设时返回 ErrDeviceUnresolved。
type fakeResolver struct {
	mutex   sync.Mutex
	devices map[string]ResolvedDevice
	calls   []string
}

func (resolver *fakeResolver) ResolveDevice(_ context.Context, deviceCode string) (ResolvedDevice, error) {
	resolver.mutex.Lock()
	defer resolver.mutex.Unlock()

	resolver.calls = append(resolver.calls, deviceCode)
	device, isFound := resolver.devices[deviceCode]

	if !isFound {
		return ResolvedDevice{}, ErrDeviceUnresolved
	}

	return device, nil
}

// setDevice 预设设备 ID 的解析结果。
func (resolver *fakeResolver) setDevice(deviceCode string, device ResolvedDevice) {
	resolver.mutex.Lock()
	defer resolver.mutex.Unlock()

	resolver.devices[deviceCode] = device
}

func (remote *fakeRemote) RequestSession(ctx context.Context, request *connect.Request[desklinkv1.RequestSessionRequest]) (*connect.Response[desklinkv1.RequestSessionResponse], error) {
	remote.recorder.add("remote-request")
	remote.mutex.Lock()
	requestFunc := remote.requestFunc
	remote.requestMessages = append(remote.requestMessages, request.Msg)
	remote.sessionCount++
	sessionNumber := remote.sessionCount
	fingerprint := remote.fingerprint
	actualBase := remote.actualBase
	isActualBaseMissing := remote.isActualBaseMissing
	remote.mutex.Unlock()

	if actualBase == 0 {
		actualBase = testRemoteActualBase
	}

	if isActualBaseMissing {
		actualBase = 0
	}

	if requestFunc != nil {
		if err := requestFunc(ctx); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.RequestSessionResponse{
		SessionId:              "session-" + string(rune('0'+sessionNumber)),
		SessionToken:           testPeerSecret + "-" + string(rune('0'+sessionNumber)),
		SunshineBasePort:       ports.StandardBase,
		CertificateFingerprint: fingerprint,
		SunshineActualBasePort: actualBase,
	}), nil
}

func (remote *fakeRemote) SubmitPairingPin(ctx context.Context, request *connect.Request[desklinkv1.SubmitPairingPinRequest]) (*connect.Response[desklinkv1.SubmitPairingPinResponse], error) {
	remote.recorder.add("remote-pair")
	remote.mutex.Lock()
	pairingFunc := remote.pairingFunc
	remote.pairingMessages = append(remote.pairingMessages, request.Msg)
	remote.pairingTokens = append(remote.pairingTokens, request.Header().Get("x-desklink-session-token"))
	remote.mutex.Unlock()

	if pairingFunc != nil {
		if err := pairingFunc(ctx); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.SubmitPairingPinResponse{}), nil
}

func (remote *fakeRemote) EndSession(_ context.Context, request *connect.Request[desklinkv1.EndSessionRequest]) (*connect.Response[desklinkv1.EndSessionResponse], error) {
	remote.recorder.add("remote-end")
	remote.mutex.Lock()
	endFunc := remote.endFunc
	remote.endSessionIDs = append(remote.endSessionIDs, request.Msg.GetSessionId())
	remote.endTokens = append(remote.endTokens, request.Header().Get("x-desklink-session-token"))
	remote.mutex.Unlock()

	if endFunc != nil {
		if err := endFunc(); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.EndSessionResponse{}), nil
}

func (remote *fakeRemote) Heartbeat(_ context.Context, request *connect.Request[desklinkv1.HeartbeatRequest]) (*connect.Response[desklinkv1.HeartbeatResponse], error) {
	remote.recorder.add("remote-heartbeat")
	remote.mutex.Lock()
	remote.heartbeatCounter++
	count := remote.heartbeatCounter
	heartbeatFunc := remote.heartbeatFunc
	lease := remote.leaseSeconds
	remote.heartbeatTokens = append(remote.heartbeatTokens, request.Header().Get("x-desklink-session-token"))
	remote.heartbeatIDs = append(remote.heartbeatIDs, request.Msg.GetSessionId())
	remote.mutex.Unlock()

	if heartbeatFunc != nil {
		if err := heartbeatFunc(count); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.HeartbeatResponse{LeaseSeconds: lease}), nil
}

func (remote *fakeRemote) setRequestFunc(requestFunc func(ctx context.Context) error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	remote.requestFunc = requestFunc
}

func (remote *fakeRemote) setPairingFunc(pairingFunc func(ctx context.Context) error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	remote.pairingFunc = pairingFunc
}

func (remote *fakeRemote) setHeartbeatFunc(heartbeatFunc func(count int) error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	remote.heartbeatFunc = heartbeatFunc
}

func (remote *fakeRemote) setEndFunc(endFunc func() error) {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	remote.endFunc = endFunc
}

func (remote *fakeRemote) getHeartbeatCount() int {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	return remote.heartbeatCounter
}

func (remote *fakeRemote) getEndTokens() []string {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	return append([]string(nil), remote.endTokens...)
}

func (remote *fakeRemote) getPairingTokens() []string {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	return append([]string(nil), remote.pairingTokens...)
}

func (remote *fakeRemote) getPairingMessages() []*desklinkv1.SubmitPairingPinRequest {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	return append([]*desklinkv1.SubmitPairingPinRequest(nil), remote.pairingMessages...)
}

func (remote *fakeRemote) getRequestMessages() []*desklinkv1.RequestSessionRequest {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	return append([]*desklinkv1.RequestSessionRequest(nil), remote.requestMessages...)
}

func (remote *fakeRemote) getEndSessionIDs() []string {
	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	return append([]string(nil), remote.endSessionIDs...)
}

// testClock 是可手动推进的测试时钟。
type testClock struct {
	mutex   sync.Mutex
	current time.Time
}

func (clock *testClock) now() time.Time {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()

	return clock.current
}

func (clock *testClock) advance(duration time.Duration) {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()

	clock.current = clock.current.Add(duration)
}

// fakeLinks 返回预设的对端链路快照，会话期间经 setLinks 替换。
type fakeLinks struct {
	mutex sync.Mutex
	links []tailnet.PeerLink
}

func (links *fakeLinks) GetLinks() []tailnet.PeerLink {
	links.mutex.Lock()
	defer links.mutex.Unlock()

	return links.links
}

// setLinks 替换链路快照，可与读取并发。
func (links *fakeLinks) setLinks(peerLinks []tailnet.PeerLink) {
	links.mutex.Lock()
	defer links.mutex.Unlock()

	links.links = peerLinks
}

// harness 是一套装配好的连接服务与全部假依赖。
type harness struct {
	records   *records.Store
	clock     *testClock
	links     *fakeLinks
	service   *Service
	peers     *fakePeers
	loopback  *fakeLoopback
	remote    *fakeRemote
	resolver  *fakeResolver
	recorder  *eventRecorder
	server    *httptest.Server
	statePath string
}

// newHarness 创建连接服务，状态文件位于临时目录，心跳间隔缩短到 20 毫秒。
func newHarness(t *testing.T) *harness {
	t.Helper()

	recorder := &eventRecorder{}
	remote := &fakeRemote{recorder: recorder}
	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewSessionServiceHandler(remote))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	peers := newFakePeers()
	loopback := &fakeLoopback{recorder: recorder}
	statePath := filepath.Join(t.TempDir(), "connection.json")
	clock := &testClock{current: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
	links := &fakeLinks{}
	recordStore, err := records.New(records.Options{Now: clock.now})
	require.NoError(t, err)

	resolver := &fakeResolver{devices: make(map[string]ResolvedDevice)}

	service, err := NewService(Options{
		Peers:     peers,
		Loopback:  loopback,
		StatePath: statePath,
		Recorder:  recordStore,
		Links:     links,
		Resolver:  resolver,
		NewSessionClient: func(_ netip.Addr, _ string) desklinkv1connect.SessionServiceClient {
			return desklinkv1connect.NewSessionServiceClient(server.Client(), server.URL)
		},
		PairingTimeout: 2 * time.Second,
	})

	require.NoError(t, err)

	service.heartbeatInterval = 20 * time.Millisecond
	service.now = clock.now

	t.Cleanup(func() {
		service.Close(context.Background())
	})

	return &harness{
		records:   recordStore,
		clock:     clock,
		links:     links,
		service:   service,
		peers:     peers,
		loopback:  loopback,
		remote:    remote,
		resolver:  resolver,
		recorder:  recorder,
		server:    server,
		statePath: statePath,
	}
}

// writeState 预置状态文件内容。
func (testHarness *harness) writeState(t *testing.T, content string) {
	t.Helper()

	require.NoError(t, os.WriteFile(testHarness.statePath, []byte(content), 0o600))
}

// readState 读取状态文件原文。
func (testHarness *harness) readState(t *testing.T) string {
	t.Helper()

	content, err := os.ReadFile(testHarness.statePath)

	require.NoError(t, err)

	return strings.TrimSpace(string(content))
}

// connectDevice 调用 ConnectDevice。
func (testHarness *harness) connectDevice(deviceID string) (*desklinkv1.ConnectDeviceResponse, error) {
	response, err := testHarness.service.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{
		DeviceId:      deviceID,
		QualityPreset: desklinkv1.QualityPreset_QUALITY_PRESET_BALANCED,
	}))

	if err != nil {
		return nil, err
	}

	return response.Msg, nil
}

// mustConnect 调用 ConnectDevice 并要求成功。
func (testHarness *harness) mustConnect(t *testing.T) *desklinkv1.ConnectDeviceResponse {
	t.Helper()

	response, err := testHarness.connectDevice(testDeviceID)

	require.NoError(t, err)

	return response
}

// pairDevice 调用 PairDevice。
func (testHarness *harness) pairDevice(deviceID string) error {
	_, err := testHarness.service.PairDevice(context.Background(), connect.NewRequest(&desklinkv1.PairDeviceRequest{DeviceId: deviceID}))

	return err
}

// endConnection 调用 EndConnection。
func (testHarness *harness) endConnection(deviceID string) error {
	_, err := testHarness.service.EndConnection(context.Background(), connect.NewRequest(&desklinkv1.EndConnectionRequest{DeviceId: deviceID}))

	return err
}

// forgetPairing 调用 ForgetPairing。
func (testHarness *harness) forgetPairing(deviceID string) error {
	_, err := testHarness.service.ForgetPairing(context.Background(), connect.NewRequest(&desklinkv1.ForgetPairingRequest{DeviceId: deviceID}))

	return err
}

// getConnectFailure 取出错误详情里的 ConnectFailure，没有时返回 nil。
func getConnectFailure(t *testing.T, err error) *desklinkv1.ConnectFailure {
	t.Helper()

	var connectError *connect.Error

	require.True(t, errors.As(err, &connectError), "错误应为 connect 错误: %v", err)

	for _, detail := range connectError.Details() {
		value, valueErr := detail.Value()

		require.NoError(t, valueErr)

		failure, isFailure := value.(*desklinkv1.ConnectFailure)

		if isFailure {
			return failure
		}
	}

	return nil
}

// requireFailure 断言错误的 connect 码与 ConnectFailure 原因。
func requireFailure(t *testing.T, err error, code connect.Code, reason desklinkv1.ConnectFailureReason) *desklinkv1.ConnectFailure {
	t.Helper()

	require.Error(t, err)
	require.Equal(t, code, connect.CodeOf(err))

	failure := getConnectFailure(t, err)

	require.NotNil(t, failure, "错误应带 ConnectFailure 详情")
	require.Equal(t, reason, failure.GetReason())

	return failure
}

// waitUntil 等待条件在 3 秒内成立。
func waitUntil(t *testing.T, condition func() bool, message string) {
	t.Helper()

	require.Eventually(t, condition, 3*time.Second, 5*time.Millisecond, message)
}
