// desk-link 后台服务入口
// 创建日期：2026-12-04
// 修改日期：2026-12-06

package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/daemon"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/winservice"
)

const serviceName = "desk-link"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	err := winservice.Run(serviceName, func(ctx context.Context) error {
		options, err := daemon.DefaultOptions()

		if err != nil {
			logger.Error("解析 desk-link 运行配置失败", "error", err)

			return err
		}

		signalCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()

		return daemon.Run(signalCtx, logger, options)
	})

	if err != nil {
		logger.Error("desk-link 服务异常退出", "error", err)
		os.Exit(1)
	}
}
