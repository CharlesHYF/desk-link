// desk-link 后台服务入口
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/daemon"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := daemon.Run(ctx, logger); err != nil {
		logger.Error("desk-link 服务异常退出", "error", err)
		os.Exit(1)
	}
}
