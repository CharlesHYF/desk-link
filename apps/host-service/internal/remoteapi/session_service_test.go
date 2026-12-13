// SessionService 服务端实现的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package remoteapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/pairing"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/display"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newRequestSession 构造申请会话请求，临时验证码与固定密码按挑战-响应提交，假校验器按校验值字段区分方式。
func newRequestSession(method desklinkv1.AuthMethod, credential string) *connect.Request[desklinkv1.RequestSessionRequest] {
	message := &desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: "home-pc",
		AuthMethod: method,
	}

	switch method {
	case desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE:
		message.AuthMethod = desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE
		message.ChallengeId = "challenge-1"
		message.CodeProof = []byte(credential)
	case desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD:
		message.AuthMethod = desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE
		message.ChallengeId = "challenge-1"
		message.PasswordProof = []byte(credential)
	}

	return connect.NewRequest(message)
}

func TestRequestSessionSameAccountReturnsTokenAndPort(t *testing.T) {
	env := newTestEnv(t, false)

	response, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))

	require.NoError(t, err)
	assert.NotEmpty(t, response.Msg.GetSessionId())
	assert.Len(t, response.Msg.GetSessionToken(), 64)
	assert.EqualValues(t, ports.StandardBase, response.Msg.GetSunshineBasePort())

	active, hasActive := env.sessions.GetActive()
	require.True(t, hasActive)
	assert.Equal(t, "home-pc", active.ClientName)
}

func TestRequestSessionReturnsSunshineActualBasePort(t *testing.T) {
	env := newTestEnv(t, true)

	response, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))

	require.NoError(t, err)
	assert.EqualValues(t, 41989, response.Msg.GetSunshineActualBasePort())
	assert.EqualValues(t, ports.StandardBase, response.Msg.GetSunshineBasePort())
}

func TestRequestSessionReturnsZeroActualBasePortWhenSunshineStopped(t *testing.T) {
	env := newTestEnv(t, true)
	env.ports.isRunning = false

	response, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))

	require.NoError(t, err)
	assert.Zero(t, response.Msg.GetSunshineActualBasePort())
}

func TestRequestSessionSameAccountRejectsOtherAccount(t *testing.T) {
	env := newTestEnv(t, false)
	env.verifier.setSameAccount(false)

	_, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))

	requireCode(t, err, connect.CodePermissionDenied)

	_, hasActive := env.sessions.GetActive()
	assert.False(t, hasActive)
}

func TestRequestSessionValidatesArguments(t *testing.T) {
	env := newTestEnv(t, false)
	client := env.sessionClient()

	_, err := client.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
		ClientName: "  ",
	}))
	requireCode(t, err, connect.CodeInvalidArgument)

	_, err = client.RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_UNSPECIFIED, ""))
	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestRequestSessionRejectsWhenRemoteControlDisabled(t *testing.T) {
	env := newTestEnv(t, false)
	require.NoError(t, env.provider.SetRemoteControlAllowed(false))

	_, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))

	requireCode(t, err, connect.CodeFailedPrecondition)
}

func TestRequestSessionRejectsSecondSessionWithActiveClientName(t *testing.T) {
	env := newTestEnv(t, false)
	env.openSession(t)

	request := newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, "")
	request.Msg.ClientId = "client-2"
	request.Msg.ClientName = "other-pc"

	_, err := env.sessionClient().RequestSession(context.Background(), request)

	requireCode(t, err, connect.CodeAborted)
	assert.Contains(t, err.Error(), "home-pc")

	var connectErr *connect.Error

	require.True(t, errors.As(err, &connectErr))
	require.Len(t, connectErr.Details(), 1)

	value, err := connectErr.Details()[0].Value()
	require.NoError(t, err)

	busyDetail, isBusyDetail := value.(*desklinkv1.SessionBusyDetail)
	require.True(t, isBusyDetail, "详情类型应为 SessionBusyDetail")
	assert.Equal(t, "home-pc", busyDetail.GetActiveClientName())
}

func TestRequestSessionFillsCertificateFingerprint(t *testing.T) {
	env := newTestEnv(t, true)

	response, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))

	require.NoError(t, err)
	assert.Equal(t, testFingerprint, response.Msg.GetCertificateFingerprint())
}

func TestRequestSessionLeavesFingerprintEmptyWithoutSourceOrOnError(t *testing.T) {
	withoutSource := newTestEnv(t, false)

	response, err := withoutSource.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))
	require.NoError(t, err)
	assert.Empty(t, response.Msg.GetCertificateFingerprint())

	failing := newTestEnv(t, true)
	failing.certificate.err = errors.New("证书文件不存在")
	failing.certificate.fingerprint = testFingerprint

	response, err = failing.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))
	require.NoError(t, err, "指纹读取失败不应拒绝会话申请")
	assert.Empty(t, response.Msg.GetCertificateFingerprint())
}

