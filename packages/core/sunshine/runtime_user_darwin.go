// 以 Sunshine 运行用户的身份初始化管理接口凭据
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package sunshine

import (
	"os/exec"
	"syscall"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

func configureRuntimeCredentials(command *exec.Cmd, user macdeploy.ConsoleUser) error {
	command.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{
			Uid: user.UID,
			Gid: user.GID,
		},
	}

	return nil
}
