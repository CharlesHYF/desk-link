// 被控端串流接线的单元测试，使用假 Sunshine、假转发与假 tailnet 节点
// 创建日期：2026-12-05
// 修改日期：2026-12-12

package daemon

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testSunshineBase 是假 Sunshine 实际使用的端口组基准，与标准端口组不同。
const testSunshineBase = 48000

// syncBuffer 是并发安全的日志缓冲。
type syncBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (buffer *syncBuffer) Write(content []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()

	return buffer.buffer.Write(content)
}

func (buffer *syncBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()

	return buffer.buffer.String()
}

// callRecorder 按发生顺序记录调用名。
type callRecorder struct {
	mutex sync.Mutex
	calls []string
}

func (recorder *callRecorder) record(call string) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()

	recorder.calls = append(recorder.calls, call)
}

func (recorder *callRecorder) getCalls() []string {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()

	return append([]string(nil), recorder.calls...)
}

// fakeSunshineAPI 是假的 Sunshine 管理接口，记录配对提交、取消配对与关闭串流调用。
type fakeSunshineAPI struct {
	mutex         sync.Mutex
	closeErr      error
	closeCount    int
	listCount     int
	submits       []sunshine.SubmitPinRequest
	pairedClients []sunshine.PairedClient
	// pairedAfterSubmit 是 SubmitPin 成功后新增到已配对列表的客户端，模拟 Sunshine 完成配对。
	pairedAfterSubmit []sunshine.PairedClient
	unpairedUUIDs     []string
	unpairErr         error
	unpairAllCount    int
	listClientsError  error
	pendingPairingID  string
	// onSubmit 与 onUnpair 在持有 mutex 时调用，模拟 Sunshine 同步更新状态文件。
	onSubmit func(api *fakeSunshineAPI)
	onUnpair func(api *fakeSunshineAPI, uuid string)
	// privacyCalls 按顺序记录会话防窥开关的设置值，privacyCloseCounts 记录每次设置时已关闭串流的次数。
	privacyCalls       []bool
	privacyCloseCounts []int
	privacyErr         error
}

func (api *fakeSunshineAPI) ListClients(_ context.Context) ([]sunshine.PairedClient, error) {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	return append([]sunshine.PairedClient(nil), api.pairedClients...), api.listClientsError
}

func (api *fakeSunshineAPI) UnpairClient(_ context.Context, uuid string) error {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	if api.unpairErr != nil {
		return api.unpairErr
	}

	api.unpairedUUIDs = append(api.unpairedUUIDs, uuid)

	if api.onUnpair != nil {
		api.onUnpair(api, uuid)
	}

	return nil
}

// setUnpairError 设置之后取消配对返回的错误，传 nil 恢复成功。
func (api *fakeSunshineAPI) setUnpairError(err error) {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	api.unpairErr = err
}

func (api *fakeSunshineAPI) UnpairAllClients(_ context.Context) error {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	api.unpairAllCount++

	return nil
}

func (api *fakeSunshineAPI) getUnpairedUUIDs() []string {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	return append([]string(nil), api.unpairedUUIDs...)
}

func (api *fakeSunshineAPI) getUnpairAllCount() int {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	return api.unpairAllCount
}

// ListPendingPairings 第一次查询（申请会话时记录基线）返回空，之后返回一个新出现的待配对请求。
func (api *fakeSunshineAPI) ListPendingPairings(_ context.Context) ([]sunshine.PendingPairing, error) {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	api.listCount++

	if api.listCount == 1 {
		return nil, nil
	}

	pairingID := api.pendingPairingID

	if pairingID == "" {
		pairingID = "pair-1"
	}

	return []sunshine.PendingPairing{{PairingID: pairingID, Name: "Control Mac"}}, nil
}

// setPendingPairingID 设置之后查询返回的待配对请求编号，默认为 pair-1。
func (api *fakeSunshineAPI) setPendingPairingID(pairingID string) {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	api.pendingPairingID = pairingID
}

func (api *fakeSunshineAPI) SubmitPin(_ context.Context, request sunshine.SubmitPinRequest) error {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	api.submits = append(api.submits, request)
	api.pairedClients = append(api.pairedClients, api.pairedAfterSubmit...)

	if api.onSubmit != nil {
		api.onSubmit(api)
	}

	return nil
}

