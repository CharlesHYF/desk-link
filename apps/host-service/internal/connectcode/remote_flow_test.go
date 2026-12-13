// 经 tailnet 接口用挑战-响应申请会话、本机确认与代为完成配对的完整流程
// 创建日期：2026-12-07
// 修改日期：2026-12-12

package connectcode

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// notSameAccountVerifier 让全部来源都按非同账号处理。
type notSameAccountVerifier struct{}

func (notSameAccountVerifier) VerifySameAccount(_ context.Context, _ string) (tailnet.PeerIdentity, error) {
	return tailnet.PeerIdentity{}, tailnet.ErrNotSameAccount
}

// recordingPairing 记录代为提交的 PIN。
type recordingPairing struct {
	sessionID  string
	pin        string
	clientName string
}

func (pairing *recordingPairing) RecordExistingPairings(_ context.Context, _ string) {}

func (pairing *recordingPairing) SubmitPairingPin(_ context.Context, sessionID string, pin string, clientName string, _ string) error {
	pairing.sessionID = sessionID
	pairing.pin = pin
	pairing.clientName = clientName

	return nil
}

func newRemoteFlow(t *testing.T, manager *Manager) (desklinkv1connect.SessionServiceClient, *recordingPairing) {
	t.Helper()

	return newRemoteFlowWithProvider(t, manager, hostinfo.NewProvider("work-mac"), session.NewManager())
}

func newRemoteFlowWithProvider(t *testing.T, manager *Manager, provider *hostinfo.Provider, sessions *session.Manager) (desklinkv1connect.SessionServiceClient, *recordingPairing) {
	t.Helper()

	pairing := &recordingPairing{}
	handler, err := remoteapi.NewHandler(remoteapi.Dependencies{
		Verifier:    notSameAccountVerifier{},
		Sessions:    sessions,
		HostInfo:    provider,
		Settings:    provider,
		Credentials: manager,
		Pairing:     pairing,
	})
	require.NoError(t, err)

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return desklinkv1connect.NewSessionServiceClient(http.DefaultClient, server.URL), pairing
}

func requireErrorCode(t *testing.T, err error, code connect.Code) *connect.Error {
	t.Helper()

	require.Error(t, err)

	var connectErr *connect.Error

	require.ErrorAs(t, err, &connectErr)
	require.Equal(t, code, connectErr.Code())

	return connectErr
}

func TestTemporaryCodeConnectWithLocalConfirmThenPairOnBehalf(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	client, pairing := newRemoteFlow(t, manager)
	code := manager.GetInfo().TemporaryCode
	respondWhenPending(t, manager, true)

	opened, err := requestSessionWith(context.Background(), client, methodCode, code)
	require.NoError(t, err)
	assert.NotEmpty(t, opened.Msg.GetSessionToken())
	assert.Equal(t, code, manager.GetInfo().TemporaryCode, "连接成功不刷新验证码")

	pairRequest := connect.NewRequest(&desklinkv1.SubmitPairingPinRequest{
		SessionId:  opened.Msg.GetSessionId(),
		Pin:        "1234",
		ClientName: "helper-pc",
	})
	pairRequest.Header().Set(remoteapi.SessionTokenHeader, opened.Msg.GetSessionToken())

	_, err = client.SubmitPairingPin(context.Background(), pairRequest)
	require.NoError(t, err)
	assert.Equal(t, opened.Msg.GetSessionId(), pairing.sessionID)
	assert.Equal(t, "1234", pairing.pin)
	assert.Equal(t, "helper-pc", pairing.clientName)
}

func TestRequestSessionMapsCredentialErrorsToConnectCodes(t *testing.T) {
	manager, _ := newTestManager(t, Options{ConfirmTimeout: 50 * time.Millisecond})
	client, _ := newRemoteFlow(t, manager)

	_, err := requestSessionWith(context.Background(), client, methodCode, wrongCode)
	rejected := requireErrorCode(t, err, connect.CodeUnauthenticated)
	assert.Contains(t, rejected.Message(), "验证码错误，还可以再试 4 次")

	_, err = requestSessionWith(context.Background(), client, methodCode, manager.GetInfo().TemporaryCode)
	timedOut := requireErrorCode(t, err, connect.CodeDeadlineExceeded)
	assert.Contains(t, timedOut.Message(), "对方没有响应")

	respondWhenPending(t, manager, false)

	_, err = requestSessionWith(context.Background(), client, methodCode, manager.GetInfo().TemporaryCode)
	denied := requireErrorCode(t, err, connect.CodePermissionDenied)
	assert.Contains(t, denied.Message(), "对方拒绝了连接请求")

	for attempt := 0; attempt < 5; attempt++ {
		_, err = requestSessionWith(context.Background(), client, methodCode, wrongCode)
	}

	locked := requireErrorCode(t, err, connect.CodeResourceExhausted)
	assert.Contains(t, locked.Message(), "请 5 分钟后再试")
}

