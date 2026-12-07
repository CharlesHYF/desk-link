// 通过 Windows 服务控制管理器创建、查询、启动、停止与删除服务
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package winsys

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	// servicePollInterval 是等待服务状态变化时的轮询间隔。
	servicePollInterval = 200 * time.Millisecond
	// serviceDefaultWaitTimeout 是调用方的 ctx 没有截止时间时，等待服务状态变化的最长时间。
	serviceDefaultWaitTimeout = 30 * time.Second
	// serviceQueryAccess 是查询服务状态与配置所需的最小访问权限。
	serviceQueryAccess = windows.SERVICE_QUERY_STATUS | windows.SERVICE_QUERY_CONFIG
)

// serviceController 通过 SCM 管理服务，每次调用单独连接并在返回前关闭句柄。
type serviceController struct{}

// newServiceController 创建 Windows 服务控制器。
func newServiceController() *serviceController {
	return &serviceController{}
}

// Query 查询服务状态与可执行文件路径，服务不存在时返回 ServiceStateNotFound。
func (serviceController) Query(name string) (ServiceStatus, error) {
	manager, err := connectManager(windows.SC_MANAGER_CONNECT)
	if err != nil {
		return ServiceStatus{}, err
	}
	defer manager.Disconnect()

	service, err := openService(manager, name, serviceQueryAccess)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return ServiceStatus{State: ServiceStateNotFound}, nil
	}

	if err != nil {
		return ServiceStatus{}, fmt.Errorf("打开服务 %s 失败: %w", name, mapAccessDenied(err))
	}
	defer service.Close()

	status, err := service.Query()
	if err != nil {
		return ServiceStatus{}, fmt.Errorf("查询服务 %s 状态失败: %w", name, mapAccessDenied(err))
	}

	config, err := service.Config()
	if err != nil {
		return ServiceStatus{}, fmt.Errorf("读取服务 %s 配置失败: %w", name, mapAccessDenied(err))
	}

	return ServiceStatus{
		State:      convertServiceState(status.State),
		BinaryPath: parseServiceBinaryPath(config.BinaryPathName),
		StartType:  convertStartTypeFromSCM(config.StartType),
	}, nil
}

// Create 按 spec.StartType 创建 LocalSystem 服务，同名服务已存在时返回 ErrServiceExists。
func (serviceController) Create(spec ServiceSpec) error {
	manager, err := connectManager(windows.SC_MANAGER_ALL_ACCESS)
	if err != nil {
		return err
	}
	defer manager.Disconnect()

	config := mgr.Config{
		DisplayName:  spec.DisplayName,
		Description:  spec.Description,
		StartType:    convertStartTypeToSCM(spec.StartType),
		ErrorControl: mgr.ErrorNormal,
	}

	service, err := manager.CreateService(spec.Name, spec.BinaryPath, config, spec.Args...)
	if errors.Is(err, windows.ERROR_SERVICE_EXISTS) {
		return fmt.Errorf("创建服务 %s 失败: %w", spec.Name, ErrServiceExists)
	}

	if err != nil {
		return fmt.Errorf("创建服务 %s 失败: %w", spec.Name, mapAccessDenied(err))
	}

	return service.Close()
}

