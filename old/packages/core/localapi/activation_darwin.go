// 通过 launchd 交付的本地 socket 唤醒已安装的后台服务
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localapi

// int desklink_activation_fd(int *primary);
import "C"

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// RuntimeActivationSocketPath 是由系统 launchd 管理的固定激活路径。
const RuntimeActivationSocketPath = "/Library/Application Support/DeskLink/core-activate.sock"

const runtimeCoreLaunchdTarget = "system/com.desklink.core"

type runtimeUnixActivation struct {
	*net.UnixListener
}

// OpenRuntimeActivation 接管系统交付的既有本地监听描述符。
func OpenRuntimeActivation() (RuntimeActivation, error) {
	var descriptor C.int
	result := C.desklink_activation_fd(&descriptor)
	if result < 0 {
		return nil, errors.New("后台激活 socket 描述符数量不正确")
	}

	if result > 0 {
		return nil, fmt.Errorf("接管后台激活 socket 失败: %w", syscall.Errno(result))
	}

	file := os.NewFile(uintptr(descriptor), "desklink-runtime-activation")
	if file == nil {
		return nil, errors.New("后台激活 socket 描述符不可用")
	}

	defer func() { _ = file.Close() }()

	listener, err := net.FileListener(file)
	if err != nil {
		return nil, err
	}

	unixListener, isUnix := listener.(*net.UnixListener)
	if !isUnix || unixListener.Addr().String() != RuntimeActivationSocketPath {
		_ = listener.Close()

		return nil, errors.New("后台激活 socket 路径不匹配")
	}

	unixListener.SetUnlinkOnClose(false)

	return &runtimeUnixActivation{UnixListener: unixListener}, nil
}

func (activation *runtimeUnixActivation) Wait(ctx context.Context) error {
	deadline, _ := ctx.Deadline()
	if err := activation.SetDeadline(deadline); err != nil {
		return err
	}

	interrupted := make(chan struct{})
	interrupt := context.AfterFunc(ctx, func() {
		_ = activation.SetDeadline(time.Now())
		close(interrupted)
	})
	defer func() {
		if !interrupt() {
			<-interrupted
		}
	}()

	connection, err := activation.AcceptUnix()
	if ctx.Err() != nil {
		if connection != nil {
			_ = connection.Close()
		}

		return ctx.Err()
	}

	if err != nil {
		return err
	}

	return connection.Close()
}

// ActivateRuntime 连接固定的本地 socket 并立即关闭客户端连接。
func ActivateRuntime(ctx context.Context) error {
	var dialer net.Dialer
	connection, err := dialer.DialContext(ctx, "unix", RuntimeActivationSocketPath)
	if err != nil {
		return err
	}

	return connection.Close()
}

// QueryRuntimeService 查询已安装系统 job，查不到进程时仍区分注册状态。
func QueryRuntimeService() (RuntimeServiceStatus, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	command := exec.CommandContext(ctx, "/bin/launchctl", "print", runtimeCoreLaunchdTarget)
	command.Env = append(os.Environ(), "LC_ALL=C")
	output, err := command.CombinedOutput()
	if err != nil {
		if strings.Contains(string(output), "Could not find service") || strings.Contains(string(output), "No such process") {
			return RuntimeServiceStatus{}, nil
		}

		return RuntimeServiceStatus{}, fmt.Errorf("无法核验 macOS 后台服务状态: %w", err)
	}

	status := RuntimeServiceStatus{IsInstalled: true}
	var hasState bool
	for _, line := range strings.Split(string(output), "\n") {
		if state, isState := strings.CutPrefix(line, "\tstate = "); isState {
			status.IsRunning = state != "not running" && state != "waiting"
			hasState = true
		}

		if value, isPID := strings.CutPrefix(line, "\tpid = "); isPID {
			status.ProcessID, err = strconv.ParseInt(value, 10, 64)
			if err != nil {
				return RuntimeServiceStatus{}, fmt.Errorf("无法解析后台进程编号: %w", err)
			}

			status.IsRunning = true
		}
	}

	if !hasState {
		return RuntimeServiceStatus{}, errors.New("无法从 launchd 核验后台服务状态")
	}

	return status, nil
}
