// 校验文件存储的默认值、持久化与损坏处理
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileStoreDefaultsToAutoCheckEnabled(t *testing.T) {
	store := NewFileStore(filepath.Join(t.TempDir(), "update.json"))

	settings, err := store.LoadSettings()
	require.NoError(t, err)
	assert.True(t, settings.IsAutoCheckEnabled)

	_, isFound, err := store.LoadPending()
	require.NoError(t, err)
	assert.False(t, isFound)
}

func TestFileStorePersistsSettingsAndPendingIndependently(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "update.json")
	store := NewFileStore(path)
	startedAt := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)

	require.NoError(t, store.SaveSettings(Settings{IsAutoCheckEnabled: false}))
	require.NoError(t, store.SavePending(PendingInstall{TargetVersion: "1.4.0", StartedAt: startedAt}))

	reopened := NewFileStore(path)

	settings, err := reopened.LoadSettings()
	require.NoError(t, err)
	assert.False(t, settings.IsAutoCheckEnabled)

	pending, isFound, err := reopened.LoadPending()
	require.NoError(t, err)
	require.True(t, isFound)
	assert.Equal(t, "1.4.0", pending.TargetVersion)
	assert.True(t, startedAt.Equal(pending.StartedAt))

	require.NoError(t, reopened.ClearPending())

	_, isFound, err = reopened.LoadPending()
	require.NoError(t, err)
	assert.False(t, isFound)

	settings, err = reopened.LoadSettings()
	require.NoError(t, err)
	assert.False(t, settings.IsAutoCheckEnabled, "清除记录不能改动设置")
}

func TestFileStoreReportsCorruptFileAndFallsBackToDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "update.json")
	require.NoError(t, os.WriteFile(path, []byte("{坏"), 0o644))

	store := NewFileStore(path)

	settings, err := store.LoadSettings()
	assert.Error(t, err)
	assert.True(t, settings.IsAutoCheckEnabled)

	_, isFound, err := store.LoadPending()
	assert.Error(t, err)
	assert.False(t, isFound)

	require.NoError(t, store.SaveSettings(Settings{IsAutoCheckEnabled: true}))

	_, err = store.LoadSettings()
	assert.NoError(t, err, "保存会覆盖损坏的文件")
}
