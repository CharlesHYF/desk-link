// 按本地日期切分的日志文件写入器与近期日志文件列表
// 创建日期：2026-12-08
// 修改日期：2026-12-08

// Package logfile 提供按日切换并自动清理旧文件的日志写入器，被控端服务与桌面端共用。
package logfile

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// RetentionDays 是日志文件保留的天数，早于该天数的同名前缀文件在打开写入器时删除。
const RetentionDays = 7

// DirectoryMode 是日志目录不存在时创建使用的权限，Windows 继承父目录 ACL。
const DirectoryMode = 0o700

// fileMode 是日志文件的权限。
const fileMode = 0o600

// dateLayout 是日志文件名中的日期格式。
const dateLayout = "2006-01-02"

// fileSuffix 是日志文件的扩展名。
const fileSuffix = ".log"

// DailyWriter 按本地日期写入 <baseName>-YYYY-MM-DD.log，跨日自动切换文件。
type DailyWriter struct {
	directory   string
	baseName    string
	now         func() time.Time
	mutex       sync.Mutex
	file        *os.File
	currentDate string
}

var _ io.WriteCloser = (*DailyWriter)(nil)

// NewDailyWriter 创建按日切换的日志写入器，目录不存在时创建，并删除早于保留天数的同名前缀文件。
func NewDailyWriter(directory string, baseName string) (io.WriteCloser, error) {
	return NewDailyWriterWithClock(directory, baseName, time.Now)
}

// NewDailyWriterWithClock 与 NewDailyWriter 相同，now 提供当前时间，测试用它模拟跨日。
func NewDailyWriterWithClock(directory string, baseName string, now func() time.Time) (io.WriteCloser, error) {
	if directory == "" {
		return nil, errors.New("日志目录为空")
	}

	if baseName == "" {
		return nil, errors.New("日志文件前缀为空")
	}

	if err := os.MkdirAll(directory, DirectoryMode); err != nil {
		return nil, fmt.Errorf("创建日志目录失败: %w", err)
	}

	writer := &DailyWriter{
		directory: directory,
		baseName:  baseName,
		now:       now,
	}

	if err := writer.removeExpiredFiles(); err != nil {
		return nil, err
	}

	return writer, nil
}

// Write 把内容追加到当天的日志文件，日期变化时先切换文件，写入失败返回错误。
func (writer *DailyWriter) Write(content []byte) (int, error) {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()

	if err := writer.switchFileIfNeeded(); err != nil {
		return 0, err
	}

	written, err := writer.file.Write(content)
	if err != nil {
		return written, fmt.Errorf("写入日志文件失败: %w", err)
	}

	return written, nil
}

// Close 关闭当前日志文件，重复关闭不报错。
func (writer *DailyWriter) Close() error {
	writer.mutex.Lock()
	defer writer.mutex.Unlock()

	if writer.file == nil {
		return nil
	}

	err := writer.file.Close()
	writer.file = nil
	writer.currentDate = ""

	if err != nil {
		return fmt.Errorf("关闭日志文件失败: %w", err)
	}

	return nil
}

// switchFileIfNeeded 在没有打开文件或日期变化时打开当天的日志文件，并清理过期文件。
func (writer *DailyWriter) switchFileIfNeeded() error {
	today := writer.now().Format(dateLayout)

	if writer.file != nil && writer.currentDate == today {
		return nil
	}

	if writer.file != nil {
		closeErr := writer.file.Close()
		writer.file = nil
		writer.currentDate = ""

		if closeErr != nil {
			return fmt.Errorf("关闭前一天日志文件失败: %w", closeErr)
		}
	}

	path := filepath.Join(writer.directory, writer.baseName+"-"+today+fileSuffix)

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, fileMode)
	if err != nil {
		return fmt.Errorf("打开日志文件失败: %w", err)
	}

	writer.file = file
	writer.currentDate = today

	return writer.removeExpiredFiles()
}

// removeExpiredFiles 删除文件名日期早于保留天数的同名前缀日志文件。
func (writer *DailyWriter) removeExpiredFiles() error {
	entries, err := os.ReadDir(writer.directory)
	if err != nil {
		return fmt.Errorf("读取日志目录失败: %w", err)
	}

	now := writer.now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cutoff := today.AddDate(0, 0, -RetentionDays)
	prefix := writer.baseName + "-"

	for _, entry := range entries {
		name := entry.Name()

		if entry.IsDir() || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, fileSuffix) {
			continue
		}

		dateText := strings.TrimSuffix(strings.TrimPrefix(name, prefix), fileSuffix)
		fileDate, parseErr := time.ParseInLocation(dateLayout, dateText, now.Location())

		if parseErr != nil || !fileDate.Before(cutoff) {
			continue
		}

		if removeErr := os.Remove(filepath.Join(writer.directory, name)); removeErr != nil && !os.IsNotExist(removeErr) {
			return fmt.Errorf("删除过期日志文件失败: %w", removeErr)
		}
	}

	return nil
}

// ListRecent 返回目录下修改时间晚于 since 的 .log 文件的完整路径，按文件名排序，目录不存在时返回空列表。
func ListRecent(directory string, since time.Time) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("读取日志目录失败: %w", err)
	}

	paths := []string{}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), fileSuffix) {
			continue
		}

		info, infoErr := entry.Info()
		if infoErr != nil {
			return nil, fmt.Errorf("读取日志文件信息失败: %w", infoErr)
		}

		if !info.ModTime().After(since) {
			continue
		}

		paths = append(paths, filepath.Join(directory, entry.Name()))
	}

	sort.Strings(paths)

	return paths, nil
}
