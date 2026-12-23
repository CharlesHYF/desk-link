// 按设备 ID 连接的单元测试，覆盖设备 ID 校验、解析失败区分、版本不兼容、设备 ID 核对与校验值计算
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connection

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// testLanPeer 是按设备 ID 在局域网找到的被控端地址。
var testLanPeer = netip.MustParseAddr("192.168.1.52")

// buildTestTranscript 返回假被控端质询对应的 transcript。
func buildTestTranscript(channelBinding string) authproof.Transcript {
	return authproof.Transcript{
		ChallengeID:    testChallengeID,
		Nonce:          testChallengeNonce,
		HostDeviceCode: testHostDeviceCode,
		ClientID:       testLocalID,
		ChannelBinding: channelBinding,
	}
}

// buildExpectedCodeProof 按假被控端质询计算验证码校验值。
func buildExpectedCodeProof(code string, channelBinding string) []byte {
	normalized, _ := authproof.NormalizeCode(code)

	return authproof.ComputeCodeProof(authproof.DigestCode(normalized), testChallengeSalt, buildTestTranscript(channelBinding))
}

// buildExpectedPasswordProof 按假被控端质询计算固定密码校验值。
func buildExpectedPasswordProof(t *testing.T, password string, channelBinding string) []byte {
	t.Helper()

	passwordHash, err := authproof.DerivePasswordHash(password, authproof.KDFParams{
		Salt:        testPasswordKDF.GetSalt(),
		MemoryKiB:   testPasswordKDF.GetMemoryKib(),
		Iterations:  testPasswordKDF.GetIterations(),
		Parallelism: uint8(testPasswordKDF.GetParallelism()),
		KeyLength:   testPasswordKDF.GetKeyLength(),
	})
	require.NoError(t, err)

	return authproof.ComputePasswordProof(passwordHash, testChallengeSalt, buildTestTranscript(channelBinding))
}

// connectByDeviceCode 按设备 ID 调用 ConnectDevice。
func (testHarness *harness) connectByDeviceCode(deviceCode string, credential string) (*desklinkv1.ConnectDeviceResponse, error) {
	response, err := testHarness.service.ConnectDevice(context.Background(), connect.NewRequest(&desklinkv1.ConnectDeviceRequest{
		DeviceId:       deviceCode,
		PeerDeviceCode: deviceCode,
		Credential:     credential,
	}))

	if err != nil {
		return nil, err
	}

	return response.Msg, nil
}

// useResolvedLanPeer 让假解析器把测试设备 ID 解析到局域网地址并启用直连回环转发。
func (testHarness *harness) useResolvedLanPeer() *fakeLoopback {
	testHarness.resolver.setDevice(testHostDeviceCode, ResolvedDevice{
		Address:                testLanPeer,
		IsRemoteControlAllowed: true,
		IsReachable:            true,
	})

	return testHarness.useDirectLoopback()
}

func TestConnectByDeviceCodeAcceptsSpacesAndUsesDeviceCodeAsRecordKey(t *testing.T) {
	testHarness := newHarness(t)
	direct := testHarness.useResolvedLanPeer()

	response, err := testHarness.connectByDeviceCode("541 995 352", testCode)

	require.NoError(t, err)
	require.Equal(t, testHostDeviceCode, response.GetDeviceName())
	require.Equal(t, []netip.Addr{testLanPeer}, direct.getOpenedArgs())
	require.Equal(t, []string{testHostDeviceCode}, testHarness.resolver.calls)

	message := testHarness.remote.getRequestMessages()[0]

	require.Equal(t, desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE, message.GetAuthMethod())
	require.Equal(t, buildExpectedCodeProof(testCode, ""), message.GetCodeProof())
	require.Empty(t, message.GetCredential())
	require.Contains(t, testHarness.readState(t), `"last_address":"192.168.1.52"`)
	require.NoError(t, testHarness.endConnection(testHostDeviceCode))
	require.Equal(t, []string{testHostDeviceCode}, direct.getClosedDevices())

	recorded := testHarness.listRecords()

	require.Equal(t, "541 995 352", recorded[0].PeerName)
	require.Equal(t, desklinkv1.ConnectionMethod_CONNECTION_METHOD_TEMPORARY_CODE, recorded[0].Method)
	require.Equal(t, desklinkv1.ConnectionLink_CONNECTION_LINK_LAN, recorded[0].Link)
}

func TestConnectByDeviceCodeRejectsInvalidDeviceCodeLocally(t *testing.T) {
	for _, deviceCode := range []string{"54199535", "041995352", "54199535a", "5419953521"} {
		testHarness := newHarness(t)

		_, err := testHarness.connectByDeviceCode(deviceCode, testCode)

		require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), deviceCode)
		require.Empty(t, testHarness.resolver.calls)
		require.Empty(t, testHarness.listRecords())
	}
}

func TestConnectByDeviceCodeDistinguishesNotFoundFromOffline(t *testing.T) {
	testHarness := newHarness(t)

	_, err := testHarness.connectByDeviceCode(testHostDeviceCode, testCode)
	requireFailure(t, err, connect.CodeNotFound, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_DEVICE_NOT_FOUND)

	testHarness.useResolvedLanPeer()
	_, err = testHarness.connectByDeviceCode(testHostDeviceCode, testCode)
	require.NoError(t, err)
	require.NoError(t, testHarness.endConnection(testHostDeviceCode))

	testHarness.resolver.mutex.Lock()
	delete(testHarness.resolver.devices, testHostDeviceCode)
	testHarness.resolver.mutex.Unlock()

	_, err = testHarness.connectByDeviceCode(testHostDeviceCode, testCode)
	requireFailure(t, err, connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE)
}

