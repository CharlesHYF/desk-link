// 验证 DeskLink 的 Moonlight 配置关闭局域网发现
// 创建日期：2026-12-10
// 修改日期：2026-12-10

package moonlight

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnsureConfigDirDisablesMdnsInNewSettings(t *testing.T) {
	configDir := t.TempDir()
	launcher := NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: configDir})

	require.NoError(t, launcher.EnsureConfigDir())

	content, err := os.ReadFile(filepath.Join(configDir, getSettingsRelativePath(runtime.GOOS)))

	require.NoError(t, err, "首次启动前就要写好配置，Moonlight 启动时不再绑定 mDNS 端口")
	assert.Equal(t, "[General]\nmdns=false\n", string(content))
}

func TestEnsureConfigDirKeepsOtherSettingsWhenDisablingMdns(t *testing.T) {
	configDir := t.TempDir()
	settingsPath := filepath.Join(configDir, getSettingsRelativePath(runtime.GOOS))
	original := "[General]\r\ncertificate=@ByteArray(abc)\r\nmdns=true\r\nuniqueid=79d9\r\n\r\n[hosts]\r\n1\\uuid=a\r\nsize=1\r\n"

	require.NoError(t, os.MkdirAll(filepath.Dir(settingsPath), 0o700))
	require.NoError(t, os.WriteFile(settingsPath, []byte(original), 0o600))

	launcher := NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: configDir})

	require.NoError(t, launcher.EnsureConfigDir())

	content, err := os.ReadFile(settingsPath)

	require.NoError(t, err)
	assert.Equal(t, "[General]\r\ncertificate=@ByteArray(abc)\r\nmdns=false\r\nuniqueid=79d9\r\n\r\n[hosts]\r\n1\\uuid=a\r\nsize=1\r\n", string(content))
}

func TestDisableMdnsAddsKeyAndGeneralSection(t *testing.T) {
	assert.Equal(t, "[General]\nmdns=false\nwidth=1280\n\n[hosts]\nsize=0\n", buildSettingsWithoutMdns("[General]\nwidth=1280\n\n[hosts]\nsize=0\n"))
	assert.Equal(t, "[General]\nmdns=false\n\n[hosts]\nsize=0\n", buildSettingsWithoutMdns("[hosts]\nsize=0\n"))
	assert.Equal(t, "[General]\nmdns=false\n", buildSettingsWithoutMdns("[General]\nmdns=false\n"))
	assert.Equal(t, "\ufeff[General]\nmdns=false\n", buildSettingsWithoutMdns("\ufeff[General]\nmdns = true\n"))
}