func TestRequestSessionSameDeviceReconnectReplacesAbandonedSession(t *testing.T) {
	env := newTestEnv(t, false)
	_, oldToken := env.openSession(t)

	newSessionID, newToken := env.openSession(t)

	assert.NotEqual(t, oldToken, newToken)

	active, hasActive := env.sessions.GetActive()
	require.True(t, hasActive)
	assert.Equal(t, newSessionID, active.ID)

	_, err := env.sessionClient().EndSession(context.Background(), withToken(&desklinkv1.EndSessionRequest{SessionId: newSessionID}, oldToken))
	requireCode(t, err, connect.CodeUnauthenticated)
}

func TestRequestSessionSucceedsAfterLeaseExpires(t *testing.T) {
	env := newTestEnv(t, false)
	env.openSession(t)

	request := newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, "")
	request.Msg.ClientId = "client-2"
	request.Msg.ClientName = "other-pc"

	_, err := env.sessionClient().RequestSession(context.Background(), request)
	requireCode(t, err, connect.CodeAborted)

	env.clock.Advance(session.DefaultLeaseDuration + time.Second)

	_, err = env.sessionClient().RequestSession(context.Background(), request)
	require.NoError(t, err)
}

func TestHeartbeatRenewsLeaseAndReturnsLeaseSeconds(t *testing.T) {
	env := newTestEnv(t, false)
	sessionID, token := env.openSession(t)
	client := env.sessionClient()

	for round := 0; round < 3; round++ {
		env.clock.Advance(20 * time.Second)

		response, err := client.Heartbeat(context.Background(), withToken(&desklinkv1.HeartbeatRequest{SessionId: sessionID}, token))
		require.NoError(t, err)
		assert.EqualValues(t, 30, response.Msg.GetLeaseSeconds())
	}

	_, hasActive := env.sessions.GetActive()
	assert.True(t, hasActive)
}

func TestHeartbeatRejectsMissingTokenWrongSessionAndExpiredSession(t *testing.T) {
	env := newTestEnv(t, false)
	sessionID, token := env.openSession(t)
	client := env.sessionClient()

	_, err := client.Heartbeat(context.Background(), connect.NewRequest(&desklinkv1.HeartbeatRequest{SessionId: sessionID}))
	requireCode(t, err, connect.CodeUnauthenticated)

	_, err = client.Heartbeat(context.Background(), withToken(&desklinkv1.HeartbeatRequest{SessionId: "other"}, token))
	requireCode(t, err, connect.CodePermissionDenied)

	env.clock.Advance(session.DefaultLeaseDuration + time.Second)

	_, err = client.Heartbeat(context.Background(), withToken(&desklinkv1.HeartbeatRequest{SessionId: sessionID}, token))
	requireCode(t, err, connect.CodeUnauthenticated)
}

func TestParsePeerHostStripsPort(t *testing.T) {
	assert.Equal(t, "100.64.0.1", parsePeerHost("100.64.0.1:51820"))
	assert.Equal(t, "fd7a::1", parsePeerHost("[fd7a::1]:51820"))
	assert.Equal(t, "no-port", parsePeerHost("no-port"))
}

func TestRequestSessionCredentialMethodsMapVerifierResults(t *testing.T) {
	env := newTestEnv(t, true)
	env.verifier.setSameAccount(false)
	client := env.sessionClient()

	env.credentials.result = ErrCredentialLocked
	_, err := client.RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456"))
	requireCode(t, err, connect.CodeResourceExhausted)

	env.credentials.result = ErrCredentialRejected
	_, err = client.RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "000000"))
	requireCode(t, err, connect.CodeUnauthenticated)

	env.credentials.result = errors.New("存储损坏")
	_, err = client.RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, "secret-pass1"))
	requireCode(t, err, connect.CodeInternal)

	env.credentials.result = nil
	response, err := client.RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, "secret-pass1"))
	require.NoError(t, err)
	assert.NotEmpty(t, response.Msg.GetSessionToken())
	assert.Equal(t, "challenge-1", env.credentials.lastRequest.ChallengeID)
	assert.Equal(t, []byte("secret-pass1"), env.credentials.lastRequest.PasswordProof)
	assert.Equal(t, "client-1", env.credentials.lastRequest.ClientID)
	assert.Empty(t, env.credentials.lastRequest.ChannelBinding, "tailnet 入口的通道绑定为空串")
}

