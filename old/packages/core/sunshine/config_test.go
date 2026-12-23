// RenderConfigWithOutput 输出显示器配置的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-12

package sunshine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderConfigWithOutputWritesOutputName(t *testing.T) {
	layout := newTestLayout(t)

	content, err := layout.RenderConfigWithOutput(48989, `\\.\DISPLAY2`)

	require.NoError(t, err)
	assert.Contains(t, content, "output_name = \\\\.\\DISPLAY2\n")
}

func TestRenderConfigWithoutOutputOmitsOutputName(t *testing.T) {
	layout := newTestLayout(t)

	content, err := layout.RenderConfigWithOutput(48989, "")

	require.NoError(t, err)
	assert.NotContains(t, content, "output_name")
}

func TestRenderConfigWithOutputRejectsNewline(t *testing.T) {
	layout := newTestLayout(t)

	_, err := layout.RenderConfigWithOutput(48989, "1\nupnp = on")

	require.ErrorIs(t, err, ErrConfigDirInvalid)
}

func TestWriteConfigWithOutputPersistsOutputName(t *testing.T) {
	layout := newTestLayout(t)

	require.NoError(t, layout.WriteConfigWithOutput(48989, "69733250"))

	content, err := os.ReadFile(layout.ConfigFile())
	require.NoError(t, err)
	assert.Contains(t, string(content), "output_name = 69733250\n")
}

func TestWriteConfigWithOverrideCreatesConfigParentAndKeepsStateInConfigDir(t *testing.T) {
	layout := newTestLayout(t)
	overridePath := filepath.Join(t.TempDir(), "DeskLink", "sunshine", "config", "sunshine.conf")

	overridden, err := layout.WithConfigFile(overridePath)
	require.NoError(t, err)

	require.NoError(t, overridden.WriteConfig(48989))

	content, err := os.ReadFile(overridePath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "file_state = "+layout.StateFile()+"\n")
	assert.Contains(t, string(content), "credentials_file = "+layout.StateFile()+"\n")
	assert.Contains(t, string(content), "pkey = "+layout.KeyFile()+"\n")
	assert.Contains(t, string(content), "cert = "+layout.CertFile()+"\n")
	assert.Contains(t, string(content), "log_path = "+layout.LogFile()+"\n")
	assert.Contains(t, string(content), "file_apps = "+layout.AppsFile()+"\n")
	assert.NoFileExists(t, layout.ConfigFile(), "覆盖后默认配置文件位置不应再写入")
}

func TestRenderConfigDisablesSystemTray(t *testing.T) {
	layout := newTestLayout(t)

	content, err := layout.RenderConfig(48989)

	require.NoError(t, err)
	assert.Contains(t, content, "system_tray = disabled\n")
	assert.Equal(t, 1, strings.Count(content, "system_tray"), "system_tray 只应出现一次")
}

func TestRenderConfigDisablesSystemTrayWithOutputName(t *testing.T) {
	layout := newTestLayout(t)

	content, err := layout.RenderConfigWithOutput(48989, "69733250")

	require.NoError(t, err)
	assert.Contains(t, content, "system_tray = disabled\n")
	assert.Contains(t, content, "output_name = 69733250\n")
}

func TestRenderConfigWritesInfoLogLevel(t *testing.T) {
	layout := newTestLayout(t)

	for _, outputName := range []string{"", "69733250"} {
		content, err := layout.RenderConfigWithOutput(48989, outputName)

		require.NoError(t, err)
		assert.Contains(t, content, "min_log_level = info\n")
		assert.Equal(t, 1, strings.Count(content, "min_log_level"), "min_log_level 只应出现一次")
		assert.NotContains(t, content, "min_log_level = debug", "debug 会记录串流输入的键码与文字")
		assert.NotContains(t, content, "min_log_level = verbose")
	}
}

func TestWriteConfigPersistsInfoLogLevel(t *testing.T) {
	layout := newTestLayout(t)

	require.NoError(t, layout.WriteConfig(48989))

	content, err := os.ReadFile(layout.ConfigFile())
	require.NoError(t, err)
	assert.Contains(t, string(content), "min_log_level = info\n")
}

func TestRenderConfigKeepsManagementAPIReachable(t *testing.T) {
	layout := newTestLayout(t)

	content, err := layout.RenderConfig(48989)

	require.NoError(t, err)
	assert.Contains(t, content, "port = 48989\n")
	assert.Contains(t, content, "bind_address = 127.0.0.1\n")
	assert.Contains(t, content, "origin_web_ui_allowed = pc\n")
	assert.Contains(t, content, "credentials_file = "+layout.StateFile()+"\n")
	assert.NotContains(t, content, "\nweb_ui_", "不得关闭或改写管理网页相关配置")
	assert.NotContains(t, content, "notify_pre_releases")
	assert.NotContains(t, content, "gamepad", "不得配置手柄驱动")
}

func TestWriteConfigPersistsSystemTrayDisabled(t *testing.T) {
	layout := newTestLayout(t)

	require.NoError(t, layout.WriteConfig(48989))

	content, err := os.ReadFile(layout.ConfigFile())
	require.NoError(t, err)
	assert.Contains(t, string(content), "system_tray = disabled\n")
}

func TestWriteConfigWithOverrideDisablesSystemTray(t *testing.T) {
	layout := newTestLayout(t)
	overridePath := filepath.Join(t.TempDir(), "DeskLink", "sunshine", "config", "sunshine.conf")

	overridden, err := layout.WithConfigFile(overridePath)
	require.NoError(t, err)
	require.NoError(t, overridden.WriteConfig(48989))

	content, err := os.ReadFile(overridePath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "system_tray = disabled\n")
}
