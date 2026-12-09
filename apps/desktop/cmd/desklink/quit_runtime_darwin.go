// 保留 AppKit 原生退出处理并识别 Dock 的明确退出动作
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package main

// #cgo LDFLAGS: -framework CoreServices -framework Security
// #include "quit_runtime_darwin.h"
import "C"

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

type nativeQuitGate struct {
	nativeQuitState
	hasPendingAppleEvent atomic.Bool
}

func (gate *nativeQuitGate) interceptWindowsMessage(uintptr, uint32, uintptr, uintptr) (uintptr, bool) {
	return 0, false
}

func (gate *nativeQuitGate) shouldQuit() bool {
	if gate.isNativeAllowed() {
		return true
	}

	source := C.getQuitSource()
	if !bool(source.isCandidate) {
		return true
	}

	if gate.hasPendingAppleEvent.CompareAndSwap(false, true) {
		go func() {
			defer gate.hasPendingAppleEvent.Store(false)

			if C.verifyDockQuit(source) {
				gate.coordinator.RequestQuit()

				return
			}

			gate.allowNative.Store(true)
			application.InvokeAsync(gate.application.Quit)
		}()
	}

	return false
}

func configureNativeQuit(app *application.App, gate *nativeQuitGate, logger *slog.Logger) {
	gate.application = app

	menu := application.DefaultApplicationMenu()
	appMenu := menu.ItemAt(0).GetSubmenu()
	if quitItem := appMenu.FindByRole(application.Quit); quitItem != nil {
		appMenu.RemoveMenuItem(quitItem)
	}

	appMenu.Add("退出 DeskLink").SetAccelerator("CmdOrCtrl+q").OnClick(func(*application.Context) {
		gate.coordinator.RequestQuit()
	})
	app.Menu.Set(menu)

	app.Event.OnApplicationEvent(events.Mac.ApplicationDidFinishLaunching, func(*application.ApplicationEvent) {
		application.InvokeAsync(func() {
			if result := C.installQuitObserver(); result != 0 {
				logger.Warn("无法识别原生退出事件来源", "status", int(result))
			}
		})
	})
}

func verifyRuntimeUninstalled() error {
	layout, err := macdeploy.NewLayout("")
	if err != nil {
		return err
	}

	managedPaths := []string{layout.HelperBinary(), layout.CorePlist(), layout.SunshinePlist(),
		layout.SunshineAgentPlist(), layout.DataDir(), layout.LogDir()}
	for _, path := range managedPaths {
		_, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			return fmt.Errorf("无法核验后台部署路径: %w", err)
		}

		return errors.New("后台部署仍有文件或资源，无法确认已停止")
	}

	return nil
}