// setPairedAfterSubmit 替换 SubmitPin 成功后新增的已配对客户端。
func (api *fakeSunshineAPI) setPairedAfterSubmit(pairedClients []sunshine.PairedClient) {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	api.pairedAfterSubmit = pairedClients
}

func (api *fakeSunshineAPI) CloseApp(_ context.Context) error {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	api.closeCount++

	return api.closeErr
}

func (api *fakeSunshineAPI) SetPrivacyMode(_ context.Context, isEnabled bool) error {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	api.privacyCalls = append(api.privacyCalls, isEnabled)
	api.privacyCloseCounts = append(api.privacyCloseCounts, api.closeCount)

	return api.privacyErr
}

func (api *fakeSunshineAPI) getPrivacyCalls() ([]bool, []int) {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	return append([]bool(nil), api.privacyCalls...), append([]int(nil), api.privacyCloseCounts...)
}

func (api *fakeSunshineAPI) getCloseCount() int {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	return api.closeCount
}

func (api *fakeSunshineAPI) getSubmits() []sunshine.SubmitPinRequest {
	api.mutex.Lock()
	defer api.mutex.Unlock()

	return append([]sunshine.SubmitPinRequest(nil), api.submits...)
}

// fakeSunshineInstance 是假的 Sunshine 实例，没有真实进程。
type fakeSunshineInstance struct {
	startErr error
	portSet  ports.PortSet
	api      *fakeSunshineAPI
	certFile string
	// stateFile 是模拟的 sunshine_state.json 路径，为空时实例不提供状态文件。
	stateFile string
	recorder  *callRecorder
}

func (instance *fakeSunshineInstance) Start(_ context.Context) (ports.PortSet, error) {
	instance.recorder.record("sunshine-start")

	if instance.startErr != nil {
		return ports.PortSet{}, instance.startErr
	}

	return instance.portSet, nil
}

func (instance *fakeSunshineInstance) Stop(_ context.Context) error {
	instance.recorder.record("sunshine-stop")

	return nil
}

func (instance *fakeSunshineInstance) NewClient() (SunshineAPI, error) {
	return instance.api, nil
}

func (instance *fakeSunshineInstance) GetCertFile() string {
	return instance.certFile
}

func (instance *fakeSunshineInstance) GetStateFile() string {
	return instance.stateFile
}

// fakeForwarding 是假的端口转发，关闭时记录调用。
type fakeForwarding struct {
	recorder *callRecorder
}

func (forwarding *fakeForwarding) Close() error {
	forwarding.recorder.record("forwarding-close")

	return nil
}

// summarizingForwarding 是支持流量汇总的假转发，记录每次汇总的原因。
type summarizingForwarding struct {
	recorder *callRecorder
	name     string
}

func (forwarding *summarizingForwarding) Close() error {
	return nil
}

func (forwarding *summarizingForwarding) LogTrafficSummary(reason string) {
	forwarding.recorder.record(forwarding.name + "-summary-" + reason)
}

// fakeLANForwarding 是假的局域网转发，关闭时记录调用。
type fakeLANForwarding struct {
	recorder *callRecorder
}

func (forwarding *fakeLANForwarding) Close() error {
	forwarding.recorder.record("lan-forwarding-close")

	return nil
}

// streamFixture 汇总被控端串流测试的假依赖。
type streamFixture struct {
	node              *fakeServiceNode
	instance          *fakeSunshineInstance
	recorder          *callRecorder
	output            *syncBuffer
	certDER           []byte
	options           Options
	mutex             sync.Mutex
	forwardConfigs    []ports.HostForwardConfig
	createdOptions    []sunshine.Options
	createInstanceErr error
	lanStartCount     int
}

func (fixture *streamFixture) getLANStartCount() int {
	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()

	return fixture.lanStartCount
}

func (fixture *streamFixture) getForwardConfigs() []ports.HostForwardConfig {
	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()

	return append([]ports.HostForwardConfig(nil), fixture.forwardConfigs...)
}

