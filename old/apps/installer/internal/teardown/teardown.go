// Windows 卸载引擎入口，按步骤停止服务、删除规则与文件并汇总残留报告
// 创建日期：2026-12-04
// 修改日期：2026-12-08

// Package teardown 实现 DeskLink 的 Windows 卸载流程，只处理 DeskLink 自己的服务、规则与目录。
package teardown

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/progress"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// 卸载被取消时写入残留的原因。
const cancelledReason = "卸载已取消，该步骤没有执行"

// ErrNotDeskLinkInstall 表示安装目录不是 DeskLink 的安装目录，卸载不会删除任何内容。
var ErrNotDeskLinkInstall = errors.New("不是 DeskLink 的安装目录")

// Options 是一次卸载的参数。
type Options struct {
	Layout      layout.Layout
	KeepData    bool
	SelfExePath string
	Logger      *slog.Logger
	LogPath     string
	RemoveAll   func(path string) error
}

// Dependencies 是卸载使用的 Windows 系统操作接口。
type Dependencies struct {
	Services  winsys.ServiceController
	Firewall  winsys.FirewallController
	Registry  winsys.RegistryController
	Shortcuts winsys.ShortcutController
	Processes winsys.ProcessController
	Info      winsys.SystemInfo
	Files     winsys.FileController
}

// Leftover 是一个没能清理干净的项目。
type Leftover struct {
	Item         string
	Reason       string
	ManualAction string
}

// Report 汇总卸载结果，Leftovers 为空表示全部清理干净。
type Report struct {
	Leftovers      []Leftover
	KeptDataDirs   []string
	RebootRequired bool
}

// stepOutcome 是单个步骤的执行结果。
type stepOutcome struct {
	state     progress.StepState
	message   string
	leftovers []Leftover
}

// stepDefinition 描述一个卸载步骤。
type stepDefinition struct {
	id        string
	run       func(ctx context.Context) stepOutcome
	cancelled func() *Leftover
}

// engine 保存一次卸载运行期间的参数、依赖与累计结果。
type engine struct {
	options Options
	deps    Dependencies
	logger  *slog.Logger
	report  Report
}

// Run 按卸载步骤顺序清理服务、规则、文件、快捷方式、卸载项、桌面应用登录项与数据，单步失败时记录残留并继续。
// 只有前置校验失败才返回 error：安装目录不属于 DeskLink 或缺少安装标记时返回 ErrNotDeskLinkInstall，且不执行任何删除。
func Run(ctx context.Context, options Options, deps Dependencies, reporter progress.Reporter) (Report, error) {
	if err := validateDependencies(deps); err != nil {
		return Report{}, err
	}

	if err := validateInstallDir(options.Layout); err != nil {
		return Report{}, err
	}

	runner := newEngine(options, deps)
	if reporter == nil {
		reporter = progress.Noop()
	}

	runner.logger.Info("开始卸载 DeskLink", "install_dir", options.Layout.InstallDir(), "keep_data", options.KeepData, "log_path", options.LogPath)
	runner.runSteps(ctx, reporter)
	runner.logger.Info("卸载结束", "leftover_count", len(runner.report.Leftovers), "reboot_required", runner.report.RebootRequired)

	return runner.report, nil
}

// validateDependencies 校验卸载依赖的系统接口都已提供。
func validateDependencies(deps Dependencies) error {
	if deps.Services == nil || deps.Firewall == nil || deps.Registry == nil || deps.Shortcuts == nil ||
		deps.Processes == nil || deps.Info == nil || deps.Files == nil {
		return errors.New("卸载依赖的系统接口不完整")
	}

	return nil
}

// validateInstallDir 校验安装目录以 DeskLink 开头且存在安装标记文件。
func validateInstallDir(installLayout layout.Layout) error {
	installDir := installLayout.InstallDir()
	if !layout.IsOwnedDir(installDir) {
		return fmt.Errorf("%w: 目录名必须以 %s 开头 %q", ErrNotDeskLinkInstall, layout.DefaultInstallDirName, installDir)
	}

	markerInfo, err := os.Stat(installLayout.MarkerFile())
	if err != nil {
		return fmt.Errorf("%w: 找不到安装标记 %s: %w", ErrNotDeskLinkInstall, layout.InstallMarkerFile, err)
	}

	if markerInfo.IsDir() {
		return fmt.Errorf("%w: %s 不是文件", ErrNotDeskLinkInstall, layout.InstallMarkerFile)
	}

	return nil
}

// newEngine 按参数创建卸载引擎，日志与删除函数缺省时使用丢弃日志与 os.RemoveAll。
func newEngine(options Options, deps Dependencies) *engine {
	if options.Logger == nil {
		options.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	if options.RemoveAll == nil {
		options.RemoveAll = os.RemoveAll
	}

	return &engine{options: options, deps: deps, logger: options.Logger}
}

// runSteps 依次执行全部步骤，ctx 取消后把剩余步骤记为残留。
func (runner *engine) runSteps(ctx context.Context, reporter progress.Reporter) {
	steps := runner.buildSteps()
	total := len(steps)

	for index, step := range steps {
		if ctx.Err() != nil {
			runner.skipCancelledStep(step, index, total, reporter)

			continue
		}

		reporter(progress.Progress{
			StepID:  step.id,
			Title:   progress.TitleOf(step.id),
			State:   progress.StateRunning,
			Percent: index * 100 / total,
		})

		outcome := step.run(ctx)
		runner.report.Leftovers = append(runner.report.Leftovers, outcome.leftovers...)

		reporter(progress.Progress{
			StepID:  step.id,
			Title:   progress.TitleOf(step.id),
			State:   outcome.state,
			Percent: (index + 1) * 100 / total,
			Message: outcome.message,
		})
	}
}

// skipCancelledStep 上报未执行的步骤，并按步骤登记需要用户手动处理的残留。
func (runner *engine) skipCancelledStep(step stepDefinition, index int, total int, reporter progress.Reporter) {
	runner.logger.Warn("卸载已取消，跳过步骤", "step", step.id)

	if step.cancelled != nil {
		leftover := step.cancelled()
		if leftover != nil {
			runner.report.Leftovers = append(runner.report.Leftovers, *leftover)
		}
	}

	reporter(progress.Progress{
		StepID:  step.id,
		Title:   progress.TitleOf(step.id),
		State:   progress.StateSkipped,
		Percent: (index + 1) * 100 / total,
		Message: cancelledReason,
	})
}
