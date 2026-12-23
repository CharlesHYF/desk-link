//go:build unix

// 以服务身份为 root 时要求接收目录属主不是 root
// 创建日期：2026-12-08
// 修改日期：2026-12-11

package filerecv

import (
	"fmt"
	"os"
)

// platformPolicy 在类 Unix 上没有额外字段，属主校验只依赖已打开的目录。
type platformPolicy struct{} //nolint:unused

// newDirectoryPolicy 返回当前进程的默认校验策略，有效用户为 root 时视为特权服务。
func newDirectoryPolicy() directoryPolicy {
	return directoryPolicy{isPrivileged: os.Geteuid() == 0}
}

// checkOpenedDirectory 在特权运行时要求已打开目录的属主不是 root，非特权运行由操作系统按当前账号限制。
func checkOpenedDirectory(root *os.Root, path string, policy directoryPolicy) error {
	if !policy.isPrivileged {
		return nil
	}

	owner, err := getRootOwner(root)

	if err != nil {
		return err
	}

	if owner.userID == 0 {
		return fmt.Errorf("%s 的属主是 root: %w", path, ErrDirectoryNotAllowed)
	}

	return nil
}
