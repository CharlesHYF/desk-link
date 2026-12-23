//go:build unix

// 查询目录所在磁盘的剩余空间并识别磁盘写满错误
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package filerecv

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// getFreeBytes 返回 path 所在文件系统对普通用户可用的剩余字节数。
func getFreeBytes(path string) (uint64, error) {
	var stat unix.Statfs_t

	if err := unix.Statfs(path, &stat); err != nil {
		return 0, fmt.Errorf("查询磁盘剩余空间失败: %w", err)
	}

	return stat.Bavail * uint64(stat.Bsize), nil
}

// isNoSpaceError 判断错误是否表示磁盘空间或配额已用完。
func isNoSpaceError(err error) bool {
	return errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT)
}