// newStreamFixture 创建配置了假 Sunshine 的服务选项，Sunshine 二进制路径只用来打开串流开关。
func newStreamFixture(t *testing.T) *streamFixture {
	t.Helper()

	portSet, err := ports.DerivePortSet(testSunshineBase)
	require.NoError(t, err)

	certDER := []byte("fake-certificate-der-bytes")
	certFile := filepath.Join(t.TempDir(), "cacert.pem")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER}), 0o600))

	recorder := &callRecorder{}
	fixture := &streamFixture{
		node:     &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()},
		recorder: recorder,
		output:   &syncBuffer{},
		certDER:  certDER,
		instance: &fakeSunshineInstance{
			portSet:  portSet,
			api:      &fakeSunshineAPI{},
			certFile: certFile,
			recorder: recorder,
		},
	}

	dataDir := t.TempDir()
	fixture.options = newServiceOptions(fixture.node, filepath.Join(dataDir, localapi.DiscoveryFileName), ":47980")
	fixture.options.SunshineBinaryPath = "/fake/sunshine"
	fixture.options.SunshineConfigDir = filepath.Join(dataDir, "DeskLink", "sunshine")
	fixture.options.SunshineConfigFile = filepath.Join(dataDir, "DeskLink", "install", "sunshine", "config", "sunshine.conf")
	fixture.options.RevocablePairingsPath = filepath.Join(dataDir, RevocablePairingsFileName)
	fixture.options.NewSunshine = func(options sunshine.Options) (SunshineInstance, error) {
		fixture.mutex.Lock()
		defer fixture.mutex.Unlock()

		fixture.createdOptions = append(fixture.createdOptions, options)

		if fixture.createInstanceErr != nil {
			return nil, fixture.createInstanceErr
		}

		return fixture.instance, nil
	}
	fixture.options.StartLANForwarding = func(_ ports.PortSet) (io.Closer, error) {
		fixture.mutex.Lock()
		defer fixture.mutex.Unlock()

		fixture.lanStartCount++

		return &fakeLANForwarding{recorder: recorder}, nil
	}
	fixture.options.StartHostForwarding = func(config ports.HostForwardConfig) (io.Closer, error) {
		fixture.mutex.Lock()
		defer fixture.mutex.Unlock()

		fixture.forwardConfigs = append(fixture.forwardConfigs, config)

		return &fakeForwarding{recorder: recorder}, nil
	}

	return fixture
}

// runFixture 启动 Run 并等待 Sunshine 启动流程结束，返回停止函数，调用后等待 Run 退出。
func (fixture *streamFixture) runFixture(t *testing.T) func() {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(fixture.output, nil))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- Run(ctx, logger, fixture.options)
	}()

	// 本地接口发现文件早于 Sunshine 启动写入，改为等待 Run 在串流启动流程结束后订阅 tailnet 状态
	select {
	case <-fixture.node.watchCalled:
	case err := <-done:
		cancel()
		t.Fatalf("Run 在 Sunshine 启动流程结束前退出: %v", err)
	case <-time.After(apiWaitTimeout):
		cancel()
		t.Fatal("等待 Sunshine 启动流程结束超时")
	}

	return func() {
		cancel()

		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(apiWaitTimeout):
			t.Fatal("取消 ctx 后 Run 没有退出")
		}
	}
}

func (fixture *streamFixture) newSessionClient() desklinkv1connect.SessionServiceClient {
	return desklinkv1connect.NewSessionServiceClient(http.DefaultClient, fixture.node.getListenURL())
}

func (fixture *streamFixture) newLocalClient(t *testing.T) desklinkv1connect.LocalServiceClient {
	t.Helper()

	discovery, err := localapi.ReadDiscovery(fixture.options.LocalAPIDiscoveryPath)
	require.NoError(t, err)

	return localapi.NewClient(nil, discovery)
}

// openSession 以同账号方式申请会话，返回响应。
func (fixture *streamFixture) openSession(t *testing.T) *desklinkv1.RequestSessionResponse {
	t.Helper()

	response, err := fixture.newSessionClient().RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: "Control Mac",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
	}))
	require.NoError(t, err)

	return response.Msg
}

