// 连接码校验返回的错误类型，消息文案直接展示给控制端用户
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package connectcode

import (
	"errors"
	"fmt"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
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

// newRejectedError 创建码错误，附带剩余可尝试次数。
func newRejectedError(remainingAttempts int) error {
	return &credentialError{
		kind:    remoteapi.ErrCredentialRejected,
		message: fmt.Sprintf("连接码或密码不正确，还可以再试 %d 次", remainingAttempts),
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
		message: "对方已暂停连接码连接，请让对方在电脑上恢复后再试",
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
