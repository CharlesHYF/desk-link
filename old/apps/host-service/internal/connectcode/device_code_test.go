// 设备 ID 的生成、保存、重复读取与损坏处理测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package connectcode

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeviceCodeIsNineDigitsWithoutLeadingZero(t *testing.T) {
	for range 2000 {
		deviceCode, err := generateDeviceCodeFrom(rand.Reader)
		require.NoError(t, err)
		require.Regexp(t, `^[1-9][0-9]{8}$`, deviceCode)
	}
}

func TestDeviceCodePersistsAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", DeviceCodeFileName)

	first, err := LoadOrCreateDeviceCode(path)
	require.NoError(t, err)

	second, err := LoadOrCreateDeviceCode(path)
	require.NoError(t, err)
	assert.Equal(t, first, second)

	info, err := os.Stat(path)
	require.NoError(t, err)

	// Windows 不支持 POSIX 权限位，文件权限只在其他系统上校验
	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	manager, _ := newTestManager(t, Options{DeviceCodePath: path})
	assert.Equal(t, first, manager.GetDeviceCode())
	assert.Equal(t, first, manager.GetInfo().DeviceCode)
}

func TestCorruptDeviceCodeFileIsKeptAndRegenerated(t *testing.T) {
	for _, content := range []string{"{broken", `{"device_code":"012345678"}`, `{"device_code":"12345"}`, `{"device_code":"12345678a"}`} {
		directory := t.TempDir()
		path := filepath.Join(directory, DeviceCodeFileName)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

		deviceCode, err := LoadOrCreateDeviceCode(path)

		require.NoError(t, err, content)
		assert.Regexp(t, `^[1-9][0-9]{8}$`, deviceCode)

		kept, err := os.ReadFile(path + corruptSuffix)
		require.NoError(t, err)
		assert.Equal(t, content, string(kept))
	}
}

func TestDeviceCodeWriteFailureReturnsError(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	require.NoError(t, os.WriteFile(blocker, []byte("file"), 0o600))

	_, err := LoadOrCreateDeviceCode(filepath.Join(blocker, DeviceCodeFileName))

	require.Error(t, err)

	_, err = NewManager(Options{DeviceCodePath: filepath.Join(blocker, DeviceCodeFileName)})
	require.Error(t, err)
}