func TestRequestSessionRejectsLegacyPlaintextCredentialAsIncompatible(t *testing.T) {
	env := newTestEnv(t, true)
	env.verifier.setSameAccount(false)

	for _, method := range []desklinkv1.AuthMethod{desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD} {
		_, err := env.sessionClient().RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
			ClientId:   "client-1",
			ClientName: "old-pc",
			AuthMethod: method,
			Credential: "123456",
		}))

		requireCode(t, err, connect.CodePermissionDenied)
		assert.Contains(t, err.Error(), "双方 DeskLink 版本不兼容")
	}

	assert.Empty(t, env.credentials.lastRequest.ChallengeID, "旧版明文请求不交给凭据校验器")
}

func TestRequestSessionPassesChannelBindingFromEntry(t *testing.T) {
	env := newTestEnv(t, true)
	env.verifier.setSameAccount(false)
	handler, err := NewHandler(env.deps)
	require.NoError(t, err)

	server := httptest.NewServer(WithChannelBinding(handler, func() string {
		return "LAN-CERT-FINGERPRINT"
	}))
	t.Cleanup(server.Close)

	client := desklinkv1connect.NewSessionServiceClient(http.DefaultClient, server.URL)
	_, err = client.RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "proof"))

	require.NoError(t, err)
	assert.Equal(t, "LAN-CERT-FINGERPRINT", env.credentials.lastRequest.ChannelBinding)
}

func TestGetDeviceIdentityAndCreateAuthChallenge(t *testing.T) {
	env := newTestEnv(t, true)
	env.verifier.setSameAccount(false)
	client := env.sessionClient()

	identity, err := client.GetDeviceIdentity(context.Background(), connect.NewRequest(&desklinkv1.GetDeviceIdentityRequest{}))
	require.NoError(t, err)
	assert.Equal(t, "541995352", identity.Msg.GetDeviceCode())
	assert.Equal(t, uint32(2), identity.Msg.GetAuthProtocolVersion())

	challenge, err := client.CreateAuthChallenge(context.Background(), connect.NewRequest(&desklinkv1.CreateAuthChallengeRequest{
		ClientId:            "client-1",
		AuthProtocolVersion: 2,
	}))
	require.NoError(t, err)
	assert.Equal(t, "challenge-1", challenge.Msg.GetChallengeId())
	assert.Equal(t, uint32(60), challenge.Msg.GetExpiresInSeconds())
	assert.Nil(t, challenge.Msg.GetPasswordKdf())

	env.credentials.challengeErr = ErrCredentialLocked
	_, err = client.CreateAuthChallenge(context.Background(), connect.NewRequest(&desklinkv1.CreateAuthChallengeRequest{
		ClientId:            "client-1",
		AuthProtocolVersion: 2,
	}))
	requireCode(t, err, connect.CodeResourceExhausted)

	_, err = client.CreateAuthChallenge(context.Background(), connect.NewRequest(&desklinkv1.CreateAuthChallengeRequest{
		ClientId:            "client-1",
		AuthProtocolVersion: 1,
	}))
	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestDeviceIdentityAndChallengeAreUnimplementedWithoutVerifier(t *testing.T) {
	env := newTestEnv(t, false)
	client := env.sessionClient()

	_, err := client.GetDeviceIdentity(context.Background(), connect.NewRequest(&desklinkv1.GetDeviceIdentityRequest{}))
	requireCode(t, err, connect.CodeUnimplemented)

	_, err = client.CreateAuthChallenge(context.Background(), connect.NewRequest(&desklinkv1.CreateAuthChallengeRequest{AuthProtocolVersion: 2}))
	requireCode(t, err, connect.CodeUnimplemented)
}

func TestRequestSessionCredentialRemoteControlOffFailsBeforeCompleting(t *testing.T) {
	env := newTestEnv(t, true)
	env.verifier.setSameAccount(false)
	require.NoError(t, env.provider.SetRemoteControlAllowed(false))

	_, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456"))

	requireCode(t, err, connect.CodeFailedPrecondition)
}

func TestRequestSessionCredentialWhileBusyFailsBeforeCompleting(t *testing.T) {
	env := newTestEnv(t, true)
	client := env.sessionClient()

	_, err := client.RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))
	require.NoError(t, err)

	env.verifier.setSameAccount(false)

	other := newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456")
	other.Msg.ClientId = "client-2"

	_, err = client.RequestSession(context.Background(), other)

	requireCode(t, err, connect.CodeAborted)
}