func TestConnectByDeviceCodeReportsDisabledAndUnreachablePeer(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.resolver.setDevice(testHostDeviceCode, ResolvedDevice{Address: testLanPeer, IsReachable: true})

	_, err := testHarness.connectByDeviceCode(testHostDeviceCode, testCode)
	requireFailure(t, err, connect.CodeFailedPrecondition, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_REMOTE_CONTROL_DISABLED)

	testHarness.resolver.setDevice(testHostDeviceCode, ResolvedDevice{Address: testLanPeer, IsRemoteControlAllowed: true})

	_, err = testHarness.connectByDeviceCode(testHostDeviceCode, testCode)
	requireFailure(t, err, connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE)
	require.Equal(t, 0, testHarness.recorder.count("remote-challenge"))
}

func TestConnectByDeviceCodeRejectsMismatchedHostDeviceCode(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useResolvedLanPeer()
	testHarness.remote.hostDeviceCode = "100000000"

	_, err := testHarness.connectByDeviceCode(testHostDeviceCode, testCode)

	requireFailure(t, err, connect.CodeNotFound, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_DEVICE_NOT_FOUND)
	require.Equal(t, 0, testHarness.recorder.count("remote-request"), "设备 ID 不一致时不发出校验值")
}

func TestConnectByDeviceCodeReportsIncompatibleVersion(t *testing.T) {
	testCases := []struct {
		name   string
		mutate func(remote *fakeRemote)
	}{
		{"对方没有质询接口", func(remote *fakeRemote) {
			remote.setChallengeError(connect.NewError(connect.CodeUnimplemented, errors.New("not found")))
		}},
		{"对方拒绝协议版本", func(remote *fakeRemote) {
			remote.setChallengeError(connect.NewError(connect.CodeInvalidArgument, errors.New("版本不兼容")))
		}},
		{"对方协议版本不同", func(remote *fakeRemote) {
			remote.protocolVersion = 3
		}},
		{"固定密码参数超出范围", func(remote *fakeRemote) {
			remote.verificationMode = desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD
			remote.isKDFOverridden = true
			remote.passwordKDF = &desklinkv1.PasswordKdfParams{Salt: []byte("password-salt-16"), MemoryKib: 8, Iterations: 1, Parallelism: 1, KeyLength: 32}
		}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			testHarness := newHarness(t)
			testHarness.useResolvedLanPeer()
			testCase.mutate(testHarness.remote)

			_, err := testHarness.connectByDeviceCode(testHostDeviceCode, "secret-pass1")

			requireFailure(t, err, connect.CodeFailedPrecondition, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_INCOMPATIBLE_VERSION)
			require.Equal(t, 0, testHarness.recorder.count("remote-request"))
		})
	}
}

func TestConnectByDeviceCodeChecksCodeFormatInTemporaryCodeMode(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useResolvedLanPeer()

	_, err := testHarness.connectByDeviceCode(testHostDeviceCode, "secret-pass1")

	requireFailure(t, err, connect.CodeUnauthenticated, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED)

	var connectError *connect.Error

	require.True(t, errors.As(err, &connectError))
	require.Equal(t, "验证码是 8 位字母和数字，请核对后重新输入", connectError.Message())
	require.Equal(t, 0, testHarness.recorder.count("remote-request"))
}

func TestConnectByDeviceCodeSendsBothProofsInAnyMode(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useResolvedLanPeer()
	testHarness.remote.setVerificationMode(desklinkv1.VerificationMode_VERIFICATION_MODE_ANY)

	_, err := testHarness.connectByDeviceCode(testHostDeviceCode, "pc4w kyft")
	require.NoError(t, err)

	message := testHarness.remote.getRequestMessages()[0]

	require.Equal(t, buildExpectedCodeProof(testCode, ""), message.GetCodeProof())
	require.Equal(t, buildExpectedPasswordProof(t, "pc4w kyft", ""), message.GetPasswordProof())
}

func TestConnectByDeviceCodeKeepsCredentialRejectionMessage(t *testing.T) {
	testHarness := newHarness(t)
	testHarness.useResolvedLanPeer()
	testHarness.remote.setRequestFunc(func(_ context.Context) error {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("验证码已过期，请向对方索取新的验证码"))
	})

	_, err := testHarness.connectByDeviceCode(testHostDeviceCode, testCode)

	requireFailure(t, err, connect.CodeUnauthenticated, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_CREDENTIAL_REJECTED)

	var connectError *connect.Error

	require.True(t, errors.As(err, &connectError))
	require.Equal(t, "验证码已过期，请向对方索取新的验证码", connectError.Message())
}

func TestChannelBindingUsesFingerprintOnlyForLANPeer(t *testing.T) {
	require.Equal(t, "", getChannelBinding(true, "AB"))
	require.Equal(t, "AB", getChannelBinding(false, "AB"))
}
