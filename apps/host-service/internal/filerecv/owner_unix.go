//go:build unix

// 读取接收目录属主并把新建的文件与目录交给该属主
// 创建日期：2026-12-07
// 修改日期：2026-12-08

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

// getRootOwner 读取已打开目录的属主，系统没有返回属主信息时报错。
func getRootOwner(root *os.Root) (fileOwner, error) {
	info, err := root.Stat(".")

	if err != nil {
		return fileOwner{}, fmt.Errorf("读取目录属主失败: %w", err)
	}

	stat, isUnixStat := info.Sys().(*syscall.Stat_t)

	if !isUnixStat {
		return fileOwner{}, errors.New("读取目录属主失败: 系统没有返回属主信息")
	}

	return fileOwner{userID: int(stat.Uid), groupID: int(stat.Gid)}, nil
}

// applyFileOwner 用已打开文件的描述符把属主改为 owner，文件系统不支持属主或当前账号无权修改时保持原属主。
func applyFileOwner(file *os.File, owner fileOwner) error {
	return ignoreOwnerError(file.Chown(owner.userID, owner.groupID))
}

// applyDirectoryOwner 以目录方式打开 root 内的 name 并用描述符修改属主，名称被换成硬链接或符号链接时打开失败，规则同 applyFileOwner。
func applyDirectoryOwner(root *os.Root, name string, owner fileOwner) error {
	directory, err := root.OpenFile(name, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)

	if err != nil {
		return fmt.Errorf("打开目录 %s 失败: %w", name, err)
	}

	defer func() {
		_ = directory.Close()
	}()

	return ignoreOwnerError(directory.Chown(owner.userID, owner.groupID))
}

// ignoreOwnerError 放行文件系统不支持属主与账号无权修改属主的错误，其余错误包装后返回。
func ignoreOwnerError(err error) error {
	if err == nil || errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) {
		return nil
	}

	return fmt.Errorf("修改文件属主失败: %w", err)
}
