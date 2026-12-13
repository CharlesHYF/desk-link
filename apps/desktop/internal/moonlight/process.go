// 启动 Moonlight 串流进程并提供等待与终止操作
// 创建日期：2026-12-05
// 修改日期：2026-12-11

package moonlight

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"time"
)

// defaultLaunchGrace 是启动后判定失败的观察时长，期间以非零状态退出视为启动失败。
const defaultLaunchGrace = 3 * time.Second

// defaultStopGrace 是请求终止后等待进程自行退出的时长，超时后强制结束。
const defaultStopGrace = 3 * time.Second

// StreamProcess 是运行中的 Moonlight 串流进程。
type StreamProcess struct {
	command   *exec.Cmd
	done      chan struct{}
	exitError error
	stopGrace time.Duration
	stopOnce  sync.Once
	isStopped bool
	stopMutex sync.Mutex
}

// streamFixedArgs 是每次串流都传入的参数：窗口化启动，窗口有焦点且鼠标已捕获时把 Win 与 Command 等系统键发给被控端。
var streamFixedArgs = []string{
	"--display-mode",
	"windowed",
	"--capture-system-keys",
	"always",
}

// Stream 执行 <bin> stream <address> <appName> [固定参数...] [extraArgs...]，extraArgs 追加在 appName 之后，启动失败返回 ErrStreamLaunchFailed。
// 进程在启动观察时长内以非零状态退出也算启动失败；退出码为 0 视为已正常结束，返回的句柄 Wait 立即返回。
func (launcher *Launcher) Stream(ctx context.Context, address string, appName string, extraArgs []string) (*StreamProcess, error) {
	if err := launcher.EnsureConfigDir(); err != nil {
		return nil, err
	}

	// 调用方已取消时不启动进程，否则 Moonlight 窗口会先弹出再被关闭。
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("启动串流被取消: %w", err)
	}

	arguments := append([]string{"stream", address, appName}, streamFixedArgs...)
	arguments = append(arguments, extraArgs...)
	command := exec.Command(launcher.options.BinaryPath, arguments...)
	command.Dir = launcher.options.ConfigDir
	logFile := launcher.openOutputLog()

	if logFile != nil {
		command.Stdout = logFile
		command.Stderr = logFile
	}

	err := command.Start()

	// 子进程持有日志文件的独立句柄，启动后关闭本进程的句柄不影响子进程写入。
	if logFile != nil {
		_ = logFile.Close()
	}

	if err != nil {
		return nil, fmt.Errorf("启动 Moonlight 串流失败: %w: %w", ErrStreamLaunchFailed, err)
	}

	process := &StreamProcess{
		command:   command,
		done:      make(chan struct{}),
		stopGrace: launcher.stopGrace,
	}

	go process.waitExit()

	timer := time.NewTimer(launcher.launchGrace)
	defer timer.Stop()

	select {
	case <-process.done:
		if process.exitError != nil {
			return nil, fmt.Errorf("串流进程提前退出: %w: %w", ErrStreamLaunchFailed, process.exitError)
		}

		return process, nil
	case <-timer.C:
		return process, nil
	case <-ctx.Done():
		_ = process.Stop()

		return nil, fmt.Errorf("启动串流被取消: %w", ctx.Err())
	}
}

// waitExit 等待进程退出并记录退出结果。
func (process *StreamProcess) waitExit() {
	process.exitError = process.command.Wait()
	close(process.done)
}

// Wait 阻塞到进程退出，正常退出或被 Stop 终止返回 nil，其余情况返回退出错误。
func (process *StreamProcess) Wait() error {
	<-process.done

	process.stopMutex.Lock()
	isStopped := process.isStopped
	process.stopMutex.Unlock()

	if isStopped {
		return nil
	}

	return process.exitError
}

// Stop 终止进程并等待其退出，先请求正常结束，超过等待时长后强制结束，可重复调用。
func (process *StreamProcess) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), process.stopGrace+defaultStopGrace)
	defer cancel()

	return process.StopWithContext(ctx)
}

// StopWithContext 使用启动时的进程句柄请求结束，并限时核验实际停止。
func (process *StreamProcess) StopWithContext(ctx context.Context) error {
	process.stopOnce.Do(func() {
		process.stopMutex.Lock()
		process.isStopped = true
		process.stopMutex.Unlock()

		select {
		case <-process.done:
			return
		default:
		}

		process.requestStop()
	})

	timer := time.NewTimer(process.stopGrace)
	defer timer.Stop()

	select {
	case <-process.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}

	if err := process.command.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("强制结束 Moonlight 失败: %w", err)
	}

	select {
	case <-process.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// requestStop 请求进程正常结束，Windows 不支持信号，直接强制结束。
func (process *StreamProcess) requestStop() {
	if runtime.GOOS == "windows" {
		_ = process.command.Process.Kill()

		return
	}

	err := process.command.Process.Signal(syscall.SIGTERM)

	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		_ = process.command.Process.Kill()
	}
}
