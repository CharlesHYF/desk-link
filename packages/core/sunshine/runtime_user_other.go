//go:build !darwin

// 返回非 macOS 系统的 Sunshine 用户会话凭据限制
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package sunshine

import (
	"os/exec"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

func configureRuntimeCredentials(_ *exec.Cmd, _ macdeploy.ConsoleUser) error {
	return macdeploy.ErrNoConsoleUser
}
