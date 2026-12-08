// 创建写入轮转日志文件的 slog 日志器并在打开失败时降级
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package logging

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

// NewLogger 创建 TextHandler 日志器，file 为 nil 时只写 stderr，alsoStderr 为 true 时同时写 stderr。
func NewLogger(file io.Writer, alsoStderr bool) *slog.Logger {
	return newLogger(file, alsoStderr, os.Stderr)
}

// OpenLogger 在 logDir 下打开轮转日志文件并创建日志器，打开失败时降级为只写 stderr 并记录一条警告。
// 返回的 Closer 用于进程退出前关闭日志文件，降级时关闭为空操作。
func OpenLogger(logDir string, fileName string, alsoStderr bool) (*slog.Logger, io.Closer) {
	return openLogger(logDir, fileName, alsoStderr, os.Stderr)
}

// newLogger 按指定 stderr 写入器创建日志器，便于测试替换。
func newLogger(file io.Writer, alsoStderr bool, stderr io.Writer) *slog.Logger {
	var writer io.Writer

	switch {
	case file == nil:
		writer = stderr
	case alsoStderr:
		writer = io.MultiWriter(file, stderr)
	default:
		writer = file
	}

	return slog.New(slog.NewTextHandler(writer, nil))
}

// openLogger 按指定 stderr 写入器打开日志文件，失败时降级为只写 stderr。
func openLogger(logDir string, fileName string, alsoStderr bool, stderr io.Writer) (*slog.Logger, io.Closer) {
	rotatingFile, err := NewRotatingFile(filepath.Join(logDir, fileName), DefaultMaxLogBytes, DefaultMaxLogBackups)
	if err != nil {
		logger := newLogger(nil, false, stderr)
		logger.Warn("打开日志文件失败，降级为只写 stderr", "dir", logDir, "file", fileName, "error", err)

		return logger, io.NopCloser(nil)
	}

	return newLogger(rotatingFile, alsoStderr, stderr), rotatingFile
}
