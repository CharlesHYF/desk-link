// DeskLink Windows 安装器入口
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package main

import (
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/ui"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	app := application.New(application.Options{
		Name:        "DeskLink 安装程序",
		Description: "安装 DeskLink 与后台服务",
		Logger:      logger,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(ui.Pages),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:         "DeskLink 安装程序",
		Width:         720,
		Height:        520,
		DisableResize: true,
		URL:           "/",
	})

	if err := app.Run(); err != nil {
		logger.Error("安装器异常退出", "error", err)
		os.Exit(1)
	}
}
