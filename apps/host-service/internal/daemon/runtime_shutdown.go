// 分阶段停止已安装后台服务并保存可核验的结果
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

const (
	runtimeShutdownTimeout     = 30 * time.Second
	runtimeSessionStopTimeout  = 4 * time.Second
	runtimeSunshineStopTimeout = 15 * time.Second
	runtimeNodeStopTimeout     = 7 * time.Second
	runtimeFinalStopTimeout    = 4 * time.Second
)

type runtimeBusinessShutdown struct {
	stopAPIServers func()
	stopSunshine   func(context.Context) error
	nodeStartup    *runtimeNodeStartup
	monitorDone    <-chan struct{}
	appWatchDone   <-chan struct{}
	stopControl    func(context.Context) error
}

type runtimeNodeStartup struct {
	node     TailnetNode
	done     chan struct{}
	startErr error
}

type runtimeStopStage struct {
	name    string
	timeout time.Duration
	stop    func(context.Context) error
}

func (controller *runtimeController) finishRuntimeStop(logger *slog.Logger, shutdown runtimeBusinessShutdown, runErr error) bool {
	if !controller.beginRuntimeExit() {
		return false
	}

	_, started := controller.currentStop()
	ctx, cancel := context.WithDeadline(context.Background(), started.Add(runtimeShutdownTimeout))
	defer cancel()

	select {
	case <-controller.stopRequested:
	case <-ctx.Done():
	}

	stages := []runtimeStopStage{
		{name: "会话及接口", timeout: runtimeSessionStopTimeout, stop: shutdown.stopSessions},
		{name: "受控 Sunshine", timeout: runtimeSunshineStopTimeout, stop: shutdown.stopCapture},
		{name: "内嵌 tsnet", timeout: runtimeNodeStopTimeout, stop: shutdown.stopNode},
		{name: "监听与发现文件", timeout: runtimeFinalStopTimeout, stop: func(stageCtx context.Context) error {
			return controller.stopRuntimeEndpoints(stageCtx, shutdown.stopControl)
		}},
	}
	if runErr != nil {
		logger.Warn("后台结束前主流程返回错误", "error", runErr)
	}

	controller.saveRuntimeStop(ctx, logger, stages)

	return true
}

func (controller *runtimeController) saveRuntimeStop(ctx context.Context, logger *slog.Logger, stages []runtimeStopStage) {
	operation, started := controller.currentStop()
	result := localapi.RuntimeStopResult{
		Operation: operation,
		StartedAt: started,
		Result:    localapi.RuntimeStopSucceeded,
	}

	for _, stage := range stages {
		stageResult := runRuntimeStopStage(ctx, stage)
		result.Stages = append(result.Stages, stageResult)
		if stageResult.Result != localapi.RuntimeStopSucceeded {
			result.Result = stageResult.Result
			logger.Warn("后台停止阶段未完成", "operation", operation.GetOperationId(),
				"stage", stageResult.Name, "message", stageResult.Message)
		}
	}

	result.FinishedAt = time.Now()
	if err := controller.repository.SaveStopResult(result); err != nil {
		logger.Error("保存后台停止结果失败", "operation", operation.GetOperationId(), "error", err)
	}
}

func runRuntimeStopStage(ctx context.Context, stage runtimeStopStage) localapi.RuntimeStopStage {
	stageCtx, cancel := context.WithTimeout(ctx, stage.timeout)
	defer cancel()

	status := localapi.RuntimeStopStage{Name: stage.name, Result: localapi.RuntimeStopSucceeded}
	if stageCtx.Err() == nil {
		result := make(chan error, 1)
		go func() { result <- stage.stop(stageCtx) }()

		select {
		case err := <-result:
			if err != nil {
				status.Result = localapi.RuntimeStopFailedResult
				status.Message = err.Error()
			}

			if !errors.Is(err, context.DeadlineExceeded) {
				return status
			}
		case <-stageCtx.Done():
		}
	}

	status.Result = localapi.RuntimeStopTimedOut
	status.Message = "超过停止阶段期限"

	return status
}