// withSessionToken 返回携带会话令牌的请求。
func withSessionToken[T any](message *T, token string) *connect.Request[T] {
	request := connect.NewRequest(message)
	request.Header().Set(remoteapi.SessionTokenHeader, token)

	return request
}

// waitUntil 轮询条件直到成立或超时。
func waitUntil(t *testing.T, description string, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(apiWaitTimeout)

	for time.Now().Before(deadline) {
		if condition() {
			return
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatalf("等待超时: %s", description)
}

func TestSubmitPairingPinIsUnimplementedWithoutSunshineBinary(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.SunshineBinaryPath = ""
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openSession(t)
	_, err := fixture.newSessionClient().SubmitPairingPin(context.Background(), withSessionToken(&desklinkv1.SubmitPairingPinRequest{
		SessionId:  response.GetSessionId(),
		Pin:        "1234",
		ClientName: "Control Mac",
	}, response.GetSessionToken()))

	assert.Equal(t, connect.CodeUnimplemented, connect.CodeOf(err))
	assert.Empty(t, response.GetCertificateFingerprint())
	assert.Empty(t, fixture.recorder.getCalls(), "没有配置二进制时不应创建或启动 Sunshine")
}

func TestSubmitPairingPinSucceedsThroughInjectedSubmitter(t *testing.T) {
	fixture := newStreamFixture(t)
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openSession(t)
	_, err := fixture.newSessionClient().SubmitPairingPin(context.Background(), withSessionToken(&desklinkv1.SubmitPairingPinRequest{
		SessionId:  response.GetSessionId(),
		Pin:        "4321",
		ClientName: "Control Mac",
	}, response.GetSessionToken()))

	require.NoError(t, err)
	assert.Equal(t, []sunshine.SubmitPinRequest{{PairingID: "pair-1", PIN: "4321", Name: "Control Mac"}}, fixture.instance.api.getSubmits())

	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()

	require.Len(t, fixture.createdOptions, 1)
	assert.Equal(t, "/fake/sunshine", fixture.createdOptions[0].BinaryPath)
	assert.Equal(t, fixture.options.SunshineConfigDir, fixture.createdOptions[0].ConfigDir)
	assert.Equal(t, fixture.options.SunshineConfigFile, fixture.createdOptions[0].ConfigFile)
}

// failingServiceControl 是启动必定失败的服务控制，用来在 conf 写好后中止启动。
type failingServiceControl struct{}

// Start 返回固定错误。
func (failingServiceControl) Start(_ context.Context) error {
	return errors.New("测试中止服务启动")
}

// Stop 什么也不做。
func (failingServiceControl) Stop(_ context.Context) error {
	return nil
}

func TestCreateInstanceWritesWindowsServiceConfigToSunshineExeDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "DeskLink")
	configDir := filepath.Join(root, "sunshine")
	configFile := filepath.Join(root, "install", "sunshine", "config", "sunshine.conf")
	options := Options{
		SunshineConfigDir:      configDir,
		SunshineConfigFile:     configFile,
		SunshineServiceControl: failingServiceControl{},
	}
	stream := newHostStream(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), nil, options)

	instance, err := stream.createInstance()
	require.NoError(t, err)

	_, startErr := instance.Start(context.Background())
	require.Error(t, startErr, "替身服务拒绝启动，此时 conf 已经写好")

	content, err := os.ReadFile(configFile)
	require.NoError(t, err, "sunshine.exe 无参数时读取的位置必须有 conf")
	assert.Contains(t, string(content), "bind_address = 127.0.0.1\n")
	assert.Regexp(t, `(?m)^port = \d+$`, string(content))
	assert.Contains(t, string(content), "file_state = "+filepath.Join(configDir, "sunshine_state.json")+"\n")
	assert.NoFileExists(t, filepath.Join(configDir, "sunshine.conf"))
	assert.FileExists(t, filepath.Join(configDir, "desklink-instance.json"), "凭据与实例文件仍在配置目录")
}

