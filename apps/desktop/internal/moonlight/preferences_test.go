// 验证 DeskLink 的 Moonlight 配置关闭局域网发现、关闭启动配置警告并使用简体中文界面
// 创建日期：2026-12-10
// 修改日期：2026-12-13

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
	assert.Equal(t, "[General]\nconfwarnings=false\nlanguage=3\nmdns=false\n", string(content))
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
	assert.Equal(t, "[General]\r\ncertificate=@ByteArray(abc)\r\nconfwarnings=false\r\nlanguage=3\r\nmdns=false\r\nuniqueid=79d9\r\n\r\n[hosts]\r\n1\\uuid=a\r\nsize=1\r\n", string(content))
}

func TestBuildSettingsWithGeneralValueAddsKeyAndGeneralSection(t *testing.T) {
	assert.Equal(t, "[General]\nmdns=false\nwidth=1280\n\n[hosts]\nsize=0\n", buildSettingsWithGeneralValue("[General]\nwidth=1280\n\n[hosts]\nsize=0\n", "mdns", "false"))
	assert.Equal(t, "[General]\nmdns=false\n\n[hosts]\nsize=0\n", buildSettingsWithGeneralValue("[hosts]\nsize=0\n", "mdns", "false"))
	assert.Equal(t, "[General]\nmdns=false\n", buildSettingsWithGeneralValue("[General]\nmdns=false\n", "mdns", "false"))
	assert.Equal(t, "\ufeff[General]\nmdns=false\n", buildSettingsWithGeneralValue("\ufeff[General]\nmdns = true\n", "mdns", "false"))
}

func TestEnsureConfigDirOverridesLanguageWithSimplifiedChinese(t *testing.T) {
	configDir := t.TempDir()
	settingsPath := filepath.Join(configDir, getSettingsRelativePath(runtime.GOOS))

	require.NoError(t, os.MkdirAll(filepath.Dir(settingsPath), 0o700))
	require.NoError(t, os.WriteFile(settingsPath, []byte("[General]\nlanguage=1\nmdns=false\n"), 0o600))

	launcher := NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: configDir})

	require.NoError(t, launcher.EnsureConfigDir())

	content, err := os.ReadFile(settingsPath)

	require.NoError(t, err)
	assert.Equal(t, "[General]\nconfwarnings=false\nlanguage=3\nmdns=false\n", string(content))
}

func TestEnsureConfigDirTwiceKeepsHostsWhenGeneralMissing(t *testing.T) {
	configDir := t.TempDir()
	settingsPath := filepath.Join(configDir, getSettingsRelativePath(runtime.GOOS))
	hostsSection := "[hosts]\n1\\hostname=DeskLink\n1\\srvcert=@ByteArray(abc)\n1\\uuid=a\nsize=1\n"

	require.NoError(t, os.MkdirAll(filepath.Dir(settingsPath), 0o700))
	require.NoError(t, os.WriteFile(settingsPath, []byte(hostsSection), 0o600))

	launcher := NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: configDir})

	require.NoError(t, launcher.EnsureConfigDir())
	require.NoError(t, launcher.EnsureConfigDir())

	content, err := os.ReadFile(settingsPath)

	require.NoError(t, err)
	assert.Equal(t, "[General]\nconfwarnings=false\nlanguage=3\nmdns=false\n\n"+hostsSection, string(content), "第二次写入不能改动 [hosts] 或重复写入固定设置")
}