func (shutdown runtimeBusinessShutdown) stopSessions(ctx context.Context) error {
	if shutdown.stopAPIServers != nil {
		shutdown.stopAPIServers()
	}

	for _, done := range []<-chan struct{}{shutdown.monitorDone, shutdown.appWatchDone} {
		if done == nil {
			continue
		}

		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	return nil
}

func (shutdown runtimeBusinessShutdown) stopCapture(ctx context.Context) error {
	if shutdown.stopSunshine != nil {
		return shutdown.stopSunshine(ctx)
	}

	return nil
}

func beginRuntimeNodeStart(ctx context.Context, node TailnetNode) *runtimeNodeStartup {
	startup := &runtimeNodeStartup{node: node, done: make(chan struct{})}
	go func() {
		startup.startErr = node.Start(ctx)
		close(startup.done)
	}()

	return startup
}

func (startup *runtimeNodeStartup) wait(ctx context.Context) error {
	select {
	case <-startup.done:
		return startup.startErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (shutdown runtimeBusinessShutdown) stopNode(ctx context.Context) error {
	if shutdown.nodeStartup == nil {
		return nil
	}

	if err := shutdown.nodeStartup.wait(ctx); err != nil {
		return fmt.Errorf("未核验 tsnet 启动结束及资源释放: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return shutdown.nodeStartup.node.Stop()
}

func (controller *runtimeController) stopRuntimeEndpoints(ctx context.Context, stopControl func(context.Context) error) error {
	var stopErr error
	if stopControl != nil {
		stopErr = stopControl(ctx)
	}

	return errors.Join(stopErr, controller.verifyDiscoveryRemoved(ctx))
}

func (controller *runtimeController) verifyDiscoveryRemoved(context.Context) error {
	controller.mutex.Lock()
	defer controller.mutex.Unlock()

	listenerErr := errors.Join(controller.listenerErrors...)
	_, err := os.Lstat(filepath.Join(controller.repository.Directory, localapi.DiscoveryFileName))
	if errors.Is(err, os.ErrNotExist) {
		return listenerErr
	}

	if err != nil {
		return errors.Join(listenerErr, err)
	}

	return errors.Join(listenerErr, errors.New("后台发现文件仍存在"))
}

func (shutdown runtimeBusinessShutdown) stopExternally(logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), runtimeShutdownTimeout)
	defer cancel()

	for _, stage := range []runtimeStopStage{
		{name: "会话及接口", timeout: runtimeSessionStopTimeout, stop: shutdown.stopSessions},
		{name: "受控 Sunshine", timeout: runtimeSunshineStopTimeout, stop: shutdown.stopCapture},
		{name: "内嵌 tsnet", timeout: runtimeNodeStopTimeout, stop: shutdown.stopNode},
	} {
		result := runRuntimeStopStage(ctx, stage)
		if result.Result != localapi.RuntimeStopSucceeded {
			logger.Warn("关闭后台资源失败", "stage", result.Name, "message", result.Message)
		}
	}
}

func stopResidualRuntime(_ context.Context, logger *slog.Logger, controller *runtimeController, stopControl func(context.Context) error) error {
	operation, started := controller.currentStop()
	if operation == nil {
		return nil
	}

	ctx, cancel := context.WithDeadline(context.Background(), started.Add(runtimeShutdownTimeout))
	defer cancel()

	select {
	case <-controller.stopRequested:
	case <-ctx.Done():
	}

	stages := []runtimeStopStage{
		{
			name:    "先前 core 与受控 Sunshine",
			timeout: runtimeSunshineStopTimeout,
			stop: func(stopCtx context.Context) error {
				if previous := controller.retrySource; previous != nil {
					actual, err := localapi.RuntimeProcessStart(previous.GetProcessId())
					if err != nil {
						return err
					}

					if actual == previous.GetProcessStartedAt() {
						return errors.New("先前后台服务进程尚未结束")
					}
				}

				return stopInstalledRuntimeSunshine(stopCtx)
			},
		},
		{name: "控制监听与发现文件", timeout: runtimeFinalStopTimeout, stop: func(stageCtx context.Context) error {
			return controller.stopRuntimeEndpoints(stageCtx, stopControl)
		}},
	}
	controller.saveRuntimeStop(ctx, logger, stages)

	return nil
}

func stopInstalledRuntimeSunshine(ctx context.Context) error {
	switch runtime.GOOS {
	case "darwin":
		layout, err := macdeploy.NewLayout("")
		if err != nil {
			return err
		}

		return macdeploy.StopInstalledSunshine(ctx, layout, macdeploy.InstalledSunshineStopOptions{})
	case "windows":
		executable, err := os.Executable()
		if err != nil {
			return err
		}

		return newInstalledWindowsSunshineControl(executable).Stop(ctx)
	default:
		return errors.New("无法核验当前平台的已安装 Sunshine")
	}
}