func TestRequestSessionReturnsSunshineCertificateFingerprint(t *testing.T) {
	fixture := newStreamFixture(t)
	stop := fixture.runFixture(t)
	defer stop()

	digest := sha256.Sum256(fixture.certDER)
	response := fixture.openSession(t)

	assert.Equal(t, hex.EncodeToString(digest[:]), response.GetCertificateFingerprint())
}

func TestSunshineStartFailureKeepsServiceRunningAndPairingUnavailable(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.startErr = errors.New("端口组全部被占用")
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openSession(t)
	_, err := fixture.newSessionClient().SubmitPairingPin(context.Background(), withSessionToken(&desklinkv1.SubmitPairingPinRequest{
		SessionId:  response.GetSessionId(),
		Pin:        "1234",
		ClientName: "Control Mac",
	}, response.GetSessionToken()))

	assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
	assert.Empty(t, response.GetCertificateFingerprint(), "Sunshine 没有运行时没有证书指纹")
	assert.Contains(t, fixture.output.String(), "启动 Sunshine 失败")

	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}
	time.Sleep(50 * time.Millisecond)

	assert.Empty(t, fixture.getForwardConfigs(), "Sunshine 启动失败时不应转发")
}

func TestSunshineStartFailureRetriesOnNextReconcile(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.startErr = errors.New("等待 Sunshine 启动超时")
	stop := fixture.runFixture(t)
	defer stop()

	waitUntil(t, "首次启动失败", func() bool { return strings.Contains(fixture.output.String(), "启动 Sunshine 失败") })
	fixture.instance.startErr = nil
	fixture.node.setStatus(tailnet.NodeStatus{
		State:        tailnet.LoginStateRunning,
		TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.5")},
	})
	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}

	assert.Eventually(t, func() bool {
		return len(fixture.getForwardConfigs()) > 0
	}, 2*time.Second, 20*time.Millisecond, "Sunshine 首次启动失败后，下一次复核应重新启动并开始转发")
}

func TestSunshineCreateFailureKeepsServiceRunning(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.createInstanceErr = errors.New("二进制不可用")
	stop := fixture.runFixture(t)
	defer stop()

	assert.Contains(t, fixture.output.String(), "创建 Sunshine 实例失败")
	assert.NotEmpty(t, fixture.openSession(t).GetSessionId())
}

func TestHostForwardingStartsOnlyAfterTailnetRunningWithIPv4(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateNeedsLogin})
	stop := fixture.runFixture(t)

	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateNeedsLogin}
	time.Sleep(50 * time.Millisecond)
	assert.Empty(t, fixture.getForwardConfigs(), "未登录时不应转发")

	fixture.node.setStatus(tailnet.NodeStatus{
		State:        tailnet.LoginStateRunning,
		TailscaleIPs: []netip.Addr{netip.MustParseAddr("fd7a:115c:a1e0::1")},
	})
	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}
	time.Sleep(50 * time.Millisecond)
	assert.Empty(t, fixture.getForwardConfigs(), "只有 IPv6 地址时不应转发")

	fixture.node.setStatus(tailnet.NodeStatus{
		State:        tailnet.LoginStateRunning,
		TailscaleIPs: []netip.Addr{netip.MustParseAddr("fd7a:115c:a1e0::1"), netip.MustParseAddr("100.64.0.5")},
	})
	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}

	waitUntil(t, "转发启动", func() bool { return len(fixture.getForwardConfigs()) == 1 })

	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}
	time.Sleep(50 * time.Millisecond)

	configs := fixture.getForwardConfigs()
	require.Len(t, configs, 1, "已经转发后不应重复启动")
	assert.Equal(t, netip.MustParseAddr("100.64.0.5"), configs[0].TailnetAddress)
	assert.Equal(t, fixture.instance.portSet, configs[0].ActualSet)
	assert.Same(t, fixture.node, configs[0].Tailnet)
	assert.NotNil(t, configs[0].Options.Logger, "被控端 tailnet 转发必须记录逐连接诊断日志")

	stop()

	assert.Equal(t, []string{"sunshine-start", "lan-forwarding-close", "forwarding-close", "sunshine-stop"}, fixture.recorder.getCalls(), "未登录时开始局域网转发，登录后关闭，退出时先停转发再停 Sunshine")
}

