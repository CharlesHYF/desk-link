// 在 Wails 默认处理前识别 Windows 注销会话确认和取消
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package main

import (
	"errors"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const runtimeWMEndSession uint32 = 0x0016

func (gate *nativeQuitGate) interceptWindowsMessage(_ uintptr, message uint32, value uintptr, _ uintptr) (uintptr, bool) {
	if message != runtimeWMEndSession {
		return 0, false
	}

	if value == 0 {
		return 0, true
	}

	gate.allowNative.Store(true)

	return 0, false
}

func (gate *nativeQuitGate) shouldQuit() bool {
	return true
}

func configureNativeQuit(app *application.App, gate *nativeQuitGate, _ *slog.Logger) {
	gate.application = app
}

func verifyRuntimeUninstalled() error {
	return errors.New("无法核验 Windows 后台服务及受管资源已停止")
}
