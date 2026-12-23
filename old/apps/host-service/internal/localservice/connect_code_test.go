// LocalService 设备 ID、验证码与固定密码接口的集成测试，使用真实的凭据管理器
// 创建日期：2026-12-07
// 修改日期：2026-12-12

package localservice

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connectcode"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

func newConnectCodeClient(t *testing.T, codes ConnectCodeController) desklinkv1connect.LocalServiceClient {
	t.Helper()

	service := New(&fakeNode{}, hostinfo.NewProvider("work-mac"), session.NewManager(), nil)

	if codes != nil {
		service.WithConnectCodes(codes)
	}

	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(service))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return desklinkv1connect.NewLocalServiceClient(http.DefaultClient, server.URL)
}

func newRealManager(t *testing.T, confirmTimeout time.Duration) *connectcode.Manager {
	t.Helper()

	manager, err := connectcode.NewManager(connectcode.Options{ConfirmTimeout: confirmTimeout})
	require.NoError(t, err)

	return manager
}

// verifyTemporaryCode 按控制端算法获取质询并提交临时验证码校验值。
func verifyTemporaryCode(ctx context.Context, manager *connectcode.Manager, code string, source string) error {
	challenge, err := manager.CreateChallenge(source, "client-1")

	if err != nil {
		return err
	}

	transcript := authproof.Transcript{
		ChallengeID:    challenge.ChallengeID,
		Nonce:          challenge.Nonce,
		HostDeviceCode: challenge.HostDeviceCode,
		ClientID:       "client-1",
	}
	_, err = manager.VerifyCredential(ctx, remoteapi.CredentialRequest{
		ChallengeID: challenge.ChallengeID,
		ClientID:    "client-1",
		CodeProof:   authproof.ComputeCodeProof(authproof.DigestCode(code), challenge.Salt, transcript),
		RemoteAddr:  source,
	}, nil)

	return err
}

