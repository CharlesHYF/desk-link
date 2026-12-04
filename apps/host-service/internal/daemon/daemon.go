// desk-link 后台服务的运行主流程
// 创建日期：2026-12-04
// 修改日期：2026-12-04

// Package daemon 负责 desk-link 后台服务的启动、运行与退出。
package daemon

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
)

// Run 启动服务并阻塞到 ctx 取消；当前只记录启动信息，tsnet、ConnectRPC 与端口转发在后续任务接入。
func Run(ctx context.Context, logger *slog.Logger) error {
	standard, err := ports.DerivePortSet(ports.StandardBase)

	if err != nil {
		return fmt.Errorf("推导标准端口组失败: %w", err)
	}

	logger.Info("desk-link 服务已启动", "standardTCP", standard.TCP, "standardUDP", standard.UDP)
	<-ctx.Done()
	logger.Info("desk-link 服务已停止")

	return nil
}