func TestRequestSessionCredentialMethodsAreUnimplementedWithoutVerifier(t *testing.T) {
	env := newTestEnv(t, false)

	_, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "123456"))

	requireCode(t, err, connect.CodeUnimplemented)
}

func TestRequestSessionRecordsExistingPairingsBeforeResponse(t *testing.T) {
	env := newTestEnv(t, true)

	response, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))

	require.NoError(t, err)
	assert.Equal(t, 1, env.pairing.recordCount)
	assert.Equal(t, response.Msg.GetSessionId(), env.pairing.recordedSessionID)
}

func TestRequestSessionSkipsRecordWhenRejected(t *testing.T) {
	env := newTestEnv(t, true)
	env.verifier.setSameAccount(false)

	_, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))

	requireCode(t, err, connect.CodePermissionDenied)
	assert.Zero(t, env.pairing.recordCount)
}

func TestRequestSessionSucceedsWithoutPairingSubmitter(t *testing.T) {
	env := newTestEnv(t, false)

	response, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))

	require.NoError(t, err)
	assert.NotEmpty(t, response.Msg.GetSessionId())
	assert.Zero(t, env.pairing.recordCount)
}

func TestSubmitPairingPinForwardsSessionID(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)

	_, err := env.sessionClient().SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{SessionId: sessionID, Pin: "0420", ClientName: "home-pc"}, token))

	require.NoError(t, err)
	assert.Equal(t, sessionID, env.pairing.lastSessionID)
}

func TestSubmitPairingPinForwardsClientUniqueID(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)

	_, err := env.sessionClient().SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{SessionId: sessionID, Pin: "0420", ClientName: "home-pc", ClientUniqueId: " c10cd87664bb3d6c "}, token))

	require.NoError(t, err)
	assert.Equal(t, "c10cd87664bb3d6c", env.pairing.lastUniqueID)
}

func TestSubmitPairingPinValidatesAndForwards(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)
	client := env.sessionClient()

	_, err := client.SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{SessionId: "other", Pin: "1234", ClientName: "home-pc"}, token))
	requireCode(t, err, connect.CodePermissionDenied)

	badPins := []string{"", "123", "12345", "12a4", "１２３４"}

	for _, badPin := range badPins {
		_, err = client.SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{SessionId: sessionID, Pin: badPin, ClientName: "home-pc"}, token))
		requireCode(t, err, connect.CodeInvalidArgument)
	}

	_, err = client.SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{SessionId: sessionID, Pin: "1234"}, token))
	requireCode(t, err, connect.CodeInvalidArgument)

	_, err = client.SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{SessionId: sessionID, Pin: "0420", ClientName: "home-pc"}, token))
	require.NoError(t, err)
	assert.Equal(t, "0420", env.pairing.lastPin)
	assert.Equal(t, "home-pc", env.pairing.lastClient)

	env.pairing.result = errors.New("Sunshine 未启动")
	_, err = client.SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{SessionId: sessionID, Pin: "0420", ClientName: "home-pc"}, token))
	requireCode(t, err, connect.CodeUnavailable)
}

func TestSubmitPairingPinForcesSessionClientNameForCredentialSession(t *testing.T) {
	methods := []desklinkv1.AuthMethod{
		desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE,
		desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD,
	}

	for _, method := range methods {
		t.Run(method.String(), func(t *testing.T) {
			env := newTestEnv(t, true)
			response, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(method, "123456"))
			require.NoError(t, err)

			_, err = env.sessionClient().SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{
				SessionId:  response.Msg.GetSessionId(),
				Pin:        "0420",
				ClientName: "Renamed Attacker",
			}, response.Msg.GetSessionToken()))

			require.NoError(t, err)
			assert.Equal(t, "home-pc", env.pairing.lastClient)
		})
	}
}

func TestSubmitPairingPinKeepsRequestedClientNameForSameAccountSession(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)

	_, err := env.sessionClient().SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{
		SessionId:  sessionID,
		Pin:        "0420",
		ClientName: "other-name",
	}, token))

	require.NoError(t, err)
	assert.Equal(t, "other-name", env.pairing.lastClient)
}

func TestSubmitPairingPinMapsPairingErrors(t *testing.T) {
	cases := []struct {
		name       string
		result     error
		expectCode connect.Code
	}{
		{"超时", fmt.Errorf("%w: 30s 内没有出现待配对请求", pairing.ErrPairingTimeout), connect.CodeDeadlineExceeded},
		{"参数不合法", fmt.Errorf("%w: 客户端名不能为空", pairing.ErrInvalidPairingRequest), connect.CodeInvalidArgument},
		{"Sunshine 不可用", fmt.Errorf("%w: 未启动", pairing.ErrSunshineUnavailable), connect.CodeUnavailable},
		{"其他错误", errors.New("连接被重置"), connect.CodeUnavailable},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			env := newTestEnv(t, true)
			sessionID, token := env.openSession(t)
			env.pairing.result = testCase.result

			_, err := env.sessionClient().SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{SessionId: sessionID, Pin: "0420", ClientName: "home-pc"}, token))

			requireCode(t, err, testCase.expectCode)
		})
	}
}

