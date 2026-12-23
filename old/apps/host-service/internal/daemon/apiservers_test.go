// 接口服务启动与停止的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package daemon

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/filerecv"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/display"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// apiWaitTimeout 是等待接口服务就绪或退出的上限。
const apiWaitTimeout = 3 * time.Second

// fakeServiceNode 在假节点上补齐接口服务需要的能力，Listen 落在本机回环地址。
type fakeServiceNode struct {
	*fakeTailnetNode
	listenErr error
	listener  net.Listener

	statusMu sync.Mutex
	status   *tailnet.NodeStatus
}

func (node *fakeServiceNode) GetStatus(_ context.Context) (tailnet.NodeStatus, error) {
	node.statusMu.Lock()
	defer node.statusMu.Unlock()

	if node.status != nil {
		return *node.status, nil
	}

	return tailnet.NodeStatus{State: tailnet.LoginStateRunning, DeviceID: "node-self", Hostname: "work-mac"}, nil
}

// setStatus 设置 GetStatus 返回的节点状态。
func (node *fakeServiceNode) setStatus(status tailnet.NodeStatus) {
	node.statusMu.Lock()
	defer node.statusMu.Unlock()

	node.status = &status
}

func (node *fakeServiceNode) FindPeer(_ context.Context, _ string) (tailnet.PeerInfo, error) {
	return tailnet.PeerInfo{}, tailnet.ErrPeerNotFound
}

func (node *fakeServiceNode) Dial(_ context.Context, _ string, _ string) (net.Conn, error) {
	return nil, errors.New("测试节点不支持拨号")
}

func (node *fakeServiceNode) ListenPacket(_ string, _ string) (net.PacketConn, error) {
	return nil, errors.New("测试节点不支持监听 UDP")
}

func (node *fakeServiceNode) Login(_ context.Context) error {
	return nil
}

func (node *fakeServiceNode) Logout(_ context.Context) error {
	return nil
}

func (node *fakeServiceNode) VerifySameAccount(_ context.Context, _ string) (tailnet.PeerIdentity, error) {
	return tailnet.PeerIdentity{LoginName: "owner@example.com"}, nil
}

func (node *fakeServiceNode) Listen(_ string, _ string) (net.Listener, error) {
	if node.listenErr != nil {
		return nil, node.listenErr
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")

	node.statusMu.Lock()
	node.listener = listener
	node.statusMu.Unlock()

	return listener, err
}

// getListenURL 返回 tailnet 接口监听地址对应的 HTTP 地址，尚未监听时返回空串。
func (node *fakeServiceNode) getListenURL() string {
	node.statusMu.Lock()
	defer node.statusMu.Unlock()

	if node.listener == nil {
		return ""
	}

	return "http://" + node.listener.Addr().String()
}

func newServiceOptions(node *fakeServiceNode, discoveryPath string, remoteAddress string) Options {
	options := Options{
		TailnetConfig:         tailnet.Config{Hostname: "work-mac", StateDir: "/tmp/desklink/tailnet"},
		NewTailnetNode:        func(_ tailnet.Config) (TailnetNode, error) { return node, nil },
		RemoteAPIAddress:      remoteAddress,
		LocalAPIDiscoveryPath: discoveryPath,
	}

	stressDir := os.Getenv("DESKLINK_STRESS_DIR")

	if stressDir != "" {
		options.ConnectionStatePath = filepath.Join(stressDir, "connections.json")

		if err := os.Setenv(DataDirEnv, stressDir); err != nil {
			panic("设置压测数据目录失败: " + err.Error())
		}

		writeStressLogs(filepath.Join(stressDir, "logs"))
	}

	return options
}

// stressLogFileCount 与 stressLogFileBytes 决定压测导出诊断包时日志目录的固定大小。
const (
	stressLogFileCount = 2
	stressLogFileBytes = 1024 * 1024
)

// writeStressLogs 在目录下写入固定数量与大小的测试日志，供压测导出诊断包，失败时直接中止压测服务。
func writeStressLogs(logDir string) {
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		panic("创建压测日志目录失败: " + err.Error())
	}

	line := "2026-12-08T10:20:30 level=INFO msg=pair owner@example.com from 100.64.1.23 code=654321 listen=127.0.0.1:47980\n"
	content := strings.Repeat(line, stressLogFileBytes/len(line))

	for index := range stressLogFileCount {
		path := filepath.Join(logDir, "desk-link-stress-"+strconv.Itoa(index)+".log")

		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			panic("写入压测日志失败: " + err.Error())
		}
	}
}

// waitForFile 等待文件出现。
func waitForFile(t *testing.T, path string) {
	t.Helper()

	deadline := time.Now().Add(apiWaitTimeout)

	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("文件 %s 没有在限定时间内出现", path)
}

