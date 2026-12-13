// 验证配对前读取或预先写入 DeskLink 的 Moonlight 客户端 uniqueid
// 创建日期：2026-12-11
// 修改日期：2026-12-11

package moonlight

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// moonlightUniqueIDPattern 是 Moonlight 6.2.0 生成 uniqueid 的格式：64 位随机数的小写十六进制，不补前导零。
var moonlightUniqueIDPattern = regexp.MustCompile(`^[0-9a-f]{1,16}$`)

func TestEnsureClientUniqueIDReturnsExistingValueWithoutRewriting(t *testing.T) {
	configDir := t.TempDir()
	settingsPath := filepath.Join(configDir, getSettingsRelativePath(runtime.GOOS))
	original := "[General]\r\ncertificate=@ByteArray(abc)\r\nuniqueid=c10cd87664bb3d6c\r\n\r\n[hosts]\r\nsize=0\r\n"

	require.NoError(t, os.MkdirAll(filepath.Dir(settingsPath), 0o700))
	require.NoError(t, os.WriteFile(settingsPath, []byte(original), 0o600))

	launcher := NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: configDir})
	uniqueID, err := launcher.EnsureClientUniqueID()

	require.NoError(t, err)
	assert.Equal(t, "c10cd87664bb3d6c", uniqueID)

	content, err := os.ReadFile(settingsPath)

	require.NoError(t, err)
	assert.Equal(t, original, string(content))
}

func TestEnsureClientUniqueIDWritesGeneratedValueBeforeMoonlightStarts(t *testing.T) {
	configDir := t.TempDir()
	launcher := NewLauncher(Options{BinaryPath: "moonlight", ConfigDir: configDir})

	uniqueID, err := launcher.EnsureClientUniqueID()

	require.NoError(t, err)
	assert.Regexp(t, moonlightUniqueIDPattern, uniqueID)

	content, err := os.ReadFile(filepath.Join(configDir, getSettingsRelativePath(runtime.GOOS)))

	require.NoError(t, err, "Moonlight 启动时读取 [General] uniqueid，已有值就不再自行生成")
	assert.Contains(t, string(content), "uniqueid="+uniqueID)

	again, err := launcher.EnsureClientUniqueID()

	require.NoError(t, err)
	assert.Equal(t, uniqueID, again)
}