func TestSubmitPairingPinIsUnimplementedWithoutSubmitter(t *testing.T) {
	env := newTestEnv(t, false)
	sessionID, token := env.openSession(t)

	_, err := env.sessionClient().SubmitPairingPin(context.Background(), withToken(&desklinkv1.SubmitPairingPinRequest{SessionId: sessionID, Pin: "1234", ClientName: "home-pc"}, token))

	requireCode(t, err, connect.CodeUnimplemented)
}

func TestSwitchDisplayAndPrivacyModeForwardToOperator(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)
	client := env.sessionClient()

	_, err := client.SwitchDisplay(context.Background(), withToken(&desklinkv1.SwitchDisplayRequest{SessionId: sessionID}, token))
	requireCode(t, err, connect.CodeInvalidArgument)

	_, err = client.SwitchDisplay(context.Background(), withToken(&desklinkv1.SwitchDisplayRequest{SessionId: sessionID, DisplayId: "display-2"}, token))
	require.NoError(t, err)
	assert.Equal(t, "display-2", env.operator.lastDisplayID)

	_, err = client.SetPrivacyMode(context.Background(), withToken(&desklinkv1.SetPrivacyModeRequest{SessionId: sessionID, IsEnabled: true}, token))
	require.NoError(t, err)
	assert.True(t, env.operator.lastIsPrivacy)

	env.operator.result = errors.New("显示器已断开")
	_, err = client.SwitchDisplay(context.Background(), withToken(&desklinkv1.SwitchDisplayRequest{SessionId: sessionID, DisplayId: "display-3"}, token))
	requireCode(t, err, connect.CodeUnavailable)

	_, err = client.SetPrivacyMode(context.Background(), withToken(&desklinkv1.SetPrivacyModeRequest{SessionId: sessionID}, token))
	requireCode(t, err, connect.CodeUnavailable)
}

func TestSessionOperationsAreUnimplementedWithoutOperator(t *testing.T) {
	env := newTestEnv(t, false)
	sessionID, token := env.openSession(t)
	client := env.sessionClient()

	_, err := client.SwitchDisplay(context.Background(), withToken(&desklinkv1.SwitchDisplayRequest{SessionId: sessionID, DisplayId: "display-2"}, token))
	requireCode(t, err, connect.CodeUnimplemented)

	_, err = client.SetPrivacyMode(context.Background(), withToken(&desklinkv1.SetPrivacyModeRequest{SessionId: sessionID}, token))
	requireCode(t, err, connect.CodeUnimplemented)
}

func TestEndSessionInvalidatesTokenAndAllowsNextSession(t *testing.T) {
	env := newTestEnv(t, false)
	sessionID, token := env.openSession(t)
	client := env.sessionClient()

	_, err := client.EndSession(context.Background(), withToken(&desklinkv1.EndSessionRequest{SessionId: "other"}, token))
	requireCode(t, err, connect.CodePermissionDenied)

	_, err = client.EndSession(context.Background(), withToken(&desklinkv1.EndSessionRequest{SessionId: sessionID}, token))
	require.NoError(t, err)

	_, err = client.EndSession(context.Background(), withToken(&desklinkv1.EndSessionRequest{SessionId: sessionID}, token))
	requireCode(t, err, connect.CodeUnauthenticated)

	_, nextToken := env.openSession(t)
	assert.NotEqual(t, token, nextToken)
}

// fakePrimaryOperator 在 fakeOperator 上增加切回主屏的记录。
type fakePrimaryOperator struct {
	fakeOperator

	primaryCalls int
}

func (operator *fakePrimaryOperator) SwitchToPrimaryDisplay(_ context.Context) error {
	operator.primaryCalls++

	return operator.result
}

func TestSwitchDisplayMapsDisplayNotFoundToNotFound(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)
	env.operator.result = fmt.Errorf("显示器 %q: %w", "display-9", hostinfo.ErrDisplayNotFound)

	_, err := env.sessionClient().SwitchDisplay(context.Background(), withToken(&desklinkv1.SwitchDisplayRequest{SessionId: sessionID, DisplayId: "display-9"}, token))

	requireCode(t, err, connect.CodeNotFound)
}

