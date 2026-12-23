// 按 IP 凭据直连的单元测试，覆盖参数校验、校验值计算、失败映射与回环转发选择
// 创建日期：2026-12-07
// 修改日期：2026-12-12

package connection

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

const testLanAddress = "192.168.1.41"

// testCode 与 testOtherCode 是格式合法的临时验证码。
const (
	testCode      = "PC4WKYFT"
	testOtherCode = "HX7KM2QR"
)

// connectByCode 按 IP 直连，method 为固定密码时假被控端只允许固定密码，其余只允许临时验证码。
func (testHarness *harness) connectByCode(address string, method desklinkv1.AuthMethod, credential string) (*desklinkv1.ConnectDeviceResponse, error) {
	if method == desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD {
		testHarness.remote.setVerificationMode(desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD)
	}

	response, err := testHarness.service.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{
		DeviceId:    address,
		PeerAddress: address,
		Credential:  credential,
	}))

	if err != nil {
		return nil, err
	}

	return response.Msg, nil
}

// useDirectLoopback 为直连配置独立的假回环转发，便于区分两类转发。
func (testHarness *harness) useDirectLoopback() *fakeLoopback {
	direct := &fakeLoopback{recorder: testHarness.recorder}
	testHarness.service.directLoopback = direct

	return direct
}

func TestConnectByCodeSendsCredentialAndUsesDirectLoopback(t *testing.T) {
	testHarness := newHarness(t)
	direct := testHarness.useDirectLoopback()

	response, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode)

	require.NoError(t, err)
	require.Equal(t, "[::1]:"+strconv.Itoa(testRemoteActualBase), response.GetMoonlightAddress())
	require.Equal(t, []int{testRemoteActualBase}, direct.getOpenedBases())
	require.Regexp(t, fourDigitPattern, response.GetPairingPin())
	require.Equal(t, testLanAddress, response.GetDeviceName())

	message := testHarness.remote.getRequestMessages()[0]

	require.Equal(t, desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE, message.GetAuthMethod())
	require.Empty(t, message.GetCredential(), "验证码不发给被控端")
	require.Equal(t, testChallengeID, message.GetChallengeId())
	require.Equal(t, buildExpectedCodeProof(testCode, ""), message.GetCodeProof())
	require.Empty(t, message.GetPasswordProof())
	require.Equal(t, testLocalID, message.GetClientId())
	require.Equal(t, testLanAddress, direct.getOpenedArgs()[0].String())
	require.Empty(t, testHarness.loopback.getOpenedArgs())
	require.Empty(t, testHarness.peers.getDialRecord())
}

func TestConnectByCodeUsesTailnetLoopbackForTailnetAddress(t *testing.T) {
	testHarness := newHarness(t)
	direct := testHarness.useDirectLoopback()

	_, err := testHarness.connectByCode("100.88.41.17", desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, "secret-pass1")

	require.NoError(t, err)
	require.Len(t, testHarness.loopback.getOpenedArgs(), 1)
	require.Empty(t, direct.getOpenedArgs())
	message := testHarness.remote.getRequestMessages()[0]

	require.Equal(t, desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE, message.GetAuthMethod())
	require.Empty(t, message.GetCodeProof())
	require.Equal(t, buildExpectedPasswordProof(t, "secret-pass1", ""), message.GetPasswordProof())
}

func TestConnectByCodeFallsBackToHostnameIdentityWhenNotLoggedIn(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.peers.statusErr = errors.New("尚未登录")

	_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode)

	require.NoError(t, err)

	message := testHarness.remote.getRequestMessages()[0]

	require.Contains(t, message.GetClientId(), "desklink-")
	require.NotEmpty(t, message.GetClientName())
}

func TestConnectByCodeRejectsInvalidArguments(t *testing.T) {
	testCases := []struct {
		name       string
		address    string
		method     desklinkv1.AuthMethod
		credential string
	}{
		{"地址不是 IP", "office-pc", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode},
		{"凭据为空", testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			testHarness := newHarness(t)

			_, err := testHarness.connectByCode(testCase.address, testCase.method, testCase.credential)

			require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			require.Equal(t, 0, testHarness.recorder.count("remote-request"))
			require.Equal(t, 0, testHarness.recorder.count("remote-challenge"))
		})
	}
}

