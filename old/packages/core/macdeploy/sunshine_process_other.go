//go:build !darwin || !cgo

// 返回当前系统缺少 Sunshine 用户会话过程检查的限制
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

import "syscall"

func listSunshineProcesses(_ sunshineProcessTarget) ([]ProcessIdentity, error) {
	return nil, ErrNoConsoleUser
}

func signalSunshineProcess(_ sunshineProcessTarget, _ ProcessIdentity, _ syscall.Signal) error {
	return ErrNoConsoleUser
}
