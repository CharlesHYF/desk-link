// 校验带轮转的日志文件写入、备份个数限制、并发安全与日志器降级
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package logging

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// 写入超过上限后当前文件改名为 .1，新内容写入新文件
func TestRotatingFileRotatesWhenExceedingMaxBytes(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "x.log")
	rotatingFile, err := NewRotatingFile(logPath, 10, 3)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = rotatingFile.Close()
	})

	_, err = rotatingFile.Write([]byte("0123456789"))
	require.NoError(t, err)
	_, err = rotatingFile.Write([]byte("abc"))
	require.NoError(t, err)

	backupContent, err := os.ReadFile(logPath + ".1")
	require.NoError(t, err)
	require.Equal(t, "0123456789", string(backupContent))

	currentContent, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.Equal(t, "abc", string(currentContent))
}

// 备份个数不超过 maxBackups，最旧的内容被删除
func TestRotatingFileKeepsAtMostMaxBackups(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "x.log")
	rotatingFile, err := NewRotatingFile(logPath, 5, 2)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = rotatingFile.Close()
	})

	for _, line := range []string{"aaaaa", "bbbbb", "ccccc", "ddddd"} {
		_, err = rotatingFile.Write([]byte(line))
		require.NoError(t, err)
	}

	_, err = os.Stat(logPath + ".3")
	require.True(t, os.IsNotExist(err))

	newestBackup, err := os.ReadFile(logPath + ".1")
	require.NoError(t, err)
	require.Equal(t, "ccccc", string(newestBackup))

	oldestBackup, err := os.ReadFile(logPath + ".2")
	require.NoError(t, err)
	require.Equal(t, "bbbbb", string(oldestBackup))

	currentContent, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.Equal(t, "ddddd", string(currentContent))
}

// maxBackups 为 0 时轮转直接丢弃旧内容，不产生备份
func TestRotatingFileDropsOldContentWithoutBackups(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "x.log")
	rotatingFile, err := NewRotatingFile(logPath, 5, 0)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = rotatingFile.Close()
	})

	_, err = rotatingFile.Write([]byte("aaaaa"))
	require.NoError(t, err)
	_, err = rotatingFile.Write([]byte("bbb"))
	require.NoError(t, err)

	_, err = os.Stat(logPath + ".1")
	require.True(t, os.IsNotExist(err))

	currentContent, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.Equal(t, "bbb", string(currentContent))
}

// 目录不存在时自动创建
func TestNewRotatingFileCreatesMissingDirectory(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "a", "b", "x.log")
	rotatingFile, err := NewRotatingFile(logPath, DefaultMaxLogBytes, DefaultMaxLogBackups)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = rotatingFile.Close()
	})

	_, err = rotatingFile.Write([]byte("hello"))
	require.NoError(t, err)

	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.Equal(t, "hello", string(content))
}

// 已有文件时追加写入并按已有大小计算是否轮转
func TestNewRotatingFileAppendsToExistingFile(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "x.log")
	require.NoError(t, os.WriteFile(logPath, []byte("12345678"), 0o644))

	rotatingFile, err := NewRotatingFile(logPath, 10, 1)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = rotatingFile.Close()
	})

	_, err = rotatingFile.Write([]byte("abc"))
	require.NoError(t, err)

	backupContent, err := os.ReadFile(logPath + ".1")
	require.NoError(t, err)
	require.Equal(t, "12345678", string(backupContent))
}

// 路径指向目录时返回错误
func TestNewRotatingFileFailsWhenPathIsDirectory(t *testing.T) {
	_, err := NewRotatingFile(t.TempDir(), 10, 1)
	require.Error(t, err)
}

// 非法参数返回错误
func TestNewRotatingFileRejectsInvalidArguments(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "x.log")

	_, err := NewRotatingFile(logPath, 0, 1)
	require.Error(t, err)

	_, err = NewRotatingFile(logPath, 10, -1)
	require.Error(t, err)

	_, err = NewRotatingFile("", 10, 1)
	require.Error(t, err)
}