func TestSetPrivacyModeMapsUnimplementedErrorToUnimplemented(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)
	env.operator.result = hostinfo.ErrPrivacyModeUnimplemented

	_, err := env.sessionClient().SetPrivacyMode(context.Background(), withToken(&desklinkv1.SetPrivacyModeRequest{SessionId: sessionID, IsEnabled: true}, token))

	requireCode(t, err, connect.CodeUnimplemented)
}

func TestRequestSessionAppliesDisplayBeforeOpeningSession(t *testing.T) {
	env := newTestEnv(t, true)
	request := newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, "")
	request.Msg.DisplayId = "display-2"

	_, err := env.sessionClient().RequestSession(context.Background(), request)

	require.NoError(t, err)
	assert.Equal(t, "display-2", env.operator.lastDisplayID)

	_, hasActive := env.sessions.GetActive()
	assert.True(t, hasActive)
}

func TestRequestSessionRejectsUnknownDisplayWithInvalidArgument(t *testing.T) {
	env := newTestEnv(t, true)
	env.operator.result = hostinfo.ErrDisplayNotFound
	request := newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, "")
	request.Msg.DisplayId = "display-9"

	_, err := env.sessionClient().RequestSession(context.Background(), request)

	requireCode(t, err, connect.CodeInvalidArgument)

	_, hasActive := env.sessions.GetActive()
	assert.False(t, hasActive, "显示器不存在时不得建立会话")
}

func TestRequestSessionDoesNotSwitchDisplayWhenBusy(t *testing.T) {
	env := newTestEnv(t, true)
	env.openSession(t)
	env.operator.lastDisplayID = ""
	request := newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, "")
	request.Msg.ClientId = "client-2"
	request.Msg.DisplayId = "display-2"

	_, err := env.sessionClient().RequestSession(context.Background(), request)

	requireCode(t, err, connect.CodeAborted)
	assert.Empty(t, env.operator.lastDisplayID)
}

func TestRequestSessionSwitchesToPrimaryWhenDisplayEmpty(t *testing.T) {
	env := newTestEnv(t, true)
	operator := &fakePrimaryOperator{}
	handler, err := NewHandler(Dependencies{
		Verifier: env.verifier,
		Sessions: env.sessions,
		HostInfo: env.provider,
		Settings: env.provider,
		Operator: operator,
	})
	require.NoError(t, err)

	server := newServerForHandler(t, handler)
	client := desklinkv1connect.NewSessionServiceClient(httpClientForTest(), server.URL)

	_, err = client.RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))

	require.NoError(t, err)
	assert.Equal(t, 1, operator.primaryCalls)
	assert.Empty(t, operator.lastDisplayID)
}

// recordingOutputController 记录 Sunshine 输出显示器的改写。
type recordingOutputController struct {
	names []string
}

func (controller *recordingOutputController) SetOutputName(_ context.Context, outputName string) error {
	controller.names = append(controller.names, outputName)

	return nil
}

func TestRequestSessionOnWindowsAppliesNonPrimaryDisplayByDeviceID(t *testing.T) {
	const (
		primaryGdiName   = `\\.\DISPLAY1`
		secondaryGdiName = `\\.\DISPLAY2`
		secondaryID      = "{a1b2c3d4-0000-5abc-8def-0123456789a2}"
	)

	env := newTestEnv(t, true)
	lister := func(_ context.Context) ([]display.Display, error) {
		return []display.Display{
			{ID: primaryGdiName, DeviceID: "{a1b2c3d4-0000-5abc-8def-0123456789a1}", Name: "主屏", IsPrimary: true},
			{ID: secondaryGdiName, DeviceID: secondaryID, Name: "副屏"},
		}, nil
	}
	provider := hostinfo.NewProvider("work-pc", hostinfo.WithDisplayLister(lister))
	provider.Refresh(context.Background())

	output := &recordingOutputController{}
	handler, err := NewHandler(Dependencies{
		Verifier: env.verifier,
		Sessions: env.sessions,
		HostInfo: provider,
		Settings: provider,
		Operator: hostinfo.NewSwitcher(provider, output, hostinfo.WithSwitcherGOOS("windows")),
	})
	require.NoError(t, err)

	server := newServerForHandler(t, handler)
	client := desklinkv1connect.NewSessionServiceClient(httpClientForTest(), server.URL)
	request := newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, "")
	request.Msg.DisplayId = secondaryGdiName

	_, err = client.RequestSession(context.Background(), request)

	require.NoError(t, err)
	assert.Equal(t, []string{secondaryID}, output.names, "Windows 上写入 Sunshine 的必须是设备 ID")

	_, hasActive := env.sessions.GetActive()
	assert.True(t, hasActive)
}

