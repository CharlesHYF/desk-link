// 非 macOS 平台的原生退出状态
// 创建日期：2026-12-09
// 修改日期：2026-12-09

//go:build !darwin

package main

type nativeQuitGate struct {
	nativeQuitState
}
