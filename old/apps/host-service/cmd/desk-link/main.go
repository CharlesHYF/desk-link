// desk-link 后台服务入口
// 创建日期：2026-12-04
// 修改日期：2026-12-11

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/daemon"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/deploy"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/winservice"
	"github.com/CharlesHYF/desk-link/packages/core/logging"
)

const serviceName = "desk-link"

const (
	// exitCodeFailure 是运行或部署失败的退出码。
	exitCodeFailure = 1

	// exitCodeUsage 是子命令不合法的退出码。
	exitCodeUsage = 2
)

func main() {
	logger, logCloser := initLogger(os.Args[1:])

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	exitCode := dispatch(ctx, logger, os.Args[1:])

	stop()
	_ = logCloser.Close()

	os.Exit(exitCode)
}

// initLogger 创建并设为默认的日志器：run 模式只写日志目录下的轮转文件，其他子命令只写 stderr。
// launchd 与 Windows 服务运行时 stderr 不是可读的日志去处，run 模式不再同时写 stderr。
func initLogger(args []string) (*slog.Logger, io.Closer) {
	var logger *slog.Logger
	var logCloser io.Closer = io.NopCloser(nil)

	isRunMode := len(args) == 0 || args[0] == "run"
	logDir, err := daemon.GetLogDir()

	switch {
	case !isRunMode:
		logger = logging.NewLogger(nil, false)
	case err != nil:
		logger = logging.NewLogger(nil, false)
		logger.Warn("解析日志目录失败，降级为只写 stderr", "error", err)
	default:
		logger, logCloser = logging.OpenLogger(logDir, daemon.LogFileName, false)
	}

	slog.SetDefault(logger)

	return logger, logCloser
}

// dispatch 按第一个参数分发子命令并返回进程退出码，无参数或 run 运行后台服务。
func dispatch(ctx context.Context, logger *slog.Logger, args []string) int {
	if len(args) == 0 || args[0] == "run" {
		return runDaemon(logger)
	}

	switch args[0] {
	case deploy.CommandVersion:
		err := deploy.WriteVersion(os.Stdout)
		if err != nil {
			logger.Error("输出版本号失败", "error", err)

			return exitCodeFailure
		}

		return 0
	case hostinfo.ListDisplaysCommand:
		if err := hostinfo.WriteDisplays(ctx, os.Stdout); err != nil {
			logger.Error("查询显示器失败", "error", err)

			return exitCodeFailure
		}

		return 0
	case deploy.CommandInstall, deploy.CommandPauseWatch, deploy.CommandResumeWatch:
		return runDeployCommand(ctx, logger, args)
	default:
		fmt.Fprintf(os.Stderr, "未知子命令 %q\n%s\n", args[0], deploy.UsageText)

		return exitCodeUsage
	}
}

// runDaemon 经 winservice.Run 解析默认配置并运行后台服务，Windows 由 SCM 启动时接管停止信号。
func runDaemon(logger *slog.Logger) int {
	err := winservice.Run(serviceName, func(ctx context.Context) error {
		signalCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()

		return daemon.RunDefault(signalCtx, logger)
	})
	if err != nil {
		logger.Error("desk-link 服务异常退出", "error", err)

		return exitCodeFailure
	}

	return 0
}

// runDeployCommand 执行部署子命令，用法错误打印用法并返回 2。
func runDeployCommand(ctx context.Context, logger *slog.Logger, args []string) int {
	err := deploy.RunCommand(ctx, args, logger)
	if err == nil {
		return 0
	}

	fmt.Fprintf(os.Stderr, "%s 失败: %s\n", args[0], err)

	if errors.Is(err, deploy.ErrUsage) {
		fmt.Fprintln(os.Stderr, deploy.UsageText)

		return exitCodeUsage
	}

	return exitCodeFailure
}