func TestHostForwardingRetriesAfterStartFailure(t *testing.T) {
	fixture := newStreamFixture(t)
	attemptCount := 0
	fixture.options.StartHostForwarding = func(_ ports.HostForwardConfig) (io.Closer, error) {
		fixture.mutex.Lock()
		defer fixture.mutex.Unlock()

		attemptCount++

		if attemptCount == 1 {
			return nil, errors.New("地址被占用")
		}

		return &fakeForwarding{recorder: fixture.recorder}, nil
	}
	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateRunning, TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.5")}})
	stop := fixture.runFixture(t)
	defer stop()

	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}
	waitUntil(t, "首次转发失败", func() bool { return containsText(fixture.output, "启动被控端端口转发失败") })

	fixture.node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}
	waitUntil(t, "再次转发成功", func() bool { return containsText(fixture.output, "被控端端口转发已启动") })
}

// containsText 判断日志是否已包含指定文本。
func containsText(output *syncBuffer, text string) bool {
	return bytes.Contains([]byte(output.String()), []byte(text))
}

func TestSessionEndedByRemoteCloseStreaming(t *testing.T) {
	fixture := newStreamFixture(t)
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openSession(t)
	_, err := fixture.newSessionClient().EndSession(context.Background(), withSessionToken(&desklinkv1.EndSessionRequest{SessionId: response.GetSessionId()}, response.GetSessionToken()))

	require.NoError(t, err)
	assert.Equal(t, 1, fixture.instance.api.getCloseCount())
}

func TestSessionEndedLocallyClosesStreaming(t *testing.T) {
	fixture := newStreamFixture(t)
	stop := fixture.runFixture(t)
	defer stop()

	fixture.openSession(t)
	_, err := fixture.newLocalClient(t).EndActiveSession(context.Background(), connect.NewRequest(&desklinkv1.EndActiveSessionRequest{}))

	require.NoError(t, err)
	assert.Equal(t, 1, fixture.instance.api.getCloseCount())
}

func TestExpiredSessionClosesStreamingThroughEndHandler(t *testing.T) {
	fixture := newStreamFixture(t)
	logger := slog.New(slog.NewTextHandler(fixture.output, nil))
	stream := newHostStream(logger, fixture.node, fixture.options)
	stream.Start(context.Background())

	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	var clockMutex sync.Mutex

	clock := func() time.Time {
		clockMutex.Lock()
		defer clockMutex.Unlock()

		return now
	}
	sessions := session.NewManagerWithLease(30*time.Second, clock)
	sessions.SetEndHandler(stream.HandleSessionEnd)

	opened, err := sessions.Open("client-1", "Control Mac", "100.64.0.9")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		sessions.RunExpiryCheck(ctx, 5*time.Millisecond)
	}()

	clockMutex.Lock()
	now = now.Add(31 * time.Second)
	clockMutex.Unlock()

	<-sessions.WatchEnd(opened.ID)
	cancel()
	<-done

	assert.Equal(t, 1, fixture.instance.api.getCloseCount())
}

func TestHandleSessionEndLogsFailureWithoutPanic(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.api.closeErr = errors.New("Sunshine 拒绝")
	logger := slog.New(slog.NewTextHandler(fixture.output, nil))
	stream := newHostStream(logger, fixture.node, fixture.options)

	stream.HandleSessionEnd(session.Session{ID: "before-start"})
	assert.Contains(t, fixture.output.String(), "Sunshine 不可用")

	stream.Start(context.Background())
	stream.HandleSessionEnd(session.Session{ID: "after-start"})

	assert.Equal(t, 1, fixture.instance.api.getCloseCount())
	assert.Contains(t, fixture.output.String(), "关闭 Sunshine 串流失败")
}

func TestHandleSessionEndLogsTrafficSummaryOfBothForwardings(t *testing.T) {
	fixture := newStreamFixture(t)
	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)
	stream.forwarding = &summarizingForwarding{recorder: fixture.recorder, name: "tailnet"}
	stream.lanForward = &summarizingForwarding{recorder: fixture.recorder, name: "lan"}

	stream.HandleSessionEnd(session.Session{ID: "ended"})

	assert.Equal(t, []string{"tailnet-summary-session_end", "lan-summary-session_end"}, fixture.recorder.getCalls())
}

