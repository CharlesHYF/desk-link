// 带大小轮转的日志文件写入器
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package logging

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

const (
	// DefaultMaxLogBytes 是单个日志文件轮转前的默认大小上限，5 MiB。
	DefaultMaxLogBytes int64 = 5 * 1024 * 1024

	// DefaultMaxLogBackups 是默认保留的轮转备份个数。
	DefaultMaxLogBackups = 3
)

const (
	// logDirMode 是创建日志目录使用的权限，Windows 忽略。
	logDirMode = 0o755

	// logFileMode 是创建日志文件使用的权限，Windows 忽略。
	logFileMode = 0o644
)

// ErrRotatingFileClosed 表示日志文件已关闭，不能再写入。
var ErrRotatingFileClosed = errors.New("日志文件已关闭")

// RotatingFile 是并发安全的日志文件，写入超过大小上限时把 x.log 依次改名为 x.log.1 到 x.log.N。
type RotatingFile struct {
	mutex      sync.Mutex
	path       string
	maxBytes   int64
	maxBackups int
	file       *os.File
	size       int64
	isClosed   bool
}

var _ io.WriteCloser = (*RotatingFile)(nil)

// NewRotatingFile 打开日志文件并按需创建目录，maxBytes 必须大于 0，maxBackups 为 0 表示轮转时直接丢弃旧内容。
func NewRotatingFile(path string, maxBytes int64, maxBackups int) (*RotatingFile, error) {
	if path == "" {
		return nil, errors.New("日志文件路径为空")
	}

	if maxBytes <= 0 {
		return nil, fmt.Errorf("日志文件大小上限必须大于 0: %d", maxBytes)
	}

	if maxBackups < 0 {
		return nil, fmt.Errorf("日志备份个数不能为负数: %d", maxBackups)
	}

	rotatingFile := &RotatingFile{
		path:       path,
		maxBytes:   maxBytes,
		maxBackups: maxBackups,
	}

	err := rotatingFile.openFile()
	if err != nil {
		return nil, err
	}

	return rotatingFile, nil
}

// Write 追加写入日志，写入后会超过上限且当前文件非空时先轮转。
func (rotatingFile *RotatingFile) Write(content []byte) (int, error) {
	rotatingFile.mutex.Lock()
	defer rotatingFile.mutex.Unlock()

	if rotatingFile.isClosed {
		return 0, ErrRotatingFileClosed
	}

	isOverLimit := rotatingFile.size+int64(len(content)) > rotatingFile.maxBytes

	if isOverLimit && rotatingFile.size > 0 {
		err := rotatingFile.rotate()
		if err != nil {
			return 0, err
		}
	}

	written, err := rotatingFile.file.Write(content)
	rotatingFile.size += int64(written)

	if err != nil {
		return written, fmt.Errorf("写入日志文件失败: %w", err)
	}

	return written, nil
}

// Close 关闭日志文件，重复关闭返回 nil。
func (rotatingFile *RotatingFile) Close() error {
	rotatingFile.mutex.Lock()
	defer rotatingFile.mutex.Unlock()

	if rotatingFile.isClosed {
		return nil
	}

	rotatingFile.isClosed = true

	return rotatingFile.file.Close()
}

// openFile 创建日志目录并以追加方式打开日志文件，读取已有大小。
func (rotatingFile *RotatingFile) openFile() error {
	err := os.MkdirAll(filepath.Dir(rotatingFile.path), logDirMode)
	if err != nil {
		return fmt.Errorf("创建日志目录失败: %w", err)
	}

	file, err := os.OpenFile(rotatingFile.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, logFileMode)
	if err != nil {
		return fmt.Errorf("打开日志文件失败: %w", err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return fmt.Errorf("读取日志文件大小失败: %w", err)
	}

	rotatingFile.file = file
	rotatingFile.size = info.Size()

	return nil
}

// rotate 关闭当前文件后改名备份并打开新文件，改名或删除失败时重新打开原文件以便后续写入恢复。
func (rotatingFile *RotatingFile) rotate() error {
	// 关闭失败时文件描述符已失效，仍继续改名并重新打开
	_ = rotatingFile.file.Close()

	err := rotatingFile.shiftBackups()
	if err != nil {
		reopenErr := rotatingFile.openFile()
		if reopenErr != nil {
			return errors.Join(err, reopenErr)
		}

		return err
	}

	return rotatingFile.openFile()
}

// shiftBackups 删除最旧备份，把 x.log.(n-1) 改名为 x.log.n，最后把 x.log 改名为 x.log.1。
func (rotatingFile *RotatingFile) shiftBackups() error {
	if rotatingFile.maxBackups == 0 {
		return removeIfExists(rotatingFile.path)
	}

	err := removeIfExists(rotatingFile.backupPath(rotatingFile.maxBackups))
	if err != nil {
		return err
	}

	for index := rotatingFile.maxBackups - 1; index >= 1; index-- {
		err = renameIfExists(rotatingFile.backupPath(index), rotatingFile.backupPath(index+1))
		if err != nil {
			return err
		}
	}

	return renameIfExists(rotatingFile.path, rotatingFile.backupPath(1))
}

// backupPath 返回第 index 个备份文件的路径。
func (rotatingFile *RotatingFile) backupPath(index int) string {
	return rotatingFile.path + "." + strconv.Itoa(index)
}

// removeIfExists 删除文件，文件不存在视为成功。
func removeIfExists(path string) error {
	err := os.Remove(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("删除日志备份失败: %w", err)
	}

	return nil
}

// renameIfExists 改名文件，源文件不存在视为成功。
func renameIfExists(oldPath string, newPath string) error {
	err := os.Rename(oldPath, newPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("改名日志备份失败: %w", err)
	}

	return nil
}