func TestRunStartsLocalAndRemoteAPIs(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	discoveryPath := filepath.Join(t.TempDir(), localapi.DiscoveryFileName)
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- Run(ctx, logger, newServiceOptions(node, discoveryPath, ":47980"))
	}()

	waitForFile(t, discoveryPath)

	discovery, err := localapi.ReadDiscovery(discoveryPath)
	require.NoError(t, err)

	localClient := localapi.NewClient(nil, discovery)
	status, err := localClient.GetLocalStatus(ctx, connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	require.NoError(t, err)
	assert.Equal(t, desklinkv1.NodeState_NODE_STATE_RUNNING, status.Msg.GetNode().GetState())
	assert.True(t, status.Msg.GetIsRemoteControlAllowed())

	wrongClient := localapi.NewClient(nil, localapi.Discovery{Address: discovery.Address, Token: "wrong"})
	_, err = wrongClient.GetLocalStatus(ctx, connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	remoteClient := desklinkv1connect.NewHostInfoServiceClient(http.DefaultClient, "http://"+node.listener.Addr().String())
	hostInfo, err := remoteClient.GetHostInfo(ctx, connect.NewRequest(&desklinkv1.GetHostInfoRequest{}))
	require.NoError(t, err)
	assert.Equal(t, "work-mac", hostInfo.Msg.GetHostInfo().GetDeviceName())
	require.NotEmpty(t, hostInfo.Msg.GetHostInfo().GetEncoder().GetCodecs(), "没有 Sunshine 时编码器按仅 H.264 上报")
	assert.Equal(t, desklinkv1.VideoCodec_VIDEO_CODEC_H264, hostInfo.Msg.GetHostInfo().GetEncoder().GetCodecs()[0].GetCodec())

	_, err = localClient.SetRemoteControlAllowed(ctx, connect.NewRequest(&desklinkv1.SetRemoteControlAllowedRequest{IsAllowed: false}))
	require.NoError(t, err)

	hostInfo, err = remoteClient.GetHostInfo(ctx, connect.NewRequest(&desklinkv1.GetHostInfoRequest{}))
	require.NoError(t, err)
	assert.False(t, hostInfo.Msg.GetHostInfo().GetIsRemoteControlAllowed())

	cancel()

	select {
	case runErr := <-done:
		require.NoError(t, runErr)
	case <-time.After(apiWaitTimeout):
		t.Fatal("取消 ctx 后 Run 没有退出")
	}

	_, statErr := os.Stat(discoveryPath)
	assert.True(t, os.IsNotExist(statErr), "退出后应删除发现文件")
	assert.Equal(t, 1, node.getStopCount())
}

func TestRunLocalAPIServesConnectionServiceWithSharedToken(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), "")
	options.ConnectionStatePath = filepath.Join(t.TempDir(), "connections.json")
	_, stop := runUntilLocalAPIReady(t, options)
	defer stop()

	discovery, err := localapi.ReadDiscovery(options.LocalAPIDiscoveryPath)
	require.NoError(t, err)

	connectionClient := localapi.NewConnectionClient(nil, discovery)
	_, err = connectionClient.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{DeviceId: "unknown-device"}))
	assert.Equal(t, connect.CodeUnavailable, connect.CodeOf(err), "带令牌应进入 ConnectionService，找不到设备返回 Unavailable")

	_, err = connectionClient.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	wrongClient := localapi.NewConnectionClient(nil, localapi.Discovery{Address: discovery.Address, Token: "wrong"})
	_, err = wrongClient.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{DeviceId: "unknown-device"}))
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestRunLocalAPIRejectsConnectionServiceWithoutToken(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), "")
	_, stop := runUntilLocalAPIReady(t, options)
	defer stop()

	discovery, err := localapi.ReadDiscovery(options.LocalAPIDiscoveryPath)
	require.NoError(t, err)

	procedure := desklinkv1connect.ConnectionServiceConnectDeviceProcedure
	request, err := http.NewRequest(http.MethodPost, "http://"+discovery.Address+procedure, strings.NewReader("{}"))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)

	defer func() {
		_ = response.Body.Close()
	}()

	assert.Equal(t, http.StatusUnauthorized, response.StatusCode)
}

func TestRunSkipsAPIsWhenAddressesAreEmpty(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	discoveryPath := filepath.Join(t.TempDir(), localapi.DiscoveryFileName)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, Run(ctx, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), newServiceOptions(node, "", "")))

	assert.Nil(t, node.listener)

	_, statErr := os.Stat(discoveryPath)
	assert.True(t, os.IsNotExist(statErr))
}

func TestRunReturnsErrorWhenTailnetListenFails(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode(), listenErr: errors.New("端口被占用")}
	discoveryPath := filepath.Join(t.TempDir(), localapi.DiscoveryFileName)

	err := Run(context.Background(), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), newServiceOptions(node, discoveryPath, ":47980"))

	require.ErrorIs(t, err, node.listenErr)
	assert.Contains(t, err.Error(), "启动接口服务失败")
	assert.Equal(t, 1, node.getStopCount())

	_, statErr := os.Stat(discoveryPath)
	assert.True(t, os.IsNotExist(statErr), "没有启动的服务不应写发现文件")
}

