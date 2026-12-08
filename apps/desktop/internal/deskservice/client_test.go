// 发现文件读取、令牌失效重试与返回结构转换的单元测试
// 创建日期：2026-12-06
// 修改日期：2026-12-08

package deskservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/connector"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

const unavailableMessage = "未连接到 DeskLink 后台服务，请确认服务已启动"

func TestGetLocalStatusWithoutDiscoveryFileReturnsUnavailable(t *testing.T) {
	fix := newFixture(t)
	fix.discoveryError = os.ErrNotExist

	_, err := fix.service.GetLocalStatus(context.Background())

	require.Error(t, err)
	assert.Equal(t, unavailableMessage, err.Error())
	assert.Equal(t, 0, fix.local.statusCalls)
}

func TestMissingDiscoveryFileOnDiskReturnsUnavailable(t *testing.T) {
	t.Setenv("DESKLINK_DATA_DIR", t.TempDir())
	service := NewDeskService(Options{})

	_, err := service.ListPeerLinks(context.Background())

	require.Error(t, err)
	assert.Equal(t, unavailableMessage, err.Error())
}

func TestUnauthenticatedRereadsDiscoveryAndRetriesOnce(t *testing.T) {
	var mutex sync.Mutex
	tokens := []string{}
	staleLocal := &fakeLocal{
		statusFunc: func(ctx context.Context) (*desklinkv1.GetLocalStatusResponse, error) {
			return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("令牌无效"))
		},
	}
	freshLocal := &fakeLocal{
		statusFunc: func(ctx context.Context) (*desklinkv1.GetLocalStatusResponse, error) {
			return &desklinkv1.GetLocalStatusResponse{Node: &desklinkv1.NodeStatus{Hostname: "mac-mini"}}, nil
		},
	}
	service := NewDeskService(Options{
		ReadDiscovery: func() (localapi.Discovery, error) {
			mutex.Lock()
			defer mutex.Unlock()

			token := fmt.Sprintf("token-%d", len(tokens)+1)
			tokens = append(tokens, token)

			return localapi.Discovery{Address: "127.0.0.1:1", Token: token}, nil
		},
		NewClients: func(discovery localapi.Discovery) Clients {
			if discovery.Token == "token-1" {
				return Clients{Local: staleLocal}
			}

			return Clients{Local: freshLocal}
		},
		GOOS: "windows",
	})

	status, err := service.GetLocalStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "mac-mini", status.Hostname)
	assert.Equal(t, []string{"token-1", "token-2"}, tokens)
	assert.Equal(t, 1, staleLocal.statusCalls)
	assert.Equal(t, 1, freshLocal.statusCalls)
}

func TestRetryableErrorAfterRetryReturnsUnavailable(t *testing.T) {
	fix := newFixture(t)
	fix.local.statusFunc = func(ctx context.Context) (*desklinkv1.GetLocalStatusResponse, error) {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("令牌无效"))
	}

	_, err := fix.service.GetLocalStatus(context.Background())

	assert.Equal(t, ErrServiceUnavailable, err)
	assert.Equal(t, 2, fix.local.statusCalls)
	assert.Equal(t, 2, fix.discoveryReads)
}

func TestConnectionRefusedRetriesOnce(t *testing.T) {
	refused := connect.NewError(connect.CodeUnavailable, &net.OpError{
		Op:  "dial",
		Err: os.NewSyscallError("connect", syscall.ECONNREFUSED),
	})
	fix := newFixture(t)
	callCount := 0
	fix.local.listFunc = func(ctx context.Context) (*desklinkv1.ListPeerLinksResponse, error) {
		callCount++

		if callCount == 1 {
			return nil, refused
		}

		return &desklinkv1.ListPeerLinksResponse{}, nil
	}

	links, err := fix.service.ListPeerLinks(context.Background())

	require.NoError(t, err)
	assert.Empty(t, links)
	assert.Equal(t, 2, fix.local.listCalls)
	assert.Equal(t, 2, fix.discoveryReads)
}

