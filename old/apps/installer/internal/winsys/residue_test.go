// WebView2 用户数据目录识别与进程树收集的回归测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package winsys

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegressionIsWebViewDataDirName(t *testing.T) {
	ownedNames := []string{"desklink.exe", "DeskLink.exe", "desklink-setup.exe", "DeskLink-Uninstall-4321.exe", "DeskLink-Setup-1.0.0-x64.exe"}
	foreignNames := []string{"DeskLink", "uninstall.exe", "Code.exe", "desklink.exe.bak", "my-desklink.exe", ""}

	for _, name := range ownedNames {
		assert.True(t, IsWebViewDataDirName(name), name)
	}

	for _, name := range foreignNames {
		assert.False(t, IsWebViewDataDirName(name), name)
	}
}

func TestRegressionBuildUserWebViewDataDirsListsOwnedRoamingDirs(t *testing.T) {
	baseDir := t.TempDir()
	aliceProfile := filepath.Join(baseDir, "Users", "alice")
	bobProfile := filepath.Join(baseDir, "Users", "bob")
	aliceDesktop := filepath.Join(aliceProfile, "AppData", "Roaming", "desklink.exe")
	aliceUninstall := filepath.Join(aliceProfile, "AppData", "Roaming", "DeskLink-Uninstall-88.exe")
	bobDesktop := filepath.Join(bobProfile, "AppData", "Roaming", "desklink.exe")

	for _, dir := range []string{aliceDesktop, aliceUninstall, bobDesktop} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "EBWebView"), 0o755))
	}

	require.NoError(t, os.MkdirAll(filepath.Join(aliceProfile, "AppData", "Roaming", "DeskLink"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(aliceProfile, "AppData", "Roaming", "uninstall.exe"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(aliceProfile, "AppData", "Local", "desklink.exe"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bobProfile, "AppData", "Roaming", "desklink-setup.exe"), []byte("file"), 0o644))

	dirs := BuildUserWebViewDataDirs([]string{aliceProfile, "", bobProfile}, listSubdirNames)

	assert.ElementsMatch(t, []string{aliceDesktop, aliceUninstall, bobDesktop}, dirs)
}

func TestRegressionCollectDescendantPIDsIncludesWebViewChildren(t *testing.T) {
	entries := []ProcessEntry{
		{PID: 10, ParentPID: 1, CreatedAt: 100},
		{PID: 20, ParentPID: 10, CreatedAt: 110},
		{PID: 21, ParentPID: 20, CreatedAt: 120},
		{PID: 22, ParentPID: 20, CreatedAt: 121},
		{PID: 30, ParentPID: 1, CreatedAt: 50},
	}

	assert.ElementsMatch(t, []uint32{20, 21, 22}, CollectDescendantPIDs(entries, []uint32{10}, 0))
}

func TestRegressionCollectDescendantPIDsSkipsSelfSubtreeAndReusedParentPID(t *testing.T) {
	entries := []ProcessEntry{
		{PID: 10, ParentPID: 1, CreatedAt: 100},
		{PID: 40, ParentPID: 10, CreatedAt: 130},
		{PID: 41, ParentPID: 40, CreatedAt: 131},
		{PID: 50, ParentPID: 10, CreatedAt: 90},
		{PID: 60, ParentPID: 10, CreatedAt: 0},
	}

	assert.Empty(t, CollectDescendantPIDs(entries, []uint32{10}, 40))
}