// UpdateConfig 更新已有服务的显示名、描述、启动命令行与启动类型。
func (serviceController) UpdateConfig(spec ServiceSpec) error {
	manager, err := connectManager(windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer manager.Disconnect()

	service, err := openService(manager, spec.Name, windows.SERVICE_CHANGE_CONFIG|windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		return fmt.Errorf("打开服务 %s 失败: %w", spec.Name, mapAccessDenied(err))
	}
	defer service.Close()

	config, err := service.Config()
	if err != nil {
		return fmt.Errorf("读取服务 %s 配置失败: %w", spec.Name, mapAccessDenied(err))
	}

	config.BinaryPathName = buildServiceCommandLine(spec.BinaryPath, spec.Args)
	config.DisplayName = spec.DisplayName
	config.Description = spec.Description
	config.StartType = convertStartTypeToSCM(spec.StartType)

	if err := service.UpdateConfig(config); err != nil {
		return fmt.Errorf("更新服务 %s 配置失败: %w", spec.Name, mapAccessDenied(err))
	}

	return nil
}

// Start 启动服务并轮询到 running，服务提前退出或 ctx 超时时返回错误。
func (serviceController) Start(ctx context.Context, name string) error {
	waitCtx, cancel := withDefaultTimeout(ctx)
	defer cancel()

	manager, err := connectManager(windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer manager.Disconnect()

	service, err := openService(manager, name, windows.SERVICE_START|windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return fmt.Errorf("打开服务 %s 失败: %w", name, mapAccessDenied(err))
	}
	defer service.Close()

	if err := service.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return fmt.Errorf("启动服务 %s 失败: %w", name, mapAccessDenied(err))
	}

	for {
		status, err := service.Query()
		if err != nil {
			return fmt.Errorf("查询服务 %s 状态失败: %w", name, err)
		}

		if status.State == svc.Running {
			return nil
		}

		if status.State == svc.Stopped {
			return fmt.Errorf("服务 %s 启动后已退出，退出码 %d", name, status.Win32ExitCode)
		}

		if err := waitForNextPoll(waitCtx); err != nil {
			return fmt.Errorf("等待服务 %s 进入运行状态失败: %w", name, err)
		}
	}
}

// Stop 发送停止请求并轮询到 stopped，服务不存在或已停止时返回 nil。
func (serviceController) Stop(ctx context.Context, name string) error {
	waitCtx, cancel := withDefaultTimeout(ctx)
	defer cancel()

	manager, err := connectManager(windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer manager.Disconnect()

	service, err := openService(manager, name, windows.SERVICE_STOP|windows.SERVICE_QUERY_STATUS)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("打开服务 %s 失败: %w", name, mapAccessDenied(err))
	}
	defer service.Close()

	for {
		status, err := service.Query()
		if err != nil {
			return fmt.Errorf("查询服务 %s 状态失败: %w", name, err)
		}

		if status.State == svc.Stopped {
			return nil
		}

		if status.State != svc.StopPending {
			if _, err := service.Control(svc.Stop); err != nil && !isServiceStopRetryable(err) {
				return fmt.Errorf("停止服务 %s 失败: %w", name, mapAccessDenied(err))
			}
		}

		if err := waitForNextPoll(waitCtx); err != nil {
			return fmt.Errorf("等待服务 %s 停止失败: %w", name, err)
		}
	}
}

// Delete 标记服务删除并轮询到它从 SCM 消失，服务不存在时返回 nil。
func (serviceController) Delete(ctx context.Context, name string) error {
	waitCtx, cancel := withDefaultTimeout(ctx)
	defer cancel()

	manager, err := connectManager(windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer manager.Disconnect()

	if err := markServiceForDelete(manager, name); err != nil {
		return err
	}

	for {
		probe, err := openService(manager, name, windows.SERVICE_QUERY_STATUS)
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("检查服务 %s 是否已删除失败: %w", name, mapAccessDenied(err))
		}

		probe.Close()

		if err := waitForNextPoll(waitCtx); err != nil {
			return fmt.Errorf("等待服务 %s 从 SCM 消失失败: %w", name, err)
		}
	}
}

// markServiceForDelete 调用 DeleteService 标记删除，服务不存在或已标记删除时视为成功。
func markServiceForDelete(manager *mgr.Mgr, name string) error {
	service, err := openService(manager, name, windows.DELETE)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("打开服务 %s 失败: %w", name, mapAccessDenied(err))
	}
	defer service.Close()

	err = service.Delete()

	if err != nil && !errors.Is(err, windows.ERROR_SERVICE_MARKED_FOR_DELETE) && !errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return fmt.Errorf("删除服务 %s 失败: %w", name, mapAccessDenied(err))
	}

	return nil
}

// connectManager 以指定权限连接本机 SCM。
func connectManager(access uint32) (*mgr.Mgr, error) {
	handle, err := windows.OpenSCManager(nil, nil, access)
	if err != nil {
		return nil, fmt.Errorf("连接服务控制管理器失败: %w", mapAccessDenied(err))
	}

	return &mgr.Mgr{Handle: handle}, nil
}

// openService 以指定权限打开服务，错误原样返回供调用方判断是否不存在。
func openService(manager *mgr.Mgr, name string, access uint32) (*mgr.Service, error) {
	namePointer, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}

	handle, err := windows.OpenService(manager.Handle, namePointer, access)
	if err != nil {
		return nil, err
	}

	return &mgr.Service{Name: name, Handle: handle}, nil
}

// convertServiceState 把 SCM 状态转换为 ServiceState，暂停相关状态按运行中处理。
func convertServiceState(state svc.State) ServiceState {
	switch state {
	case svc.Stopped:
		return ServiceStateStopped
	case svc.StartPending:
		return ServiceStateStartPending
	case svc.StopPending:
		return ServiceStateStopPending
	default:
		return ServiceStateRunning
	}
}

// convertStartTypeToSCM 把启动类型转换为 SCM 取值，手动对应按需启动，其余按自动处理。
func convertStartTypeToSCM(startType ServiceStartType) uint32 {
	if startType == ServiceStartManual {
		return mgr.StartManual
	}

	return mgr.StartAutomatic
}

// convertStartTypeFromSCM 把 SCM 启动类型转换为 ServiceStartType，只有手动按手动返回。
func convertStartTypeFromSCM(startType uint32) ServiceStartType {
	if startType == mgr.StartManual {
		return ServiceStartManual
	}

	return ServiceStartAutomatic
}

// isServiceStopRetryable 判断发送停止请求的失败是否属于服务正在切换状态，可在下一轮轮询重试。
func isServiceStopRetryable(err error) bool {
	return errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) || errors.Is(err, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL)
}

// withDefaultTimeout 在 ctx 没有截止时间时附加默认等待超时。
func withDefaultTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return context.WithCancel(ctx)
	}

	return context.WithTimeout(ctx, serviceDefaultWaitTimeout)
}

// waitForNextPoll 等待一个轮询间隔，ctx 结束时返回其错误。
func waitForNextPoll(ctx context.Context) error {
	timer := time.NewTimer(servicePollInterval)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
