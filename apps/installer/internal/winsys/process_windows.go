// 枚举进程并结束可执行文件位于指定目录下的进程
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package winsys

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// processExitWaitMillis 是结束进程后等待其真正退出的最长毫秒数。
	processExitWaitMillis = 5000
	// processTerminateExitCode 是强制结束进程时设置的退出码。
	processTerminateExitCode = 1
	// processImagePathBufferSize 是读取进程映像路径的缓冲区字符数，覆盖长路径上限。
	processImagePathBufferSize = 32768
)

// processController 通过 Toolhelp 快照枚举并结束进程。
type processController struct{}

// newProcessController 创建 Windows 进程控制器。
func newProcessController() *processController {
	return &processController{}
}

// TerminateUnderDir 结束映像位于 dir 下的进程，排除自身，返回已结束的进程；个别进程结束失败时继续处理其余进程并汇总错误。
func (processController) TerminateUnderDir(ctx context.Context, dir string) ([]ProcessInfo, error) {
	processIDs, err := listProcessIDs()
	if err != nil {
		return nil, err
	}

	selfPID := uint32(os.Getpid())
	terminated := []ProcessInfo{}
	failures := []error{}

	for _, processID := range processIDs {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)

			break
		}

		if processID == selfPID {
			continue
		}

		imagePath, err := queryProcessImagePath(processID)
		if err != nil || !IsPathUnderDir(imagePath, dir) {
			continue
		}

		if err := terminateProcess(processID); err != nil {
			failures = append(failures, fmt.Errorf("结束进程 %d(%s)失败: %w", processID, imagePath, mapAccessDenied(err)))

			continue
		}

		terminated = append(terminated, ProcessInfo{PID: processID, ImagePath: imagePath})
	}

	return terminated, errors.Join(failures...)
}

// listProcessIDs 通过 Toolhelp 快照获取当前全部进程号。
func listProcessIDs() ([]uint32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("创建进程快照失败: %w", err)
	}
	defer windows.CloseHandle(snapshot)

	entry := windows.ProcessEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))

	if err := windows.Process32First(snapshot, &entry); err != nil {
		return nil, fmt.Errorf("读取进程快照失败: %w", err)
	}

	processIDs := []uint32{}

	for {
		processIDs = append(processIDs, entry.ProcessID)

		if err := windows.Process32Next(snapshot, &entry); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				return processIDs, nil
			}

			return nil, fmt.Errorf("读取进程快照失败: %w", err)
		}
	}
}

// queryProcessImagePath 读取进程的可执行文件完整路径，无权限或进程已退出时返回错误。
func queryProcessImagePath(processID uint32) (string, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, processID)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)

	buffer := make([]uint16, processImagePathBufferSize)
	size := uint32(len(buffer))

	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return "", err
	}

	return syscall.UTF16ToString(buffer[:size]), nil
}

// terminateProcess 强制结束进程并等待其退出，进程在等待前已退出时视为成功。
func terminateProcess(processID uint32) error {
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, processID)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil
	}

	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)

	if err := windows.TerminateProcess(handle, processTerminateExitCode); err != nil {
		return err
	}

	waitResult, err := windows.WaitForSingleObject(handle, processExitWaitMillis)
	if err != nil {
		return err
	}

	if waitResult == uint32(windows.WAIT_TIMEOUT) {
		return fmt.Errorf("等待进程退出超过 %s", time.Duration(processExitWaitMillis)*time.Millisecond)
	}

	return nil
}
