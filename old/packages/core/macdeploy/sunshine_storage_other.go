//go:build !darwin

// 返回非 macOS 系统的 Sunshine 用户会话目录限制
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

import "os"

func PrepareSunshineStorage(_ Layout, _ ConsoleUser) error {
	return ErrNoConsoleUser
}

func OpenSunshineRuntimeState(_ string, _ ConsoleUser) (*os.File, error) {
	return nil, ErrNoConsoleUser
}

func OpenSunshineRuntimeLog(_ string, _ ConsoleUser) (*os.File, error) {
	return nil, ErrNoConsoleUser
}
