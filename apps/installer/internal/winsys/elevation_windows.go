// 检测管理员权限、以管理员身份重新启动程序，以及以普通权限启动程序
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package winsys

import (
	"errors"
	"fmt"
	"os/exec"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

const (
	// elevationVerb 是 ShellExecute 触发 UAC 提权的动作名。
	elevationVerb = "runas"
	// shellExecuteVerbOpen 是 IShellDispatch2.ShellExecute 打开文件的动作名。
	shellExecuteVerbOpen = "open"
	// shellApplicationProgID 是 Shell.Application COM 对象的 ProgID。
	shellApplicationProgID = "Shell.Application"
	// shellWindowsDesktopClass 对应 SWC_DESKTOP，表示查找桌面窗口。
	shellWindowsDesktopClass int32 = 8
	// shellWindowsNeedDispatch 对应 SWFO_NEEDDISPATCH，要求返回窗口的 IDispatch。
	shellWindowsNeedDispatch int32 = 1
	// shellShowNormal 对应 SW_SHOWNORMAL，正常显示窗口。
	shellShowNormal int32 = 1
	// explorerExecutable 是桌面 Shell 回退启动时使用的程序。
	explorerExecutable = "explorer.exe"
)

// IsElevated 判断当前进程是否以管理员权限运行。
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// RelaunchElevated 通过 ShellExecute 的 runas 动作以管理员身份启动程序，用户在 UAC 中取消时返回包装了 ErrAccessDenied 的错误。
func RelaunchElevated(exePath string, args []string) error {
	verbPointer, err := windows.UTF16PtrFromString(elevationVerb)
	if err != nil {
		return fmt.Errorf("转换提权动作失败: %w", err)
	}

	filePointer, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return fmt.Errorf("转换程序路径 %s 失败: %w", exePath, err)
	}

	var argsPointer *uint16

	if len(args) > 0 {
		argsPointer, err = windows.UTF16PtrFromString(buildCommandLineArgs(args))
		if err != nil {
			return fmt.Errorf("转换启动参数失败: %w", err)
		}
	}

	if err := windows.ShellExecute(0, verbPointer, filePointer, argsPointer, nil, windows.SW_NORMAL); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return fmt.Errorf("用户取消了管理员授权: %w", errors.Join(ErrAccessDenied, err))
		}

		return fmt.Errorf("以管理员身份启动 %s 失败: %w", exePath, err)
	}

	return nil
}

// LaunchUnelevated 经桌面 Shell 的 IShellDispatch2.ShellExecute 以登录用户的普通权限启动程序，失败时退回 explorer.exe。
func LaunchUnelevated(exePath string, args []string) error {
	shellErr := launchViaDesktopShell(exePath, args)
	if shellErr == nil {
		return nil
	}

	if len(args) > 0 {
		return fmt.Errorf("经桌面 Shell 启动 %s 失败且带参数时无法退回 explorer.exe: %w", exePath, shellErr)
	}

	if err := exec.Command(explorerExecutable, exePath).Start(); err != nil {
		return fmt.Errorf("经 explorer.exe 启动 %s 失败: %w", exePath, errors.Join(shellErr, err))
	}

	return nil
}

// launchViaDesktopShell 查找桌面窗口的 Shell 视图并调用其 Application 的 ShellExecute。
func launchViaDesktopShell(exePath string, args []string) error {
	return withCOM(func() error {
		shellUnknown, err := oleutil.CreateObject(shellApplicationProgID)
		if err != nil {
			return fmt.Errorf("创建 Shell.Application 对象失败: %w", err)
		}
		defer shellUnknown.Release()

		shell, err := shellUnknown.QueryInterface(ole.IID_IDispatch)
		if err != nil {
			return fmt.Errorf("获取 Shell.Application 接口失败: %w", err)
		}
		defer shell.Release()

		shellWindowsVariant, err := oleutil.CallMethod(shell, "Windows")
		if err != nil {
			return fmt.Errorf("获取 Shell 窗口集合失败: %w", err)
		}
		defer shellWindowsVariant.Clear()

		location := ole.VARIANT{VT: ole.VT_I4}
		locationRoot := ole.VARIANT{VT: ole.VT_EMPTY}

		var windowHandle int32

		desktopVariant, err := oleutil.CallMethod(shellWindowsVariant.ToIDispatch(), "FindWindowSW", &location, &locationRoot, shellWindowsDesktopClass, &windowHandle, shellWindowsNeedDispatch)
		if err != nil {
			return fmt.Errorf("查找桌面窗口失败: %w", err)
		}
		defer desktopVariant.Clear()

		documentVariant, err := oleutil.GetProperty(desktopVariant.ToIDispatch(), "Document")
		if err != nil {
			return fmt.Errorf("读取桌面 Shell 视图失败: %w", err)
		}
		defer documentVariant.Clear()

		applicationVariant, err := oleutil.GetProperty(documentVariant.ToIDispatch(), "Application")
		if err != nil {
			return fmt.Errorf("读取桌面 Shell 应用对象失败: %w", err)
		}
		defer applicationVariant.Clear()

		_, err = oleutil.CallMethod(applicationVariant.ToIDispatch(), "ShellExecute", exePath, buildCommandLineArgs(args), "", shellExecuteVerbOpen, shellShowNormal)
		if err != nil {
			return fmt.Errorf("经桌面 Shell 启动 %s 失败: %w", exePath, err)
		}

		return nil
	})
}
