// 验证码与固定密码校验返回的错误类型，消息文案直接展示给控制端用户
// 创建日期：2026-12-07
// 修改日期：2026-12-12

package connectcode

import (
	"errors"
	"fmt"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// credentialError 携带展示文案，并通过 Is 匹配 remoteapi 中对应的错误类别。
type credentialError struct {
	kind    error
	message string
}

func (credentialErr *credentialError) Error() string {
	return credentialErr.message
}

func (credentialErr *credentialError) Is(target error) bool {
	return target == credentialErr.kind
}

// newRejectedError 按验证方式创建凭据错误，附带剩余可尝试次数。
func newRejectedError(mode desklinkv1.VerificationMode, remainingAttempts int) error {
	subject := "验证码"

	switch mode {
	case desklinkv1.VerificationMode_VERIFICATION_MODE_FIXED_PASSWORD:
		subject = "固定密码"
	case desklinkv1.VerificationMode_VERIFICATION_MODE_ANY:
		subject = "验证码或固定密码"
	}

	return &credentialError{
		kind:    remoteapi.ErrCredentialRejected,
		message: fmt.Sprintf("%s错误，还可以再试 %d 次", subject, remainingAttempts),
	}
}

// newExpiredError 创建验证码已过期的错误，控制端提交的是刚被刷新掉的旧验证码。
func newExpiredError() error {
	return &credentialError{
		kind:    remoteapi.ErrCredentialRejected,
		message: "验证码已过期，请向对方索取新的验证码",
	}
}

// newChallengeInvalidError 创建质询不存在、已过期、已使用或来源不符的错误。
func newChallengeInvalidError() error {
	return &credentialError{
		kind:    remoteapi.ErrCredentialRejected,
		message: "验证已失效，请重新连接",
	}
}

// newChallengeBusyError 创建未使用的质询过多的错误。
func newChallengeBusyError() error {
	return &credentialError{
		kind:    remoteapi.ErrCredentialLocked,
		message: "对方正忙，请稍后再试",
	}
}

// newLockedError 创建来源被锁定的错误，附带剩余分钟数。
func newLockedError(remainingMinutes int) error {
	return &credentialError{
		kind:    remoteapi.ErrCredentialLocked,
		message: fmt.Sprintf("尝试次数过多，请 %d 分钟后再试", remainingMinutes),
	}
}

// newSuspendedError 创建连接码连接被暂停的错误。
func newSuspendedError() error {
	return &credentialError{
		kind:    remoteapi.ErrCredentialLocked,
		message: "对方已暂停验证码连接，请让对方在电脑上恢复后再试",
	}
}

// newDeniedError 创建对方拒绝的错误。
func newDeniedError(message string) error {
	return &credentialError{
		kind:    remoteapi.ErrConnectDenied,
		message: message,
	}
}

// newTimeoutError 创建对方未响应的错误。
func newTimeoutError() error {
	return &credentialError{
		kind:    remoteapi.ErrConnectTimeout,
		message: "对方没有响应，请让对方点击'允许'",
	}
}

// ErrUnknownRequest 表示响应的确认请求不存在或已结束。
var ErrUnknownRequest = errors.New("连接确认请求不存在或已结束")

// ErrPasswordRequired 表示没有设置固定密码时选择了需要固定密码的验证方式。
var ErrPasswordRequired = errors.New("请先设置固定密码")

// ErrInvalidVerificationMode 表示验证方式取值无效。
var ErrInvalidVerificationMode = errors.New("验证方式无效")