func TestRunStopsAPIsWhenWatchStateFails(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	node.watchErr = errors.New("订阅失败")
	discoveryPath := filepath.Join(t.TempDir(), localapi.DiscoveryFileName)
	done := make(chan error, 1)

	go func() {
		done <- Run(context.Background(), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), newServiceOptions(node, discoveryPath, ":47980"))
	}()

	select {
	case err := <-done:
		require.ErrorIs(t, err, node.watchErr)
	case <-time.After(apiWaitTimeout):
		t.Fatal("订阅失败后 Run 应停止接口服务并返回")
	}

	_, statErr := os.Stat(discoveryPath)
	assert.True(t, os.IsNotExist(statErr))
}

func TestRunReturnsErrorWhenDiscoveryPathIsNotWritable(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))

	err := Run(context.Background(), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), newServiceOptions(node, filepath.Join(blocker, localapi.DiscoveryFileName), ":47980"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "启动接口服务失败")
	assert.Equal(t, 1, node.getStopCount())
}

// runUntilLocalAPIReady 启动 Run 并返回本地客户端与停止函数，停止后等待 Run 退出。
func runUntilLocalAPIReady(t *testing.T, options Options) (desklinkv1connect.LocalServiceClient, func()) {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- Run(ctx, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), options)
	}()

	waitForFile(t, options.LocalAPIDiscoveryPath)

	discovery, err := localapi.ReadDiscovery(options.LocalAPIDiscoveryPath)
	require.NoError(t, err)

	return localapi.NewClient(nil, discovery), func() {
		cancel()

		select {
		case runErr := <-done:
			require.NoError(t, runErr)
		case <-time.After(apiWaitTimeout):
			t.Fatal("取消 ctx 后 Run 没有退出")
		}
	}
}

func TestRunAppliesDiscoveryAccessOnEveryStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不使用 Unix 权限位与属组")
	}

	group, err := user.LookupGroupId(strconv.Itoa(os.Getgid()))
	require.NoError(t, err)

	discoveryPath := filepath.Join(t.TempDir(), localapi.DiscoveryFileName)

	for start := 0; start < 2; start++ {
		node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
		options := newServiceOptions(node, discoveryPath, "")
		options.LocalAPIAccess = localapi.DiscoveryAccess{Mode: 0o640, GroupName: group.Name}

		_, stop := runUntilLocalAPIReady(t, options)

		info, statErr := os.Stat(discoveryPath)
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0o640), info.Mode().Perm(), "第 %d 次启动后发现文件应为 0640", start)

		stop()
	}
}

func TestRunKeepsRemoteSwitchOffAfterRestart(t *testing.T) {
	dataDir := t.TempDir()
	discoveryPath := filepath.Join(dataDir, localapi.DiscoveryFileName)
	options := newServiceOptions(&fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}, discoveryPath, "")
	options.RemoteSettingsPath = filepath.Join(dataDir, hostinfo.SettingsFileName)

	firstClient, stopFirst := runUntilLocalAPIReady(t, options)
	_, err := firstClient.SetRemoteControlAllowed(context.Background(), connect.NewRequest(&desklinkv1.SetRemoteControlAllowedRequest{IsAllowed: false}))
	require.NoError(t, err)
	stopFirst()

	options = newServiceOptions(&fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}, discoveryPath, "")
	options.RemoteSettingsPath = filepath.Join(dataDir, hostinfo.SettingsFileName)

	secondClient, stopSecond := runUntilLocalAPIReady(t, options)
	defer stopSecond()

	status, err := secondClient.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	require.NoError(t, err)
	assert.False(t, status.Msg.GetIsRemoteControlAllowed(), "关闭被控后重启服务，开关应保持关闭")
}

func TestRunReturnsErrorWhenSettingsFileIsCorrupt(t *testing.T) {
	dataDir := t.TempDir()
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(dataDir, localapi.DiscoveryFileName), "")
	options.RemoteSettingsPath = filepath.Join(dataDir, hostinfo.SettingsFileName)
	require.NoError(t, os.WriteFile(options.RemoteSettingsPath, []byte("not json"), 0o600))

	err := Run(context.Background(), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), options)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "加载被控开关失败")
	assert.Equal(t, 1, node.getStopCount())
}

// useUnprivilegedReceivePolicy 让接收目录使用非特权策略，避免以 LocalSystem 或 root 运行测试时临时目录被拒绝。
func useUnprivilegedReceivePolicy(t *testing.T) {
	t.Helper()

	policy := filerecv.NewUnprivilegedPolicy()
	receiveDirectoryPolicyOverride = &policy

	t.Cleanup(func() {
		receiveDirectoryPolicyOverride = nil
	})
}

func TestReceiveDirectoryPolicyOverrideIsNilByDefault(t *testing.T) {
	assert.Nil(t, receiveDirectoryPolicyOverride)
}

// startTransferAPIs 启动配置了接收目录记录文件的服务，返回本地传输客户端、tailnet 地址与停止函数。
func startTransferAPIs(t *testing.T) (desklinkv1connect.LocalTransferServiceClient, string, func()) {
	client, _, remoteURL, stop := startTransferAPIsWithDiscovery(t)

	return client, remoteURL, stop
}