func TestPlainConnectionRefusedErrorIsRetryable(t *testing.T) {
	assert.True(t, isRetryable(fmt.Errorf("拨号失败: %w", syscall.ECONNREFUSED)))
	assert.True(t, isRetryable(connect.NewError(connect.CodeUnavailable, &net.OpError{Op: "dial", Err: errors.New("拨号失败")})))
	assert.False(t, isRetryable(connect.NewError(connect.CodeUnavailable, errors.New("节点未启动"))))
	assert.True(t, isRetryable(connect.NewError(connect.CodeUnauthenticated, errors.New("未认证"))))
	assert.False(t, isRetryable(connect.NewError(connect.CodeInternal, errors.New("内部错误"))))
	assert.False(t, isRetryable(context.Canceled))
	assert.False(t, isRetryable(nil))
}

func TestNodeNotStartedUnavailableIsReturnedWithoutRetry(t *testing.T) {
	fix := newFixture(t)
	fix.local.statusFunc = func(ctx context.Context) (*desklinkv1.GetLocalStatusResponse, error) {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("tailnet 节点未启动"))
	}

	_, err := fix.service.GetLocalStatus(context.Background())

	require.Error(t, err)
	assert.NotEqual(t, ErrServiceUnavailable, err)
	assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
	assert.Equal(t, 1, fix.local.statusCalls)
	assert.Equal(t, 1, fix.discoveryReads)
}

func TestOtherErrorsAreReturnedWithoutRetry(t *testing.T) {
	fix := newFixture(t)
	fix.local.statusFunc = func(ctx context.Context) (*desklinkv1.GetLocalStatusResponse, error) {
		return nil, connect.NewError(connect.CodeInternal, errors.New("服务内部错误"))
	}

	_, err := fix.service.GetLocalStatus(context.Background())

	require.Error(t, err)
	assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	assert.Equal(t, 1, fix.local.statusCalls)
	assert.Equal(t, 1, fix.discoveryReads)
}

func TestDiscoveryDisappearsDuringRetryReturnsUnavailable(t *testing.T) {
	fix := newFixture(t)
	fix.local.statusFunc = func(ctx context.Context) (*desklinkv1.GetLocalStatusResponse, error) {
		fix.mutex.Lock()
		fix.discoveryError = os.ErrNotExist
		fix.mutex.Unlock()

		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("令牌无效"))
	}

	_, err := fix.service.GetLocalStatus(context.Background())

	assert.Equal(t, ErrServiceUnavailable, err)
	assert.Equal(t, 1, fix.local.statusCalls)
}

func TestClientsAreCachedBetweenCalls(t *testing.T) {
	fix := newFixture(t)

	_, err := fix.service.GetLocalStatus(context.Background())
	require.NoError(t, err)

	_, err = fix.service.ListPeerLinks(context.Background())
	require.NoError(t, err)

	assert.Equal(t, 1, fix.discoveryReads)
}

func TestGetLocalStatusConvertsFields(t *testing.T) {
	fix := newFixture(t)
	fix.local.statusFunc = func(ctx context.Context) (*desklinkv1.GetLocalStatusResponse, error) {
		return &desklinkv1.GetLocalStatusResponse{
			Node: &desklinkv1.NodeStatus{
				State:            desklinkv1.NodeState_NODE_STATE_RUNNING,
				AuthUrl:          "https://login.example/a",
				Hostname:         "mac-mini",
				DnsName:          "mac-mini.tail.ts.net.",
				TailscaleIps:     []string{"100.64.0.1", "fd7a::1"},
				AccountLoginName: "me@example.com",
				TailnetName:      "example.com",
				DeviceId:         "node-a",
			},
			IsRemoteControlAllowed: true,
			HasActiveSession:       true,
			ActiveClientName:       "办公室电脑",
		}, nil
	}

	status, err := fix.service.GetLocalStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, LocalStatusResponse{
		State:                  "running",
		AuthURL:                "https://login.example/a",
		Hostname:               "mac-mini",
		DNSName:                "mac-mini.tail.ts.net.",
		TailscaleIPs:           []string{"100.64.0.1", "fd7a::1"},
		AccountLoginName:       "me@example.com",
		TailnetName:            "example.com",
		DeviceID:               "node-a",
		OS:                     "macos",
		IsRemoteControlAllowed: true,
		HasActiveSession:       true,
		ActiveClientName:       "办公室电脑",
	}, status)
}

