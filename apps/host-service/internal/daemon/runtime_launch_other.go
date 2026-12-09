// 非 macOS 平台不执行应用包安装维护
// 创建日期：2026-12-09
// 修改日期：2026-12-09

//go:build !darwin

package daemon

import "context"

func runMacRuntimeMaintenance(context.Context) error {
	return nil
}

func verifyMacRuntimeBundle() error {
	return nil
}

func verifyMacRuntimeStart(context.Context) error {
	return nil
}