// startTransferAPIsWithDiscovery 与 startTransferAPIs 相同，并额外返回本地接口发现信息。
func startTransferAPIsWithDiscovery(t *testing.T) (desklinkv1connect.LocalTransferServiceClient, localapi.Discovery, string, func()) {
	t.Helper()

	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":0")
	options.ConnectionStatePath = filepath.Join(t.TempDir(), "connections.json")

	_, stop := runUntilLocalAPIReady(t, options)

	discovery, err := localapi.ReadDiscovery(options.LocalAPIDiscoveryPath)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		return node.getListenURL() != ""
	}, apiWaitTimeout, 10*time.Millisecond)

	return localapi.NewTransferClient(localapi.NewH2CHTTPClient(), discovery), discovery, node.getListenURL(), stop
}

func TestStartAPIServersLocalInterfaceReadsAndWritesReceiveDirectory(t *testing.T) {
	useUnprivilegedReceivePolicy(t)

	transferClient, _, stop := startTransferAPIs(t)

	defer stop()

	ctx := context.Background()
	initial, err := transferClient.GetReceiveDirectory(ctx, connect.NewRequest(&desklinkv1.GetReceiveDirectoryRequest{}))

	require.NoError(t, err)
	assert.Empty(t, initial.Msg.GetPath())

	_, err = transferClient.SetReceiveDirectory(ctx, connect.NewRequest(&desklinkv1.SetReceiveDirectoryRequest{Path: "relative/dir"}))

	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	target := filepath.Join(t.TempDir(), "incoming")

	_, err = transferClient.SetReceiveDirectory(ctx, connect.NewRequest(&desklinkv1.SetReceiveDirectoryRequest{Path: target}))

	require.NoError(t, err)

	updated, err := transferClient.GetReceiveDirectory(ctx, connect.NewRequest(&desklinkv1.GetReceiveDirectoryRequest{}))

	require.NoError(t, err)
	assert.Equal(t, target, updated.Msg.GetPath())
}

func TestStartAPIServersLocalTransferRejectsWrongToken(t *testing.T) {
	_, discovery, _, stop := startTransferAPIsWithDiscovery(t)

	defer stop()

	wrongClient := localapi.NewTransferClient(localapi.NewH2CHTTPClient(), localapi.Discovery{Address: discovery.Address, Token: "wrong"})
	_, err := wrongClient.GetReceiveDirectory(context.Background(), connect.NewRequest(&desklinkv1.GetReceiveDirectoryRequest{}))

	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}

func TestStartAPIServersRemoteInterfaceReceivesUploadedFile(t *testing.T) {
	useUnprivilegedReceivePolicy(t)

	transferClient, remoteURL, stop := startTransferAPIs(t)

	defer stop()

	ctx := context.Background()
	target := filepath.Join(t.TempDir(), "incoming")

	_, err := transferClient.SetReceiveDirectory(ctx, connect.NewRequest(&desklinkv1.SetReceiveDirectoryRequest{Path: target}))

	require.NoError(t, err)

	httpClient := localapi.NewH2CHTTPClient()
	sessionClient := desklinkv1connect.NewSessionServiceClient(httpClient, remoteURL)
	fileClient := desklinkv1connect.NewFileServiceClient(httpClient, remoteURL)
	session, err := sessionClient.RequestSession(ctx, connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "peer-1",
		ClientName: "peer",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
	}))

	require.NoError(t, err)

	prepareRequest := connect.NewRequest(&desklinkv1.PrepareUploadRequest{
		SessionId:  session.Msg.GetSessionId(),
		FileCount:  1,
		TotalBytes: 5,
	})
	prepareRequest.Header().Set("x-desklink-session-token", session.Msg.GetSessionToken())

	prepared, err := fileClient.PrepareUpload(ctx, prepareRequest)

	require.NoError(t, err)

	stream := fileClient.Upload(ctx)
	stream.RequestHeader().Set("x-desklink-session-token", session.Msg.GetSessionToken())

	require.NoError(t, stream.Send(&desklinkv1.UploadRequest{
		Payload: &desklinkv1.UploadRequest_FileInfo{
			FileInfo: &desklinkv1.FileInfo{RelativePath: "hello.txt", SizeBytes: 5, TransferId: prepared.Msg.GetTransferId()},
		},
	}))
	require.NoError(t, stream.Send(&desklinkv1.UploadRequest{Payload: &desklinkv1.UploadRequest_Chunk{Chunk: []byte("hello")}}))

	uploaded, err := stream.CloseAndReceive()

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(target, "hello.txt"), uploaded.Msg.GetSavedPath())

	content, err := os.ReadFile(uploaded.Msg.GetSavedPath())

	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))
}

