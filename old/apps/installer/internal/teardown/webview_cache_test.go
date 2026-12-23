// WebView2 用户数据目录在两种数据选择下都被删除的回归测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package teardown

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedWebViewDataDir 在 fixture 用户的 Roaming 下创建桌面端 WebView2 用户数据目录并登记到 fake。
func seedWebViewDataDir(t *testing.T, env *fixture) string {
	t.Helper()

	webViewDir := filepath.Join(filepath.Dir(env.userDataDir), "desklink.exe")
	writeTestFile(t, filepath.Join(webViewDir, "EBWebView", "Default", "Local Storage", "leveldb", "000003.log"), "theme")
	env.fake.SetUserWebViewDataDirs([]string{webViewDir})

	return webViewDir
}

func TestRegressionRunRemovesWebViewCacheWhenNotKeepingData(t *testing.T) {
	env := newFixture(t)
	webViewDir := seedWebViewDataDir(t, env)

	report, err := Run(context.Background(), env.options(false), env.dependencies(), nil)
	require.NoError(t, err)

	assert.Empty(t, report.Leftovers)
	assert.False(t, pathExists(webViewDir))
}

func TestRegressionRunRemovesWebViewCacheWhenKeepingData(t *testing.T) {
	env := newFixture(t)
	webViewDir := seedWebViewDataDir(t, env)

	report, err := Run(context.Background(), env.options(true), env.dependencies(), nil)
	require.NoError(t, err)

	assert.Empty(t, report.Leftovers)
	assert.False(t, pathExists(webViewDir), "界面缓存属于应用缓存，保留数据时也删除")
	assert.NotContains(t, report.KeptDataDirs, webViewDir)
	assert.True(t, pathExists(env.userDataDir), "用户数据按选择保留")
}
