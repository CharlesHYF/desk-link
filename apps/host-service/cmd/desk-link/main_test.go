// 校验 desk-link 服务入口的日志初始化
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/daemon"
	"github.com/stretchr/testify/require"
)

// run 模式的日志写入日志目录下的 desk-link.log
func TestInitLoggerWritesRunLogToLogDirectory(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv(daemon.DataDirEnv, dataDir)

	logger, closer := initLogger([]string{"run"})
	logger.Info("服务启动", "port", 1234)
	require.NoError(t, closer.Close())

	content, err := os.ReadFile(filepath.Join(dataDir, "logs", daemon.LogFileName))
	require.NoError(t, err)
	require.Contains(t, string(content), "服务启动")
	require.Contains(t, string(content), "port=1234")
}

// 无参数等同 run，日志同样写入文件
func TestInitLoggerTreatsNoArgumentsAsRun(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv(daemon.DataDirEnv, dataDir)

	logger, closer := initLogger(nil)
	logger.Info("无参数启动")
	require.NoError(t, closer.Close())

	content, err := os.ReadFile(filepath.Join(dataDir, "logs", daemon.LogFileName))
	require.NoError(t, err)
	require.Contains(t, string(content), "无参数启动")
}

// 初始化后 slog 默认日志器也写入日志文件
func TestInitLoggerSetsDefaultLogger(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv(daemon.DataDirEnv, dataDir)

	_, closer := initLogger([]string{"run"})
	defaultLoggerWrite("默认日志器输出")
	require.NoError(t, closer.Close())

	content, err := os.ReadFile(filepath.Join(dataDir, "logs", daemon.LogFileName))
	require.NoError(t, err)
	require.Contains(t, string(content), "默认日志器输出")
}

// version 等子命令只写 stderr，不创建日志文件
func TestInitLoggerSkipsFileForOtherCommands(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv(daemon.DataDirEnv, dataDir)

	logger, closer := initLogger([]string{"version"})
	logger.Info("子命令输出")
	require.NoError(t, closer.Close())

	_, err := os.Stat(filepath.Join(dataDir, "logs"))
	require.True(t, os.IsNotExist(err))
}

// 日志目录无法创建时降级为 stderr，进程不退出且日志器可用
func TestInitLoggerFallsBackWhenLogDirectoryUnavailable(t *testing.T) {
	blockerFile := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blockerFile, []byte("x"), 0o644))
	t.Setenv(daemon.DataDirEnv, blockerFile)

	logger, closer := initLogger([]string{"run"})
	require.NotNil(t, logger)
	require.NotPanics(t, func() {
		logger.Info("降级后仍可输出")
	})
	require.NoError(t, closer.Close())
}

// 经 slog 默认日志器输出一条日志
func defaultLoggerWrite(message string) {
	slog.Info(message)
}
