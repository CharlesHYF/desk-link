//go:build !windows

// 校验暂停监视标记的写入、过期、截断与损坏处理
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package macdeploy

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var pauseTestNow = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

func TestPauseMarkerActiveThenExpired(t *testing.T) {
	layout := newTestLayout(t)

	require.NoError(t, WritePauseMarker(layout, 5*time.Minute, pauseTestNow))

	isPaused, err := IsWatchPaused(layout, pauseTestNow.Add(4*time.Minute))
	require.NoError(t, err)
	assert.True(t, isPaused)

	isPaused, err = IsWatchPaused(layout, pauseTestNow.Add(5*time.Minute))
	require.NoError(t, err)
	assert.False(t, isPaused)

	isPaused, err = IsWatchPaused(layout, pauseTestNow.Add(time.Hour))
	require.NoError(t, err)
	assert.False(t, isPaused)
}

func TestPauseMarkerTruncatesToMaximum(t *testing.T) {
	layout := newTestLayout(t)

	require.NoError(t, WritePauseMarker(layout, 3*time.Hour, pauseTestNow))

	isPaused, err := IsWatchPaused(layout, pauseTestNow.Add(MaxPauseDuration-time.Second))
	require.NoError(t, err)
	assert.True(t, isPaused)

	isPaused, err = IsWatchPaused(layout, pauseTestNow.Add(MaxPauseDuration+time.Second))
	require.NoError(t, err)
	assert.False(t, isPaused)
}

func TestPauseMarkerContentFormat(t *testing.T) {
	layout := newTestLayout(t)
	require.NoError(t, WritePauseMarker(layout, time.Minute, pauseTestNow))

	content, err := os.ReadFile(layout.PauseMarkerFile())
	require.NoError(t, err)

	var fields map[string]string
	require.NoError(t, json.Unmarshal(content, &fields))
	assert.Equal(t, map[string]string{"until": "2026-12-04T12:01:00Z"}, fields)
}

func TestWritePauseMarkerRejectsNonPositiveDuration(t *testing.T) {
	layout := newTestLayout(t)

	for _, duration := range []time.Duration{0, -time.Minute} {
		assert.Error(t, WritePauseMarker(layout, duration, pauseTestNow))
	}

	_, err := os.Stat(layout.PauseMarkerFile())
	assert.True(t, os.IsNotExist(err))
}

func TestIsWatchPausedMissingFile(t *testing.T) {
	isPaused, err := IsWatchPaused(newTestLayout(t), pauseTestNow)

	require.NoError(t, err)
	assert.False(t, isPaused)
}

func TestIsWatchPausedCorruptedContent(t *testing.T) {
	contents := []string{"not json", "", `{"until":"yesterday"}`, `{}`}

	for _, content := range contents {
		layout := newTestLayout(t)
		require.NoError(t, os.MkdirAll(layout.DataDir(), 0o755))
		require.NoError(t, os.WriteFile(layout.PauseMarkerFile(), []byte(content), 0o644))

		isPaused, err := IsWatchPaused(layout, pauseTestNow)

		assert.Error(t, err, content)
		assert.False(t, isPaused, content)
	}
}

func TestRemovePauseMarker(t *testing.T) {
	layout := newTestLayout(t)

	require.NoError(t, RemovePauseMarker(layout))

	require.NoError(t, WritePauseMarker(layout, time.Minute, pauseTestNow))
	require.NoError(t, RemovePauseMarker(layout))

	isPaused, err := IsWatchPaused(layout, pauseTestNow)
	require.NoError(t, err)
	assert.False(t, isPaused)
}