func TestConnectByCodeMapsRemoteFailures(t *testing.T) {
	testCases := []struct {
		name         string
		remoteError  error
		expectedCode connect.Code
		reason       desklinkv1.ConnectFailureReason
		message      string
	}{
		{
			name:         "码错误保留被控端文案",
			remoteError:  connect.NewError(connect.CodeUnauthenticated, errors.New("验证码错误，还可以再试 4 次")),
			expectedCode: connect.CodeUnauthenticated,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED,
			message:      "验证码错误，还可以再试 4 次",
		},
		{
			name:         "来源被锁定",
			remoteError:  connect.NewError(connect.CodeResourceExhausted, errors.New("尝试次数过多，请 5 分钟后再试")),
			expectedCode: connect.CodeResourceExhausted,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED,
			message:      "尝试次数过多，请 5 分钟后再试",
		},
		{
			name:         "本机拒绝",
			remoteError:  connect.NewError(connect.CodePermissionDenied, errors.New("对方拒绝了连接请求")),
			expectedCode: connect.CodePermissionDenied,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED,
			message:      "对方拒绝了连接请求",
		},
		{
			name:         "确认超时",
			remoteError:  connect.NewError(connect.CodeDeadlineExceeded, errors.New("对方没有响应，请让对方点击'允许'")),
			expectedCode: connect.CodeDeadlineExceeded,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED,
			message:      "对方没有响应，请让对方点击'允许'",
		},
		{
			name:         "未开启被控开关",
			remoteError:  connect.NewError(connect.CodeFailedPrecondition, errors.New("disabled")),
			expectedCode: connect.CodeFailedPrecondition,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED,
		},
		{
			name:         "被控端不可用",
			remoteError:  connect.NewError(connect.CodeUnavailable, errors.New("down")),
			expectedCode: connect.CodeUnavailable,
			reason:       desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			testHarness := newHarness(t)
			testHarness.remote.setRequestFunc(func(_ context.Context) error {
				return testCase.remoteError
			})

			_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode)

			requireFailure(t, err, testCase.expectedCode, testCase.reason)

			if testCase.message != "" {
				var connectError *connect.Error

				require.True(t, errors.As(err, &connectError))
				require.Equal(t, testCase.message, connectError.Message())
			}

			require.Equal(t, 0, testHarness.recorder.count("loopback-open"))
		})
	}
}

func TestConnectByCodePairsAndEndsOnDirectLoopback(t *testing.T) {
	testHarness := newHarness(t)
	direct := testHarness.useDirectLoopback()

	response, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode)

	require.NoError(t, err)
	require.NoError(t, testHarness.pairDevice(testLanAddress))
	require.Equal(t, response.GetPairingPin(), testHarness.remote.getPairingMessages()[0].GetPin())
	require.NoError(t, testHarness.endConnection(testLanAddress))
	require.Equal(t, []string{testLanAddress}, direct.getClosedDevices())
	require.Empty(t, testHarness.loopback.getClosedDevices())
	require.Equal(t, []string{"session-1"}, testHarness.remote.getEndSessionIDs())
}

func TestConnectByCodeEndsRemoteSessionWhenLoopbackFails(t *testing.T) {
	testHarness := newHarness(t)
	direct := testHarness.useDirectLoopback()
	direct.openError = errors.New("端口耗尽")

	_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode)

	require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	require.Equal(t, []string{"session-1"}, testHarness.remote.getEndSessionIDs())
}

func TestIsTailnetAddress(t *testing.T) {
	testCases := map[string]bool{
		"100.64.0.2:47980":             true,
		"100.127.255.254:47980":        true,
		"[fd7a:115c:a1e0::1]:47980":    true,
		"192.168.1.41:47980":           false,
		"8.8.8.8:47980":                false,
		"100.128.0.1:47980":            false,
		"[2001:db8::1]:47980":          false,
		"home-pc.tailnet.ts.net:47980": true,
		"no-port":                      true,
	}

	for address, expected := range testCases {
		require.Equal(t, expected, isTailnetAddress(address), address)
	}
}

