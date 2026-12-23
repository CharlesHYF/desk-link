// 通过本机命名管道激活 Windows 后台服务并查询服务状态
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localapi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	// RuntimeActivationPipeName 是已安装后台服务的固定本机激活路径。
	RuntimeActivationPipeName = `\\.\pipe\DeskLink.Core.Activation`
	runtimeCoreServiceName    = "desk-link"
	runtimeActivationACL      = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GR;;;BU)"
	activationRetryInterval   = 100 * time.Millisecond
	activationPeerCloseLimit  = time.Second
	activationPeerPoll        = 10 * time.Millisecond
)

var peekRuntimePipe = windows.NewLazySystemDLL("kernel32.dll").NewProc("PeekNamedPipe")

type runtimePipeActivation struct {
	pipe      windows.Handle
	closeCtx  context.Context
	cancel    context.CancelFunc
	waitMutex sync.Mutex
	closeOnce sync.Once
	closeErr  error
}

// OpenRuntimeActivation 创建仅本机可访问的后台激活管道。
func OpenRuntimeActivation() (RuntimeActivation, error) {
	return openRuntimePipe(RuntimeActivationPipeName)
}

func openRuntimePipe(name string) (*runtimePipeActivation, error) {
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}

	descriptor, err := windows.SecurityDescriptorFromString(runtimeActivationACL)
	if err != nil {
		return nil, fmt.Errorf("组装后台激活管道权限失败: %w", err)
	}

	security := windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: descriptor,
	}
	pipe, err := windows.CreateNamedPipe(path,
		windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE|windows.FILE_FLAG_OVERLAPPED,
		windows.PIPE_TYPE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 0, 0, 0, &security)
	if err != nil {
		return nil, fmt.Errorf("创建后台激活管道失败: %w", err)
	}

	closeCtx, cancel := context.WithCancel(context.Background())

	return &runtimePipeActivation{
		pipe:     pipe,
		closeCtx: closeCtx,
		cancel:   cancel,
	}, nil
}

