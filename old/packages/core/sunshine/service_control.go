// 通过 launchctl 启停 macOS 上的 Sunshine 系统服务
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package sunshine

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

// serviceWaitTimeout 是未带更短截止时间时，等待服务进入目标状态的上限。
const serviceWaitTimeout = 30 * time.Second

// servicePollInterval 是轮询服务状态的间隔。
const servicePollInterval = 200 * time.Millisecond

// launchctlProgram 是 launchd 控制命令。
const launchctlProgram = "launchctl"

// launchdPidPattern 匹配 launchctl print 输出里的 pid 行。
var launchdPidPattern = regexp.MustCompile(`(?m)^\s*pid = \d+\s*$`)

// ServiceControl 启停 Sunshine 系统服务，Manager 在服务模式下通过它拉起与结束 Sunshine。
type ServiceControl interface {
	// Start 启动服务并等待其进入运行状态，ctx 到期时返回错误。
	Start(ctx context.Context) error
	// Stop 停止服务并等待其退出，服务已停止时返回 nil。
	Stop(ctx context.Context) error
}

// launchdServiceControl 用 launchctl 控制 system 域下的一个 LaunchDaemon。
type launchdServiceControl struct {
	label        string
	plistPath    string
	runner       macdeploy.CommandRunner
	waitTimeout  time.Duration
	pollInterval time.Duration
}

// NewLaunchdServiceControl 创建 launchd 服务控制，服务未加载时用 plistPath 加载后再启动。
func NewLaunchdServiceControl(label string, plistPath string) ServiceControl {
	return newLaunchdServiceControl(label, plistPath, macdeploy.ExecRunner{}, serviceWaitTimeout, servicePollInterval)
}

// newLaunchdServiceControl 创建可注入命令执行器与等待参数的实现，供测试使用。
func newLaunchdServiceControl(label string, plistPath string, runner macdeploy.CommandRunner, waitTimeout time.Duration, pollInterval time.Duration) *launchdServiceControl {
	return &launchdServiceControl{
		label:        label,
		plistPath:    plistPath,
		runner:       runner,
		waitTimeout:  waitTimeout,
		pollInterval: pollInterval,
	}
}

// Name 返回 launchd 标签，用于错误信息。
func (control *launchdServiceControl) Name() string {
	return control.label
}

// Start 用 kickstart 启动服务，服务未加载时先 bootstrap，再等到 launchd 报告有 pid。
func (control *launchdServiceControl) Start(ctx context.Context) error {
	waitCtx, cancel := context.WithTimeout(ctx, control.waitTimeout)
	defer cancel()

	if err := control.kickstartService(waitCtx); err != nil {
		return err
	}

	return control.waitRunning(waitCtx)
}

// Stop 发送 SIGTERM 并等到 launchd 不再报告 pid，服务未加载或没有进程时返回 nil。
func (control *launchdServiceControl) Stop(ctx context.Context) error {
	waitCtx, cancel := context.WithTimeout(ctx, control.waitTimeout)
	defer cancel()

	_, err := control.runner.Run(waitCtx, launchctlProgram, "kill", "SIGTERM", control.getTarget())

	if macdeploy.IsServiceNotLoaded(err) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("停止服务 %s 失败: %w", control.label, err)
	}

	return control.waitStopped(waitCtx)
}

// getTarget 返回 launchctl 使用的 system 域服务标识。
func (control *launchdServiceControl) getTarget() string {
	return "system/" + control.label
}

// kickstartService 执行 kickstart，服务未加载时先 bootstrap 再重试一次。
func (control *launchdServiceControl) kickstartService(ctx context.Context) error {
	_, err := control.runner.Run(ctx, launchctlProgram, "kickstart", control.getTarget())

	if err == nil {
		return nil
	}

	if !macdeploy.IsServiceNotLoaded(err) {
		return fmt.Errorf("启动服务 %s 失败: %w", control.label, err)
	}

	if _, bootstrapErr := control.runner.Run(ctx, launchctlProgram, "bootstrap", "system", control.plistPath); bootstrapErr != nil {
		return fmt.Errorf("加载服务 %s 失败: %w", control.label, bootstrapErr)
	}

	if _, retryErr := control.runner.Run(ctx, launchctlProgram, "kickstart", control.getTarget()); retryErr != nil {
		return fmt.Errorf("启动服务 %s 失败: %w", control.label, retryErr)
	}

	return nil
}

// waitRunning 轮询 launchctl print 直到出现 pid 或 ctx 到期。
func (control *launchdServiceControl) waitRunning(ctx context.Context) error {
	return control.pollService(ctx, "启动", true)
}

// waitStopped 轮询 launchctl print 直到没有 pid 或服务已卸载，ctx 到期时返回错误。
func (control *launchdServiceControl) waitStopped(ctx context.Context) error {
	return control.pollService(ctx, "停止", false)
}

// pollService 轮询服务状态直到是否有 pid 与 wantRunning 一致，actionName 只用于错误信息。
func (control *launchdServiceControl) pollService(ctx context.Context, actionName string, wantRunning bool) error {
	ticker := time.NewTicker(control.pollInterval)
	defer ticker.Stop()

	for {
		isRunning, err := control.checkRunning(ctx)

		if err != nil {
			return err
		}

		if isRunning == wantRunning {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("等待服务 %s %s完成被中断: %w", control.label, actionName, ctx.Err())
		case <-ticker.C:
		}
	}
}

// checkRunning 执行 launchctl print 判断服务是否有运行中的进程，未加载视为没有运行。
func (control *launchdServiceControl) checkRunning(ctx context.Context) (bool, error) {
	output, err := control.runner.Run(ctx, launchctlProgram, "print", control.getTarget())

	if macdeploy.IsServiceNotLoaded(err) {
		return false, nil
	}

	if err != nil {
		if ctx.Err() != nil {
			return false, fmt.Errorf("查询服务 %s 状态被中断: %w", control.label, ctx.Err())
		}

		return false, fmt.Errorf("查询服务 %s 状态失败: %w", control.label, err)
	}

	return launchdPidPattern.Match(output), nil
}