func TestGetLocalStatusWithoutNodeUsesUnknownState(t *testing.T) {
	fix := newFixture(t)

	status, err := fix.service.GetLocalStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "unknown", status.State)
	assert.NotNil(t, status.TailscaleIPs)
	assert.Empty(t, status.TailscaleIPs)
}

func TestLocalStatusJSONFieldNames(t *testing.T) {
	content, err := json.Marshal(buildLocalStatusResponse(&desklinkv1.GetLocalStatusResponse{}, "windows"))
	require.NoError(t, err)

	var fields map[string]any
	require.NoError(t, json.Unmarshal(content, &fields))

	wantKeys := []string{
		"state", "authUrl", "hostname", "dnsName", "tailscaleIps", "accountLoginName", "tailnetName",
		"deviceId", "os", "isRemoteControlAllowed", "hasActiveSession", "activeClientName",
	}

	assert.Len(t, fields, len(wantKeys))

	for _, key := range wantKeys {
		assert.Contains(t, fields, key)
	}

	assert.Equal(t, "windows", fields["os"])
	assert.Equal(t, []any{}, fields["tailscaleIps"])
}

func TestEventJSONFieldNames(t *testing.T) {
	testCases := []struct {
		name     string
		payload  any
		wantKeys []string
	}{
		{name: "PeerLinkResponse", payload: PeerLinkResponse{}, wantKeys: []string{"deviceId", "name", "dnsName", "kind", "regionName", "latencyMs"}},
		{name: "NodeStateEvent", payload: NodeStateEvent{}, wantKeys: []string{"state", "authUrl", "isLoginFinished", "errorMessage"}},
		{name: "ServiceStatusEvent", payload: ServiceStatusEvent{}, wantKeys: []string{"isAvailable", "message"}},
		{name: "ConnectProgressEvent", payload: ConnectProgressEvent{}, wantKeys: []string{"deviceId", "stage"}},
		{name: "ConnectFinishedEvent", payload: ConnectFinishedEvent{}, wantKeys: []string{"deviceId", "deviceName", "isSuccess", "stage", "reason", "message", "peerCertificateFingerprint"}},
		{name: "SessionEndedEvent", payload: SessionEndedEvent{}, wantKeys: []string{"deviceId", "errorMessage"}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			content, err := json.Marshal(testCase.payload)
			require.NoError(t, err)

			var fields map[string]any
			require.NoError(t, json.Unmarshal(content, &fields))

			assert.Len(t, fields, len(testCase.wantKeys))

			for _, key := range testCase.wantKeys {
				assert.Contains(t, fields, key)
			}
		})
	}
}

func TestEventNameConstants(t *testing.T) {
	assert.Equal(t, "desk:node-state", EventNodeState)
	assert.Equal(t, "desk:service-status", EventServiceStatus)
	assert.Equal(t, "desk:connect-progress", EventConnectProgress)
	assert.Equal(t, "desk:connect-finished", EventConnectFinished)
	assert.Equal(t, "desk:session-ended", EventSessionEnded)
}

func TestListPeerLinksWithoutPeersReturnsEmptySlice(t *testing.T) {
	fix := newFixture(t)

	links, err := fix.service.ListPeerLinks(context.Background())

	require.NoError(t, err)
	assert.NotNil(t, links)
	assert.Empty(t, links)

	content, err := json.Marshal(links)
	require.NoError(t, err)
	assert.JSONEq(t, "[]", string(content))
}

