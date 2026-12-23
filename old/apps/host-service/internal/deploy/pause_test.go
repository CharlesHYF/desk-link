//go:build !windows

// 暂停与恢复监视函数的单元测试
// 创建日期：2026-12-06
// 修改日期：2026-12-07

package deploy

import (
	"os"
	"testing"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestLayout(t *testing.T) macdeploy.Layout {
	t.Helper()

	layout, err := macdeploy.NewLayout(t.TempDir())
	require.NoError(t, err)

	return layout
}

func TestPauseWatchWritesMarker(t *testing.T) {
	layout := newTestLayout(t)
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

	require.NoError(t, PauseWatch(layout, 5*time.Minute, now))

	isPaused, err := macdeploy.IsWatchPaused(layout, now.Add(4*time.Minute))
	require.NoError(t, err)
	assert.True(t, isPaused)

	isPaused, err = macdeploy.IsWatchPaused(layout, now.Add(6*time.Minute))
	require.NoError(t, err)
	assert.False(t, isPaused)
}

func TestPauseWatchRejectsNonPositiveDuration(t *testing.T) {
	layout := newTestLayout(t)

	err := PauseWatch(layout, 0, time.Now())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "暂停监视应用包失败")
	assert.NoFileExists(t, layout.PauseMarkerFile())
}

func TestResumeWatchRemovesMarkerAndToleratesMissing(t *testing.T) {
	layout := newTestLayout(t)
	now := time.Now()

	require.NoError(t, ResumeWatch(layout))
	require.NoError(t, PauseWatch(layout, time.Minute, now))
	require.NoError(t, ResumeWatch(layout))

	_, err := os.Stat(layout.PauseMarkerFile())
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestResumeWatchReturnsErrorWhenRemoveFails(t *testing.T) {
	layout := newTestLayout(t)
	require.NoError(t, os.MkdirAll(layout.PauseMarkerFile(), 0o755))
	require.NoError(t, os.WriteFile(layout.PauseMarkerFile()+"/child", []byte("x"), 0o644))

	err := ResumeWatch(layout)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "恢复监视应用包失败")
}
