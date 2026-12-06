//go:build !windows

// 部署子命令解析与分发的单元测试
// 创建日期：2026-12-06
// 修改日期：2026-12-07

package deploy

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/version"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type commandFixture struct {
	environment commandEnvironment
	runner      *fakeRunner
	stderr      *bytes.Buffer
	now         time.Time
}

func newCommandFixture(t *testing.T) *commandFixture {
	t.Helper()

	runner := &fakeRunner{}
	stderr := &bytes.Buffer{}
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

	return &commandFixture{
		environment: commandEnvironment{
			goos:   "darwin",
			isRoot: func() bool { return true },
			layout: newTestLayout(t),
			runner: runner,
			now:    func() time.Time { return now },
			stderr: stderr,
		},
		runner: runner,
		stderr: stderr,
		now:    now,
	}
}

func (fixture *commandFixture) run(args ...string) error {
	return runCommand(context.Background(), args, nil, fixture.environment)
}

func (fixture *commandFixture) isPausedAfter(offset time.Duration) bool {
	isPaused, err := macdeploy.IsWatchPaused(fixture.environment.layout, fixture.now.Add(offset))
	if err != nil {
		return false
	}

	return isPaused
}

func TestRunCommandRejectsUnknownOrMissingCommand(t *testing.T) {
	fixture := newCommandFixture(t)

	err := fixture.run("unknown")
	require.ErrorIs(t, err, ErrUsage)
	assert.Contains(t, err.Error(), "未知子命令")

	err = fixture.run()
	require.ErrorIs(t, err, ErrUsage)
}

func TestRunCommandRejectsNonDarwin(t *testing.T) {
	fixture := newCommandFixture(t)
	fixture.environment.goos = "windows"

	err := fixture.run("resume-watch")

	require.ErrorIs(t, err, ErrUnsupportedPlatform)
	assert.Equal(t, "仅支持 macOS", err.Error())
}

func TestRunCommandRejectsNonRoot(t *testing.T) {
	fixture := newCommandFixture(t)
	fixture.environment.isRoot = func() bool { return false }

	for _, args := range [][]string{{"install", "--app-bundle", "/Applications/DeskLink.app"}, {"pause-watch"}, {"resume-watch"}} {
		err := fixture.run(args...)

		require.ErrorIs(t, err, ErrNeedsAdmin)
		assert.Equal(t, "需要管理员权限", err.Error())
	}

	assert.Empty(t, fixture.runner.getCalls())
}

func TestPauseWatchCommandDefaultsToFifteenMinutes(t *testing.T) {
	fixture := newCommandFixture(t)

	require.NoError(t, fixture.run("pause-watch"))

	assert.True(t, fixture.isPausedAfter(14*time.Minute))
	assert.False(t, fixture.isPausedAfter(16*time.Minute))
}

func TestPauseWatchCommandUsesMinutesAndCapsAtThirty(t *testing.T) {
	fixture := newCommandFixture(t)

	require.NoError(t, fixture.run("pause-watch", "--minutes", "5"))
	assert.True(t, fixture.isPausedAfter(4*time.Minute))
	assert.False(t, fixture.isPausedAfter(6*time.Minute))

	require.NoError(t, fixture.run("pause-watch", "--minutes", "90"))
	assert.True(t, fixture.isPausedAfter(29*time.Minute))
	assert.False(t, fixture.isPausedAfter(31*time.Minute))
}

func TestPauseWatchCommandRejectsInvalidArguments(t *testing.T) {
	testCases := [][]string{
		{"pause-watch", "--minutes", "abc"},
		{"pause-watch", "--unknown"},
		{"pause-watch", "extra"},
	}

	for _, args := range testCases {
		fixture := newCommandFixture(t)

		require.ErrorIs(t, fixture.run(args...), ErrUsage, args)
		assert.NoFileExists(t, fixture.environment.layout.PauseMarkerFile())
	}
}

func TestPauseWatchCommandRejectsZeroMinutes(t *testing.T) {
	fixture := newCommandFixture(t)

	err := fixture.run("pause-watch", "--minutes", "0")

	require.Error(t, err)
	assert.NoFileExists(t, fixture.environment.layout.PauseMarkerFile())
}

func TestResumeWatchCommandRemovesMarker(t *testing.T) {
	fixture := newCommandFixture(t)
	require.NoError(t, fixture.run("pause-watch"))

	require.NoError(t, fixture.run("resume-watch"))

	assert.NoFileExists(t, fixture.environment.layout.PauseMarkerFile())
	require.ErrorIs(t, fixture.run("resume-watch", "extra"), ErrUsage)
}

func TestInstallCommandRequiresAppBundle(t *testing.T) {
	fixture := newCommandFixture(t)

	err := fixture.run("install")

	require.ErrorIs(t, err, ErrUsage)
	assert.Contains(t, err.Error(), "--app-bundle")
}

func TestInstallCommandRejectsInvalidArguments(t *testing.T) {
	fixture := newCommandFixture(t)

	require.ErrorIs(t, fixture.run("install", "--bogus"), ErrUsage)
	require.ErrorIs(t, fixture.run("install", "--app-bundle", "/a.app", "extra"), ErrUsage)
}

func TestInstallCommandPassesArgumentsToInstall(t *testing.T) {
	fixture := newCommandFixture(t)
	appBundlePath := filepath.Join(t.TempDir(), "DeskLink.app")
	writeTestBundle(t, appBundlePath, macdeploy.AppBundleID)
	helperSource := filepath.Join(t.TempDir(), "desk-link")
	require.NoError(t, os.WriteFile(helperSource, []byte("helper"), 0o700))
	fixture.environment.helperSource = helperSource

	err := fixture.run("install", "--app-bundle", appBundlePath)
	require.ErrorIs(t, err, ErrSunshinePayloadMissing)

	fixture.environment.isRoot = func() bool { return true }
	err = runCommand(context.Background(), []string{"install", "--app-bundle", appBundlePath, "--allow-missing-sunshine"}, nil, fixture.environment)
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrSunshinePayloadMissing)
}

func TestWriteVersionPrintsCurrentVersion(t *testing.T) {
	var output bytes.Buffer

	require.NoError(t, WriteVersion(&output))

	assert.Equal(t, version.Get()+"\n", output.String())
}

func TestRunCommandUsesRealEnvironment(t *testing.T) {
	err := RunCommand(context.Background(), []string{"unknown"}, nil)

	require.ErrorIs(t, err, ErrUsage)
}
