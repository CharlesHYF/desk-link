// 安装器 WebView2 用户数据目录位置与退出后删除的回归测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegressionWebViewDataDirIsPerProcessUnderTemp(t *testing.T) {
	tempDir := filepath.Join("C:", "Users", "alice", "AppData", "Local", "Temp")

	assert.Equal(t, filepath.Join(tempDir, "DeskLink", "webview2-4321"), buildWebViewDataDir(tempDir, 4321))
}

func TestRegressionRemoveWebViewDataDirRetriesWhileLocked(t *testing.T) {
	webViewDir := filepath.Join(t.TempDir(), "DeskLink", "webview2-1")
	require.NoError(t, os.MkdirAll(filepath.Join(webViewDir, "EBWebView"), 0o755))
	lockedAttempts := 2
	removeCount := 0
	waitCount := 0

	err := removeWebViewDataDir(webViewDir, func(path string) error {
		removeCount++
		if removeCount <= lockedAttempts {
			return errors.New("文件正在被占用")
		}

		return os.RemoveAll(path)
	}, 5, func() { waitCount++ })

	require.NoError(t, err)
	assert.Equal(t, 3, removeCount)
	assert.Equal(t, 2, waitCount)
	assert.NoDirExists(t, webViewDir)
}

func TestRegressionRemoveWebViewDataDirReturnsLastErrorAfterAttempts(t *testing.T) {
	lockedErr := errors.New("文件正在被占用")
	removeCount := 0

	err := removeWebViewDataDir("unused", func(string) error {
		removeCount++

		return lockedErr
	}, 3, func() {})

	assert.ErrorIs(t, err, lockedErr)
	assert.Equal(t, 3, removeCount)
}