// newServerForHandler 用支持明文 HTTP/2 的配置启动测试服务。
func newServerForHandler(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	server := httptest.NewUnstartedServer(handler)
	server.Config.Protocols = protocols
	server.Start()
	t.Cleanup(server.Close)

	return server
}

// listAllRecords 返回测试环境里的全部连接记录，按开始时间倒序。
func listAllRecords(env *testEnv) []records.Record {
	return env.store.List(records.Filter{}, 0)
}

func TestRequestSessionRecordsControlledRecordPerOutcome(t *testing.T) {
	const temporaryCode = "482913"

	testCases := []struct {
		name          string
		method        desklinkv1.AuthMethod
		credentialErr error
		isRemoteOff   bool
		wantResult    desklinkv1.ConnectionResult
		wantMethod    desklinkv1.ConnectionMethod
	}{
		{"临时码错误", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, ErrCredentialRejected, false, desklinkv1.ConnectionResult_CONNECTION_RESULT_WRONG_PASSWORD, desklinkv1.ConnectionMethod_CONNECTION_METHOD_TEMPORARY_CODE},
		{"本机拒绝", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, ErrConnectDenied, false, desklinkv1.ConnectionResult_CONNECTION_RESULT_REJECTED, desklinkv1.ConnectionMethod_CONNECTION_METHOD_TEMPORARY_CODE},
		{"确认超时", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, ErrConnectTimeout, false, desklinkv1.ConnectionResult_CONNECTION_RESULT_TIMEOUT, desklinkv1.ConnectionMethod_CONNECTION_METHOD_TEMPORARY_CODE},
		{"输错过多被锁定", desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, ErrCredentialLocked, false, desklinkv1.ConnectionResult_CONNECTION_RESULT_LOCKED, desklinkv1.ConnectionMethod_CONNECTION_METHOD_FIXED_PASSWORD},
		{"被控开关关闭", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, nil, true, desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE, desklinkv1.ConnectionMethod_CONNECTION_METHOD_TEMPORARY_CODE},
		{"成功", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, nil, false, desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS, desklinkv1.ConnectionMethod_CONNECTION_METHOD_TEMPORARY_CODE},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			env := newTestEnv(t, true)
			env.verifier.setSameAccount(false)
			env.credentials.result = testCase.credentialErr

			if testCase.isRemoteOff {
				require.NoError(t, env.provider.SetRemoteControlAllowed(false))
			}

			_, _ = env.sessionClient().RequestSession(context.Background(), newRequestSession(testCase.method, temporaryCode))

			recorded := listAllRecords(env)

			require.Len(t, recorded, 1)
			assert.Equal(t, desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROLLED, recorded[0].Direction)
			assert.Equal(t, testCase.wantResult, recorded[0].Result)
			assert.Equal(t, testCase.wantMethod, recorded[0].Method)
			assert.Equal(t, "home-pc", recorded[0].PeerName)
			assert.Equal(t, testCase.wantResult == desklinkv1.ConnectionResult_CONNECTION_RESULT_SUCCESS, recorded[0].IsInProgress)

			content, err := json.Marshal(recorded)
			require.NoError(t, err)
			assert.NotContains(t, string(content), temporaryCode, "记录里不得出现连接码")
		})
	}
}

func TestRequestSessionRecordDoesNotContainFixedPassword(t *testing.T) {
	const fixedPassword = "Secret-pass-8899"

	env := newTestEnv(t, true)
	env.verifier.setSameAccount(false)

	_, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, fixedPassword))
	require.NoError(t, err)

	content, err := json.Marshal(listAllRecords(env))
	require.NoError(t, err)

	assert.NotContains(t, string(content), fixedPassword)
	assert.Equal(t, desklinkv1.ConnectionMethod_CONNECTION_METHOD_FIXED_PASSWORD, listAllRecords(env)[0].Method)
}

func TestRequestSessionRecordsSameAccountMismatchAsRejected(t *testing.T) {
	env := newTestEnv(t, true)
	env.verifier.setSameAccount(false)

	_, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))
	requireCode(t, err, connect.CodePermissionDenied)

	recorded := listAllRecords(env)

	require.Len(t, recorded, 1)
	assert.Equal(t, desklinkv1.ConnectionResult_CONNECTION_RESULT_REJECTED, recorded[0].Result)
	assert.Equal(t, desklinkv1.ConnectionMethod_CONNECTION_METHOD_SAME_ACCOUNT, recorded[0].Method)
}