func TestHandleSessionEndSkipsForwardingWithoutSummary(t *testing.T) {
	fixture := newStreamFixture(t)
	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)
	stream.forwarding = &fakeForwarding{recorder: fixture.recorder}

	stream.HandleSessionEnd(session.Session{ID: "ended"})

	assert.Empty(t, fixture.recorder.getCalls(), "不支持汇总的转发器不调用，也不关闭")
}

func TestGetCertificateFingerprintReportsErrors(t *testing.T) {
	fixture := newStreamFixture(t)
	logger := slog.New(slog.NewTextHandler(fixture.output, nil))
	stream := newHostStream(logger, fixture.node, fixture.options)

	_, err := stream.GetCertificateFingerprint()
	require.Error(t, err, "Sunshine 没有运行")

	stream.Start(context.Background())

	fixture.instance.certFile = filepath.Join(t.TempDir(), "missing.pem")
	_, err = stream.GetCertificateFingerprint()
	require.Error(t, err, "证书文件不存在")

	emptyFile := filepath.Join(t.TempDir(), "empty.pem")
	require.NoError(t, os.WriteFile(emptyFile, []byte("not pem"), 0o600))

	fixture.instance.certFile = emptyFile
	_, err = stream.GetCertificateFingerprint()
	require.Error(t, err, "没有 CERTIFICATE 块")
}

func TestHostStreamIsInertWithoutSunshineBinary(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.SunshineBinaryPath = ""
	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)

	stream.Start(context.Background())
	stream.HandleTailnetEvent(context.Background())
	require.NoError(t, stream.Stop())

	assert.False(t, stream.isEnabled())
	assert.Nil(t, stream.buildPairingSubmitter())
	assert.Nil(t, stream.buildCertificateSource())
	assert.Empty(t, fixture.recorder.getCalls())
}

// fakeServiceControl 是假的 Sunshine 服务控制，只用来判断选项是否被透传。
type fakeServiceControl struct{}

func (control *fakeServiceControl) Start(_ context.Context) error {
	return nil
}

func (control *fakeServiceControl) Stop(_ context.Context) error {
	return nil
}

func TestHostStreamPassesServiceControlToSunshineOptions(t *testing.T) {
	fixture := newStreamFixture(t)
	serviceControl := &fakeServiceControl{}
	fixture.options.SunshineServiceControl = serviceControl
	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)

	stream.Start(context.Background())

	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()

	require.Len(t, fixture.createdOptions, 1)
	assert.Same(t, serviceControl, fixture.createdOptions[0].ServiceControl, "服务模式下透传服务控制")
	assert.Equal(t, fixture.options.SunshineBinaryPath, fixture.createdOptions[0].BinaryPath)
}

func TestHostStreamLeavesServiceControlNilInSubprocessMode(t *testing.T) {
	fixture := newStreamFixture(t)
	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)

	stream.Start(context.Background())

	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()

	require.Len(t, fixture.createdOptions, 1)
	assert.Nil(t, fixture.createdOptions[0].ServiceControl, "子进程模式下服务控制为 nil")
}

// fakeSwitchingInstance 是切换显示器时换端口组的假 Sunshine 实例，由 SetOutputName 把端口组切到 nextSet。
type fakeSwitchingInstance struct {
	*fakeSunshineInstance

	mutex      sync.Mutex
	currentSet ports.PortSet
	nextSet    ports.PortSet
}

func (instance *fakeSwitchingInstance) Start(_ context.Context) (ports.PortSet, error) {
	instance.recorder.record("sunshine-start")

	instance.mutex.Lock()
	defer instance.mutex.Unlock()

	return instance.currentSet, nil
}

func (instance *fakeSwitchingInstance) SetOutputName(_ context.Context, _ string) error {
	instance.mutex.Lock()
	defer instance.mutex.Unlock()

	instance.currentSet = instance.nextSet

	return nil
}

func (instance *fakeSwitchingInstance) PortSet() (ports.PortSet, bool) {
	instance.mutex.Lock()
	defer instance.mutex.Unlock()

	return instance.currentSet, true
}

