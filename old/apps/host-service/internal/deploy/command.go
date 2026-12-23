// 解析并分发 install、pause-watch、resume-watch 部署子命令
// 创建日期：2026-12-06
// 修改日期：2026-12-07

// Package deploy 实现 desk-link 的 macOS 部署子命令：安装后台服务、暂停与恢复应用包监视。
package deploy

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/version"
)

const (
	// CommandVersion 是打印版本号的子命令名。
	CommandVersion = "version"

	// CommandInstall 是安装后台服务的子命令名。
	CommandInstall = "install"

	// CommandPauseWatch 是暂停应用包监视的子命令名。
	CommandPauseWatch = "pause-watch"

	// CommandResumeWatch 是恢复应用包监视的子命令名。
	CommandResumeWatch = "resume-watch"

	// defaultPauseMinutes 是 pause-watch 未指定 --minutes 时的暂停分钟数。
	defaultPauseMinutes = 15
)

// ErrUsage 表示子命令或参数不合法，入口据此以退出码 2 结束。
var ErrUsage = errors.New("用法错误")

// ErrUnsupportedPlatform 表示当前系统不是 macOS。
var ErrUnsupportedPlatform = errors.New("仅支持 macOS")

// ErrNeedsAdmin 表示当前进程没有管理员权限。
var ErrNeedsAdmin = errors.New("需要管理员权限")

// UsageText 是部署子命令的用法说明。
const UsageText = `用法:
  desk-link [run]                                           运行后台服务
  desk-link version                                         打印版本号
  desk-link install --app-bundle <路径> [--allow-missing-sunshine]  部署后台服务，整包复制 <路径>/Contents/Resources/Sunshine.app
  desk-link pause-watch [--minutes N]                       暂停应用包监视，默认 15 分钟，最长 30 分钟
  desk-link resume-watch                                    恢复应用包监视`

// commandEnvironment 是子命令依赖的系统环境，测试用假实现替换。
type commandEnvironment struct {
	goos   string
	isRoot func() bool
	layout macdeploy.Layout
	runner macdeploy.CommandRunner
	now    func() time.Time
	stderr io.Writer
	// helperSource 是 install 复制的服务程序，为空时取当前可执行文件。
	helperSource string
}

// WriteVersion 向 writer 输出一行当前版本号。
func WriteVersion(writer io.Writer) error {
	_, err := fmt.Fprintln(writer, version.Get())
	if err != nil {
		return fmt.Errorf("输出版本号失败: %w", err)
	}

	return nil
}

// RunCommand 执行部署子命令，args 的第一项是子命令名；子命令或参数不合法时错误可用 errors.Is 与 ErrUsage 判断。
func RunCommand(ctx context.Context, args []string, logger *slog.Logger) error {
	layout, err := macdeploy.NewLayout("")
	if err != nil {
		return fmt.Errorf("创建部署布局失败: %w", err)
	}

	environment := commandEnvironment{
		goos:   runtime.GOOS,
		isRoot: func() bool { return os.Geteuid() == 0 },
		layout: layout,
		runner: macdeploy.ExecRunner{},
		now:    time.Now,
		stderr: os.Stderr,
	}

	return runCommand(ctx, args, logger, environment)
}

// runCommand 按子命令名分发，先校验系统与权限再解析参数。
func runCommand(ctx context.Context, args []string, logger *slog.Logger, environment commandEnvironment) error {
	if len(args) == 0 {
		return fmt.Errorf("缺少子命令: %w", ErrUsage)
	}

	commandName := args[0]

	switch commandName {
	case CommandInstall, CommandPauseWatch, CommandResumeWatch:
	default:
		return fmt.Errorf("未知子命令 %q: %w", commandName, ErrUsage)
	}

	if environment.goos != "darwin" {
		return ErrUnsupportedPlatform
	}

	if !environment.isRoot() {
		return ErrNeedsAdmin
	}

	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	flagSet := flag.NewFlagSet(commandName, flag.ContinueOnError)
	flagSet.SetOutput(environment.stderr)

	switch commandName {
	case CommandInstall:
		return runInstallCommand(ctx, flagSet, args[1:], logger, environment)
	case CommandPauseWatch:
		return runPauseCommand(flagSet, args[1:], environment)
	default:
		return runResumeCommand(flagSet, args[1:], environment)
	}
}

// runInstallCommand 解析 install 参数并执行部署。
func runInstallCommand(ctx context.Context, flagSet *flag.FlagSet, arguments []string, logger *slog.Logger, environment commandEnvironment) error {
	appBundlePath := flagSet.String("app-bundle", "", "DeskLink.app 的绝对路径")
	isSunshineOptional := flagSet.Bool("allow-missing-sunshine", false, "应用包缺少 Contents/Resources/Sunshine.app 时跳过 Sunshine 部署")

	err := parseFlags(flagSet, arguments)
	if err != nil {
		return err
	}

	if *appBundlePath == "" {
		return fmt.Errorf("install 缺少 --app-bundle: %w", ErrUsage)
	}

	return Install(ctx, InstallOptions{
		Layout:             environment.layout,
		Runner:             environment.runner,
		Logger:             logger,
		AppBundlePath:      *appBundlePath,
		HelperSource:       environment.helperSource,
		IsSunshineOptional: *isSunshineOptional,
		Now:                environment.now,
	})
}

// runPauseCommand 解析 pause-watch 参数并写入暂停标记。
func runPauseCommand(flagSet *flag.FlagSet, arguments []string, environment commandEnvironment) error {
	minutes := flagSet.Int("minutes", defaultPauseMinutes, "暂停分钟数，超过 30 分钟按 30 分钟处理")

	err := parseFlags(flagSet, arguments)
	if err != nil {
		return err
	}

	return PauseWatch(environment.layout, time.Duration(*minutes)*time.Minute, environment.now())
}

// runResumeCommand 解析 resume-watch 参数并删除暂停标记。
func runResumeCommand(flagSet *flag.FlagSet, arguments []string, environment commandEnvironment) error {
	err := parseFlags(flagSet, arguments)
	if err != nil {
		return err
	}

	return ResumeWatch(environment.layout)
}

// parseFlags 解析子命令参数，多余的位置参数与解析失败都按用法错误处理。
func parseFlags(flagSet *flag.FlagSet, arguments []string) error {
	err := flagSet.Parse(arguments)
	if err != nil {
		return fmt.Errorf("解析 %s 参数失败 %w: %w", flagSet.Name(), err, ErrUsage)
	}

	if flagSet.NArg() > 0 {
		return fmt.Errorf("%s 不接受多余参数 %q: %w", flagSet.Name(), flagSet.Args(), ErrUsage)
	}

	return nil
}
