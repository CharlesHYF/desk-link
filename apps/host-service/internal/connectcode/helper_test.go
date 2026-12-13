// 凭据管理器测试共用的质询获取与校验值计算，按控制端的算法生成校验值
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connectcode

import (
	"context"
	"crypto/rand"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// wrongCode 是格式合法但与当前验证码不同的验证码，随机命中的概率可以忽略。
const wrongCode = "BBBBBBBB"

// testClientID 是测试控制端的设备标识。
const testClientID = "client-1"

// modeAny 是允许临时验证码与固定密码的验证方式。
const modeAny = desklinkv1.VerificationMode_VERIFICATION_MODE_ANY

// buildTestProof 按认证方式计算校验值，固定密码参数缺失时用随机哈希代替，模拟猜测者。
func buildTestProof(challenge remoteapi.AuthChallenge, method desklinkv1.AuthMethod, credential string, channelBinding string) ([]byte, []byte) {
	transcript := authproof.Transcript{
		ChallengeID:    challenge.ChallengeID,
		Nonce:          challenge.Nonce,
		HostDeviceCode: challenge.HostDeviceCode,
		ClientID:       testClientID,
		ChannelBinding: channelBinding,
	}

	if method == methodCode {
		normalized, _ := authproof.NormalizeCode(credential)

		return authproof.ComputeCodeProof(authproof.DigestCode(normalized), challenge.Salt, transcript), nil
	}

	passwordHash := make([]byte, 32)
	_, _ = rand.Read(passwordHash)

	if challenge.PasswordKDF != nil {
		derived, err := authproof.DerivePasswordHash(credential, *challenge.PasswordKDF)

		if err == nil {
			passwordHash = derived
		}
	}

	return nil, authproof.ComputePasswordProof(passwordHash, challenge.Salt, transcript)
}

// verifyWith 获取质询、计算校验值后调用 VerifyCredential，返回获取质询或核验的错误。
func verifyWith(manager *Manager, ctx context.Context, method desklinkv1.AuthMethod, credential string, source string, check func() error) error {
	challenge, err := manager.CreateChallenge(source, testClientID)

	if err != nil {
		return err
	}

	codeProof, passwordProof := buildTestProof(challenge, method, credential, "")
	_, err = manager.VerifyCredential(ctx, remoteapi.CredentialRequest{
		ChallengeID:   challenge.ChallengeID,
		ClientID:      testClientID,
		CodeProof:     codeProof,
		PasswordProof: passwordProof,
		RemoteAddr:    source,
	}, check)

	return err
}

// requestSessionWith 经接口获取质询并按认证方式提交校验值申请会话。
func requestSessionWith(ctx context.Context, client desklinkv1connect.SessionServiceClient, method desklinkv1.AuthMethod, credential string) (*connect.Response[desklinkv1.RequestSessionResponse], error) {
	created, err := client.CreateAuthChallenge(ctx, connect.NewRequest(&desklinkv1.CreateAuthChallengeRequest{
		ClientId:            testClientID,
		AuthProtocolVersion: authproof.ProtocolVersion,
	}))

	if err != nil {
		return nil, err
	}

	challenge := remoteapi.AuthChallenge{
		ChallengeID:    created.Msg.GetChallengeId(),
		Nonce:          created.Msg.GetNonce(),
		Salt:           created.Msg.GetChallengeSalt(),
		HostDeviceCode: created.Msg.GetHostDeviceCode(),
	}

	if kdf := created.Msg.GetPasswordKdf(); kdf != nil {
		challenge.PasswordKDF = &authproof.KDFParams{
			Salt:        kdf.GetSalt(),
			MemoryKiB:   kdf.GetMemoryKib(),
			Iterations:  kdf.GetIterations(),
			Parallelism: uint8(kdf.GetParallelism()),
			KeyLength:   kdf.GetKeyLength(),
		}
	}

	codeProof, passwordProof := buildTestProof(challenge, method, credential, "")

	return client.RequestSession(ctx, connect.NewRequest(&desklinkv1.RequestSessionRequest{
		ClientId:      testClientID,
		ClientName:    "helper-pc",
		AuthMethod:    desklinkv1.AuthMethod_AUTH_METHOD_CHALLENGE_RESPONSE,
		ChallengeId:   challenge.ChallengeID,
		CodeProof:     codeProof,
		PasswordProof: passwordProof,
	}))
}