func (activation *runtimePipeActivation) Wait(ctx context.Context) (waitErr error) {
	activation.waitMutex.Lock()
	defer activation.waitMutex.Unlock()

	if err := activation.closeCtx.Err(); err != nil {
		return net.ErrClosed
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	stopClose := context.AfterFunc(activation.closeCtx, cancel)
	defer stopClose()

	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return fmt.Errorf("创建后台激活等待事件失败: %w", err)
	}

	defer func() { waitErr = errors.Join(waitErr, windows.CloseHandle(event)) }()

	connection := &windows.Overlapped{HEvent: event}
	connectErr := windows.ConnectNamedPipe(activation.pipe, connection)
	if errors.Is(connectErr, windows.ERROR_IO_PENDING) {
		connectErr = activation.waitConnection(waitCtx, connection)
	}

	if connectErr == nil || errors.Is(connectErr, windows.ERROR_PIPE_CONNECTED) || errors.Is(connectErr, windows.ERROR_NO_DATA) {
		connectErr = activation.closeConnection(waitCtx)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := activation.closeCtx.Err(); err != nil {
		return net.ErrClosed
	}

	if connectErr != nil {
		return fmt.Errorf("等待后台激活管道连接失败: %w", connectErr)
	}

	return nil
}

func (activation *runtimePipeActivation) waitConnection(ctx context.Context, connection *windows.Overlapped) error {
	cancelResult := make(chan error, 1)
	stop := context.AfterFunc(ctx, func() {
		err := windows.CancelIoEx(activation.pipe, connection)
		if errors.Is(err, windows.ERROR_NOT_FOUND) {
			err = nil
		}

		cancelResult <- err
	})

	// 读取异步操作的最终结果后再释放 OVERLAPPED 和事件句柄。
	var completedBytes uint32
	err := windows.GetOverlappedResult(activation.pipe, connection, &completedBytes, true)
	if !stop() {
		cancelErr := <-cancelResult
		if cancelErr != nil {
			return errors.Join(err, fmt.Errorf("取消后台激活管道等待失败: %w", cancelErr))
		}
	}

	return err
}

func (activation *runtimePipeActivation) closeConnection(ctx context.Context) (closeErr error) {
	defer func() { closeErr = errors.Join(closeErr, windows.DisconnectNamedPipe(activation.pipe)) }()

	// 保持连接直到客户端关闭句柄，以便客户端核验服务端所有者。
	deadline := time.NewTimer(activationPeerCloseLimit)
	defer deadline.Stop()
	ticker := time.NewTicker(activationPeerPoll)
	defer ticker.Stop()
	for {
		result, _, err := peekRuntimePipe.Call(uintptr(activation.pipe), 0, 0, 0, 0, 0)
		if result == 0 {
			if errors.Is(err, windows.ERROR_BROKEN_PIPE) || errors.Is(err, windows.ERROR_NO_DATA) ||
				errors.Is(err, windows.ERROR_PIPE_NOT_CONNECTED) {
				return nil
			}

			return fmt.Errorf("检查后台激活管道连接失败: %w", err)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return nil
		case <-ticker.C:
		}
	}
}

func (activation *runtimePipeActivation) Close() error {
	activation.closeOnce.Do(func() {
		activation.cancel()
		activation.waitMutex.Lock()
		defer activation.waitMutex.Unlock()

		activation.closeErr = windows.CloseHandle(activation.pipe)
	})

	return activation.closeErr
}

// ActivateRuntime 连接受信本机管道并立即关闭连接，等待期间响应 ctx 取消。
func ActivateRuntime(ctx context.Context) error {
	return activateRuntimePipe(ctx, RuntimeActivationPipeName)
}

func activateRuntimePipe(ctx context.Context, name string) error {
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}

	ticker := time.NewTicker(activationRetryInterval)
	defer ticker.Stop()

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		pipe, err := windows.CreateFile(path, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING,
			windows.SECURITY_SQOS_PRESENT|windows.SECURITY_ANONYMOUS, 0)
		if err == nil {
			trustErr := verifyRuntimePipeOwner(pipe)

			return errors.Join(trustErr, windows.CloseHandle(pipe), ctx.Err())
		}

		if !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) && !errors.Is(err, windows.ERROR_PIPE_BUSY) {
			return fmt.Errorf("连接后台激活管道失败: %w", err)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func verifyRuntimePipeOwner(pipe windows.Handle) error {
	descriptor, err := windows.GetSecurityInfo(pipe, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("读取后台激活管道所有者失败: %w", err)
	}

	owner, _, err := descriptor.Owner()
	if err != nil {
		return fmt.Errorf("解析后台激活管道所有者失败: %w", err)
	}

	if !isRuntimeSystemOwner(owner) {
		return errors.New("后台激活管道所有者不可信")
	}

	return nil
}

// QueryRuntimeService 以只读权限查询后台服务，包括尚未完成的启动与停止。
func QueryRuntimeService() (RuntimeServiceStatus, error) {
	return queryRuntimeService(runtimeCoreServiceName)
}

func queryRuntimeService(name string) (status RuntimeServiceStatus, queryErr error) {
	manager, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return RuntimeServiceStatus{}, fmt.Errorf("连接服务控制管理器失败: %w", err)
	}

	defer func() { queryErr = errors.Join(queryErr, windows.CloseServiceHandle(manager)) }()

	namePointer, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return RuntimeServiceStatus{}, err
	}

	handle, err := windows.OpenService(manager, namePointer, windows.SERVICE_QUERY_STATUS)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return RuntimeServiceStatus{}, nil
	}

	if err != nil {
		return RuntimeServiceStatus{}, fmt.Errorf("打开后台服务状态失败: %w", err)
	}

	service := mgr.Service{Handle: handle}
	defer func() { queryErr = errors.Join(queryErr, service.Close()) }()

	nativeStatus, err := service.Query()
	if err != nil {
		return RuntimeServiceStatus{}, fmt.Errorf("查询后台服务状态失败: %w", err)
	}

	return RuntimeServiceStatus{
		IsInstalled: true,
		IsRunning:   nativeStatus.State != svc.Stopped,
		ProcessID:   int64(nativeStatus.ProcessId),
	}, nil
}