func TestStartAPIServersRemoteClipboardIsImplemented(t *testing.T) {
	_, remoteURL, stop := startTransferAPIs(t)

	defer stop()

	ctx := context.Background()
	httpClient := localapi.NewH2CHTTPClient()
	sessionClient := desklinkv1connect.NewSessionServiceClient(httpClient, remoteURL)
	session, err := sessionClient.RequestSession(ctx, connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "peer-1",
		ClientName: "peer",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
	}))

	require.NoError(t, err)

	stream := desklinkv1connect.NewClipboardServiceClient(httpClient, remoteURL).Sync(ctx)
	stream.RequestHeader().Set("x-desklink-session-token", session.Msg.GetSessionToken())

	require.NoError(t, stream.Send(nil))
	require.NoError(t, stream.CloseRequest())

	_, err = stream.Receive()

	assert.ErrorIs(t, err, io.EOF)
}

func TestStartAPIServersWithoutConnectionStatePathLeavesFilesUnimplemented(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":0")
	_, stop := runUntilLocalAPIReady(t, options)

	defer stop()

	require.Eventually(t, func() bool {
		return node.getListenURL() != ""
	}, apiWaitTimeout, 10*time.Millisecond)

	ctx := context.Background()
	httpClient := localapi.NewH2CHTTPClient()
	session, err := desklinkv1connect.NewSessionServiceClient(httpClient, node.getListenURL()).RequestSession(ctx, connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "peer-1",
		ClientName: "peer",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
	}))

	require.NoError(t, err)

	prepareRequest := connect.NewRequest(&desklinkv1.PrepareUploadRequest{SessionId: session.Msg.GetSessionId(), FileCount: 1})
	prepareRequest.Header().Set("x-desklink-session-token", session.Msg.GetSessionToken())

	_, err = desklinkv1connect.NewFileServiceClient(httpClient, node.getListenURL()).PrepareUpload(ctx, prepareRequest)

	assert.Equal(t, connect.CodeUnimplemented, connect.CodeOf(err))
}

// fakeOutputInstance 在假 Sunshine 实例上增加切换输出显示器的记录。
type fakeOutputInstance struct {
	*fakeSunshineInstance

	lastDisplayID string
	result        error
}

func (instance *fakeOutputInstance) SetOutputName(_ context.Context, displayID string) error {
	instance.lastDisplayID = displayID

	return instance.result
}

func TestStreamOutputControllerRoutesToSunshineInstance(t *testing.T) {
	stream := &hostStream{}
	controller := &streamOutputController{stream: stream}

	require.ErrorIs(t, controller.SetOutputName(context.Background(), "2"), errSunshineNotRunning)

	stream.instance = &fakeSunshineInstance{}
	require.ErrorIs(t, controller.SetOutputName(context.Background(), "2"), errOutputUnsupported)

	outputInstance := &fakeOutputInstance{fakeSunshineInstance: &fakeSunshineInstance{}}
	stream.instance = outputInstance

	require.NoError(t, controller.SetOutputName(context.Background(), "2"))
	assert.Equal(t, "2", outputInstance.lastDisplayID)

	outputInstance.result = errors.New("重启失败")
	require.Error(t, controller.SetOutputName(context.Background(), "3"))
}

func TestNewProviderSkipsSwitcherWithoutSunshine(t *testing.T) {
	options := Options{TailnetConfig: tailnet.Config{Hostname: "work-mac"}}
	stream := newHostStream(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), nil, options)

	provider, switcher, err := newProvider(options, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), stream, session.NewManager())

	require.NoError(t, err)
	assert.Nil(t, switcher)

	hostInfo, err := provider.GetHostInfo(context.Background())
	require.NoError(t, err)
	require.Len(t, hostInfo.GetEncoder().GetLimits(), 1)
	assert.Equal(t, uint32(60), hostInfo.GetEncoder().GetLimits()[0].GetMaxFps())
}

func TestNewProviderUsesConfiguredDisplayLister(t *testing.T) {
	options := Options{
		TailnetConfig: tailnet.Config{Hostname: "work-pc"},
		DisplayLister: func(context.Context) ([]display.Display, error) {
			return []display.Display{
				{
					ID:         "injected-display",
					Name:       "注入的显示器",
					IsPrimary:  true,
					NativeMode: display.Mode{Width: 1920, Height: 1080, RefreshHz: 60},
					Modes: []display.Mode{
						{Width: 1920, Height: 1080, RefreshHz: 60},
					},
					MaxRefreshHz: 60,
				},
			}, nil
		},
	}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	stream := newHostStream(logger, nil, options)

	provider, _, err := newProvider(options, logger, stream, session.NewManager())

	require.NoError(t, err)

	provider.Refresh(context.Background())

	hostInfo, err := provider.GetHostInfo(context.Background())
	require.NoError(t, err)
	require.Len(t, hostInfo.GetDisplays(), 1, "Windows 服务在会话 0 查不到显示器，必须使用注入的查询函数")
	assert.Equal(t, "injected-display", hostInfo.GetDisplays()[0].GetId())
}

