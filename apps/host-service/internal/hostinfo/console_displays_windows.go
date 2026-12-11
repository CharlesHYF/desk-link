// Windows 服务在会话 0 中改为以控制台用户身份启动查询进程获取显示器
// 创建日期：2026-12-11
// 修改日期：2026-12-11

package hostinfo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// consoleDisplayCacheDuration 是控制台会话显示器结果的复用时长，避免每秒轮询都启动一次查询进程。
const consoleDisplayCacheDuration = 3 * time.Second

// invalidConsoleSessionID 是 WTSGetActiveConsoleSessionId 没有控制台会话时的返回值。
const invalidConsoleSessionID = 0xFFFFFFFF

// serviceSessionID 是 Windows 服务运行的会话，这个会话没有显示器，QueryDisplayConfig 返回 0 条路径。
const serviceSessionID = 0

// SelectDisplayLister 在服务运行于会话 0 时返回控制台会话查询函数，其他情况返回 nil 使用 display.List。
func SelectDisplayLister() DisplayLister {
	var sessionID uint32

	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &sessionID); err != nil {
		slog.Warn("读取当前进程会话失败，直接查询显示器", "error", err)

		return nil
	}

	if sessionID != serviceSessionID {
		return nil
	}

	executablePath, err := os.Executable()

	if err != nil {
		slog.Warn("获取当前程序路径失败，直接查询显示器", "error", err)

		return nil
	}

	return newConsoleDisplayLister(func(ctx context.Context) ([]byte, error) {
		return runInConsoleSession(ctx, executablePath, ListDisplaysCommand)
	}, consoleDisplayCacheDuration, time.Now)
}

// runInConsoleSession 以当前控制台登录用户的身份运行程序并返回标准输出，没有登录用户时返回错误。
func runInConsoleSession(ctx context.Context, executablePath string, args ...string) ([]byte, error) {
	sessionID := windows.WTSGetActiveConsoleSessionId()

	if sessionID == invalidConsoleSessionID {
		return nil, errors.New("没有活动的控制台会话")
	}

	var userToken windows.Token

	if err := windows.WTSQueryUserToken(sessionID, &userToken); err != nil {
		return nil, fmt.Errorf("获取控制台用户令牌失败: %w", err)
	}

	defer func() { _ = userToken.Close() }()

	command := exec.CommandContext(ctx, executablePath, args...)
	command.SysProcAttr = &syscall.SysProcAttr{
		Token:         syscall.Token(userToken),
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}

	output, err := command.Output()

	if err != nil {
		return nil, fmt.Errorf("运行显示器查询进程失败: %w", err)
	}

	return output, nil
}
