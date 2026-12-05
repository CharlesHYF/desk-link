// 服务默认运行配置解析的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-05

package daemon

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultOptionsUsesEnvironmentOverrides(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv(DataDirEnv, dataDir)
	t.Setenv(HostnameEnv, "office-pc")
	t.Setenv(SunshineBinaryEnv, "/opt/sunshine/sunshine")

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Equal(t, "office-pc", options.TailnetConfig.Hostname)
	assert.Equal(t, filepath.Join(dataDir, "tailnet"), options.TailnetConfig.StateDir)
	assert.Nil(t, options.NewTailnetNode)
	assert.Equal(t, ":47980", options.RemoteAPIAddress)
	assert.Equal(t, filepath.Join(dataDir, "local-api.json"), options.LocalAPIDiscoveryPath)
	assert.Equal(t, filepath.Join(dataDir, "remote-control.json"), options.RemoteSettingsPath)
	assert.Equal(t, localapi.DiscoveryAccess{}, options.LocalAPIAccess, "覆盖数据目录时发现文件只有所有者可读")
	assert.Equal(t, "/opt/sunshine/sunshine", options.SunshineBinaryPath)
	assert.Equal(t, filepath.Join(dataDir, "sunshine"), options.SunshineConfigDir)
	assert.Equal(t, filepath.Join(dataDir, "connections.json"), options.ConnectionStatePath)
}

func TestDefaultOptionsLeavesSunshineBinaryEmptyWithoutEnvironment(t *testing.T) {
	t.Setenv(DataDirEnv, t.TempDir())
	t.Setenv(SunshineBinaryEnv, "")

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Empty(t, options.SunshineBinaryPath, "未设置环境变量时不启动 Sunshine")
}

func TestGetLocalAPIAccessOpensFileToAdminGroupOnlyOnMacOSSystemDirectory(t *testing.T) {
	t.Setenv(DataDirEnv, "")

	access := getLocalAPIAccess()

	if runtime.GOOS == "darwin" {
		assert.Equal(t, localapi.DiscoveryAccess{Mode: 0o640, GroupName: "admin"}, access)
	} else {
		assert.Equal(t, localapi.DiscoveryAccess{}, access)
	}

	t.Setenv(DataDirEnv, t.TempDir())

	assert.Equal(t, localapi.DiscoveryAccess{}, getLocalAPIAccess())
}

func TestDefaultOptionsFallsBackToComputerName(t *testing.T) {
	t.Setenv(DataDirEnv, t.TempDir())
	t.Setenv(HostnameEnv, "")

	computerName, err := os.Hostname()
	require.NoError(t, err)

	options, err := DefaultOptions()

	require.NoError(t, err)
	assert.Equal(t, computerName, options.TailnetConfig.Hostname)
}

func TestGetDataDirUsesSystemLocationWithoutOverride(t *testing.T) {
	t.Setenv(DataDirEnv, "")
	t.Setenv("ProgramData", `C:\ProgramData`)

	dataDir, err := getDataDir()

	require.NoError(t, err)

	switch runtime.GOOS {
	case "darwin":
		assert.Equal(t, "/Library/Application Support/DeskLink", dataDir)
	case "windows":
		assert.Equal(t, filepath.Join(`C:\ProgramData`, "DeskLink"), dataDir)
	default:
		assert.Equal(t, "DeskLink", filepath.Base(dataDir))
	}
}
