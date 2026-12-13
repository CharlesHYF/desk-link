// 局域网接口与局域网端口转发的单元测试，覆盖未登录时用连接码直连被控端的链路
// 创建日期：2026-12-07
// 修改日期：2026-12-12

package daemon

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// newLANTestHTTPClient 创建访问局域网接口的 HTTPS 客户端，测试证书为自签名，不校验证书链。
func newLANTestHTTPClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
		ForceAttemptHTTP2: true,
	}}
}

// newLANCodeSessionRequest 经局域网接口获取质询，用验证码与局域网证书指纹计算校验值后组装申请会话请求。
func newLANCodeSessionRequest(t *testing.T, client desklinkv1connect.SessionServiceClient, clientName string, code string, channelBinding string) *connect.Request[desklinkv1.RequestSessionRequest] {
	t.Helper()

	created, err := client.CreateAuthChallenge(context.Background(), connect.NewRequest(&desklinkv1.CreateAuthChallengeRequest{
		ClientId:            "client-1",
		AuthProtocolVersion: authproof.ProtocolVersion,
	}))
	require.NoError(t, err)

	normalized, _ := authproof.NormalizeCode(code)
	transcript := authproof.Transcript{
		ChallengeID:    created.Msg.GetChallengeId(),
		Nonce:          created.Msg.GetNonce(),
		HostDeviceCode: created.Msg.GetHostDeviceCode(),
		ClientID:       "client-1",
		ChannelBinding: channelBinding,
	}

	return connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:    "client-1",
		ClientName:  clientName,
		AuthMethod:  desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE,
		ChallengeId: created.Msg.GetChallengeId(),
		CodeProof:   authproof.ComputeCodeProof(authproof.DigestCode(normalized), created.Msg.GetChallengeSalt(), transcript),
	})
}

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

	lanClient := desklinkv1connect.NewSessionServiceClient(newLANTestHTTPClient(), "https://"+options.LANRemoteAPIAddress)
	fingerprint := info.Msg.GetCertificateFingerprint()
	_, err = lanClient.RequestSession(context.Background(), newLANCodeSessionRequest(t, lanClient, "Control PC", "BBBBBBBB", fingerprint))

	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err), "错误的验证码应被拒绝")

	_, err = lanClient.RequestSession(context.Background(), newLANCodeSessionRequest(t, lanClient, "Control PC", info.Msg.GetTemporaryCode(), ""))
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err), "局域网入口的校验值必须绑定证书指纹")

	response, err := lanClient.RequestSession(context.Background(), newLANCodeSessionRequest(t, lanClient, "Control PC", info.Msg.GetTemporaryCode(), fingerprint))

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

	baseURL := "https://" + options.LANRemoteAPIAddress
	sessionClient := desklinkv1connect.NewSessionServiceClient(newLANTestHTTPClient(), baseURL)
	_, err := sessionClient.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: "Control PC",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
	}))

	require.Error(t, err, "局域网接口不应接受 SAME_ACCOUNT 方式且不带凭据的会话申请")

	hostInfoClient := desklinkv1connect.NewHostInfoServiceClient(newLANTestHTTPClient(), baseURL)
	_, err = hostInfoClient.GetHostInfo(context.Background(), connect.NewRequest(&desklinkv1.GetHostInfoRequest{}))

	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err), "局域网接口不信任来源 IP，没有令牌的设备信息读取应被拒绝")

	wakeClient := desklinkv1connect.NewWakeServiceClient(newLANTestHTTPClient(), baseURL)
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
	assert.Equal(t, filepath.Join(filepath.Dir(options.RevocablePairingsPath), LANCertificateFileName), options.LANCertificatePath, "局域网接口证书保存在数据目录")
}

// openLANTLSConnection 建立到局域网接口的 TLS 连接并返回协商结果。
func openLANTLSConnection(t *testing.T, address string, config *tls.Config) (tls.ConnectionState, error) {
	t.Helper()

	conn, err := tls.Dial("tcp", address, config)

	if err != nil {
		return tls.ConnectionState{}, err
	}

	defer func() {
		_ = conn.Close()
	}()

	return conn.ConnectionState(), nil
}