func TestListPeerLinksConvertsFields(t *testing.T) {
	fix := newFixture(t)
	fix.local.listFunc = func(ctx context.Context) (*desklinkv1.ListPeerLinksResponse, error) {
		return &desklinkv1.ListPeerLinksResponse{PeerLinks: []*desklinkv1.PeerLink{
			{DeviceId: "node-b", Name: "办公室电脑", DnsName: "office.tail.ts.net.", Kind: desklinkv1.LinkKind_LINK_KIND_DIRECT, LatencyMs: 12},
			{DeviceId: "node-c", Name: "家里电脑", Kind: desklinkv1.LinkKind_LINK_KIND_RELAY, RegionName: "东京", LatencyMs: 80},
		}}, nil
	}

	links, err := fix.service.ListPeerLinks(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []PeerLinkResponse{
		{DeviceID: "node-b", Name: "办公室电脑", DNSName: "office.tail.ts.net.", Kind: "direct", LatencyMs: 12},
		{DeviceID: "node-c", Name: "家里电脑", Kind: "relay", RegionName: "东京", LatencyMs: 80},
	}, links)
}

func TestListPeerLinksReturnsErrorWithEmptySlice(t *testing.T) {
	fix := newFixture(t)
	fix.discoveryError = os.ErrNotExist

	links, err := fix.service.ListPeerLinks(context.Background())

	require.Error(t, err)
	assert.NotNil(t, links)
}

func TestConvertNodeState(t *testing.T) {
	testCases := []struct {
		state desklinkv1.NodeState
		want  string
	}{
		{desklinkv1.NodeState_NODE_STATE_STARTING, "starting"},
		{desklinkv1.NodeState_NODE_STATE_NEEDS_LOGIN, "needs-login"},
		{desklinkv1.NodeState_NODE_STATE_NEEDS_MACHINE_AUTH, "needs-machine-auth"},
		{desklinkv1.NodeState_NODE_STATE_RUNNING, "running"},
		{desklinkv1.NodeState_NODE_STATE_STOPPED, "stopped"},
		{desklinkv1.NodeState_NODE_STATE_UNSPECIFIED, "unknown"},
		{desklinkv1.NodeState(99), "unknown"},
	}

	for _, testCase := range testCases {
		assert.Equal(t, testCase.want, convertNodeState(testCase.state), testCase.state.String())
	}
}

func TestConvertLinkKind(t *testing.T) {
	testCases := []struct {
		kind desklinkv1.LinkKind
		want string
	}{
		{desklinkv1.LinkKind_LINK_KIND_DIRECT, "direct"},
		{desklinkv1.LinkKind_LINK_KIND_RELAY, "relay"},
		{desklinkv1.LinkKind_LINK_KIND_PEER_RELAY, "peer-relay"},
		{desklinkv1.LinkKind_LINK_KIND_OFFLINE, "offline"},
		{desklinkv1.LinkKind_LINK_KIND_UNSPECIFIED, "unknown"},
		{desklinkv1.LinkKind(99), "unknown"},
	}

	for _, testCase := range testCases {
		assert.Equal(t, testCase.want, convertLinkKind(testCase.kind), testCase.kind.String())
	}
}

func TestConvertOS(t *testing.T) {
	assert.Equal(t, "macos", convertOS("darwin"))
	assert.Equal(t, "windows", convertOS("windows"))
	assert.Equal(t, "unknown", convertOS("linux"))
	assert.Equal(t, "unknown", convertOS(""))
}

func TestConvertStage(t *testing.T) {
	assert.Equal(t, "network", convertStage(connector.StageCheckNetwork))
	assert.Equal(t, "identity", convertStage(connector.StageVerifyIdentity))
	assert.Equal(t, "pairing", convertStage(connector.StagePairing))
	assert.Equal(t, "streaming", convertStage(connector.StageStartStream))
}

