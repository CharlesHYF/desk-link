// 画质设置存储单元测试，覆盖默认值、损坏备份、原子写入与按设备保存
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package streaming

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestStore 在临时目录创建存储。
func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "DeskLink", "quality.json")
	store, err := NewStore(path, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	return store, path
}

func TestStoreUsesBalancedWhenFileMissing(t *testing.T) {
	store, path := newTestStore(t)

	assert.Equal(t, "balanced", store.GetDefaultPreset())
	assert.Equal(t, DeviceSetting{Preset: "balanced"}, store.GetDevice("node-a"))
	assert.NoFileExists(t, path)
}

func TestStoreBacksUpCorruptFileAndContinuesWithDefaults(t *testing.T) {
	store, path := newTestStore(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("{坏掉的内容"), 0o600))

	assert.Equal(t, "balanced", store.GetDefaultPreset())
	assert.NoFileExists(t, path)

	backup, err := os.ReadFile(path + ".corrupt")
	require.NoError(t, err)
	assert.Equal(t, "{坏掉的内容", string(backup))

	require.NoError(t, store.SetDefaultPreset("smooth"))
	assert.FileExists(t, path)
}

func TestStoreSetDefaultPresetPersistsAcrossInstances(t *testing.T) {
	store, path := newTestStore(t)

	require.NoError(t, store.SetDefaultPreset("hd"))

	reopened, err := NewStore(path, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	assert.Equal(t, "hd", reopened.GetDefaultPreset())
}

func TestStoreRejectsUnsupportedDefaultPreset(t *testing.T) {
	store, _ := newTestStore(t)

	assert.ErrorIs(t, store.SetDefaultPreset("custom"), ErrUnsupportedPreset)
	assert.ErrorIs(t, store.SetDefaultPreset("ultra"), ErrUnsupportedPreset)
	assert.Equal(t, "balanced", store.GetDefaultPreset())
}

func TestStoreSavesEachDeviceIndependently(t *testing.T) {
	store, path := newTestStore(t)
	custom := &CustomSetting{Width: 2560, Height: 1440, FPS: 90, BitrateMbps: 40, Codec: "HEVC", IsHDR: true}

	require.NoError(t, store.SaveDevice("node-a", DeviceSetting{Preset: "custom", DisplayID: "display-2", Custom: custom}))
	require.NoError(t, store.SaveDevice("node-b", DeviceSetting{Preset: "smooth"}))

	reopened, err := NewStore(path, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	assert.Equal(t, DeviceSetting{Preset: "custom", DisplayID: "display-2", Custom: custom}, reopened.GetDevice("node-a"))
	assert.Equal(t, DeviceSetting{Preset: "smooth"}, reopened.GetDevice("node-b"))
	assert.Equal(t, DeviceSetting{Preset: "balanced"}, reopened.GetDevice("node-c"))
}

func TestStoreSetDeviceDisplayKeepsFollowingDefaultPreset(t *testing.T) {
	store, _ := newTestStore(t)

	require.NoError(t, store.SetDeviceDisplay("node-a", "display-2"))
	require.NoError(t, store.SetDefaultPreset("smooth"))

	assert.Equal(t, DeviceSetting{Preset: "smooth", DisplayID: "display-2"}, store.GetDevice("node-a"))

	require.NoError(t, store.SaveDevice("node-b", DeviceSetting{Preset: "hd"}))
	require.NoError(t, store.SetDeviceDisplay("node-b", "display-3"))

	assert.Equal(t, DeviceSetting{Preset: "hd", DisplayID: "display-3"}, store.GetDevice("node-b"))
}

func TestStoreWritesAtomicallyWithoutLeavingTemporaryFiles(t *testing.T) {
	store, path := newTestStore(t)

	require.NoError(t, store.SetDefaultPreset("hd"))
	require.NoError(t, store.SetDefaultPreset("smooth"))

	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)

	names := []string{}

	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	assert.Equal(t, []string{"quality.json"}, names)

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(content), `"version": 1`)
	assert.Contains(t, string(content), `"defaultPreset": "smooth"`)
}

func TestStoreFixesInvalidDefaultPresetInFile(t *testing.T) {
	store, path := newTestStore(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(`{"version":1,"defaultPreset":"weird"}`), 0o600))

	assert.Equal(t, "balanced", store.GetDefaultPreset())
	assert.Equal(t, DeviceSetting{Preset: "balanced"}, store.GetDevice("node-a"))
}