func TestLANAPIRefusesPlaintextCredential(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	options.IsLANForwardingEnabled = true
	_, stop := runUntilLocalAPIReady(t, options)
	defer stop()

	plainClient := desklinkv1connect.NewSessionServiceClient(http.DefaultClient, "http://"+options.LANRemoteAPIAddress)
	_, err := plainClient.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: "Control PC",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD,
		Credential: "SecretFixedPass123",
	}))

	require.Error(t, err, "局域网接口不应再接受明文 HTTP 的会话申请")

	conn, err := net.Dial("tcp", options.LANRemoteAPIAddress)
	require.NoError(t, err)

	defer func() {
		_ = conn.Close()
	}()

	_, err = conn.Write([]byte("POST /desklink.v1.SessionService/RequestSession HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 2\r\n\r\n{}"))
	require.NoError(t, err)
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(time.Second)))

	reply, _ := io.ReadAll(conn)

	assert.NotContains(t, string(reply), "HTTP/1.1 200", "明文请求不应得到成功响应")
	assert.NotContains(t, string(reply), "sessionToken")
}

func TestLANAPIRequiresTLS13(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	options.IsLANForwardingEnabled = true
	_, stop := runUntilLocalAPIReady(t, options)
	defer stop()

	state, err := openLANTLSConnection(t, options.LANRemoteAPIAddress, &tls.Config{InsecureSkipVerify: true})

	require.NoError(t, err)
	assert.Equal(t, uint16(tls.VersionTLS13), state.Version)

	_, err = openLANTLSConnection(t, options.LANRemoteAPIAddress, &tls.Config{InsecureSkipVerify: true, MaxVersion: tls.VersionTLS12})

	assert.Error(t, err, "TLS 1.2 及以下应被拒绝")
}

func TestLANAPIKeepsCertificateAcrossRestarts(t *testing.T) {
	certificatePath := filepath.Join(t.TempDir(), LANCertificateFileName)
	fingerprints := make([]string, 0, 2)

	for range 2 {
		node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
		options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
		options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
		options.IsLANForwardingEnabled = true
		options.LANCertificatePath = certificatePath
		_, stop := runUntilLocalAPIReady(t, options)

		state, err := openLANTLSConnection(t, options.LANRemoteAPIAddress, &tls.Config{InsecureSkipVerify: true})

		require.NoError(t, err)
		require.NotEmpty(t, state.PeerCertificates)

		fingerprints = append(fingerprints, getCertificateFingerprint(tls.Certificate{Certificate: [][]byte{state.PeerCertificates[0].Raw}}))
		stop()
	}

	assert.Equal(t, fingerprints[0], fingerprints[1], "重启后证书指纹应保持不变，控制端才能固定证书")
}

func TestLocalAPIExposesLANCertificateFingerprint(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	options.IsLANForwardingEnabled = true
	options.LANCertificatePath = filepath.Join(t.TempDir(), LANCertificateFileName)
	client, stop := runUntilLocalAPIReady(t, options)

	defer stop()

	state, err := openLANTLSConnection(t, options.LANRemoteAPIAddress, &tls.Config{InsecureSkipVerify: true})

	require.NoError(t, err)
	require.NotEmpty(t, state.PeerCertificates)

	info, err := client.GetConnectCodeInfo(context.Background(), connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))

	require.NoError(t, err)
	assert.Equal(t, getCertificateFingerprint(tls.Certificate{Certificate: [][]byte{state.PeerCertificates[0].Raw}}), info.Msg.GetCertificateFingerprint(), "界面展示的指纹必须等于局域网接口实际出示的证书指纹")
}