func TestConvertReason(t *testing.T) {
	testCases := []struct {
		reason connector.Reason
		want   string
	}{
		{connector.ReasonPeerOffline, "peer-offline"},
		{connector.ReasonRemoteControlDisabled, "remote-control-disabled"},
		{connector.ReasonAccountMismatch, "account-mismatch"},
		{connector.ReasonPeerBusy, "peer-busy"},
		{connector.ReasonPeerPermissionMissing, "peer-permission-missing"},
		{connector.ReasonPairingTimeout, "pairing-timeout"},
		{connector.ReasonPairingFailed, "pairing-failed"},
		{connector.ReasonMoonlightLaunchFailed, "moonlight-launch-failed"},
		{connector.ReasonUnknown, "unknown"},
		{connector.Reason(99), "unknown"},
	}

	for _, testCase := range testCases {
		assert.Equal(t, testCase.want, convertReason(testCase.reason))
	}
}

// fakeLocalHandler 是真实 ConnectRPC 服务端，用来验证默认客户端与流适配器。
type fakeLocalHandler struct {
	desklinkv1connect.UnimplementedLocalServiceHandler
}

func (handler *fakeLocalHandler) GetLocalStatus(ctx context.Context, request *connect.Request[desklinkv1.GetLocalStatusRequest]) (*connect.Response[desklinkv1.GetLocalStatusResponse], error) {
	if request.Header().Get("Authorization") != "Bearer secret" {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("令牌无效"))
	}

	return connect.NewResponse(&desklinkv1.GetLocalStatusResponse{
		Node: &desklinkv1.NodeStatus{State: desklinkv1.NodeState_NODE_STATE_RUNNING, Hostname: "mac-mini"},
	}), nil
}

func (handler *fakeLocalHandler) WatchNodeState(ctx context.Context, request *connect.Request[desklinkv1.WatchNodeStateRequest], stream *connect.ServerStream[desklinkv1.WatchNodeStateResponse]) error {
	return stream.Send(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_NEEDS_LOGIN, AuthUrl: "https://login.example/a"})
}

func (handler *fakeLocalHandler) WatchActiveSession(ctx context.Context, request *connect.Request[desklinkv1.WatchActiveSessionRequest], stream *connect.ServerStream[desklinkv1.WatchActiveSessionResponse]) error {
	return stream.Send(&desklinkv1.WatchActiveSessionResponse{HasActiveSession: true, ClientName: "控制端", SessionId: "session-1"})
}

func (handler *fakeLocalHandler) ExportDiagnostics(ctx context.Context, request *connect.Request[desklinkv1.ExportDiagnosticsRequest]) (*connect.Response[desklinkv1.ExportDiagnosticsResponse], error) {
	archive, err := buildArchiveBytes(map[string]string{"manifest.json": "{}"})

	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&desklinkv1.ExportDiagnosticsResponse{
		Archive:           archive,
		SuggestedFileName: "desklink-diagnostics-real.zip",
	}), nil
}

func TestDefaultClientsWatchSessionAndExportDiagnosticsAgainstRealServer(t *testing.T) {
	_, handler := desklinkv1connect.NewLocalServiceHandler(&fakeLocalHandler{})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	dataDir := t.TempDir()
	t.Setenv("DESKLINK_DATA_DIR", dataDir)
	require.NoError(t, localapi.WriteDiscovery(filepath.Join(dataDir, localapi.DiscoveryFileName), localapi.Discovery{
		Address: server.Listener.Addr().String(),
		Token:   "secret",
	}))

	emitter := &fakeEmitter{}
	dialog := &fakeSaveDialog{path: filepath.Join(t.TempDir(), "real.zip")}
	service := NewDeskService(Options{
		Emitter: emitter,
		GOOS:    "darwin",
	})
	ConfigureDiagnostics(service, DiagnosticsOptions{SaveDialog: dialog, DesktopLogDir: t.TempDir()})

	require.NoError(t, service.ServiceStartup(context.Background(), applicationServiceOptions()))
	t.Cleanup(func() { _ = service.ServiceShutdown() })

	stopSessionWatch := StartSessionWatch(service)
	t.Cleanup(stopSessionWatch)

	emitter.waitForCount(t, EventActiveSession, 1)
	assert.Equal(t, ActiveSessionState{HasActiveSession: true, ClientName: "控制端", SessionID: "session-1"}, emitter.getNamed(EventActiveSession)[0])

	response, err := service.ExportDiagnostics(context.Background())

	require.NoError(t, err)
	assert.Equal(t, dialog.path, response.FilePath)
	assert.Equal(t, "desklink-diagnostics-real.zip", dialog.options.DefaultFileName)
	assert.Contains(t, readTestArchive(t, dialog.path), "manifest.json")
}

