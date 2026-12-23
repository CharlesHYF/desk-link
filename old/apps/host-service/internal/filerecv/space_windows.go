// 查询目录所在磁盘的剩余空间并识别磁盘写满错误
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package filerecv

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

// getFreeBytes 返回 path 所在磁盘对当前账号可用的剩余字节数。
func getFreeBytes(path string) (uint64, error) {
	pathPointer, err := windows.UTF16PtrFromString(path)

	if err != nil {
		return 0, fmt.Errorf("转换磁盘路径失败: %w", err)
	}

	var freeBytesAvailable uint64

	if err := windows.GetDiskFreeSpaceEx(pathPointer, &freeBytesAvailable, nil, nil); err != nil {
		return 0, fmt.Errorf("查询磁盘剩余空间失败: %w", err)
	}

	return freeBytesAvailable, nil
}

// isNoSpaceError 判断错误是否表示磁盘空间已用完。
func isNoSpaceError(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}
