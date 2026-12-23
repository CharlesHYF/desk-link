// 在 macOS 核验运行文件归属及进程代次
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localapi

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

var getRuntimeAdminGID = sync.OnceValues(func() (uint32, error) {
	group, err := user.LookupGroup("admin")
	if err != nil {
		return 0, err
	}

	groupID, err := strconv.ParseUint(group.Gid, 10, 32)

	return uint32(groupID), err
})

func verifyRuntimePathTrust(path string, info os.FileInfo) error {
	if info.Mode().IsDir() {
		return verifyRuntimeDirectory(path, info)
	}

	status, isUnixStatus := info.Sys().(*syscall.Stat_t)
	mode := info.Mode()
	if !isUnixStatus || status.Uid != 0 || !mode.IsRegular() || mode&^(os.FileMode(0o640)) != 0 || mode&0o400 == 0 {
		return errors.New("后台运行文件归属或权限不可信")
	}

	if mode&0o040 == 0 {
		return nil
	}

	switch filepath.Base(path) {
	case DiscoveryFileName, runtimeStopResultFileName:
		adminGID, err := getRuntimeAdminGID()
		if err == nil && status.Gid == adminGID {
			return nil
		}
	}

	return errors.New("后台运行文件的读取属组超出允许范围")
}

func verifyRuntimeDirectory(path string, info os.FileInfo) error {
	if !filepath.IsAbs(path) {
		return errors.New("后台运行目录必须使用绝对路径")
	}

	for current := filepath.Clean(path); ; current = filepath.Dir(current) {
		status, isUnixStatus := info.Sys().(*syscall.Stat_t)
		if !isUnixStatus || status.Uid != 0 || !info.Mode().IsDir() || info.Mode().Perm()&0o022 != 0 {
			return errors.New("后台运行目录或父目录的归属与权限不可信")
		}

		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}

		var err error
		info, err = os.Lstat(parent)
		if err != nil {
			return err
		}
	}
}

func replaceRuntimeFile(source, target string) error {
	parent, err := os.Open(filepath.Dir(target))
	if err != nil {
		return err
	}

	defer func() { _ = parent.Close() }()

	if err := os.Rename(source, target); err != nil {
		return err
	}

	return parent.Sync()
}

// RuntimeProcessStart 读取进程启动代次，进程不存在时返回零值。
func RuntimeProcessStart(processID int64) (uint64, error) {
	process, err := unix.SysctlKinfoProc("kern.proc.pid", int(processID))
	if err != nil {
		if errors.Is(err, unix.ESRCH) || errors.Is(err, unix.ENOENT) {
			return 0, nil
		}

		if errors.Is(unix.Kill(int(processID), 0), unix.ESRCH) {
			return 0, nil
		}

		return 0, err
	}

	return uint64(process.Proc.P_starttime.Nano()), nil
}