func TestRequestSessionRecordsBusyAsPeerUnavailable(t *testing.T) {
	env := newTestEnv(t, true)
	client := env.sessionClient()

	_, err := client.RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))
	require.NoError(t, err)

	other := newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, "")
	other.Msg.ClientId = "client-2"
	other.Msg.ClientName = "other-pc"

	_, err = client.RequestSession(context.Background(), other)
	requireCode(t, err, connect.CodeAborted)

	recorded := listAllRecords(env)

	require.Len(t, recorded, 2)
	assert.Equal(t, desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE, recorded[0].Result)
	assert.Equal(t, "other-pc", recorded[0].PeerName)
}

func TestRequestSessionDoesNotRecordInvalidArguments(t *testing.T) {
	env := newTestEnv(t, true)
	client := env.sessionClient()

	_, err := client.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		AuthMethod: desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT,
	}))
	requireCode(t, err, connect.CodeInvalidArgument)

	_, err = client.RequestSession(context.Background(), connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:   "client-1",
		ClientName: "home-pc",
	}))
	requireCode(t, err, connect.CodeInvalidArgument)

	assert.Empty(t, listAllRecords(env))
}

func TestRequestSessionRecordsLinkFromPeerLinks(t *testing.T) {
	testCases := []struct {
		name       string
		links      []tailnet.PeerLink
		wantLink   desklinkv1.ConnectionLink
		wantRegion string
	}{
		{"直连", []tailnet.PeerLink{{Address: netip.MustParseAddr("127.0.0.1"), LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindDirect}}}, desklinkv1.ConnectionLink_CONNECTION_LINK_DIRECT, ""},
		{"中继带区域", []tailnet.PeerLink{{Address: netip.MustParseAddr("127.0.0.1"), LinkInfo: tailnet.LinkInfo{Kind: tailnet.LinkKindRelay, RegionName: "东京"}}}, desklinkv1.ConnectionLink_CONNECTION_LINK_RELAY, "东京"},
		{"没有快照", nil, desklinkv1.ConnectionLink_CONNECTION_LINK_UNSPECIFIED, ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			env := newTestEnv(t, true)
			env.links.links = testCase.links

			_, err := env.sessionClient().RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))
			require.NoError(t, err)

			recorded := listAllRecords(env)

			require.Len(t, recorded, 1)
			assert.Equal(t, testCase.wantLink, recorded[0].Link)
			assert.Equal(t, testCase.wantRegion, recorded[0].RegionName)
		})
	}
}

func TestRequestSessionRecordsLANLinkForLANEntry(t *testing.T) {
	env := newTestEnv(t, true)
	handler, err := NewHandler(Dependencies{
		Verifier: env.verifier,
		Sessions: env.sessions,
		HostInfo: env.provider,
		Settings: env.provider,
	})
	require.NoError(t, err)

	server := newServerForHandler(t, WithRecording(handler, RecordingOptions{
		Recorder:   env.store,
		IsLANEntry: true,
	}))
	client := desklinkv1connect.NewSessionServiceClient(http.DefaultClient, server.URL)

	_, err = client.RequestSession(context.Background(), newRequestSession(desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, ""))
	require.NoError(t, err)

	assert.Equal(t, desklinkv1.ConnectionLink_CONNECTION_LINK_LAN, listAllRecords(env)[0].Link)
}

func TestEndSessionFinishesRecordAsControllerEnded(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)

	_, err := env.sessionClient().EndSession(context.Background(), withToken(&desklinkv1.EndSessionRequest{SessionId: sessionID}, token))
	require.NoError(t, err)

	recorded := listAllRecords(env)

	require.Len(t, recorded, 1)
	assert.False(t, recorded[0].IsInProgress)
	assert.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED, recorded[0].EndReason)
}

func TestLeaseExpiryFinishesRecordAsNetworkLost(t *testing.T) {
	env := newTestEnv(t, true)
	env.openSession(t)

	env.clock.Advance(31 * time.Second)
	_, hasActive := env.sessions.GetActive()
	require.False(t, hasActive)

	recorded := listAllRecords(env)

	require.Len(t, recorded, 1)
	assert.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_NETWORK_LOST, recorded[0].EndReason)
}

func TestSameDeviceReconnectFinishesOldRecordAsControllerEnded(t *testing.T) {
	env := newTestEnv(t, true)
	env.openSession(t)
	env.openSession(t)

	recorded := listAllRecords(env)

	require.Len(t, recorded, 2)
	assert.True(t, recorded[0].IsInProgress)
	assert.False(t, recorded[1].IsInProgress)
	assert.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED, recorded[1].EndReason)
}
