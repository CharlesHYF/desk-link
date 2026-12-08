// 校验按日日志写入器的跨日切换、过期清理与近期文件列表
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package logfile

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stepClock 是可手动调整的测试时钟。
type stepClock struct {
	current time.Time
}

func (clock *stepClock) Now() time.Time {
	return clock.current
}

func TestDailyWriterSwitchesFileAcrossDays(t *testing.T) {
	directory := t.TempDir()
	clock := &stepClock{current: time.Date(2026, 12, 8, 23, 59, 0, 0, time.Local)}

	writer, err := NewDailyWriterWithClock(directory, "desk-link", clock.Now)
	require.NoError(t, err)

	_, err = writer.Write([]byte("first\n"))
	require.NoError(t, err)

	clock.current = time.Date(2026, 12, 9, 0, 1, 0, 0, time.Local)

	_, err = writer.Write([]byte("second\n"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	first, err := os.ReadFile(filepath.Join(directory, "desk-link-2026-12-08.log"))
	require.NoError(t, err)
	second, err := os.ReadFile(filepath.Join(directory, "desk-link-2026-12-09.log"))
	require.NoError(t, err)

	assert.Equal(t, "first\n", string(first))
	assert.Equal(t, "second\n", string(second))
}

func TestNewDailyWriterRemovesFilesOlderThanRetention(t *testing.T) {
	directory := t.TempDir()
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)

	names := map[string]bool{
		"desk-link-2026-11-30.log": false,
		"desk-link-2026-12-01.log": true,
		"desk-link-2026-12-07.log": true,
		"other-2026-11-01.log":     true,
		"desk-link-notes.txt":      true,
	}

	for name := range names {
		require.NoError(t, os.WriteFile(filepath.Join(directory, name), []byte("x"), 0o600))
	}

	writer, err := NewDailyWriterWithClock(directory, "desk-link", func() time.Time { return now })
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	for name, isKept := range names {
		_, statErr := os.Stat(filepath.Join(directory, name))

		if isKept {
			assert.NoError(t, statErr, name)
		} else {
			assert.True(t, os.IsNotExist(statErr), name)
		}
	}
}

func TestNewDailyWriterCreatesMissingDirectory(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "nested", "logs")

	writer, err := NewDailyWriter(directory, "desk-link")
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	info, err := os.Stat(directory)
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestNewDailyWriterRejectsEmptyArguments(t *testing.T) {
	_, err := NewDailyWriter("", "desk-link")
	assert.Error(t, err)

	_, err = NewDailyWriter(t.TempDir(), "")
	assert.Error(t, err)
}

func TestWriteReturnsErrorWhenDirectoryIsRemoved(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "logs")
	clock := &stepClock{current: time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)}

	writer, err := NewDailyWriterWithClock(directory, "desk-link", clock.Now)
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(directory))

	clock.current = time.Date(2026, 12, 9, 10, 0, 0, 0, time.Local)

	assert.NotPanics(t, func() {
		_, writeErr := writer.Write([]byte("lost\n"))
		assert.Error(t, writeErr)
	})
}

func TestListRecentReturnsOnlyFilesModifiedAfterSince(t *testing.T) {
	directory := t.TempDir()
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local)

	files := map[string]time.Time{
		"a-recent.log": now.AddDate(0, 0, -2),
		"b-old.log":    now.AddDate(0, 0, -8),
		"c-recent.txt": now.AddDate(0, 0, -1),
	}

	for name, modifiedAt := range files {
		path := filepath.Join(directory, name)
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
		require.NoError(t, os.Chtimes(path, modifiedAt, modifiedAt))
	}

	paths, err := ListRecent(directory, now.AddDate(0, 0, -RetentionDays))
	require.NoError(t, err)

	assert.Equal(t, []string{filepath.Join(directory, "a-recent.log")}, paths)
}

func TestListRecentReturnsEmptyForMissingDirectory(t *testing.T) {
	paths, err := ListRecent(filepath.Join(t.TempDir(), "missing"), time.Now())

	require.NoError(t, err)
	assert.Empty(t, paths)
}
