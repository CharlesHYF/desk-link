//go:build windows

// 通过 Windows 服务控制管理器启停 Sunshine 系统服务
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package sunshine

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// windowsServiceControl 用 SCM 控制一个按名称注册的 Windows 服务。
type windowsServiceControl struct {
	name         string
	waitTimeout  time.Duration
	pollInterval time.Duration
}

// NewWindowsServiceControl 创建 Windows 服务控制，Start 等到 Running，Stop 等到 Stopped。
func NewWindowsServiceControl(name string) ServiceControl {
	return &windowsServiceControl{
		name:         name,
		waitTimeout:  serviceWaitTimeout,
		pollInterval: servicePollInterval,
	}
}

// Name 返回服务名，用于错误信息。
func (control *windowsServiceControl) Name() string {
	return control.name
}

// Start 启动服务并等到进入 Running，服务正在停止时先等它停稳。
func (control *windowsServiceControl) Start(ctx context.Context) error {
	waitCtx, cancel := context.WithTimeout(ctx, control.waitTimeout)
	defer cancel()

	return control.withService(func(service *mgr.Service) error {
		status, err := service.Query()

		if err != nil {
			return fmt.Errorf("查询服务 %s 状态失败: %w", control.name, err)
		}

		if status.State == svc.Running {
			return nil
		}

		if status.State == svc.StopPending {
			if err := control.waitState(waitCtx, service, svc.Stopped); err != nil {
				return err
			}

			status.State = svc.Stopped
		}

		if status.State == svc.Stopped {
			if err := service.Start(); err != nil {
				return fmt.Errorf("启动服务 %s 失败: %w", control.name, err)
			}
		}

		return control.waitState(waitCtx, service, svc.Running)
	})
}

// Stop 发送停止控制码并等到 Stopped，服务已停止时返回 nil。
func (control *windowsServiceControl) Stop(ctx context.Context) error {
	waitCtx, cancel := context.WithTimeout(ctx, control.waitTimeout)
	defer cancel()

	return control.withService(func(service *mgr.Service) error {
		status, err := service.Query()

		if err != nil {
			return fmt.Errorf("查询服务 %s 状态失败: %w", control.name, err)
		}

		if status.State == svc.Stopped {
			return nil
		}

		if status.State != svc.StopPending {
			if _, err := service.Control(svc.Stop); err != nil {
				return fmt.Errorf("停止服务 %s 失败: %w", control.name, err)
			}
		}

		return control.waitState(waitCtx, service, svc.Stopped)
	})
}

// withService 连接 SCM 并打开服务，执行完 action 后释放句柄。
func (control *windowsServiceControl) withService(action func(service *mgr.Service) error) error {
	manager, err := mgr.Connect()

	if err != nil {
		return fmt.Errorf("连接服务控制管理器失败: %w", err)
	}

	defer func() {
		_ = manager.Disconnect()
	}()

	service, err := manager.OpenService(control.name)

	if err != nil {
		return fmt.Errorf("打开服务 %s 失败: %w", control.name, err)
	}

	defer func() {
		_ = service.Close()
	}()

	return action(service)
}

// waitState 轮询服务状态直到进入 wantStates 之一，ctx 到期时返回错误。
func (control *windowsServiceControl) waitState(ctx context.Context, service *mgr.Service, wantStates ...svc.State) error {
	ticker := time.NewTicker(control.pollInterval)
	defer ticker.Stop()

	for {
		status, err := service.Query()

		if err != nil {
			return fmt.Errorf("查询服务 %s 状态失败: %w", control.name, err)
		}

		for _, wantState := range wantStates {
			if status.State == wantState {
				return nil
			}
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("等待服务 %s 进入目标状态被中断: %w", control.name, ctx.Err())
		case <-ticker.C:
		}
	}
}
