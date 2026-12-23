//go:build !windows

// macOS 卸载清理用户目录残留与符号链接越界的回归测试
// 创建日期：2026-12-13
// 修改日期：2026-12-13

package cleanup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegressionRemoveUserDataDeletesWebKitWebsiteData(t *testing.T) {
	state := newDeployment(t)
	webKitDir := filepath.Join(state.usersRoot, "alice", "Library", "WebKit", "com.desklink.app")
	writeTestFile(t, filepath.Join(webKitDir, "WebsiteData", "Default", "LocalStorage", "localstorage.sqlite3"))
	foreignWebKit := filepath.Join(state.usersRoot, "alice", "Library", "WebKit", "com.example.other", "WebsiteData", "keep.txt")
	writeTestFile(t, foreignWebKit)
	current := newCleaner(state.options(&fakeRunner{}))

	current.removeUserData(context.Background())

	assert.Empty(t, current.failures)
	assert.NoDirExists(t, webKitDir)
	assert.FileExists(t, foreignWebKit)
}

func TestRegressionRemoveUserDataDoesNotFollowSymlinkedParentDirectory(t *testing.T) {
	state := newDeployment(t)
	home := filepath.Join(state.usersRoot, "alice")
	victimRoot := filepath.Join(t.TempDir(), "victim")
	victimFile := filepath.Join(victimRoot, "DeskLink", "important.txt")
	writeTestFile(t, victimFile)
	applicationSupport := filepath.Join(home, "Library", "Application Support")
	require.NoError(t, os.RemoveAll(applicationSupport))
	require.NoError(t, os.Symlink(victimRoot, applicationSupport))
	current := newCleaner(state.options(&fakeRunner{}))

	current.removeUserData(context.Background())

	assert.FileExists(t, victimFile, "用户可控的父目录是符号链接时不得删除链接目标下的同名目录")
	assert.NotEmpty(t, current.failures, "跳过的路径记录失败，保留服务以便下次重试")
	assert.NoDirExists(t, filepath.Join(home, "Library", "Caches", "com.desklink.app"), "其他路径照常删除")
}
