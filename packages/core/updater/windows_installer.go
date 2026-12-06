// Windows 更新安装：以静默覆盖模式运行下载好的新安装器
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"context"
	"fmt"
)

// SilentArgument 是安装器静默覆盖模式的命令行参数，与 desklink-setup 的约定一致。
const SilentArgument = "--silent"

// Installer 用下载好的安装包替换当前安装的 DeskLink。
type Installer interface {
	Install(ctx context.Context, packagePath string, release Release) error
}

// WindowsInstaller 运行新安装器并等待其退出，安装器自行申请一次 UAC。
type WindowsInstaller struct {
	Runner CommandRunner
}

// Install 以 --silent 运行安装器，退出码非 0（含用户拒绝 UAC）按失败处理。
func (installer *WindowsInstaller) Install(ctx context.Context, packagePath string, _ Release) error {
	if _, err := installer.Runner.Run(ctx, packagePath, SilentArgument); err != nil {
		return fmt.Errorf("运行安装器失败: %w", err)
	}

	return nil
}