// 轮转改名失败后原文件被重新打开，阻塞解除后后续写入恢复正常
func TestRotatingFileRecoversAfterRotateFailure(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "x.log")
	rotatingFile, err := NewRotatingFile(logPath, 10, 1)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = rotatingFile.Close()
	})

	_, err = rotatingFile.Write([]byte("0123456789"))
	require.NoError(t, err)

	blockerDir := logPath + ".1"
	require.NoError(t, os.MkdirAll(filepath.Join(blockerDir, "keep"), 0o755))

	_, err = rotatingFile.Write([]byte("abc"))
	require.Error(t, err)

	require.NoError(t, os.RemoveAll(blockerDir))

	_, err = rotatingFile.Write([]byte("def"))
	require.NoError(t, err)

	backupContent, err := os.ReadFile(logPath + ".1")
	require.NoError(t, err)
	require.Equal(t, "0123456789", string(backupContent))

	currentContent, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.Equal(t, "def", string(currentContent))
}

// 并发写入不丢内容，且文件总数不超过 maxBackups+1
func TestRotatingFileIsSafeForConcurrentWrites(t *testing.T) {
	logDir := t.TempDir()
	logPath := filepath.Join(logDir, "x.log")
	rotatingFile, err := NewRotatingFile(logPath, 200, 2)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = rotatingFile.Close()
	})

	var waitGroup sync.WaitGroup

	for worker := 0; worker < 8; worker++ {
		waitGroup.Add(1)

		go func() {
			defer waitGroup.Done()

			for line := 0; line < 50; line++ {
				_, writeErr := rotatingFile.Write([]byte(strings.Repeat("x", 19) + "\n"))
				require.NoError(t, writeErr)
			}
		}()
	}

	waitGroup.Wait()

	entries, err := os.ReadDir(logDir)
	require.NoError(t, err)
	require.LessOrEqual(t, len(entries), 3)
}

// 关闭后再写入返回错误
func TestRotatingFileWriteFailsAfterClose(t *testing.T) {
	rotatingFile, err := NewRotatingFile(filepath.Join(t.TempDir(), "x.log"), 10, 1)
	require.NoError(t, err)
	require.NoError(t, rotatingFile.Close())

	_, err = rotatingFile.Write([]byte("a"))
	require.Error(t, err)
}

// 只写文件时日志不输出到 stderr
func TestNewLoggerWritesToFileOnly(t *testing.T) {
	var fileBuffer bytes.Buffer
	var stderrBuffer bytes.Buffer

	logger := newLogger(&fileBuffer, false, &stderrBuffer)
	logger.Info("启动完成", "port", 8080)

	require.Contains(t, fileBuffer.String(), "启动完成")
	require.Contains(t, fileBuffer.String(), "port=8080")
	require.Empty(t, stderrBuffer.String())
}

// 同时写 stderr 时两处都有输出
func TestNewLoggerWritesToFileAndStderr(t *testing.T) {
	var fileBuffer bytes.Buffer
	var stderrBuffer bytes.Buffer

	logger := newLogger(&fileBuffer, true, &stderrBuffer)
	logger.Warn("磁盘空间不足")

	require.Contains(t, fileBuffer.String(), "磁盘空间不足")
	require.Contains(t, stderrBuffer.String(), "磁盘空间不足")
}

// 文件为 nil 时只写 stderr
func TestNewLoggerFallsBackToStderrWhenFileIsNil(t *testing.T) {
	var stderrBuffer bytes.Buffer

	logger := newLogger(nil, false, &stderrBuffer)
	logger.Info("仅 stderr")

	require.Contains(t, stderrBuffer.String(), "仅 stderr")
}

// 日志文件可以打开时日志写入目录下的指定文件
func TestOpenLoggerWritesToLogFile(t *testing.T) {
	logDir := filepath.Join(t.TempDir(), "logs")
	var stderrBuffer bytes.Buffer

	logger, closer := openLogger(logDir, "app.log", false, &stderrBuffer)
	logger.Info("写入文件")
	require.NoError(t, closer.Close())

	content, err := os.ReadFile(filepath.Join(logDir, "app.log"))
	require.NoError(t, err)
	require.Contains(t, string(content), "写入文件")
	require.Empty(t, stderrBuffer.String())
}

// 日志目录无法创建时降级为 stderr，记录警告且不 panic
func TestOpenLoggerFallsBackToStderrWhenDirectoryUnavailable(t *testing.T) {
	blockerFile := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blockerFile, []byte("x"), 0o644))
	var stderrBuffer bytes.Buffer

	logger, closer := openLogger(filepath.Join(blockerFile, "logs"), "app.log", false, &stderrBuffer)
	logger.Info("降级后仍可输出")
	require.NoError(t, closer.Close())

	require.Contains(t, stderrBuffer.String(), "打开日志文件失败")
	require.Contains(t, stderrBuffer.String(), "降级后仍可输出")
}
