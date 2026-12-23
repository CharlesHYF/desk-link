//go:build !darwin || !cgo

// 返回无 macOS 主控台会话的平台限制
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

func GetConsoleUser() (ConsoleUser, error) {
	return ConsoleUser{}, ErrNoConsoleUser
}
