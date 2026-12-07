//go:build unix

// 读取接收目录属主并把新建的文件与目录交给该属主
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package filerecv

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// fileOwner 是文件属主的用户与用户组编号。
type fileOwner struct {
	userID  int
	groupID int
}

// getFileOwner 读取 path 的属主，系统没有返回属主信息时报错。
func getFileOwner(path string) (fileOwner, error) {
	info, err := os.Stat(path)

	if err != nil {
		return fileOwner{}, fmt.Errorf("读取目录属主失败: %w", err)
	}

	stat, isUnixStat := info.Sys().(*syscall.Stat_t)

	if !isUnixStat {
		return fileOwner{}, errors.New("读取目录属主失败: 系统没有返回属主信息")
	}

	return fileOwner{userID: int(stat.Uid), groupID: int(stat.Gid)}, nil
}

// applyFileOwner 把 path 的属主改为 owner，文件系统不支持属主或当前账号无权修改时保持原属主。
func applyFileOwner(path string, owner fileOwner) error {
	err := os.Lchown(path, owner.userID, owner.groupID)

	if err == nil || errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) {
		return nil
	}

	return fmt.Errorf("修改文件属主失败: %w", err)
}
