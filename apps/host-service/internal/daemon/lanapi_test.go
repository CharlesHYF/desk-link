// 局域网接口与局域网端口转发的单元测试，覆盖未登录时用连接码直连被控端的链路
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package daemon

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// pickFreeLoopbackAddress 返回一个当前空闲的回环地址与端口。
func pickFreeLoopbackAddress(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()

	require.NoError(t, listener.Close())

	return address
}

func TestRunServesRequestSessionOnLANAddress(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	options.IsLANForwardingEnabled = true
	_, stop := runUntilLocalAPIReady(t, options)
	defer stop()

	discovery, err := localapi.ReadDiscovery(options.LocalAPIDiscoveryPath)
	require.NoError(t, err)

	localClient := localapi.NewClient(nil, discovery)
	_, err = localClient.SetConnectConfirmRequired(context.Background(), connect.NewRequest(&desklinkv1.SetConnectConfirmRequiredRequest{IsRequired: false}))
	require.NoError(t, err)

	info, err := localClient.GetConnectCodeInfo(context.Background(), connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	require.NoError(t, err)

	lanClient := desklinkv1connect.NewSessionServiceClient(http.DefaultClient, "http://"+options.LANRemoteAPIAddress)
	_, err = lanClient.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: "Control PC",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE,
		Credential: "000000",
	}))

	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err), "错误的临时码应被拒绝")

	response, err := lanClient.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: "Control PC",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE,
		Credential: info.Msg.GetTemporaryCode(),
	}))

	require.NoError(t, err)
	assert.NotEmpty(t, response.Msg.GetSessionToken())
}

func TestLANAddressRejectsSameAccountSourceWithoutCredential(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	options.IsLANForwardingEnabled = true
	_, stop := runUntilLocalAPIReady(t, options)
	defer stop()

	baseURL := "http://" + options.LANRemoteAPIAddress
	sessionClient := desklinkv1connect.NewSessionServiceClient(http.DefaultClient, baseURL)
	_, err := sessionClient.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: "Control PC",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
	}))

	require.Error(t, err, "局域网接口不应接受 SAME_ACCOUNT 方式且不带凭据的会话申请")

	hostInfoClient := desklinkv1connect.NewHostInfoServiceClient(http.DefaultClient, baseURL)
	_, err = hostInfoClient.GetHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetHostInfoRequest{}))

	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err), "局域网接口不信任来源 IP，没有令牌的设备信息读取应被拒绝")

	wakeClient := desklinkv1connect.NewWakeServiceClient(http.DefaultClient, baseURL)
	_, err = wakeClient.WakePeer(context.Background(), connect.NewRequest(&desklinkv1.WakePeerRequest{}))

	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), "局域网接口不应放行仅限同账号的唤醒接口")
}

func TestRunDoesNotListenOnLANWhenAddressIsEmpty(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	options.LANRemoteAPIAddress = ""
	output := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- Run(ctx, slog.New(slog.NewTextHandler(output, nil)), options)
	}()

	waitForFile(t, options.LocalAPIDiscoveryPath)
	cancel()
	require.NoError(t, <-done)

	assert.NotContains(t, output.String(), "局域网接口已开始监听")
}

func TestRunKeepsRunningWhenLANAddressIsOccupied(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer func() {
		_ = occupied.Close()
	}()

	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	options.LANRemoteAPIAddress = occupied.Addr().String()
	options.IsLANForwardingEnabled = true
	output := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- Run(ctx, slog.New(slog.NewTextHandler(output, nil)), options)
	}()

	waitForFile(t, options.LocalAPIDiscoveryPath)
	cancel()

	select {
	case runErr := <-done:
		require.NoError(t, runErr)
	case <-time.After(apiWaitTimeout):
		t.Fatal("取消 ctx 后 Run 没有退出")
	}

	assert.Contains(t, output.String(), "监听局域网接口失败")
}

func TestLANForwardingStartsWithSunshineWithoutTailnetLogin(t *testing.T) {
	fixture := newStreamFixture(t)
	startedSets := make(chan ports.PortSet, 1)
	fixture.options.IsLANForwardingEnabled = true
	fixture.options.StartLANForwarding = func(actualSet ports.PortSet) (io.Closer, error) {
		startedSets <- actualSet

		return &fakeForwarding{recorder: fixture.recorder}, nil
	}

	stop := fixture.runFixture(t)

	select {
	case actualSet := <-startedSets:
		assert.Equal(t, fixture.instance.portSet, actualSet)
	case <-time.After(apiWaitTimeout):
		t.Fatal("Sunshine 启动后应开始局域网转发")
	}

	assert.Empty(t, fixture.getForwardConfigs(), "未登录 tailnet 时不应开始 tailnet 转发")

	stop()

	assert.Equal(t, []string{"sunshine-start", "forwarding-close", "sunshine-stop"}, fixture.recorder.getCalls())
}

func TestLANForwardingIsDisabledByDefault(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.StartLANForwarding = func(_ ports.PortSet) (io.Closer, error) {
		t.Error("未开启局域网转发时不应调用")

		return nil, nil
	}

	stop := fixture.runFixture(t)
	stop()
}

func TestLANForwardingFailureKeepsServiceRunning(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.options.IsLANForwardingEnabled = true
	fixture.options.StartLANForwarding = func(_ ports.PortSet) (io.Closer, error) {
		return nil, io.ErrClosedPipe
	}

	stop := fixture.runFixture(t)

	waitUntil(t, "记录局域网转发失败", func() bool {
		return bytes.Contains([]byte(fixture.output.String()), []byte("启动被控端局域网端口转发失败"))
	})
	stop()
}

func TestDefaultOptionsEnableLANAccess(t *testing.T) {
	t.Setenv(DataDirEnv, t.TempDir())

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Equal(t, ":"+strconv.Itoa(ports.RemoteAPIPort), options.LANRemoteAPIAddress)
	assert.True(t, options.IsLANForwardingEnabled)
}