func TestFixedPasswordConnectSkipsConfirm(t *testing.T) {
	manager, _ := newTestManager(t, Options{ConfirmTimeout: 50 * time.Millisecond})
	require.NoError(t, manager.SetFixedPassword(validPassword))
	require.NoError(t, manager.SetVerificationMode(modeAny))
	client, _ := newRemoteFlow(t, manager)

	opened, err := requestSessionWith(context.Background(), client, methodPassword, validPassword)

	require.NoError(t, err)
	assert.NotEmpty(t, opened.Msg.GetSessionId())
}

func TestRemoteControlOffDoesNotConfirmOrConsumeCode(t *testing.T) {
	manager, _ := newTestManager(t, Options{ConfirmTimeout: 50 * time.Millisecond})
	provider := hostinfo.NewProvider("work-mac")
	require.NoError(t, provider.SetRemoteControlAllowed(false))
	client, _ := newRemoteFlowWithProvider(t, manager, provider, session.NewManager())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := manager.WatchRequests(ctx)
	code := manager.GetInfo().TemporaryCode

	_, err := requestSessionWith(context.Background(), client, methodCode, code)

	_ = requireErrorCode(t, err, connect.CodeFailedPrecondition)
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)

	select {
	case event := <-events:
		t.Fatalf("未开启被控时不应弹出本机确认: %+v", event)
	default:
	}
}

func TestBusySessionDoesNotConfirmOrConsumeCode(t *testing.T) {
	manager, _ := newTestManager(t, Options{ConfirmTimeout: 50 * time.Millisecond})
	sessions := session.NewManager()
	_, err := sessions.Open("client-9", "other-pc", "100.64.0.9")
	require.NoError(t, err)

	client, _ := newRemoteFlowWithProvider(t, manager, hostinfo.NewProvider("work-mac"), sessions)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := manager.WatchRequests(ctx)
	code := manager.GetInfo().TemporaryCode

	_, err = requestSessionWith(context.Background(), client, methodCode, code)

	_ = requireErrorCode(t, err, connect.CodeAborted)
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)

	select {
	case event := <-events:
		t.Fatalf("会话被占用时不应弹出本机确认: %+v", event)
	default:
	}
}

func TestConnectWithoutConfirmKeepsCode(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))
	client, _ := newRemoteFlow(t, manager)
	code := manager.GetInfo().TemporaryCode

	_, err := requestSessionWith(context.Background(), client, methodCode, code)
	require.NoError(t, err)
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)
}

func TestLegacyPlaintextCredentialIsRejectedAsIncompatible(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	client, _ := newRemoteFlow(t, manager)

	for _, method := range []desklinkv1.AuthMethod{methodCode, methodPassword} {
		_, err := client.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
			ClientId:   testClientID,
			ClientName: "old-pc",
			AuthMethod: method,
			Credential: manager.GetInfo().TemporaryCode,
		}))

		denied := requireErrorCode(t, err, connect.CodePermissionDenied)
		assert.Equal(t, "双方 DeskLink 版本不兼容，请把本机 DeskLink 升级到最新版本后再连接", denied.Message())
	}

	_, err := requestSessionWith(context.Background(), client, methodCode, wrongCode)
	rejected := requireErrorCode(t, err, connect.CodeUnauthenticated)
	assert.Contains(t, rejected.Message(), "还可以再试 4 次", "旧版明文请求不计入输错")
}

func TestGetDeviceIdentityReturnsDeviceCode(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	client, _ := newRemoteFlow(t, manager)

	identity, err := client.GetDeviceIdentity(context.Background(), connect.NewRequest(&desklinkv1.GetDeviceIdentityRequest{}))

	require.NoError(t, err)
	assert.Equal(t, manager.GetDeviceCode(), identity.Msg.GetDeviceCode())
	assert.Equal(t, uint32(2), identity.Msg.GetAuthProtocolVersion())
	assert.True(t, identity.Msg.GetIsRemoteControlAllowed())
}

func TestCreateAuthChallengeRejectsOldProtocolVersionAndDisabledHost(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	client, _ := newRemoteFlow(t, manager)

	_, err := client.CreateAuthChallenge(context.Background(), connect.NewRequest(&desklinkv1.CreateAuthChallengeRequest{
		ClientId:            testClientID,
		AuthProtocolVersion: 1,
	}))
	_ = requireErrorCode(t, err, connect.CodeInvalidArgument)

	provider := hostinfo.NewProvider("work-mac")
	require.NoError(t, provider.SetRemoteControlAllowed(false))
	disabledClient, _ := newRemoteFlowWithProvider(t, manager, provider, session.NewManager())

	_, err = disabledClient.CreateAuthChallenge(context.Background(), connect.NewRequest(&desklinkv1.CreateAuthChallengeRequest{
		ClientId:            testClientID,
		AuthProtocolVersion: 2,
	}))
	_ = requireErrorCode(t, err, connect.CodeFailedPrecondition)
}