func TestNewProviderBuildsSwitcherAndEncoderSourceWithSunshine(t *testing.T) {
	options := Options{
		TailnetConfig:      tailnet.Config{Hostname: "work-mac"},
		SunshineBinaryPath: "/usr/bin/sunshine",
		SunshineConfigDir:  filepath.Join(t.TempDir(), "DeskLink", "sunshine"),
	}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	stream := newHostStream(logger, nil, options)

	provider, switcher, err := newProvider(options, logger, stream, session.NewManager())

	require.NoError(t, err)
	require.NotNil(t, switcher)

	provider.Refresh(context.Background())

	hostInfo, err := provider.GetHostInfo(context.Background())
	require.NoError(t, err)
	require.Len(t, hostInfo.GetEncoder().GetCodecs(), 1, "Sunshine 未运行时编码器仅 H.264")
}

// fakePortOutputInstance 在切换显示器后报告新的端口组。
type fakePortOutputInstance struct {
	*fakeSunshineInstance

	reportedSet ports.PortSet
	isRunning   bool
}

func (instance *fakePortOutputInstance) SetOutputName(_ context.Context, _ string) error {
	return nil
}

func (instance *fakePortOutputInstance) PortSet() (ports.PortSet, bool) {
	return instance.reportedSet, instance.isRunning
}

func TestStreamOutputControllerRebuildsForwardingWhenPortSetChanges(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.node.setStatus(tailnet.NodeStatus{
		State:        tailnet.LoginStateRunning,
		TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.5")},
	})

	oldSet := fixture.instance.portSet
	newSet, err := ports.DerivePortSet(oldSet.Base + 100)
	require.NoError(t, err)

	instance := &fakePortOutputInstance{fakeSunshineInstance: fixture.instance, reportedSet: newSet, isRunning: true}
	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)
	stream.instance = instance
	stream.actualSet = oldSet
	stream.isRunning = true
	stream.forwarding = &fakeForwarding{recorder: fixture.recorder}

	controller := &streamOutputController{stream: stream}

	require.NoError(t, controller.SetOutputName(context.Background(), "2"))

	assert.Equal(t, newSet, stream.actualSet)
	assert.Equal(t, []string{"forwarding-close"}, fixture.recorder.getCalls(), "旧转发必须关闭")

	configs := fixture.getForwardConfigs()
	require.Len(t, configs, 1)
	assert.Equal(t, newSet, configs[0].ActualSet, "新转发必须指向新端口组")
}

func TestStreamOutputControllerKeepsForwardingWhenPortSetUnchanged(t *testing.T) {
	fixture := newStreamFixture(t)
	instance := &fakePortOutputInstance{fakeSunshineInstance: fixture.instance, reportedSet: fixture.instance.portSet, isRunning: true}
	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)
	stream.instance = instance
	stream.actualSet = fixture.instance.portSet
	stream.isRunning = true
	stream.forwarding = &fakeForwarding{recorder: fixture.recorder}

	controller := &streamOutputController{stream: stream}

	require.NoError(t, controller.SetOutputName(context.Background(), "2"))

	assert.Empty(t, fixture.recorder.getCalls())
	assert.Empty(t, fixture.getForwardConfigs())
}

func TestStreamOutputControllerSyncsPortSetEvenWhenRestartFails(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.node.setStatus(tailnet.NodeStatus{
		State:        tailnet.LoginStateRunning,
		TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.5")},
	})

	newSet, err := ports.DerivePortSet(fixture.instance.portSet.Base + 100)
	require.NoError(t, err)

	instance := &failingPortOutputInstance{fakePortOutputInstance: &fakePortOutputInstance{fakeSunshineInstance: fixture.instance, reportedSet: newSet, isRunning: true}}
	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)
	stream.instance = instance
	stream.actualSet = fixture.instance.portSet
	stream.isRunning = true

	controller := &streamOutputController{stream: stream}

	require.Error(t, controller.SetOutputName(context.Background(), "2"))

	assert.Equal(t, newSet, stream.actualSet, "回滚重启后端口组变化也必须同步")
}

// failingPortOutputInstance 切换显示器时返回错误，但 Sunshine 已按回滚配置重新运行。
type failingPortOutputInstance struct {
	*fakePortOutputInstance
}

func (instance *failingPortOutputInstance) SetOutputName(_ context.Context, _ string) error {
	return errors.New("重启 Sunshine 失败，已恢复原显示器")
}

func TestRunFallsBackToMemoryRecordsWhenRecordsFileIsUnreadable(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	stateDir := t.TempDir()
	options.ConnectionStatePath = filepath.Join(stateDir, "connections.json")
	require.NoError(t, os.Mkdir(filepath.Join(stateDir, records.FileName), 0o700))
	localClient, stop := runUntilLocalAPIReady(t, options)
	defer stop()

	response, err := localClient.ListConnectionRecords(context.Background(), connect.NewRequest(&desklinkv1.ListConnectionRecordsRequest{}))

	require.NoError(t, err, "记录文件无法读取时服务仍应启动并提供内存记录")
	assert.Empty(t, response.Msg.GetRecords())
}

