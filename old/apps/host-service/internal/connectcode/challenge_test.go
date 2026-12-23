// 挑战-响应核验的正确、错误、重放、篡改盐、过期、来源不符、通道绑定与质询数量上限测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connectcode

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// newCodeRequest 用 challenge 与验证码组装核验请求，channelBinding 为计算校验值时使用的通道标识。
func newCodeRequest(challenge remoteapi.AuthChallenge, code string, channelBinding string) remoteapi.CredentialRequest {
	codeProof, _ := buildTestProof(challenge, methodCode, code, channelBinding)

	return remoteapi.CredentialRequest{
		ChallengeID: challenge.ChallengeID,
		ClientID:    testClientID,
		CodeProof:   codeProof,
		RemoteAddr:  sourceAddress,
	}
}

// newConfirmFreeManager 创建关闭本机确认的管理器。
func newConfirmFreeManager(t *testing.T) (*Manager, *fakeClock) {
	t.Helper()

	manager, clock := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))

	return manager, clock
}

func TestChallengeWithCorrectCodeMatchesTemporaryCode(t *testing.T) {
	manager, _ := newConfirmFreeManager(t)
	challenge, err := manager.CreateChallenge(sourceAddress, testClientID)
	require.NoError(t, err)

	assert.Equal(t, manager.GetDeviceCode(), challenge.HostDeviceCode)
	assert.Len(t, challenge.Nonce, challengeNonceBytes)
	assert.Len(t, challenge.Salt, challengeSaltBytes)
	assert.Nil(t, challenge.PasswordKDF, "仅临时验证码时不下发固定密码参数")

	method, err := manager.VerifyCredential(context.Background(), newCodeRequest(challenge, manager.GetInfo().TemporaryCode, ""), nil)

	require.NoError(t, err)
	assert.Equal(t, methodCode, method)
}

func TestChallengeWithWrongCodeIsRejected(t *testing.T) {
	manager, _ := newConfirmFreeManager(t)
	challenge, err := manager.CreateChallenge(sourceAddress, testClientID)
	require.NoError(t, err)

	_, err = manager.VerifyCredential(context.Background(), newCodeRequest(challenge, wrongCode, ""), nil)

	require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
	assert.Equal(t, "验证码错误，还可以再试 4 次", err.Error())
}

func TestReplayedChallengeIsRejectedWithoutCounting(t *testing.T) {
	manager, _ := newConfirmFreeManager(t)
	challenge, err := manager.CreateChallenge(sourceAddress, testClientID)
	require.NoError(t, err)
	request := newCodeRequest(challenge, manager.GetInfo().TemporaryCode, "")

	_, err = manager.VerifyCredential(context.Background(), request, nil)
	require.NoError(t, err)

	for range maxConsecutiveFailures + 1 {
		_, err = manager.VerifyCredential(context.Background(), request, nil)
		require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
		assert.Equal(t, "验证已失效，请重新连接", err.Error())
	}

	err = verifyWith(manager, context.Background(), methodCode, wrongCode, sourceAddress, nil)
	assert.Contains(t, err.Error(), "还可以再试 4 次")
}

func TestTamperedSaltProducesRejectedProof(t *testing.T) {
	manager, _ := newConfirmFreeManager(t)
	challenge, err := manager.CreateChallenge(sourceAddress, testClientID)
	require.NoError(t, err)

	tampered := challenge
	tampered.Salt = append([]byte{}, challenge.Salt...)
	tampered.Salt[0] ^= 0xFF

	_, err = manager.VerifyCredential(context.Background(), newCodeRequest(tampered, manager.GetInfo().TemporaryCode, ""), nil)

	require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
	assert.Contains(t, err.Error(), "验证码错误")
}

func TestTamperedNonceOrDeviceCodeProducesRejectedProof(t *testing.T) {
	manager, _ := newConfirmFreeManager(t)

	for _, mutate := range []func(challenge *remoteapi.AuthChallenge){
		func(challenge *remoteapi.AuthChallenge) {
			challenge.Nonce = append([]byte{0}, challenge.Nonce[1:]...)
		},
		func(challenge *remoteapi.AuthChallenge) {
			challenge.HostDeviceCode = "100000000"
		},
	} {
		challenge, err := manager.CreateChallenge(sourceAddress, testClientID)
		require.NoError(t, err)

		tampered := challenge
		mutate(&tampered)

		_, err = manager.VerifyCredential(context.Background(), newCodeRequest(tampered, manager.GetInfo().TemporaryCode, ""), nil)
		require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
	}
}

func TestChannelBindingMismatchIsRejected(t *testing.T) {
	manager, _ := newConfirmFreeManager(t)
	challenge, err := manager.CreateChallenge(sourceAddress, testClientID)
	require.NoError(t, err)
	request := newCodeRequest(challenge, manager.GetInfo().TemporaryCode, "ATTACKER-CERT")
	request.ChannelBinding = "HOST-CERT"

	_, err = manager.VerifyCredential(context.Background(), request, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)

	matched, err := manager.CreateChallenge(sourceAddress, testClientID)
	require.NoError(t, err)
	request = newCodeRequest(matched, manager.GetInfo().TemporaryCode, "HOST-CERT")
	request.ChannelBinding = "HOST-CERT"

	_, err = manager.VerifyCredential(context.Background(), request, nil)
	require.NoError(t, err)
}

