// 描述有效的 macOS 主控台运行用户
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

import "errors"

const minimumConsoleUID = 500

var ErrNoConsoleUser = errors.New("没有可用的 macOS 主控台用户会话")

// ConsoleUser 是经管理员部署登记的 Sunshine 运行用户。
type ConsoleUser struct {
	UID uint32 `json:"uid"`
	GID uint32 `json:"gid"`
}

func (user ConsoleUser) IsValid() bool {
	return user.UID >= minimumConsoleUID && user.GID != 0
}