func TestNewServiceDefaultsDirectLoopbackToLoopback(t *testing.T) {
	loopback := &fakeLoopback{recorder: &eventRecorder{}}
	service, err := NewService(Options{Peers: newFakePeers(), Loopback: loopback})

	require.NoError(t, err)
	require.Same(t, loopback, service.directLoopback)
}

func TestConnectByCodeRequiresPairingAgainAfterPreviousSession(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useDirectLoopback()

	first, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode)

	require.NoError(t, err)
	require.False(t, first.GetIsPaired())
	require.NoError(t, testHarness.pairDevice(testLanAddress))

	_, err = testHarness.service.EndConnection(context.Background(), connect.NewRequest(&desklinkv1.EndConnectionRequest{DeviceId: testLanAddress}))

	require.NoError(t, err)

	second, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testOtherCode)

	require.NoError(t, err)
	require.False(t, second.GetIsPaired(), "被控端在验证码会话结束后取消配对，再次直连必须重新配对")
	require.Regexp(t, fourDigitPattern, second.GetPairingPin())
	require.NoError(t, testHarness.pairDevice(testLanAddress))
	require.Equal(t, 2, testHarness.recorder.count("remote-pair"))
}

func TestConnectByCodeForwardsDisplayAndQuality(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useDirectLoopback()

	_, err := testHarness.service.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{
		DeviceId:      testLanAddress,
		PeerAddress:   testLanAddress,
		Credential:    testCode,
		DisplayId:     " display-2 ",
		QualityPreset: desklinkv1.QualityPreset_QUALITY_PRESET_SMOOTH,
	}))

	require.NoError(t, err)

	messages := testHarness.remote.getRequestMessages()

	require.Len(t, messages, 1)
	require.Equal(t, "display-2", messages[0].GetDisplayId())
	require.Equal(t, desklinkv1.QualityPreset_QUALITY_PRESET_SMOOTH, messages[0].GetQualityPreset())
}

func TestConnectByCodeKeepsDisplayEmptyWhenNotSelected(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useDirectLoopback()

	_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode)

	require.NoError(t, err)
	require.Empty(t, testHarness.remote.getRequestMessages()[0].GetDisplayId())
}

func TestConnectByCodeWaitsForConfirmWindowPlusDisplaySwitch(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useDirectLoopback()

	originalConfirmTimeout := codeConfirmTimeout
	codeConfirmTimeout = 100 * time.Millisecond
	testHarness.service.displaySwitchTimeout = 5 * time.Second

	t.Cleanup(func() {
		codeConfirmTimeout = originalConfirmTimeout
	})

	testHarness.remote.setRequestFunc(func(ctx context.Context) error {
		time.Sleep(400 * time.Millisecond)

		return ctx.Err()
	})

	response, err := testHarness.service.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{
		DeviceId:    testLanAddress,
		PeerAddress: testLanAddress,
		Credential:  testCode,
		DisplayId:   "display-2",
	}))

	require.NoError(t, err)
	require.Equal(t, "session-1", response.Msg.GetSessionId())
}

func TestConnectByCodeTimesOutAfterConfirmWindowPlusDisplaySwitch(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useDirectLoopback()

	originalConfirmTimeout := codeConfirmTimeout
	codeConfirmTimeout = 100 * time.Millisecond
	testHarness.service.displaySwitchTimeout = 200 * time.Millisecond

	t.Cleanup(func() {
		codeConfirmTimeout = originalConfirmTimeout
	})

	testHarness.remote.setRequestFunc(func(ctx context.Context) error {
		<-ctx.Done()

		return ctx.Err()
	})

	_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode)

	require.Error(t, err)
	require.Equal(t, 0, testHarness.recorder.count("loopback-open"))
}

func TestConnectByCodeDefaultTimeoutCoversConfirmAndDisplaySwitch(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useDirectLoopback()

	const remoteConfirmWindow = 30 * time.Second

	var remainingTimeout time.Duration

	testHarness.remote.setRequestFunc(func(ctx context.Context) error {
		deadline, hasDeadline := ctx.Deadline()

		require.True(t, hasDeadline)

		remainingTimeout = time.Until(deadline)

		return nil
	})

	_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode)

	require.NoError(t, err)
	require.GreaterOrEqual(t, remainingTimeout, remoteConfirmWindow+testHarness.service.displaySwitchTimeout-5*time.Second)
}

