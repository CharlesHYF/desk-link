// macOS 卸载清理执行器，按固定顺序删除 DeskLink 的服务、数据与自身
// 创建日期：2026-12-04
// 修改日期：2026-12-09

// Package cleanup 在确认 DeskLink.app 被删除后清理后台服务、数据与授权记录。
package cleanup

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

const (
	// stepStopApps 是结束界面与 Moonlight 的步骤名。
	stepStopApps = "结束界面与 Moonlight"

	// stepRemoveSunshine 是移除 Sunshine 服务的步骤名。
	stepRemoveSunshine = "移除 Sunshine 服务"

	// stepRemoveData 是删除数据与日志目录的步骤名。
	stepRemoveData = "删除数据与日志目录"

	// stepRemovePrivacy 是移除防窥辅助程序的步骤名。
	stepRemovePrivacy = "移除防窥辅助程序"

	// stepRemovePacketFilter 是清除 pf 规则的步骤名。
	stepRemovePacketFilter = "清除 pf 规则"

	// stepRemoveUserData 是删除用户数据的步骤名。
	stepRemoveUserData = "删除用户数据"

	// stepRemoveSelf 是移除后台服务自身的步骤名。
	stepRemoveSelf = "移除后台服务自身"
)

// Options 是清理执行器的依赖与模式。
type Options struct {
	Layout macdeploy.Layout
	Runner macdeploy.CommandRunner
	// Logger 为 nil 时丢弃日志。
	Logger *slog.Logger
	// UsersRoot 是用户主目录的父目录，为空时取部署根目录下的 Users。
	UsersRoot string
	// IsResidueMode 为 true 表示重新安装时清理旧残留，跳过结束界面进程、清除授权记录与移除自身。
	IsResidueMode bool

	stopLegacySunshineProcesses func(context.Context, macdeploy.Layout) error
}

// StepFailure 记录一个失败的清理步骤。
type StepFailure struct {
	Step string
	Err  error
}

// Report 是一次清理的结果。
type Report struct {
	FailedSteps   []StepFailure
	SunshineError error
}

// cleaner 保存一次清理的运行状态，非并发安全。
type cleaner struct {
	options         Options
	runner          macdeploy.CommandRunner
	logger          *slog.Logger
	usersRoot       string
	failures        []StepFailure
	isLogDirRemoved bool
}

// Run 按卸载流程依次执行各步骤，Sunshine 停止失败时保留全部部署数据。
// 有失败时保留服务以便下次开机重试。
func Run(ctx context.Context, options Options) Report {
	current := newCleaner(options)

	if !options.IsResidueMode {
		current.stopApps(ctx)
	}

	failuresBeforeSunshine := len(current.failures)
	current.removeSunshineService(ctx)
	if len(current.failures) > failuresBeforeSunshine {
		return Report{
			FailedSteps:   current.failures,
			SunshineError: current.failures[failuresBeforeSunshine].Err,
		}
	}

	current.removeDataAndLogs(ctx)
	current.removePrivacyHelper(ctx)
	current.removePacketFilterAnchor(ctx)
	current.removeUserData(ctx)

	hasEarlierFailure := len(current.failures) > 0

	if !options.IsResidueMode {
		current.resetPermissions(ctx)
	}

	switch {
	case options.IsResidueMode:
		current.logger.Info("清理旧残留模式，不移除后台服务自身")
	case hasEarlierFailure:
		current.logWarning(ctx, "前序步骤有失败，保留后台服务以便下次开机重试")
	default:
		current.removeSelf(ctx)
	}

	return Report{FailedSteps: current.failures}
}

// newCleaner 补全默认依赖并创建清理状态。
func newCleaner(options Options) *cleaner {
	runner := options.Runner
	if runner == nil {
		runner = macdeploy.ExecRunner{}
	}

	if options.stopLegacySunshineProcesses == nil {
		options.stopLegacySunshineProcesses = macdeploy.StopLegacySunshineProcesses
	}

	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	usersRoot := options.UsersRoot
	if usersRoot == "" {
		usersRoot = filepath.Join(options.Layout.Root(), "Users")
	}

	return &cleaner{
		options:   options,
		runner:    runner,
		logger:    logger,
		usersRoot: usersRoot,
	}
}

// recordFailure 记录失败步骤并写入日志。
func (current *cleaner) recordFailure(ctx context.Context, step string, err error) {
	current.failures = append(current.failures, StepFailure{Step: step, Err: err})
	current.writeLog(ctx, slog.LevelError, fmt.Sprintf("清理步骤失败 [%s]: %s", step, err.Error()))
}

// logWarning 写入警告日志。
func (current *cleaner) logWarning(ctx context.Context, message string) {
	current.writeLog(ctx, slog.LevelWarn, message)
}

// writeLog 写日志；日志目录已删除后改用 logger 命令写入系统统一日志，命令失败时回退到 Logger。
func (current *cleaner) writeLog(ctx context.Context, level slog.Level, message string) {
	if current.isLogDirRemoved {
		_, err := current.runner.Run(ctx, "logger", "-t", "desk-link", message)
		if err == nil {
			return
		}
	}

	current.logger.Log(ctx, level, message)
}