func TestRunExportDiagnosticsReturnsRedactedArchive(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	dataDir := t.TempDir()
	t.Setenv(DataDirEnv, dataDir)

	logDir := filepath.Join(dataDir, "logs")
	options.ConnectionStatePath = filepath.Join(t.TempDir(), "connections.json")
	require.NoError(t, os.MkdirAll(logDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(logDir, LogFileName), []byte("pair code=654321 owner@example.com\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(logDir, LogFileName+".1"), []byte("old code=111222 owner@example.com\n"), 0o600))
	localClient, stop := runUntilLocalAPIReady(t, options)
	defer stop()

	response, err := localClient.ExportDiagnostics(context.Background(), connect.NewRequest(&desklinkv1.ExportDiagnosticsRequest{}))

	require.NoError(t, err)
	assert.Regexp(t, `^desklink-diagnostics-\d{8}-\d{6}\.zip$`, response.Msg.GetSuggestedFileName())
	require.NotEmpty(t, response.Msg.GetArchive())

	reader, err := zip.NewReader(bytes.NewReader(response.Msg.GetArchive()), int64(len(response.Msg.GetArchive())))
	require.NoError(t, err)

	entryNames := []string{}

	for _, file := range reader.File {
		entryNames = append(entryNames, file.Name)
	}

	assert.Contains(t, entryNames, "manifest.json")
	assert.Contains(t, entryNames, "tailnet.json")
	assert.Contains(t, entryNames, "logs/desk-link/desk-link.log")
	assert.Contains(t, entryNames, "logs/desk-link/desk-link.log.1")
}

func TestNewDiagnosticsCollectorUsesGetLogDir(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv(DataDirEnv, dataDir)

	logDir, err := GetLogDir()
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dataDir, "logs"), logDir)
	require.NoError(t, os.MkdirAll(logDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(logDir, LogFileName), []byte("hello\n"), 0o600))

	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := Options{}
	store, err := records.New(records.Options{})
	require.NoError(t, err)

	archive, _, err := newDiagnosticsCollector(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), node, nil, store, nil, &hostStream{}, options).Export(context.Background())
	require.NoError(t, err)

	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	require.NoError(t, err)

	entryNames := []string{}

	for _, file := range reader.File {
		entryNames = append(entryNames, file.Name)
	}

	assert.Contains(t, entryNames, "logs/desk-link/"+LogFileName, "没有配置设备记录文件时仍应采集 GetLogDir 目录下的日志")
}

// fakeLastBaseInstance 报告最近一次启动是否沿用上次基准端口。
type fakeLastBaseInstance struct {
	*fakeSunshineInstance

	isReused bool
}

func (instance *fakeLastBaseInstance) IsReusedLastBase() bool {
	return instance.isReused
}

func TestStreamPortsSourceUsesInstanceLastBaseReport(t *testing.T) {
	testCases := []struct {
		name     string
		isReused bool
		base     int
		expected bool
	}{
		{name: "沿用上次端口", isReused: true, base: testSunshineBase, expected: true},
		{name: "回退到其他候选端口", isReused: false, base: testSunshineBase, expected: false},
		{name: "基准端口恰为首选候选但没有沿用", isReused: false, base: ports.FirstCandidateBase, expected: false},
		{name: "Sunshine 没有运行", isReused: true, base: 0, expected: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newStreamFixture(t)
			stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)
			stream.instance = &fakeLastBaseInstance{fakeSunshineInstance: fixture.instance, isReused: testCase.isReused}
			stream.actualSet = ports.PortSet{Base: testCase.base}

			info, err := (&streamPortsSource{stream: stream}).GetPortsInfo()

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, info.IsReusedPrevious)
		})
	}
}

func TestStreamPortsSourceTreatsInstanceWithoutReportAsNotReused(t *testing.T) {
	fixture := newStreamFixture(t)
	stream := newHostStream(slog.New(slog.NewTextHandler(fixture.output, nil)), fixture.node, fixture.options)
	stream.instance = fixture.instance
	stream.actualSet = fixture.instance.portSet

	info, err := (&streamPortsSource{stream: stream}).GetPortsInfo()

	require.NoError(t, err)
	assert.False(t, info.IsReusedPrevious)
}

// fakeServerInfoAPI 是能读取 serverinfo 的假 Sunshine 客户端。
type fakeServerInfoAPI struct {
	*fakeSunshineAPI

	info sunshine.ServerInfo
	err  error
}

func (api *fakeServerInfoAPI) GetServerInfo(_ context.Context) (sunshine.ServerInfo, error) {
	return api.info, api.err
}

// fakeServerInfoInstance 返回能读取 serverinfo 的假客户端。
type fakeServerInfoInstance struct {
	*fakeSunshineInstance

	client SunshineAPI
}

func (instance *fakeServerInfoInstance) NewClient() (SunshineAPI, error) {
	return instance.client, nil
}