func TestConnectCodeInfoRefreshAndSettings(t *testing.T) {
	client := newConnectCodeClient(t, newRealManager(t, 0))
	ctx := context.Background()

	info, err := client.GetConnectCodeInfo(ctx, connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	require.NoError(t, err)
	assert.Regexp(t, `^[2-9A-HJKMNP-Z]{8}$`, info.Msg.GetTemporaryCode())
	assert.Regexp(t, `^[1-9][0-9]{8}$`, info.Msg.GetDeviceCode())
	assert.Equal(t, desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE, info.Msg.GetVerificationMode())
	assert.False(t, info.Msg.GetHasFixedPassword())
	assert.True(t, info.Msg.GetIsConfirmRequired())
	assert.False(t, info.Msg.GetIsSuspended())

	for _, lanIP := range info.Msg.GetLanIps() {
		parsed := net.ParseIP(lanIP)

		require.NotNil(t, parsed)
		assert.False(t, parsed.IsLoopback())
	}

	refreshed, err := client.RefreshConnectCode(ctx, connect.NewRequest(&desklinkv1.RefreshConnectCodeRequest{}))
	require.NoError(t, err)
	assert.Regexp(t, `^[2-9A-HJKMNP-Z]{8}$`, refreshed.Msg.GetTemporaryCode())

	_, err = client.SetFixedPassword(ctx, connect.NewRequest(&desklinkv1.SetFixedPasswordRequest{Password: "Passw0rdLong"}))
	require.NoError(t, err)
	_, err = client.SetConnectConfirmRequired(ctx, connect.NewRequest(&desklinkv1.SetConnectConfirmRequiredRequest{IsRequired: false}))
	require.NoError(t, err)

	info, err = client.GetConnectCodeInfo(ctx, connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	require.NoError(t, err)
	assert.Equal(t, refreshed.Msg.GetTemporaryCode(), info.Msg.GetTemporaryCode())
	assert.True(t, info.Msg.GetHasFixedPassword())
	assert.False(t, info.Msg.GetIsConfirmRequired())

	_, err = client.SetVerificationMode(ctx, connect.NewRequest(&desklinkv1.SetVerificationModeRequest{Mode: desklinkv1.VerificationMode_VERIFICATION_MODE_ANY}))
	require.NoError(t, err)

	info, err = client.GetConnectCodeInfo(ctx, connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	require.NoError(t, err)
	assert.Equal(t, desklinkv1.VerificationMode_VERIFICATION_MODE_ANY, info.Msg.GetVerificationMode())

	_, err = client.ClearFixedPassword(ctx, connect.NewRequest(&desklinkv1.ClearFixedPasswordRequest{}))
	require.NoError(t, err)
	_, err = client.ResumeConnectCode(ctx, connect.NewRequest(&desklinkv1.ResumeConnectCodeRequest{}))
	require.NoError(t, err)

	info, err = client.GetConnectCodeInfo(ctx, connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	require.NoError(t, err)
	assert.False(t, info.Msg.GetHasFixedPassword())
	assert.Equal(t, desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE, info.Msg.GetVerificationMode(), "清除固定密码后改回仅临时验证码")
}

func TestSetVerificationModeMapsErrors(t *testing.T) {
	client := newConnectCodeClient(t, newRealManager(t, 0))
	ctx := context.Background()

	_, err := client.SetVerificationMode(ctx, connect.NewRequest(&desklinkv1.SetVerificationModeRequest{Mode: desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD}))
	requireConnectCode(t, err, connect.CodeFailedPrecondition)

	_, err = client.SetVerificationMode(ctx, connect.NewRequest(&desklinkv1.SetVerificationModeRequest{}))
	requireConnectCode(t, err, connect.CodeInvalidArgument)

	unimplemented := newConnectCodeClient(t, nil)
	_, err = unimplemented.SetVerificationMode(ctx, connect.NewRequest(&desklinkv1.SetVerificationModeRequest{Mode: desklinkv1.VerificationMode_VERIFICATION_MODE_ANY}))
	requireConnectCode(t, err, connect.CodeUnimplemented)
}

func TestConnectCodeInfoReportsCertificateFingerprint(t *testing.T) {
	service := New(&fakeNode{}, hostinfo.NewProvider("work-mac"), session.NewManager(), nil)
	service.WithConnectCodes(newRealManager(t, 0))
	service.WithCertificateFingerprint(func() string {
		return "ABCDEF"
	})

	response, err := service.GetConnectCodeInfo(context.Background(), connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))

	require.NoError(t, err)
	assert.Equal(t, "ABCDEF", response.Msg.GetCertificateFingerprint())

	unsetService := New(&fakeNode{}, hostinfo.NewProvider("work-mac"), session.NewManager(), nil)
	unsetService.WithConnectCodes(newRealManager(t, 0))

	response, err = unsetService.GetConnectCodeInfo(context.Background(), connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))

	require.NoError(t, err)
	assert.Empty(t, response.Msg.GetCertificateFingerprint())
}

func TestSetFixedPasswordRejectsWeakPassword(t *testing.T) {
	client := newConnectCodeClient(t, newRealManager(t, 0))

	_, err := client.SetFixedPassword(context.Background(), connect.NewRequest(&desklinkv1.SetFixedPasswordRequest{Password: "short"}))

	requireConnectCode(t, err, connect.CodeInvalidArgument)
}

func TestConnectCodeRpcsReturnUnimplementedWithoutManager(t *testing.T) {
	client := newConnectCodeClient(t, nil)
	ctx := context.Background()

	_, err := client.GetConnectCodeInfo(ctx, connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	requireConnectCode(t, err, connect.CodeUnimplemented)

	_, err = client.RefreshConnectCode(ctx, connect.NewRequest(&desklinkv1.RefreshConnectCodeRequest{}))
	requireConnectCode(t, err, connect.CodeUnimplemented)

	_, err = client.SetFixedPassword(ctx, connect.NewRequest(&desklinkv1.SetFixedPasswordRequest{Password: "Passw0rdLong"}))
	requireConnectCode(t, err, connect.CodeUnimplemented)

	_, err = client.ClearFixedPassword(ctx, connect.NewRequest(&desklinkv1.ClearFixedPasswordRequest{}))
	requireConnectCode(t, err, connect.CodeUnimplemented)

	_, err = client.SetConnectConfirmRequired(ctx, connect.NewRequest(&desklinkv1.SetConnectConfirmRequiredRequest{}))
	requireConnectCode(t, err, connect.CodeUnimplemented)

	_, err = client.ResumeConnectCode(ctx, connect.NewRequest(&desklinkv1.ResumeConnectCodeRequest{}))
	requireConnectCode(t, err, connect.CodeUnimplemented)

	_, err = client.RespondConnectRequest(ctx, connect.NewRequest(&desklinkv1.RespondConnectRequestRequest{}))
	requireConnectCode(t, err, connect.CodeUnimplemented)

	_, err = client.VerifyConnectRequest(ctx, connect.NewRequest(&desklinkv1.VerifyConnectRequestRequest{RequestId: "unknown"}))
	requireConnectCode(t, err, connect.CodeUnimplemented)

	stream, err := client.WatchConnectRequests(ctx, connect.NewRequest(&desklinkv1.WatchConnectRequestsRequest{}))
	require.NoError(t, err)
	assert.False(t, stream.Receive())
	requireConnectCode(t, stream.Err(), connect.CodeUnimplemented)
}

func TestWatchConnectRequestsAndRespond(t *testing.T) {
	manager := newRealManager(t, 5*time.Second)
	client := newConnectCodeClient(t, manager)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	code := manager.GetInfo().TemporaryCode
	result := make(chan error, 1)
	ready := manager.WatchRequests(ctx)

	go func() {
		result <- verifyTemporaryCode(ctx, manager, code, "192.168.1.8:9")
	}()

	<-ready

	stream, err := client.WatchConnectRequests(ctx, connect.NewRequest(&desklinkv1.WatchConnectRequestsRequest{}))
	require.NoError(t, err)

	require.True(t, stream.Receive())
	assert.Equal(t, "192.168.1.8", stream.Msg().GetSourceHost())
	assert.False(t, stream.Msg().GetIsResolved())
	assert.Greater(t, stream.Msg().GetExpiresAtUnixMs(), time.Now().UnixMilli())

	_, err = client.RespondConnectRequest(ctx, connect.NewRequest(&desklinkv1.RespondConnectRequestRequest{
		RequestId: stream.Msg().GetRequestId(),
		IsAllowed: true,
	}))
	require.NoError(t, err)
	require.NoError(t, <-result)

	require.True(t, stream.Receive())
	assert.True(t, stream.Msg().GetIsResolved())
}

func TestVerifyConnectRequestConfirmsHostStateBeforeStreamIsConsumed(t *testing.T) {
	manager := newRealManager(t, 5*time.Second)
	client := newConnectCodeClient(t, manager)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	events := manager.WatchRequests(ctx)
	result := make(chan error, 1)
	code := manager.GetInfo().TemporaryCode

	go func() {
		result <- verifyTemporaryCode(ctx, manager, code, "192.0.2.4:9")
	}()

	var pending connectcode.ConfirmEvent
	select {
	case pending = <-events:
	case <-ctx.Done():
		t.Fatal("等待主机发出确认请求超时")
	}

	verifyRequest := &desklinkv1.VerifyConnectRequestRequest{RequestId: pending.RequestID}
	response, err := client.VerifyConnectRequest(ctx, connect.NewRequest(verifyRequest))
	require.NoError(t, err)
	require.True(t, response.Msg.GetIsPending())

	unknown, err := client.VerifyConnectRequest(ctx, connect.NewRequest(&desklinkv1.VerifyConnectRequestRequest{RequestId: "unknown"}))
	require.NoError(t, err)
	require.False(t, unknown.Msg.GetIsPending())

	_, err = client.VerifyConnectRequest(ctx, connect.NewRequest(&desklinkv1.VerifyConnectRequestRequest{}))
	requireConnectCode(t, err, connect.CodeInvalidArgument)

	_, err = client.RespondConnectRequest(ctx, connect.NewRequest(&desklinkv1.RespondConnectRequestRequest{RequestId: pending.RequestID, IsAllowed: true}))
	require.NoError(t, err)

	response, err = client.VerifyConnectRequest(ctx, connect.NewRequest(verifyRequest))
	require.NoError(t, err)
	require.False(t, response.Msg.GetIsPending())
	require.NoError(t, <-result)
	require.True(t, (<-events).IsResolved)
}

func TestRespondUnknownConnectRequestReturnsNotFound(t *testing.T) {
	client := newConnectCodeClient(t, newRealManager(t, 0))

	_, err := client.RespondConnectRequest(context.Background(), connect.NewRequest(&desklinkv1.RespondConnectRequestRequest{RequestId: "none"}))

	requireConnectCode(t, err, connect.CodeNotFound)
}

func TestIsExcludedLanIP(t *testing.T) {
	assert.True(t, isExcludedLanIP(net.ParseIP("127.0.0.1")))
	assert.True(t, isExcludedLanIP(net.ParseIP("::1")))
	assert.True(t, isExcludedLanIP(net.ParseIP("169.254.1.1")))
	assert.True(t, isExcludedLanIP(net.ParseIP("fe80::1")))
	assert.True(t, isExcludedLanIP(net.ParseIP("100.100.1.1")))
	assert.True(t, isExcludedLanIP(net.ParseIP("fd7a:115c:a1e0::1234")))
	assert.False(t, isExcludedLanIP(net.ParseIP("fd2d:94e5:7429::1")))
	assert.False(t, isExcludedLanIP(net.ParseIP("192.168.1.5")))
	assert.False(t, isExcludedLanIP(net.ParseIP("10.0.0.5")))
}

func parseIPs(texts ...string) []net.IP {
	addresses := make([]net.IP, 0, len(texts))

	for _, text := range texts {
		addresses = append(addresses, net.ParseIP(text))
	}

	return addresses
}

func TestSortLanIPsPutsPrivateIPv4FirstOnDualStack(t *testing.T) {
	lanIPs := sortLanIPs(parseIPs(
		"240e:3b5:d07d:9f0:1c94:eecb:e312:b5ee",
		"240e:3b5:d07d:9f0:c59c:6814:9401:d7bc",
		"fd2d:94e5:7429:0:c84:595c:7e43:813b",
		"fd7a:115c:a1e0::5",
		"100.101.102.103",
		"fe80::1",
		"127.0.0.1",
		"192.168.8.167",
	))

	assert.Equal(t, []string{
		"192.168.8.167",
		"fd2d:94e5:7429:0:c84:595c:7e43:813b",
		"240e:3b5:d07d:9f0:1c94:eecb:e312:b5ee",
		"240e:3b5:d07d:9f0:c59c:6814:9401:d7bc",
	}, lanIPs)
}

func TestSortLanIPsOrdersIPv4ByRange(t *testing.T) {
	lanIPs := sortLanIPs(parseIPs("8.8.4.4", "172.16.0.9", "10.0.0.2", "192.168.1.5", "192.168.1.5"))

	assert.Equal(t, []string{"192.168.1.5", "10.0.0.2", "172.16.0.9", "8.8.4.4"}, lanIPs)
}

func TestSortLanIPsReturnsEmptyWhenAllExcluded(t *testing.T) {
	assert.Empty(t, sortLanIPs(parseIPs("127.0.0.1", "169.254.3.3", "fd7a:115c:a1e0::9")))
}

func TestSetLANConnectAllowedUpdatesInfoAndNotifiesHandler(t *testing.T) {
	codes := newRealManager(t, 0)
	service := New(&fakeNode{}, hostinfo.NewProvider("work-mac"), session.NewManager(), nil).WithConnectCodes(codes)
	changedCount := 0
	service.WithLANConnectChangeHandler(func() { changedCount++ })

	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(service))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := desklinkv1connect.NewLocalServiceClient(http.DefaultClient, server.URL)
	ctx := context.Background()

	info, err := client.GetConnectCodeInfo(ctx, connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	require.NoError(t, err)
	assert.True(t, info.Msg.GetIsLanConnectAllowed(), "默认允许局域网连接码连接")

	_, err = client.SetLANConnectAllowed(ctx, connect.NewRequest(&desklinkv1.SetLANConnectAllowedRequest{IsAllowed: false}))
	require.NoError(t, err)

	info, err = client.GetConnectCodeInfo(ctx, connect.NewRequest(&desklinkv1.GetConnectCodeInfoRequest{}))
	require.NoError(t, err)
	assert.False(t, info.Msg.GetIsLanConnectAllowed())
	assert.Equal(t, 1, changedCount)
}

func TestSetLANConnectAllowedIsUnimplementedWithoutManager(t *testing.T) {
	client := newConnectCodeClient(t, nil)

	_, err := client.SetLANConnectAllowed(context.Background(), connect.NewRequest(&desklinkv1.SetLANConnectAllowedRequest{IsAllowed: false}))

	requireConnectCode(t, err, connect.CodeUnimplemented)
}
