//go:build !windows

// 校验安装记录的读写往返与缺失处理
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package macdeploy

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstallRecordRoundTrip(t *testing.T) {
	layout := newTestLayout(t)
	record := InstallRecord{
		AppBundlePath: "/Applications/DeskLink.app",
		Version:       "1.0.0",
		InstalledAt:   time.Date(2026, 12, 4, 10, 30, 0, 0, time.UTC),
	}

	require.NoError(t, WriteInstallRecord(layout, record))

	loaded, err := ReadInstallRecord(layout)
	require.NoError(t, err)

	assert.Equal(t, record.AppBundlePath, loaded.AppBundlePath)
	assert.Equal(t, record.Version, loaded.Version)
	assert.True(t, record.InstalledAt.Equal(loaded.InstalledAt))
}

func TestInstallRecordUsesDocumentedJSONFields(t *testing.T) {
	layout := newTestLayout(t)
	require.NoError(t, WriteInstallRecord(layout, InstallRecord{AppBundlePath: "/Applications/DeskLink.app", Version: "1.0.0", InstalledAt: time.Now()}))

	content, err := os.ReadFile(layout.InstallRecordFile())
	require.NoError(t, err)

	assert.Contains(t, string(content), `"appBundlePath"`)
	assert.Contains(t, string(content), `"version"`)
	assert.Contains(t, string(content), `"installedAt"`)
}

func TestInstallRecordFilePermissionAndNoTempLeftover(t *testing.T) {
	layout := newTestLayout(t)

	require.NoError(t, WriteInstallRecord(layout, InstallRecord{Version: "1.0.0"}))
	require.NoError(t, WriteInstallRecord(layout, InstallRecord{Version: "1.0.1"}))

	info, err := os.Stat(layout.InstallRecordFile())
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())

	entries, err := os.ReadDir(filepath.Dir(layout.InstallRecordFile()))
	require.NoError(t, err)
	assert.Len(t, entries, 1)

	loaded, err := ReadInstallRecord(layout)
	require.NoError(t, err)
	assert.Equal(t, "1.0.1", loaded.Version)
}

func TestReadInstallRecordMissing(t *testing.T) {
	_, err := ReadInstallRecord(newTestLayout(t))

	assert.ErrorIs(t, err, ErrRecordMissing)
}

func TestReadInstallRecordCorrupted(t *testing.T) {
	layout := newTestLayout(t)
	require.NoError(t, os.MkdirAll(layout.DataDir(), 0o755))
	require.NoError(t, os.WriteFile(layout.InstallRecordFile(), []byte("{broken"), 0o644))

	_, err := ReadInstallRecord(layout)

	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrRecordMissing)
}

func TestInstallRecordWithoutSunshineFieldReadsAsNotSkipped(t *testing.T) {
	layout := newTestLayout(t)
	require.NoError(t, os.MkdirAll(layout.DataDir(), 0o755))
	oldRecord := `{"appBundlePath":"/Applications/DeskLink.app","version":"1.0.0","installedAt":"2026-12-04T10:30:00Z"}`
	require.NoError(t, os.WriteFile(layout.InstallRecordFile(), []byte(oldRecord), 0o644))

	loaded, err := ReadInstallRecord(layout)
	require.NoError(t, err)

	assert.False(t, loaded.IsSunshineSkipped)
}

func TestInstallRecordRoundTripKeepsSunshineSkipped(t *testing.T) {
	layout := newTestLayout(t)
	record := InstallRecord{Version: "1.0.0", IsSunshineSkipped: true}

	require.NoError(t, WriteInstallRecord(layout, record))

	content, err := os.ReadFile(layout.InstallRecordFile())
	require.NoError(t, err)
	assert.Contains(t, string(content), `"isSunshineSkipped":true`)

	loaded, err := ReadInstallRecord(layout)
	require.NoError(t, err)
	assert.True(t, loaded.IsSunshineSkipped)

	require.NoError(t, WriteInstallRecord(layout, InstallRecord{Version: "1.0.0"}))

	content, err = os.ReadFile(layout.InstallRecordFile())
	require.NoError(t, err)
	assert.NotContains(t, string(content), "isSunshineSkipped")
}
