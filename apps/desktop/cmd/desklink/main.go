// DeskLink 桌面应用入口
// 创建日期：2026-12-04
// 修改日期：2026-12-05

package main

import (
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CharlesHYF/desk-link/apps/desktop"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/setup"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	assets, err := desktop.FrontendAssets()

	if err != nil {
		logger.Error("读取前端页面失败", "error", err)
		os.Exit(1)
	}

	app := application.New(application.Options{
		Name:        "DeskLink",
		Description: "低延迟远程桌面",
		Logger:      logger,
		Services: []application.Service{
			application.NewService(setup.NewService()),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "DeskLink",
		Width:     1200,
		Height:    780,
		MinWidth:  960,
		MinHeight: 640,
		URL:       "/",
	})

	if err := app.Run(); err != nil {
		logger.Error("DeskLink 桌面应用异常退出", "error", err)
		os.Exit(1)
	}
}