func TestLANRequestSessionRecordsLANControlledRecordsWithoutSecrets(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	options.IsLANForwardingEnabled = true
	options.ConnectionStatePath = filepath.Join(t.TempDir(), "connections.json")
	localClient, stop := runUntilLocalAPIReady(t, options)

	_, err := localClient.SetConnectConfirmRequired(context.Background(), connect.NewRequest(&desklinkv1.SetConnectConfirmRequiredRequest{IsRequired: false}))
	require.NoError(t, err)

	info, err := localClient.GetConnectCodeInfo(context.Background(), connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	require.NoError(t, err)

	lanClient := desklinkv1connect.NewSessionServiceClient(newLANTestHTTPClient(), "https://"+options.LANRemoteAPIAddress)
	request := func(credential string) *connect.Request[desklinkv1.RequestSessionRequest] {
		return newLANCodeSessionRequest(t, lanClient, "Control PC", credential, info.Msg.GetCertificateFingerprint())
	}

	_, err = lanClient.RequestSession(context.Background(), request("BBBBBBBB"))
	require.Error(t, err)

	_, err = lanClient.RequestSession(context.Background(), request(info.Msg.GetTemporaryCode()))
	require.NoError(t, err)

	response, err := localClient.ListConnectionRecords(context.Background(), connect.NewRequest(&desklinkv1.ListConnectionRecordsRequest{}))
	require.NoError(t, err)

	require.Len(t, response.Msg.GetRecords(), 2)
	assert.Equal(t, desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS, response.Msg.GetRecords()[0].GetResult())
	assert.Equal(t, desklinkv1.ConnectionResult_CONNECTION_RESULT_WRONG_PASSWORD, response.Msg.GetRecords()[1].GetResult())

	for _, record := range response.Msg.GetRecords() {
		assert.Equal(t, desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED, record.GetDirection())
		assert.Equal(t, desklinkv1.ConnectionLink_CONNECTION_LINK_LAN, record.GetLink())
		assert.Equal(t, desklinkv1.ConnectionMethod_CONNECTION_METHOD_TEMPORARY_CODE, record.GetMethod())
		assert.Equal(t, "Control PC", record.GetPeerName())
	}

	stop()

	content, err := os.ReadFile(getConnectionRecordsPath(options))
	require.NoError(t, err)
	assert.NotContains(t, string(content), info.Msg.GetTemporaryCode(), "记录文件不得出现连接码")
	assert.NotContains(t, string(content), "BBBBBBBB", "记录文件不得出现输错的验证码")

	reloaded, err := records.New(records.Options{Path: getConnectionRecordsPath(options)})
	require.NoError(t, err)

	for _, record := range reloaded.List(records.Filter{}, 0) {
		assert.False(t, record.IsInProgress, "服务退出时进行中的记录必须已结束")
	}
}

func TestClearConnectionRecordsThroughLocalAPIPersistsEmptyList(t *testing.T) {
	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	options := newServiceOptions(node, filepath.Join(t.TempDir(), localapi.DiscoveryFileName), ":47980")
	options.LANRemoteAPIAddress = pickFreeLoopbackAddress(t)
	options.IsLANForwardingEnabled = true
	options.ConnectionStatePath = filepath.Join(t.TempDir(), "connections.json")
	localClient, stop := runUntilLocalAPIReady(t, options)

	lanClient := desklinkv1connect.NewSessionServiceClient(newLANTestHTTPClient(), "https://"+options.LANRemoteAPIAddress)
	_, err := lanClient.RequestSession(context.Background(), newLANCodeSessionRequest(t, lanClient, "Control PC", "BBBBBBBB", ""))
	require.Error(t, err)

	_, err = localClient.ClearConnectionRecords(context.Background(), connect.NewRequest(&desklinkv1.ClearConnectionRecordsRequest{}))
	require.NoError(t, err)

	response, err := localClient.ListConnectionRecords(context.Background(), connect.NewRequest(&desklinkv1.ListConnectionRecordsRequest{}))
	require.NoError(t, err)
	assert.Empty(t, response.Msg.GetRecords())

	stop()

	reloaded, err := records.New(records.Options{Path: getConnectionRecordsPath(options)})
	require.NoError(t, err)
	assert.Empty(t, reloaded.List(records.Filter{}, 0))
}