func TestExportDiagnosticsRefusedConnectionReturnsStoppedMessage(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	dataDir := t.TempDir()
	t.Setenv("DESKLINK_DATA_DIR", dataDir)
	require.NoError(t, localapi.WriteDiscovery(filepath.Join(dataDir, localapi.DiscoveryFileName), localapi.Discovery{Address: address, Token: "secret"}))

	dialog := &fakeSaveDialog{path: filepath.Join(t.TempDir(), "never.zip")}
	service := NewDeskService(Options{GOOS: "darwin"})
	ConfigureDiagnostics(service, DiagnosticsOptions{SaveDialog: dialog})

	_, err = service.ExportDiagnostics(context.Background())

	assert.Equal(t, ErrDiagnosticsServiceUnavailable, err)
	assert.Zero(t, dialog.calls)
}

func TestDefaultClientsWorkAgainstRealServer(t *testing.T) {
	_, handler := desklinkv1connect.NewLocalServiceHandler(&fakeLocalHandler{})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	dataDir := t.TempDir()
	t.Setenv("DESKLINK_DATA_DIR", dataDir)
	require.NoError(t, localapi.WriteDiscovery(filepath.Join(dataDir, localapi.DiscoveryFileName), localapi.Discovery{
		Address: server.Listener.Addr().String(),
		Token:   "secret",
	}))

	emitter := &fakeEmitter{}
	service := NewDeskService(Options{Emitter: emitter, Browser: &fakeBrowser{}, GOOS: "darwin"})

	status, err := service.GetLocalStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "running", status.State)
	assert.Equal(t, "mac-mini", status.Hostname)

	require.NoError(t, service.ServiceStartup(context.Background(), applicationServiceOptions()))
	t.Cleanup(func() { _ = service.ServiceShutdown() })

	emitter.waitForCount(t, EventNodeState, 1)
	assert.Equal(t, NodeStateEvent{State: "needs-login", AuthURL: "https://login.example/a"}, emitter.getNamed(EventNodeState)[0])
}

func TestDefaultClientsRereadTokenAfterServiceRestart(t *testing.T) {
	_, handler := desklinkv1connect.NewLocalServiceHandler(&fakeLocalHandler{})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	dataDir := t.TempDir()
	t.Setenv("DESKLINK_DATA_DIR", dataDir)
	discoveryPath := filepath.Join(dataDir, localapi.DiscoveryFileName)
	require.NoError(t, localapi.WriteDiscovery(discoveryPath, localapi.Discovery{Address: server.Listener.Addr().String(), Token: "old"}))

	service := NewDeskService(Options{GOOS: "darwin"})

	_, err := service.GetLocalStatus(context.Background())
	assert.Equal(t, ErrServiceUnavailable, err, "旧令牌重试后仍被拒绝")

	require.NoError(t, localapi.WriteDiscovery(discoveryPath, localapi.Discovery{Address: server.Listener.Addr().String(), Token: "secret"}))

	status, err := service.GetLocalStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "mac-mini", status.Hostname)
}

func TestDefaultClientsRefusedConnectionReturnsUnavailable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	dataDir := t.TempDir()
	t.Setenv("DESKLINK_DATA_DIR", dataDir)
	require.NoError(t, localapi.WriteDiscovery(filepath.Join(dataDir, localapi.DiscoveryFileName), localapi.Discovery{Address: address, Token: "secret"}))

	service := NewDeskService(Options{GOOS: "darwin"})

	_, err = service.GetLocalStatus(context.Background())

	assert.Equal(t, ErrServiceUnavailable, err)
}
