// 桌面退出的原生许可、资源清理与失败重试提示
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package main

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/deskservice"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/presence"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/update"
)

type nativeQuitGate struct {
	coordinator          *presence.QuitCoordinator
	application          *application.App
	allowNative          atomic.Bool
	hasPendingAppleEvent atomic.Bool
}

func (gate *nativeQuitGate) isNativeAllowed() bool {
	return gate.allowNative.Load() || gate.coordinator.CanClose()
}

func prepareDesktopQuit(ctx context.Context, deskService *deskservice.DeskService, streamingService *streaming.Service,
	updateService *update.Service, stopSessionWatch func(), hasVerifiedCoreStop bool) error {
	results := make(chan error, 4)
	go func() { results <- deskservice.PrepareQuit(ctx, deskService, hasVerifiedCoreStop) }()
	go func() {
		streaming.PrepareQuit(streamingService)
		results <- nil
	}()
	go func() {
		update.PrepareQuit(updateService)
		results <- nil
	}()
	go func() {
		stopSessionWatch()
		results <- nil
	}()

	var result error
	for range 4 {
		select {
		case err := <-results:
			result = errors.Join(result, err)
		case <-ctx.Done():
			return errors.Join(result, ctx.Err())
		}
	}

	return result
}

func showQuitFailure(app *application.App, retry func(), err error) {
	dialog := app.Dialog.Warning().SetTitle("尚未完成退出").SetMessage(err.Error())
	dialog.AddButton("重试退出").OnClick(retry)
	dialog.AddButton("关闭提示").SetAsCancel()
	dialog.Show()
}
