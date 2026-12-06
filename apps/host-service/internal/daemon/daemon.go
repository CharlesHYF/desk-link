// desk-link 后台服务的运行主流程
// 创建日期：2026-12-04
// 修改日期：2026-12-06

// Package daemon 负责 desk-link 后台服务的启动、运行与退出。
package daemon

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

// TailnetNode 是服务依赖的 tailnet 节点能力，由 tailnet.Node 实现，测试用假实现替换。
type TailnetNode interface {
	Start(ctx context.Context) error
	Stop() error
	WatchState(ctx context.Context) (<-chan tailnet.StateEvent, error)
}

// AppWatcher 是应用包删除监视能力，由 appwatch.Watcher 实现，测试用假实现替换。
type AppWatcher interface {
	Run(ctx context.Context) error
}

// Options 是服务的运行配置。
type Options struct {
	// TailnetConfig 是内嵌 tsnet 节点的配置。
	TailnetConfig tailnet.Config
	// NewTailnetNode 创建 tailnet 节点，为 nil 时创建真实的 tsnet 节点。
	NewTailnetNode func(config tailnet.Config) (TailnetNode, error)
	// AppWatch 监视应用包是否被删除，为 nil 时不监视。
	AppWatch AppWatcher
}

// Run 启动 tailnet 节点并阻塞到 ctx 取消，退出前停止节点；ConnectRPC 与端口转发在后续任务接入。
func Run(ctx context.Context, logger *slog.Logger, options Options) error {
	standard, err := ports.DerivePortSet(ports.StandardBase)

	if err != nil {
		return fmt.Errorf("推导标准端口组失败: %w", err)
	}

	options.TailnetConfig.Logger = logger

	node, err := createTailnetNode(options)

	if err != nil {
		return fmt.Errorf("创建 tailnet 节点失败: %w", err)
	}

	if err := node.Start(ctx); err != nil {
		return fmt.Errorf("启动 tailnet 节点失败: %w", err)
	}

	defer stopTailnetNode(node, logger)

	events, err := node.WatchState(ctx)

	if err != nil {
		return fmt.Errorf("订阅 tailnet 状态失败: %w", err)
	}

	appWatchDone := startAppWatch(ctx, logger, options.AppWatch)
	defer waitAppWatch(appWatchDone)

	logger.Info("desk-link 服务已启动", "standardTCP", standard.TCP, "standardUDP", standard.UDP)
	logTailnetEvents(ctx, logger, events)
	logger.Info("desk-link 服务已停止")

	return nil
}

// startAppWatch 在独立 goroutine 中运行应用包监视并返回结束信号通道，监视返回错误只记日志，不影响服务运行。
// 没有监视器时返回 nil。
func startAppWatch(ctx context.Context, logger *slog.Logger, appWatch AppWatcher) <-chan struct{} {
	if appWatch == nil {
		return nil
	}

	done := make(chan struct{})

	go func() {
		defer close(done)

		err := appWatch.Run(ctx)
		if err != nil {
			logger.Error("应用包监视异常退出，服务继续运行", "error", err)
		}
	}()

	return done
}

// waitAppWatch 等待应用包监视结束，没有监视器时立即返回。
func waitAppWatch(done <-chan struct{}) {
	if done == nil {
		return
	}

	<-done
}

// createTailnetNode 按配置创建 tailnet 节点。
func createTailnetNode(options Options) (TailnetNode, error) {
	if options.NewTailnetNode != nil {
		return options.NewTailnetNode(options.TailnetConfig)
	}

	return tailnet.NewTSNetNode(options.TailnetConfig)
}

// logTailnetEvents 记录 tailnet 状态变化直到 ctx 取消或事件流结束，登录链接含一次性凭据，不写入日志。
func logTailnetEvents(ctx context.Context, logger *slog.Logger, events <-chan tailnet.StateEvent) {
	for {
		select {
		case event, isOpen := <-events:
			if !isOpen {
				<-ctx.Done()

				return
			}

			logTailnetEvent(logger, event)
		case <-ctx.Done():
			return
		}
	}
}

// logTailnetEvent 记录一条 tailnet 状态事件。
func logTailnetEvent(logger *slog.Logger, event tailnet.StateEvent) {
	if event.State != tailnet.LoginStateUnknown {
		logger.Info("tailnet 状态变化", "state", string(event.State))
	}

	if event.AuthURL != "" {
		logger.Info("tailnet 需要登录，已生成登录链接")
	}

	if event.IsLoginFinished {
		logger.Info("tailnet 登录完成")
	}

	if event.ErrMessage != "" {
		logger.Warn("tailnet 后端报告错误", "message", event.ErrMessage)
	}
}

// stopTailnetNode 停止 tailnet 节点，失败时只记录日志。
func stopTailnetNode(node TailnetNode, logger *slog.Logger) {
	if err := node.Stop(); err != nil {
		logger.Error("停止 tailnet 节点失败", "error", err)
	}
}
