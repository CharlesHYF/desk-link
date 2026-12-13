// 在类 Unix 系统上用文件排他锁标记测试进程已选定的候选基准端口
// 创建日期：2026-12-12
// 修改日期：2026-12-12

//go:build unix

package sunshine

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// lockTestBase 以不等待的方式对基准端口的锁文件加排他锁，已被其他进程锁定时第二个返回值为 false。
func lockTestBase(base int) (func(), bool, error) {
	file, err := os.OpenFile(getTestBaseLockPath(base), os.O_CREATE|os.O_RDWR, 0o600)

	if err != nil {
		return nil, false, err
	}

	err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)

	if err == nil {
		return func() {
			_ = file.Close()
		}, true, nil
	}

	_ = file.Close()

	if errors.Is(err, unix.EWOULDBLOCK) {
		return nil, false, nil
	}

	return nil, false, err
}
