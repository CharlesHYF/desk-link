//go:build darwin

// macOS 登录项注册器，写入当前用户 Library/LaunchAgents 下的 plist
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package presence

import (
	"fmt"
	"os"
)

// NewLoginItemRegistrar 创建以当前用户主目录为根的 LaunchAgent 注册器。
func NewLoginItemRegistrar() (LoginItemRegistrar, error) {
	homeDir, err := os.UserHomeDir()

	if err != nil {
		return nil, fmt.Errorf("获取用户主目录失败: %w", err)
	}

	return LaunchAgentRegistrar{HomeDir: homeDir}, nil
}