func TestExpiredOrForeignChallengeIsInvalid(t *testing.T) {
	manager, clock := newConfirmFreeManager(t)
	code := manager.GetInfo().TemporaryCode

	expired, err := manager.CreateChallenge(sourceAddress, testClientID)
	require.NoError(t, err)
	clock.Advance(challengeLifetime)
	_, err = manager.VerifyCredential(context.Background(), newCodeRequest(expired, code, ""), nil)
	assert.Equal(t, "验证已失效，请重新连接", err.Error())

	otherSource, err := manager.CreateChallenge("192.168.1.99:1", testClientID)
	require.NoError(t, err)
	_, err = manager.VerifyCredential(context.Background(), newCodeRequest(otherSource, code, ""), nil)
	assert.Equal(t, "验证已失效，请重新连接", err.Error())

	otherClient, err := manager.CreateChallenge(sourceAddress, "client-2")
	require.NoError(t, err)
	_, err = manager.VerifyCredential(context.Background(), newCodeRequest(otherClient, code, ""), nil)
	assert.Equal(t, "验证已失效，请重新连接", err.Error())

	_, err = manager.VerifyCredential(context.Background(), remoteapi.CredentialRequest{ChallengeID: "missing", ClientID: testClientID, RemoteAddr: sourceAddress}, nil)
	assert.Equal(t, "验证已失效，请重新连接", err.Error())
}

func TestOutstandingChallengesAreLimitedPerSourceAndInTotal(t *testing.T) {
	manager, clock := newConfirmFreeManager(t)

	for range maxChallengesPerSource {
		_, err := manager.CreateChallenge(sourceAddress, testClientID)
		require.NoError(t, err)
	}

	_, err := manager.CreateChallenge(sourceAddress, testClientID)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)
	assert.Equal(t, "对方正忙，请稍后再试", err.Error())

	for index := 0; len(manager.challenges) < maxChallengesTotal; index++ {
		_, err := manager.CreateChallenge(fmt.Sprintf("10.9.%d.%d:1", index/200, index%200), testClientID)
		require.NoError(t, err)
	}

	_, err = manager.CreateChallenge("10.8.0.1:1", testClientID)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)

	clock.Advance(challengeLifetime + time.Second)
	_, err = manager.CreateChallenge(sourceAddress, testClientID)
	require.NoError(t, err, "过期的质询不再占用名额")
}

func TestVerificationModesAcceptOnlyAllowedCredentials(t *testing.T) {
	manager, _ := newConfirmFreeManager(t)
	require.NoError(t, manager.SetFixedPassword(validPassword))
	code := manager.GetInfo().TemporaryCode

	cases := []struct {
		mode            desklinkv1.VerificationMode
		isCodeAccepted  bool
		isPasswordOK    bool
		rejectedMessage string
	}{
		{desklinkv1.VerificationMode_VERIFICATION_MODE_TEMPORARY_CODE, true, false, "验证码错误"},
		{desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD, false, true, "固定密码错误"},
		{desklinkv1.VerificationMode_VERIFICATION_MODE_ANY, true, true, "验证码或固定密码错误"},
	}

	for _, testCase := range cases {
		require.NoError(t, manager.SetVerificationMode(testCase.mode))
		source := fmt.Sprintf("10.3.0.%d:1", testCase.mode)

		challenge, err := manager.CreateChallenge(source, testClientID)
		require.NoError(t, err)
		assert.Equal(t, testCase.mode, challenge.Mode)
		assert.Equal(t, testCase.isPasswordOK, challenge.PasswordKDF != nil, "只有允许固定密码时下发哈希参数")

		codeErr := verifyWith(manager, context.Background(), methodCode, code, source, nil)
		passwordErr := verifyWith(manager, context.Background(), methodPassword, validPassword, source, nil)

		if testCase.isCodeAccepted {
			require.NoError(t, codeErr, testCase.mode.String())
		} else {
			require.ErrorIs(t, codeErr, remoteapi.ErrCredentialRejected)
			assert.Contains(t, codeErr.Error(), testCase.rejectedMessage)
		}

		if testCase.isPasswordOK {
			require.NoError(t, passwordErr, testCase.mode.String())
		} else {
			require.ErrorIs(t, passwordErr, remoteapi.ErrCredentialRejected)
			assert.Contains(t, passwordErr.Error(), testCase.rejectedMessage)
		}
	}
}

func TestAnyModeReturnsMatchedMethod(t *testing.T) {
	manager, _ := newConfirmFreeManager(t)
	require.NoError(t, manager.SetFixedPassword(validPassword))
	require.NoError(t, manager.SetVerificationMode(modeAny))

	challenge, err := manager.CreateChallenge(sourceAddress, testClientID)
	require.NoError(t, err)
	_, passwordProof := buildTestProof(challenge, methodPassword, validPassword, "")
	codeProof, _ := buildTestProof(challenge, methodCode, wrongCode, "")

	method, err := manager.VerifyCredential(context.Background(), remoteapi.CredentialRequest{
		ChallengeID:   challenge.ChallengeID,
		ClientID:      testClientID,
		CodeProof:     codeProof,
		PasswordProof: passwordProof,
		RemoteAddr:    sourceAddress,
	}, nil)

	require.NoError(t, err)
	assert.Equal(t, methodPassword, method)
}

func TestSuspendedManagerRefusesChallenges(t *testing.T) {
	manager, _ := newConfirmFreeManager(t)

	for host := range 5 {
		for range 4 {
			_ = verifyWith(manager, context.Background(), methodCode, wrongCode, fmt.Sprintf("10.4.0.%d:1", host), nil)
		}
	}

	require.True(t, manager.GetInfo().IsSuspended)

	_, err := manager.CreateChallenge("10.4.1.1:1", testClientID)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)
	assert.Equal(t, "对方已暂停验证码连接，请让对方在电脑上恢复后再试", err.Error())
}
