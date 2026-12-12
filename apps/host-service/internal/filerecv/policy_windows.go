// 以 LocalSystem 运行时要求控制台登录用户对接收目录真实路径有新建文件与子目录的权限
// 创建日期：2026-12-08
// 修改日期：2026-12-11

package filerecv

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// invalidSessionID 是没有控制台会话时 WTSGetActiveConsoleSessionId 返回的编号。
const invalidSessionID = 0xFFFFFFFF

// extendedPathPrefix 与 extendedUNCPrefix 是 GetFinalPathNameByHandle 返回路径的前缀。
const (
	extendedPathPrefix = `\\?\`
	extendedUNCPrefix  = `\\?\UNC\`
)

// 目录对象的 FILE_ADD_FILE 与 FILE_ADD_SUBDIRECTORY 权限位，x/sys/windows 没有定义。
const (
	fileAddFile         = 0x2
	fileAddSubdirectory = 0x4
)

// requiredDirectoryAccess 是接收文件需要的目录权限：在目录中新建文件与新建子目录。
const requiredDirectoryAccess = fileAddFile | fileAddSubdirectory

// 文件对象的通用权限映射，取自 Windows SDK 的 FILE_GENERIC_* 定义。
const (
	fileGenericRead    = 0x120089
	fileGenericWrite   = 0x120116
	fileGenericExecute = 0x1200A0
	fileAllAccess      = 0x1F01FF
)

// privilegeSetBufferSize 是 AccessCheck 输出特权集的缓冲区大小，desiredAccess 不含需要特权的权限时只写入表头。
const privilegeSetBufferSize = 256

// procAccessCheck 是 advapi32 的 AccessCheck，x/sys/windows 没有封装。
var procAccessCheck = windows.NewLazySystemDLL("advapi32.dll").NewProc("AccessCheck")

// genericMapping 对应 Windows 的 GENERIC_MAPPING 结构。
type genericMapping struct {
	genericRead    uint32
	genericWrite   uint32
	genericExecute uint32
	genericAll     uint32
}

// platformPolicy 保存 Windows 上校验写入权限用的控制台用户令牌来源，测试替换为当前进程令牌。
type platformPolicy struct {
	getUserToken func() (windows.Token, error)
}

// newDirectoryPolicy 返回当前进程的默认校验策略，以 LocalSystem 运行时视为特权服务。
func newDirectoryPolicy() directoryPolicy {
	return directoryPolicy{
		isPrivileged: isLocalSystem(),
		platformPolicy: platformPolicy{
			getUserToken: getConsoleUserToken,
		},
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

// getConsoleUserToken 返回当前控制台会话登录用户的令牌，没有控制台用户时报错，调用方负责关闭。
func getConsoleUserToken() (windows.Token, error) {
	sessionID := windows.WTSGetActiveConsoleSessionId()

	if sessionID == invalidSessionID {
		return 0, errors.New("没有活动的控制台会话")
	}

	var userToken windows.Token

	if err := windows.WTSQueryUserToken(sessionID, &userToken); err != nil {
		return 0, fmt.Errorf("获取控制台用户令牌失败: %w", err)
	}

	return userToken, nil
}

// checkOpenedDirectory 在特权运行时校验控制台用户对已打开目录的真实路径有新建文件与子目录的权限。
// 真实路径通过路径打开的句柄取得，再用 os.SameFile 确认与 root 是同一个目录，防止校验过程中目录被替换。
func checkOpenedDirectory(root *os.Root, path string, policy directoryPolicy) error {
	if !policy.isPrivileged {
		return nil
	}

	if policy.getUserToken == nil {
		return fmt.Errorf("%s: 没有可用的控制台用户令牌: %w", path, ErrDirectoryNotAllowed)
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

	userToken, err := policy.getUserToken()

	if err != nil {
		return fmt.Errorf("%s: 获取控制台用户令牌失败: %w: %w", path, ErrDirectoryNotAllowed, err)
	}

	defer func() {
		_ = userToken.Close()
	}()

	hasAccess, err := hasDirectoryWriteAccess(userToken, root)

	if err != nil {
		return fmt.Errorf("%s: 检查控制台用户写入权限失败: %w: %w", path, ErrDirectoryNotAllowed, err)
	}

	if !hasAccess {
		return fmt.Errorf("%s 的真实路径 %s 控制台用户没有写入权限: %w", path, finalPath, ErrDirectoryNotAllowed)
	}

	return nil
}

// hasDirectoryWriteAccess 按 root 已打开目录的访问控制判断 userToken 代表的用户能否在目录中新建文件与子目录。
// 访问控制从 root 打开的句柄读取，不再按路径查找，校验对象与后续写入的目录是同一个。
func hasDirectoryWriteAccess(userToken windows.Token, root *os.Root) (bool, error) {
	var impersonationToken windows.Token

	err := windows.DuplicateTokenEx(userToken, windows.TOKEN_QUERY, nil, windows.SecurityIdentification, windows.TokenImpersonation, &impersonationToken)

	if err != nil {
		return false, fmt.Errorf("复制用户令牌失败: %w", err)
	}

	defer func() {
		_ = impersonationToken.Close()
	}()

	directory, err := root.Open(".")

	if err != nil {
		return false, fmt.Errorf("打开接收目录句柄失败: %w", err)
	}

	defer func() {
		_ = directory.Close()
	}()

	descriptor, err := windows.GetSecurityInfo(
		windows.Handle(directory.Fd()),
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION,
	)

	if err != nil {
		return false, fmt.Errorf("读取目录访问控制失败: %w", err)
	}

	mapping := genericMapping{
		genericRead:    fileGenericRead,
		genericWrite:   fileGenericWrite,
		genericExecute: fileGenericExecute,
		genericAll:     fileAllAccess,
	}

	privilegeSet := make([]byte, privilegeSetBufferSize)
	privilegeSetLength := uint32(len(privilegeSet))

	var grantedAccess uint32

	var accessStatus int32

	result, _, callErr := procAccessCheck.Call(
		uintptr(unsafe.Pointer(descriptor)),
		uintptr(impersonationToken),
		uintptr(requiredDirectoryAccess),
		uintptr(unsafe.Pointer(&mapping)),
		uintptr(unsafe.Pointer(&privilegeSet[0])),
		uintptr(unsafe.Pointer(&privilegeSetLength)),
		uintptr(unsafe.Pointer(&grantedAccess)),
		uintptr(unsafe.Pointer(&accessStatus)),
	)

	if result == 0 {
		return false, fmt.Errorf("AccessCheck 调用失败: %w", callErr)
	}

	return accessStatus != 0 && grantedAccess&requiredDirectoryAccess == requiredDirectoryAccess, nil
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

	defer func() {
		_ = windows.CloseHandle(handle)
	}()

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
