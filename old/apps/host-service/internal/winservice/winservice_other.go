//go:build !windows

// 非 Windows 平台没有服务控制管理器，直接以前台方式执行运行函数
// 创建日期：2026-12-04
// 修改日期：2026-12-04

// Package winservice 让 desk-link 既能被 Windows SCM 作为服务启动，也能在前台直接运行。
package winservice

import "context"

// Run 在非 Windows 平台直接执行 run，name 仅为与 Windows 实现保持一致的签名。
func Run(name string, run func(ctx context.Context) error) error {
	return run(context.Background())
}
