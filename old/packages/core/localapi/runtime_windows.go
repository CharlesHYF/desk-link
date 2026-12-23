// 在 Windows 核验运行文件归属、权限与进程代次
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localapi

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

const runtimeDeleteChildAccess = 0x40

const runtimeWriteAccess = windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_EA |
	windows.FILE_WRITE_ATTRIBUTES | runtimeDeleteChildAccess | windows.DELETE | windows.WRITE_DAC |
	windows.WRITE_OWNER | windows.GENERIC_WRITE | windows.GENERIC_ALL

func verifyRuntimePathTrust(path string, _ os.FileInfo) error {
	nativePath, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}

	attributes, err := windows.GetFileAttributes(nativePath)
	if err != nil {
		return err
	}

	if attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("后台运行路径使用重解析点")
	}

	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}

	owner, _, err := descriptor.Owner()
	if err != nil {
		return err
	}

	if !isRuntimeSystemOwner(owner) {
		return errors.New("后台运行文件所有者不可信")
	}

	acl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}

	if acl == nil {
		return errors.New("后台运行文件缺少受保护的访问权限")
	}

	for aceIndex := range uint32(acl.AceCount) {
		var access *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, aceIndex, &access); err != nil {
			return err
		}

		if access.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}

		if access.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			return errors.New("后台运行文件包含无法核验的访问规则")
		}

		identity := (*windows.SID)(unsafe.Pointer(&access.SidStart))
		if access.Mask&runtimeWriteAccess != 0 && !isRuntimeSystemOwner(identity) {
			return errors.New("后台运行文件允许普通用户修改")
		}
	}

	return nil
}

func isRuntimeSystemOwner(identity *windows.SID) bool {
	return identity != nil && (identity.IsWellKnown(windows.WinLocalSystemSid) ||
		identity.IsWellKnown(windows.WinBuiltinAdministratorsSid))
}

func replaceRuntimeFile(source, target string) error {
	nativeSource, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}

	nativeTarget, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}

	return windows.MoveFileEx(nativeSource, nativeTarget, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}

// RuntimeProcessStart 读取 Windows 进程的创建时间，进程不存在时返回零值。
func RuntimeProcessStart(processID int64) (uint64, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(processID))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return 0, nil
	}

	if err != nil {
		return 0, err
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &created, &exited, &kernel, &user); err != nil {
		return 0, err
	}

	if exited.HighDateTime != 0 || exited.LowDateTime != 0 {
		return 0, nil
	}

	return uint64(created.HighDateTime)<<32 | uint64(created.LowDateTime), nil
}