func TestNewSunshineVersionReaderReadsServerInfoVersion(t *testing.T) {
	testCases := []struct {
		name            string
		client          SunshineAPI
		hasInstance     bool
		expectedVersion string
		expectedError   string
	}{
		{name: "Sunshine 没有运行", hasInstance: false},
		{name: "读取到版本", hasInstance: true, client: &fakeServerInfoAPI{fakeSunshineAPI: &fakeSunshineAPI{}, info: sunshine.ServerInfo{AppVersion: "2026.914.0"}}, expectedVersion: "2026.914.0"},
		{name: "serverinfo 请求失败", hasInstance: true, client: &fakeServerInfoAPI{fakeSunshineAPI: &fakeSunshineAPI{}, err: errors.New("连接被拒绝")}, expectedError: "读取 serverinfo 失败"},
		{name: "客户端不支持 serverinfo", hasInstance: true, client: &fakeSunshineAPI{}, expectedError: errServerInfoUnsupported.Error()},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			stream := &hostStream{}

			if testCase.hasInstance {
				stream.instance = &fakeServerInfoInstance{fakeSunshineInstance: &fakeSunshineInstance{}, client: testCase.client}
			}

			version, err := newSunshineVersionReader(stream)(context.Background())

			if testCase.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), testCase.expectedError)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedVersion, version)
		})
	}
}

func TestNewDiagnosticsCollectorFillsSunshineVersion(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	stream := &hostStream{}
	stream.instance = &fakeServerInfoInstance{
		fakeSunshineInstance: &fakeSunshineInstance{},
		client:               &fakeServerInfoAPI{fakeSunshineAPI: &fakeSunshineAPI{}, info: sunshine.ServerInfo{AppVersion: "2026.914.0"}},
	}
	store, err := records.New(records.Options{})
	require.NoError(t, err)

	archive, _, err := newDiagnosticsCollector(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), node, nil, store, nil, stream, options).Export(context.Background())

	require.NoError(t, err)

	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	require.NoError(t, err)

	for _, file := range reader.File {
		if file.Name != "manifest.json" {
			continue
		}

		opened, openErr := file.Open()
		require.NoError(t, openErr)

		content, readErr := io.ReadAll(opened)
		require.NoError(t, readErr)
		require.NoError(t, opened.Close())
		assert.Contains(t, string(content), `"sunshine_version": "2026.914.0"`)

		return
	}

	t.Fatal("压缩包缺少 manifest.json")
}

func TestExportDiagnosticsUsesFixedSunshineRuntimeLog(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Geteuid() < 500 {
		t.Skip("需要 macOS 普通用户来模拟已登记的 Sunshine 运行目录")
	}

	dataDir := t.TempDir()
	t.Setenv(DataDirEnv, dataDir)
	configDir := filepath.Join(dataDir, "sunshine")
	runtimeDir := filepath.Join(configDir, "runtime")
	logPath := filepath.Join(runtimeDir, "sunshine.log")
	secretPath := filepath.Join(dataDir, "outside.log")
	require.NoError(t, os.MkdirAll(runtimeDir, 0o700))
	require.NoError(t, os.WriteFile(logPath, []byte("current Sunshine owner@example.com\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "sunshine.log"), []byte("legacy Sunshine\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(runtimeDir, "extra.log"), []byte("unrelated runtime file\n"), 0o600))
	require.NoError(t, os.WriteFile(secretPath, []byte("outside file must never be read\n"), 0o600))
	options := Options{
		SunshineConfigDir: configDir,
		SunshineRuntimeUser: &macdeploy.ConsoleUser{
			UID: uint32(os.Geteuid()),
			GID: uint32(os.Getegid()),
		},
		IsInstalledMacOS: true,
	}
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	store, err := records.New(records.Options{})
	require.NoError(t, err)
	collector := newDiagnosticsCollector(newDiscardLogger(), node, nil, store, nil, &hostStream{}, options)
	collectEntries := func() map[string]string {
		archive, _, err := collector.Export(t.Context())
		require.NoError(t, err)
		reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		require.NoError(t, err)
		entries := make(map[string]string)

		for _, entry := range reader.File {
			file, err := entry.Open()
			require.NoError(t, err)
			content, err := io.ReadAll(file)
			require.NoError(t, err)
			require.NoError(t, file.Close())
			entries[entry.Name] = string(content)
		}

		return entries
	}
	const logEntry = "logs/sunshine/sunshine.log"
	entries := collectEntries()
	assert.Contains(t, entries[logEntry], "current Sunshine")
	assert.NotContains(t, entries[logEntry], "owner@example.com")
	assert.NotContains(t, entries, "logs/sunshine/extra.log")

	require.NoError(t, os.Remove(logPath))
	require.NoError(t, os.Symlink(secretPath, logPath))
	entries = collectEntries()
	assert.NotContains(t, entries, logEntry)
	assert.Contains(t, entries["manifest.json"], logEntry)
	assert.NotContains(t, entries["manifest.json"], "outside file must never be read")

	require.NoError(t, os.Rename(runtimeDir, filepath.Join(configDir, "runtime-saved")))
	require.NoError(t, os.Symlink(dataDir, runtimeDir))
	entries = collectEntries()
	assert.NotContains(t, entries, logEntry)
	assert.Contains(t, entries["manifest.json"], logEntry)
}