// lanOpenRecorder 记录一次局域网转发打开使用的端口组。
type lanOpenRecorder struct {
	mutex    sync.Mutex
	openSets []ports.PortSet
}

func (recorder *lanOpenRecorder) getOpenSets() []ports.PortSet {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()

	return append([]ports.PortSet(nil), recorder.openSets...)
}

// newSwitchingStream 创建以端口组 A 启动的串流，tailnet 为未登录状态，局域网转发会打开并记录端口组。
func newSwitchingStream(t *testing.T, fixture *streamFixture) (*streamOutputController, *hostStream, *lanOpenRecorder, ports.PortSet, ports.PortSet) {
	t.Helper()

	setA := fixture.instance.portSet
	setB, err := ports.DerivePortSet(setA.Base + 100)
	require.NoError(t, err)

	lanRecorder := &lanOpenRecorder{}
	fixture.options.StartLANForwarding = func(actualSet ports.PortSet) (io.Closer, error) {
		lanRecorder.mutex.Lock()
		defer lanRecorder.mutex.Unlock()

		lanRecorder.openSets = append(lanRecorder.openSets, actualSet)

		return &fakeLANForwarding{recorder: fixture.recorder}, nil
	}
	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateNeedsLogin})

	instance := &fakeSwitchingInstance{fakeSunshineInstance: fixture.instance, currentSet: setA, nextSet: setB}
	fixture.options.NewSunshine = func(_ sunshine.Options) (SunshineInstance, error) {
		return instance, nil
	}

	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)
	stream.Start(context.Background())

	return &streamOutputController{stream: stream}, stream, lanRecorder, setA, setB
}

func TestSwitchOutputRebuildsLANForwardingWhenPortSetChanges(t *testing.T) {
	fixture := newStreamFixture(t)
	controller, _, lanRecorder, setA, setB := newSwitchingStream(t, fixture)

	require.Equal(t, []ports.PortSet{setA}, lanRecorder.getOpenSets(), "启动后局域网转发指向端口组 A")

	require.NoError(t, controller.SetOutputName(context.Background(), "2"))

	assert.True(t, containsCall(fixture.recorder, "lan-forwarding-close"), "旧局域网转发必须关闭")
	assert.Equal(t, []ports.PortSet{setA, setB}, lanRecorder.getOpenSets(), "新局域网转发必须指向端口组 B")
}

func TestSwitchOutputKeepsForwardingWhenPortSetUnchanged(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateRunning, TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.5")}})
	fixture.options.IsLANForwardingEnabled = true

	lanRecorder := &lanOpenRecorder{}
	fixture.options.StartLANForwarding = func(actualSet ports.PortSet) (io.Closer, error) {
		lanRecorder.mutex.Lock()
		defer lanRecorder.mutex.Unlock()

		lanRecorder.openSets = append(lanRecorder.openSets, actualSet)

		return &fakeLANForwarding{recorder: fixture.recorder}, nil
	}

	setA := fixture.instance.portSet
	instance := &fakeSwitchingInstance{fakeSunshineInstance: fixture.instance, currentSet: setA, nextSet: setA}
	fixture.options.NewSunshine = func(_ sunshine.Options) (SunshineInstance, error) {
		return instance, nil
	}

	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)
	stream.Start(context.Background())

	require.Equal(t, []ports.PortSet{setA}, lanRecorder.getOpenSets())
	require.Len(t, fixture.getForwardConfigs(), 1)

	controller := &streamOutputController{stream: stream}

	require.NoError(t, controller.SetOutputName(context.Background(), "2"))

	assert.False(t, containsCall(fixture.recorder, "lan-forwarding-close"), "端口组不变时不关闭局域网转发")
	assert.False(t, containsCall(fixture.recorder, "forwarding-close"), "端口组不变时不关闭 tailnet 转发")
	assert.Len(t, lanRecorder.getOpenSets(), 1, "端口组不变时不重建局域网转发")
	assert.Len(t, fixture.getForwardConfigs(), 1, "端口组不变时不重建 tailnet 转发")
}
