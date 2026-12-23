// 非桌面发行版平台保留系统自带的窗口关闭入口
// 创建日期：2026-12-09
// 修改日期：2026-12-09

//go:build !darwin && !windows

package main

import (
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func (gate *nativeQuitGate) interceptWindowsMessage(uintptr, uint32, uintptr, uintptr) (uintptr, bool) {
	return 0, false
}

func (gate *nativeQuitGate) shouldQuit() bool {
	return true
}

func configureNativeQuit(app *application.App, gate *nativeQuitGate, _ *slog.Logger) {
	gate.application = app
}

func verifyRuntimeUninstalled() error {
	return nil
}