func TestConnectByCodePassesThroughInvalidArgumentWhenDisplayRejected(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useDirectLoopback()
	testHarness.remote.setRequestFunc(func(_ context.Context) error {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("显示器不存在"))
	})

	_, err := testHarness.service.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{
		DeviceId:    testLanAddress,
		PeerAddress: testLanAddress,
		Credential:  testCode,
		DisplayId:   "display-9",
	}))

	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	require.Equal(t, 0, testHarness.recorder.count("loopback-open"))
}

func TestConnectByCodeRecordsLANControlRecordWithoutCredential(t *testing.T) {
	const credential = testOtherCode

	testHarness := newHarness(t)
	testHarness.useDirectLoopback()

	_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, credential)
	require.NoError(t, err)

	recorded := testHarness.listRecords()

	require.Len(t, recorded, 1)
	require.Equal(t, desklinkv1.ConnectionDirection_CONNECTION_DIRECTION_CONTROL, recorded[0].Direction)
	require.Equal(t, testLanAddress, recorded[0].PeerName)
	require.Equal(t, desklinkv1.ConnectionMethod_CONNECTION_METHOD_TEMPORARY_CODE, recorded[0].Method)
	require.Equal(t, desklinkv1.ConnectionLink_CONNECTION_LINK_LAN, recorded[0].Link)
	require.True(t, recorded[0].IsInProgress)

	content, err := json.Marshal(recorded)
	require.NoError(t, err)
	require.NotContains(t, string(content), credential)

	testHarness.clock.advance(time.Minute)
	require.NoError(t, testHarness.endConnection(testLanAddress))

	finished := testHarness.listRecords()

	require.Equal(t, int64(60000), finished[0].DurationMs)
	require.Equal(t, desklinkv1.ConnectionEndReason_CONNECTION_END_REASON_CONTROLLER_ENDED, finished[0].EndReason)
}

func TestConnectByCodeFailureRecordsMappedResult(t *testing.T) {
	testCases := []struct {
		name       string
		code       connect.Code
		wantResult desklinkv1.ConnectionResult
	}{
		{"密码错误", connect.CodeUnauthenticated, desklinkv1.ConnectionResult_CONNECTION_RESULT_WRONG_PASSWORD},
		{"被锁定", connect.CodeResourceExhausted, desklinkv1.ConnectionResult_CONNECTION_RESULT_LOCKED},
		{"本机拒绝", connect.CodePermissionDenied, desklinkv1.ConnectionResult_CONNECTION_RESULT_REJECTED},
		{"确认超时", connect.CodeDeadlineExceeded, desklinkv1.ConnectionResult_CONNECTION_RESULT_TIMEOUT},
		{"被控开关关闭", connect.CodeFailedPrecondition, desklinkv1.ConnectionResult_CONNECTION_RESULT_PEER_UNAVAILABLE},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			testHarness := newHarness(t)
			testHarness.useDirectLoopback()
			testHarness.remote.setRequestFunc(func(_ context.Context) error {
				return connect.NewError(testCase.code, errors.New("refused"))
			})

			_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD, "secret-pass1")
			require.Error(t, err)

			recorded := testHarness.listRecords()

			require.Len(t, recorded, 1)
			require.Equal(t, testCase.wantResult, recorded[0].Result)
			require.Equal(t, desklinkv1.ConnectionMethod_CONNECTION_METHOD_FIXED_PASSWORD, recorded[0].Method)
			require.False(t, recorded[0].IsInProgress)
		})
	}
}

func TestConnectByCodeInvalidArgumentsAreNotRecorded(t *testing.T) {
	testHarness := newHarness(t)

	_, err := testHarness.connectByCode(testLanAddress, desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, "")
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	_, err = testHarness.connectByCode("not-an-ip", desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE, testCode)
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	require.Empty(t, testHarness.listRecords())
}
