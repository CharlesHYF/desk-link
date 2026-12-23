// 在 Windows 上用文件排他锁标记测试进程已选定的候选基准端口
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package sunshine

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// lockTestBase 以不等待的方式对基准端口的锁文件加排他锁，已被其他进程锁定时第二个返回值为 false。
func lockTestBase(base int) (func(), bool, error) {
	file, err := os.OpenFile(getTestBaseLockPath(base), os.O_CREATE|os.O_RDWR, 0o600)

	if err != nil {
		return nil, false, err
	}

	handle := windows.Handle(file.Fd())
	err = windows.LockFileEx(handle, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))

	if err == nil {
		return func() {
			_ = windows.UnlockFileEx(handle, 0, 1, 0, new(windows.Overlapped))
			_ = file.Close()
		}, true, nil
	}

	_ = file.Close()

	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return nil, false, nil
	}

	return nil, false, err
}
