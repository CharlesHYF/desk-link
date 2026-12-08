// desk-link 后台服务入口
// 创建日期：2026-12-04
// 修改日期：2026-12-08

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
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/winservice"
	"github.com/CharlesHYF/desk-link/packages/core/logfile"
)

const serviceName = "desk-link"

// logFileBaseName 是服务日志文件名的前缀，文件为 desk-link-YYYY-MM-DD.log。
const logFileBaseName = "desk-link"

const (
	// exitCodeFailure 是运行或部署失败的退出码。
	exitCodeFailure = 1

	// exitCodeUsage 是子命令不合法的退出码。
	exitCodeUsage = 2
)

func main() {
	args := os.Args[1:]
	logOutput, closeLogFile := openLogOutput(isDaemonRun(args))
	logger := slog.New(slog.NewTextHandler(logOutput, nil))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	exitCode := dispatch(ctx, logger, args)

	stop()
	closeLogFile()
	os.Exit(exitCode)
}

// teeLogWriter 把日志写入全部目标，某个目标写入失败时仍继续写其余目标，并返回第一个错误。
type teeLogWriter struct {
	targets []io.Writer
}

func (writer teeLogWriter) Write(content []byte) (int, error) {
	var firstErr error

	for _, target := range writer.targets {
		if _, err := target.Write(content); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return len(content), firstErr
}

// isDaemonRun 判断参数是否表示运行后台服务，只有运行后台服务时才写日志文件。
func isDaemonRun(args []string) bool {
	return len(args) == 0 || args[0] == "run"
}

// openLogOutput 返回日志输出：运行后台服务时同时写 stderr 与数据目录下的日志文件，日志文件打不开时只写 stderr 并输出原因。
// 返回的函数用于退出前关闭日志文件。
func openLogOutput(isDaemon bool) (io.Writer, func()) {
	if !isDaemon {
		return os.Stderr, func() {}
	}

	logDir, err := daemon.GetDefaultLogDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "解析日志目录失败，日志只写入 stderr: %s\n", err)

		return os.Stderr, func() {}
	}

	fileWriter, err := logfile.NewDailyWriter(logDir, logFileBaseName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "打开日志文件失败，日志只写入 stderr: %s\n", err)

		return os.Stderr, func() {}
	}

	closeFile := func() {
		if closeErr := fileWriter.Close(); closeErr != nil {
			fmt.Fprintf(os.Stderr, "关闭日志文件失败: %s\n", closeErr)
		}
	}

	return teeLogWriter{targets: []io.Writer{os.Stderr, fileWriter}}, closeFile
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
