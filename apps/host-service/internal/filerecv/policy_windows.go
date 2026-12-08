// 以 LocalSystem 运行时要求接收目录真实路径位于控制台登录用户的配置目录内
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package filerecv

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// invalidSessionID 是没有控制台会话时 WTSGetActiveConsoleSessionId 返回的编号。
const invalidSessionID = 0xFFFFFFFF

// extendedPathPrefix 与 extendedUNCPrefix 是 GetFinalPathNameByHandle 返回路径的前缀。
const (
	extendedPathPrefix = `\\?\`
	extendedUNCPrefix  = `\\?\UNC\`
)

// newDirectoryPolicy 返回当前进程的默认校验策略，以 LocalSystem 运行时视为特权服务。
func newDirectoryPolicy() directoryPolicy {
	return directoryPolicy{
		isPrivileged:   isLocalSystem(),
		getAllowedRoot: getConsoleUserProfileDirectory,
	}
}

// isLocalSystem 判断进程令牌用户是否是 LocalSystem，读取失败时按特权处理。
func isLocalSystem() bool {
	tokenUser, err := windows.GetCurrentProcessToken().GetTokenUser()

	if err != nil {
		return true
	}

	return tokenUser.User.Sid.IsWellKnown(windows.WinLocalSystemSid)
}

// getConsoleUserProfileDirectory 返回当前控制台会话登录用户的配置目录，没有控制台用户时报错。
func getConsoleUserProfileDirectory() (string, error) {
	sessionID := windows.WTSGetActiveConsoleSessionId()

	if sessionID == invalidSessionID {
		return "", errors.New("没有活动的控制台会话")
	}

	var userToken windows.Token

	if err := windows.WTSQueryUserToken(sessionID, &userToken); err != nil {
		return "", fmt.Errorf("获取控制台用户令牌失败: %w", err)
	}

	defer userToken.Close()

	profileDirectory, err := userToken.GetUserProfileDirectory()

	if err != nil {
		return "", fmt.Errorf("读取控制台用户配置目录失败: %w", err)
	}

	return profileDirectory, nil
}

// checkOpenedDirectory 在特权运行时校验已打开目录解析联接与符号链接后的真实路径位于控制台用户的配置目录内。
// 真实路径通过路径打开的句柄取得，再用 os.SameFile 确认与 root 是同一个目录，防止校验过程中目录被替换。
func checkOpenedDirectory(root *os.Root, path string, policy directoryPolicy) error {
	if !policy.isPrivileged {
		return nil
	}

	if policy.getAllowedRoot == nil {
		return fmt.Errorf("%s: 没有可用的用户目录范围: %w", path, ErrDirectoryNotAllowed)
	}

	rootInfo, err := root.Stat(".")

	if err != nil {
		return fmt.Errorf("读取接收目录信息失败: %w", err)
	}

	finalPath, err := getFinalPath(path)

	if err != nil {
		return fmt.Errorf("解析接收目录真实路径失败: %w", err)
	}

	finalInfo, err := os.Stat(finalPath)

	if err != nil {
		return fmt.Errorf("读取接收目录真实路径信息失败: %w", err)
	}

	if !os.SameFile(rootInfo, finalInfo) {
		return fmt.Errorf("%s 在校验过程中被替换: %w", path, ErrDirectoryNotAllowed)
	}

	allowedRoot, err := policy.getAllowedRoot()

	if err != nil {
		return fmt.Errorf("%s: 获取控制台用户目录失败: %w: %w", path, ErrDirectoryNotAllowed, err)
	}

	finalAllowedRoot, err := getFinalPath(allowedRoot)

	if err != nil {
		return fmt.Errorf("%s: 解析控制台用户目录失败: %w: %w", path, ErrDirectoryNotAllowed, err)
	}

	if !isPathWithin(finalAllowedRoot, finalPath, true) {
		return fmt.Errorf("%s 的真实路径 %s 不在用户目录 %s 内: %w", path, finalPath, finalAllowedRoot, ErrDirectoryNotAllowed)
	}

	return nil
}

// getFinalPath 打开目录并返回解析联接与符号链接后的真实路径，去掉扩展路径前缀。
func getFinalPath(path string) (string, error) {
	pathPointer, err := windows.UTF16PtrFromString(path)

	if err != nil {
		return "", fmt.Errorf("转换路径 %s 失败: %w", path, err)
	}

	handle, err := windows.CreateFile(
		pathPointer,
		0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)

	if err != nil {
		return "", fmt.Errorf("打开目录 %s 失败: %w", path, err)
	}

	defer windows.CloseHandle(handle)

	buffer := make([]uint16, windows.MAX_PATH)

	for {
		length, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)

		if err != nil {
			return "", fmt.Errorf("读取目录 %s 的真实路径失败: %w", path, err)
		}

		if int(length) > len(buffer) {
			buffer = make([]uint16, length)

			continue
		}

		return trimExtendedPrefix(windows.UTF16ToString(buffer[:length])), nil
	}
}

// trimExtendedPrefix 把 \\?\C:\x 还原为 C:\x，把 \\?\UNC\host\share 还原为 \\host\share。
func trimExtendedPrefix(path string) string {
	if strings.HasPrefix(path, extendedUNCPrefix) {
		return `\\` + strings.TrimPrefix(path, extendedUNCPrefix)
	}

	return strings.TrimPrefix(path, extendedPathPrefix)
}
