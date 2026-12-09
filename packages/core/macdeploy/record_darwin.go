// 核验 macOS 特权安装记录及其父目录
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const maximumInstallRecordBytes = 64 << 10

func readTrustedInstallRecordFile(layout Layout) ([]byte, error) {
	fd, err := unix.Open(layout.Root(), directoryOpenFlags, 0)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrRecordUntrusted, err.Error())
	}

	directory := os.NewFile(uintptr(fd), layout.Root())
	defer func() {
		_ = directory.Close()
	}()

	owner := uint32(os.Geteuid())
	if err := validateDirectory(directory, owner); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrRecordUntrusted, err.Error())
	}

	for _, name := range []string{"Library", "Application Support", "DeskLink"} {
		next, err := openDirectoryAt(directory, name, owner)
		if errors.Is(err, os.ErrNotExist) {
			return nil, os.ErrNotExist
		}

		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrRecordUntrusted, err.Error())
		}

		_ = directory.Close()
		directory = next
	}

	file, err := openRegularFileAt(directory, filepath.Base(layout.InstallRecordFile()), owner)
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrRecordUntrusted, err.Error())
	}

	defer func() {
		_ = file.Close()
	}()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRecordUntrusted, err)
	}

	if info.Mode().Perm()&0o022 != 0 || info.Size() > maximumInstallRecordBytes {
		return nil, ErrRecordUntrusted
	}

	content, err := io.ReadAll(io.LimitReader(file, maximumInstallRecordBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrRecordUntrusted, err)
	}

	if len(content) > maximumInstallRecordBytes {
		return nil, ErrRecordUntrusted
	}

	return content, nil
}
