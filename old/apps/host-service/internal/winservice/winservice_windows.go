// desk-link 在 Windows 上以服务方式运行：向 SCM 报告状态并把停止请求转换为 ctx 取消
// 创建日期：2026-12-04
// 修改日期：2026-12-09

// Package winservice 让 desk-link 既能被 Windows SCM 作为服务启动，也能在前台直接运行。
package winservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"syscall"

	"golang.org/x/sys/windows/svc"
)

const (
	// acceptedCommands 是服务运行期间接受的控制命令，停止与系统关机都要优雅退出。
	acceptedCommands = svc.AcceptStop | svc.AcceptShutdown
	// stopWaitHintMillis 是向 SCM 声明的停止等待时间，超过后 SCM 视为服务无响应。
	stopWaitHintMillis uint32 = 30000
	// runFailedExitCode 是 run 返回错误时报告给 SCM 的 Win32 退出码。
	runFailedExitCode uint32 = 1
)

// serviceHandler 实现 svc.Handler，把 SCM 的控制请求映射到 run 的生命周期。
type serviceHandler struct {
	run            func(ctx context.Context) error
	getStartReason func() (svc.StartReason, error)
}

// Run 在被 SCM 启动时按服务方式运行 run，否则以前台方式直接执行 run。
func Run(name string, run func(ctx context.Context) error) error {
	isService, err := svc.IsWindowsService()
	if err != nil {
		return fmt.Errorf("检测是否由服务控制管理器启动失败: %w", err)
	}

	if !isService {
		return run(context.Background())
	}

	if err := svc.Run(name, &serviceHandler{
		run:            run,
		getStartReason: svc.DynamicStartReason,
	}); err != nil {
		return fmt.Errorf("以 Windows 服务方式运行失败: %w", err)
	}

	return nil
}

// Execute 先报告 start-pending，启动 run 后报告 running，收到停止或关机请求时取消 ctx、等待 run 返回再报告 stopped。
func (handler *serviceHandler) Execute(args []string, requests <-chan svc.ChangeRequest, statuses chan<- svc.Status) (bool, uint32) {
	statuses <- svc.Status{State: svc.StartPending}

	// SCM 只允许在服务入口使用本次注册的状态句柄查询启动原因。
	reason := handler.queryLaunchReason()
	launchCtx := context.WithValue(context.Background(), launchReasonContextKey{}, reason)
	ctx, cancel := context.WithCancel(launchCtx)
	defer cancel()

	runResult := make(chan error, 1)

	go func() {
		runResult <- handler.run(ctx)
	}()

	statuses <- svc.Status{State: svc.Running, Accepts: acceptedCommands}

	for {
		select {
		case request := <-requests:
			switch request.Cmd {
			case svc.Interrogate:
				statuses <- request.CurrentStatus
			case svc.Stop, svc.Shutdown:
				statuses <- svc.Status{State: svc.StopPending, WaitHint: stopWaitHintMillis}
				cancel()

				return finishStop(<-runResult, statuses)
			}
		case err := <-runResult:
			return finishStop(err, statuses)
		}
	}
}

func (handler *serviceHandler) queryLaunchReason() LaunchReason {
	rawReason, err := handler.getStartReason()
	if err != nil {
		attributes := []any{
			slog.Uint64("启动原因原值", uint64(rawReason)),
			slog.Any("错误", err),
		}
		var nativeError syscall.Errno
		if errors.As(err, &nativeError) {
			attributes = append(attributes, slog.Uint64("Windows 错误码", uint64(nativeError)))
		}

		slog.Warn("查询 Windows 后台服务启动原因失败", attributes...)

		return LaunchUnknown
	}

	reason := convertLaunchReason(rawReason)
	if reason == LaunchUnknown {
		slog.Warn("Windows 后台服务启动原因未识别", "启动原因原值", uint32(rawReason))
	} else {
		slog.Info("读取 Windows 后台服务启动原因", "启动原因原值", uint32(rawReason))
	}

	return reason
}

func convertLaunchReason(reason svc.StartReason) LaunchReason {
	switch reason {
	case svc.StartReasonAuto:
		return LaunchAuto
	case svc.StartReasonDelayedAuto:
		return LaunchDelayedAuto
	case svc.StartReasonDemand:
		return LaunchDemand
	case svc.StartReasonRestartOnFailure:
		return LaunchRestartOnFailure
	case svc.StartReasonTrigger, svc.StartReasonDemand | svc.StartReasonTrigger:
		// SCM 通过命名管道唤醒服务时可同时报告 Demand 与 Trigger。
		return LaunchTrigger
	default:
		return LaunchUnknown
	}
}

// finishStop 在 run 返回后报告结果：成功时报告 stopped 并返回退出码 0，失败时返回非零退出码交给 SCM 记录。
func finishStop(runErr error, statuses chan<- svc.Status) (bool, uint32) {
	if runErr != nil {
		return false, runFailedExitCode
	}

	statuses <- svc.Status{State: svc.Stopped}

	return false, 0
}
