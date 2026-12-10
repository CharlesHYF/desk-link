//go:build !windows

// 校验监视器的启动检查、60 秒等待期、暂停监视与安装记录更新
// 创建日期：2026-12-05
// 修改日期：2026-12-10

package appwatch

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testWaitTimeout = 3 * time.Second

var watcherTestStart = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

// fakeClock 是手动推进的时钟，Advance 触发所有到期的定时器。
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

// fakeTimer 是 fakeClock 创建的定时器。
type fakeTimer struct {
	clock     *fakeClock
	deadline  time.Time
	channel   chan time.Time
	isStopped bool
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: watcherTestStart}
}

func (clock *fakeClock) Now() time.Time {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	return clock.now
}

func (clock *fakeClock) NewTimer(duration time.Duration) Timer {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	timer := &fakeTimer{clock: clock, deadline: clock.now.Add(duration), channel: make(chan time.Time, 1)}
	clock.timers = append(clock.timers, timer)

	return timer
}

// Advance 推进时间并触发到期的定时器。
func (clock *fakeClock) Advance(duration time.Duration) {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	clock.now = clock.now.Add(duration)

	for _, timer := range clock.timers {
		if timer.isStopped || timer.deadline.After(clock.now) {
			continue
		}

		timer.isStopped = true
		timer.channel <- clock.now
	}
}

// hasActiveTimerAt 判断是否存在到期时刻为 deadline 且未停止、未触发的定时器。
func (clock *fakeClock) hasActiveTimerAt(deadline time.Time) bool {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	for _, timer := range clock.timers {
		if !timer.isStopped && timer.deadline.Equal(deadline) {
			return true
		}
	}

	return false
}

func (timer *fakeTimer) Channel() <-chan time.Time {
	return timer.channel
}

func (timer *fakeTimer) Stop() {
	timer.clock.mu.Lock()
	defer timer.clock.mu.Unlock()

	timer.isStopped = true
}

// fakeFinder 返回预设的副本列表并统计调用次数。
type fakeFinder struct {
	mu        sync.Mutex
	copies    []string
	err       error
	callCount int
}

func (finder *fakeFinder) FindCopies(_ context.Context) ([]string, error) {
	finder.mu.Lock()
	defer finder.mu.Unlock()

	finder.callCount++

	return finder.copies, finder.err
}

func (finder *fakeFinder) setResult(copies []string, err error) {
	finder.mu.Lock()
	defer finder.mu.Unlock()

	finder.copies = copies
	finder.err = err
}

func (finder *fakeFinder) getCallCount() int {
	finder.mu.Lock()
	defer finder.mu.Unlock()

	return finder.callCount
}

// fakeEventSource 由测试手动触发信号，并记录监视路径。
type fakeEventSource struct {
	mu         sync.Mutex
	signals    chan struct{}
	watched    []string
	closeCount int
	watchErr   error
}

func newFakeEventSource() *fakeEventSource {
	return &fakeEventSource{signals: make(chan struct{}, 8)}
}

func (source *fakeEventSource) Signals() <-chan struct{} {
	return source.signals
}

func (source *fakeEventSource) Watch(appPath string) error {
	source.mu.Lock()
	defer source.mu.Unlock()

	source.watched = append(source.watched, appPath)

	return source.watchErr
}

func (source *fakeEventSource) Close() error {
	source.mu.Lock()
	defer source.mu.Unlock()

	source.closeCount++

	return nil
}

func (source *fakeEventSource) trigger() {
	source.signals <- struct{}{}
}

func (source *fakeEventSource) getWatched() []string {
	source.mu.Lock()
	defer source.mu.Unlock()

	return append([]string(nil), source.watched...)
}

// watcherFixture 汇总一次监视器测试的依赖与运行结果通道。
type watcherFixture struct {
	layout       macdeploy.Layout
	clock        *fakeClock
	finder       *fakeFinder
	source       *fakeEventSource
	confirmCalls chan struct{}
	confirmErr   error
	runResult    chan error
	cancel       context.CancelFunc
}

func newWatcherFixture(t *testing.T) *watcherFixture {
	t.Helper()

	return &watcherFixture{
		layout:       newTestLayout(t),
		clock:        newFakeClock(),
		finder:       &fakeFinder{},
		source:       newFakeEventSource(),
		confirmCalls: make(chan struct{}, 4),
		runResult:    make(chan error, 1),
	}
}

// start 创建监视器并在后台运行，测试结束时自动取消。
func (fixture *watcherFixture) start(t *testing.T) {
	t.Helper()

	watcher, err := NewWatcher(WatcherOptions{
		Layout: fixture.layout,
		Finder: fixture.finder,
		Clock:  fixture.clock,
		OnConfirmDelete: func(_ context.Context) error {
			fixture.confirmCalls <- struct{}{}

			return fixture.confirmErr
		},
		EventSource: fixture.source,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	fixture.cancel = cancel

	t.Cleanup(cancel)

	go func() {
		fixture.runResult <- watcher.Run(ctx)
	}()
}

// writeRecord 写入指向 appPath 的安装记录。
func (fixture *watcherFixture) writeRecord(t *testing.T, appPath string) {
	t.Helper()

	record := macdeploy.InstallRecord{AppBundlePath: appPath, Version: "1.2.3", InstalledAt: watcherTestStart.Add(-time.Hour)}
	require.NoError(t, macdeploy.WriteInstallRecord(fixture.layout, record))
}

// waitForActiveTimer 等待指定到期时刻的定时器出现，用于同步后台协程的进度。
func (fixture *watcherFixture) waitForActiveTimer(t *testing.T, deadline time.Time) {
	t.Helper()

	require.Eventually(t, func() bool {
		return fixture.clock.hasActiveTimerAt(deadline)
	}, testWaitTimeout, time.Millisecond, "等待定时器 %s", deadline)
}

// waitForTimerGone 等待指定到期时刻的定时器被取消或触发。
func (fixture *watcherFixture) waitForTimerGone(t *testing.T, deadline time.Time) {
	t.Helper()

	require.Eventually(t, func() bool {
		return !fixture.clock.hasActiveTimerAt(deadline)
	}, testWaitTimeout, time.Millisecond, "等待定时器 %s 取消", deadline)
}

// expectConfirm 断言回调已被调用且 Run 正常返回。
func (fixture *watcherFixture) expectConfirm(t *testing.T) {
	t.Helper()

	select {
	case <-fixture.confirmCalls:
	case <-time.After(testWaitTimeout):
		t.Fatal("等待 OnConfirmDelete 被调用超时")
	}

	select {
	case err := <-fixture.runResult:
		require.NoError(t, err)
	case <-time.After(testWaitTimeout):
		t.Fatal("等待 Run 返回超时")
	}
}

// expectNoConfirm 断言回调没有被调用。
func (fixture *watcherFixture) expectNoConfirm(t *testing.T) {
	t.Helper()

	assert.Empty(t, fixture.confirmCalls, "不应触发清理")
}

// stop 取消 ctx 并断言 Run 返回 nil。
func (fixture *watcherFixture) stop(t *testing.T) {
	t.Helper()

	fixture.cancel()

	select {
	case err := <-fixture.runResult:
		require.NoError(t, err)
	case <-time.After(testWaitTimeout):
		t.Fatal("取消后等待 Run 返回超时")
	}
}

func TestNewWatcherValidatesOptions(t *testing.T) {
	finder := &fakeFinder{}
	layout := newTestLayout(t)
	onConfirm := func(_ context.Context) error { return nil }

	_, err := NewWatcher(WatcherOptions{Finder: finder, OnConfirmDelete: onConfirm})
	require.Error(t, err)

	_, err = NewWatcher(WatcherOptions{Layout: layout, OnConfirmDelete: onConfirm})
	require.Error(t, err)

	_, err = NewWatcher(WatcherOptions{Layout: layout, Finder: finder})
	require.Error(t, err)

	watcher, err := NewWatcher(WatcherOptions{Layout: layout, Finder: finder, OnConfirmDelete: onConfirm})
	require.NoError(t, err)
	assert.NotNil(t, watcher)
}

func TestWatcherDeletesOnlyAfterFullWaitWhenAppAlreadyMissingAtStartup(t *testing.T) {
	fixture := newWatcherFixture(t)
	fixture.writeRecord(t, filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app"))
	fixture.start(t)

	waitDeadline := watcherTestStart.Add(DeleteConfirmWait)
	fixture.waitForActiveTimer(t, waitDeadline)

	fixture.clock.Advance(59 * time.Second)
	fixture.waitForActiveTimer(t, watcherTestStart.Add(59*time.Second+PollInterval))
	fixture.expectNoConfirm(t)
	assert.Equal(t, 0, fixture.finder.getCallCount())

	fixture.clock.Advance(time.Second)
	fixture.expectConfirm(t)
	assert.Equal(t, 1, fixture.finder.getCallCount())
}

func TestWatcherEnterWaitWhenAppRemovedWhileRunning(t *testing.T) {
	fixture := newWatcherFixture(t)
	appPath := filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app")
	writeBundle(t, appPath, macdeploy.AppBundleID)
	fixture.writeRecord(t, appPath)
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(PollInterval))
	fixture.expectNoConfirm(t)

	require.NoError(t, os.RemoveAll(appPath))
	fixture.source.trigger()
	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))

	fixture.clock.Advance(DeleteConfirmWait)
	fixture.expectConfirm(t)
}

func TestWatcherPutBackWithinWaitDoesNotDelete(t *testing.T) {
	fixture := newWatcherFixture(t)
	appPath := filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app")
	fixture.writeRecord(t, appPath)
	fixture.start(t)

	waitDeadline := watcherTestStart.Add(DeleteConfirmWait)
	fixture.waitForActiveTimer(t, waitDeadline)

	fixture.clock.Advance(30 * time.Second)
	writeBundle(t, appPath, macdeploy.AppBundleID)
	fixture.source.trigger()
	fixture.waitForTimerGone(t, waitDeadline)

	fixture.clock.Advance(time.Hour)
	fixture.waitForActiveTimer(t, watcherTestStart.Add(30*time.Second+time.Hour+PollInterval))
	fixture.expectNoConfirm(t)
	assert.Equal(t, 0, fixture.finder.getCallCount())

	fixture.stop(t)
}

func TestWatcherRewatchesCopyAndUpdatesInstallRecord(t *testing.T) {
	fixture := newWatcherFixture(t)
	oldPath := filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app")
	newPath := filepath.Join(fixture.layout.Root(), "Users", "a", "Applications", "DeskLink.app")
	fixture.writeRecord(t, oldPath)
	fixture.finder.setResult([]string{newPath}, nil)
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))
	fixture.clock.Advance(DeleteConfirmWait)

	require.Eventually(t, func() bool {
		record, err := macdeploy.ReadInstallRecord(fixture.layout)

		return err == nil && record.AppBundlePath == newPath
	}, testWaitTimeout, time.Millisecond)

	record, err := macdeploy.ReadInstallRecord(fixture.layout)
	require.NoError(t, err)
	assert.Equal(t, "1.2.3", record.Version, "版本字段保持不变")
	assert.Equal(t, watcherTestStart.Add(-time.Hour), record.InstalledAt, "安装时间保持不变")

	require.Eventually(t, func() bool {
		watched := fixture.source.getWatched()

		return watched[len(watched)-1] == newPath
	}, testWaitTimeout, time.Millisecond)

	fixture.expectNoConfirm(t)
	fixture.stop(t)
	assert.Equal(t, 1, fixture.source.closeCount)
}

func TestWatcherMissingRecordWithoutCopyDeletesAfterWait(t *testing.T) {
	fixture := newWatcherFixture(t)
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))
	fixture.clock.Advance(DeleteConfirmWait)

	fixture.expectConfirm(t)
}

func TestWatcherMissingRecordWithCopyRewritesRecord(t *testing.T) {
	fixture := newWatcherFixture(t)
	copyPath := filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app")
	fixture.finder.setResult([]string{copyPath}, nil)
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))
	fixture.clock.Advance(DeleteConfirmWait)

	require.Eventually(t, func() bool {
		record, err := macdeploy.ReadInstallRecord(fixture.layout)

		return err == nil && record.AppBundlePath == copyPath
	}, testWaitTimeout, time.Millisecond)

	record, err := macdeploy.ReadInstallRecord(fixture.layout)
	require.NoError(t, err)
	assert.Equal(t, watcherTestStart.Add(DeleteConfirmWait), record.InstalledAt, "记录缺失时安装时间取当前时刻")

	fixture.expectNoConfirm(t)
	fixture.stop(t)
}

func TestWatcherCorruptRecordIsTreatedAsMissing(t *testing.T) {
	fixture := newWatcherFixture(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(fixture.layout.InstallRecordFile()), 0o755))
	require.NoError(t, os.WriteFile(fixture.layout.InstallRecordFile(), []byte("{broken"), 0o644))
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))
	fixture.clock.Advance(DeleteConfirmWait)

	fixture.expectConfirm(t)
}

func TestWatcherRecordPointingIntoTrashIsTreatedAsMissing(t *testing.T) {
	fixture := newWatcherFixture(t)
	trashPath := filepath.Join(fixture.layout.Root(), "Users", "a", ".Trash", "DeskLink.app")
	writeBundle(t, trashPath, macdeploy.AppBundleID)
	fixture.writeRecord(t, trashPath)
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))
	fixture.clock.Advance(DeleteConfirmWait)

	fixture.expectConfirm(t)
}

func TestWatcherPresentPathWithOtherBundleIDCountsAsMissing(t *testing.T) {
	fixture := newWatcherFixture(t)
	appPath := filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app")
	writeBundle(t, appPath, "com.example.replacement")
	fixture.writeRecord(t, appPath)
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))
	fixture.clock.Advance(DeleteConfirmWait)

	fixture.expectConfirm(t)
}

func TestWatcherPauseMarkerCancelsWaitAndResumeRechecksImmediately(t *testing.T) {
	fixture := newWatcherFixture(t)
	appPath := filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app")
	writeBundle(t, appPath, macdeploy.AppBundleID)
	fixture.writeRecord(t, appPath)
	fixture.start(t)
	fixture.waitForActiveTimer(t, watcherTestStart.Add(PollInterval))

	require.NoError(t, macdeploy.WritePauseMarker(fixture.layout, 5*time.Minute, fixture.clock.Now()))
	require.NoError(t, os.RemoveAll(appPath))
	fixture.source.trigger()

	fixture.clock.Advance(time.Minute)
	fixture.waitForActiveTimer(t, watcherTestStart.Add(time.Minute+PollInterval))
	fixture.expectNoConfirm(t)
	assert.Equal(t, 0, fixture.finder.getCallCount())
	assert.False(t, fixture.clock.hasActiveTimerAt(watcherTestStart.Add(time.Minute+DeleteConfirmWait)), "暂停期间不得启动等待期")

	require.NoError(t, macdeploy.RemovePauseMarker(fixture.layout))
	fixture.source.trigger()

	fixture.waitForActiveTimer(t, watcherTestStart.Add(time.Minute+DeleteConfirmWait))

	fixture.clock.Advance(DeleteConfirmWait)
	fixture.expectConfirm(t)
}

func TestWatcherPauseMarkerAppearingDuringWaitCancelsIt(t *testing.T) {
	fixture := newWatcherFixture(t)
	fixture.writeRecord(t, filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app"))
	fixture.start(t)

	waitDeadline := watcherTestStart.Add(DeleteConfirmWait)
	fixture.waitForActiveTimer(t, waitDeadline)

	require.NoError(t, macdeploy.WritePauseMarker(fixture.layout, 10*time.Minute, fixture.clock.Now()))
	fixture.source.trigger()
	fixture.waitForTimerGone(t, waitDeadline)

	fixture.clock.Advance(DeleteConfirmWait)
	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait+PollInterval))
	fixture.expectNoConfirm(t)
	assert.Equal(t, 0, fixture.finder.getCallCount())

	fixture.stop(t)
}

func TestWatcherFinderFailureDoesNotDeleteAndRestartsWait(t *testing.T) {
	fixture := newWatcherFixture(t)
	fixture.writeRecord(t, filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app"))
	fixture.finder.setResult(nil, errors.New("Spotlight 不可用"))
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))
	fixture.clock.Advance(DeleteConfirmWait)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(2*DeleteConfirmWait))
	fixture.expectNoConfirm(t)

	fixture.finder.setResult(nil, nil)
	fixture.clock.Advance(DeleteConfirmWait)

	fixture.expectConfirm(t)
	assert.Equal(t, 2, fixture.finder.getCallCount())
}

func TestWatcherConfirmDeleteErrorIsReturned(t *testing.T) {
	fixture := newWatcherFixture(t)
	fixture.confirmErr = errors.New("清理失败")
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))
	fixture.clock.Advance(DeleteConfirmWait)

	select {
	case err := <-fixture.runResult:
		require.ErrorIs(t, err, fixture.confirmErr)
	case <-time.After(testWaitTimeout):
		t.Fatal("等待 Run 返回超时")
	}
}

func TestWatcherContextCancelReturnsNilWithoutDelete(t *testing.T) {
	fixture := newWatcherFixture(t)
	fixture.writeRecord(t, filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app"))
	fixture.start(t)
	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))

	fixture.stop(t)

	fixture.expectNoConfirm(t)
	assert.False(t, fixture.clock.hasActiveTimerAt(watcherTestStart.Add(DeleteConfirmWait)), "取消后等待期定时器应被停止")
}

func TestWatcherPollingFindsRemovalWithoutEvents(t *testing.T) {
	fixture := newWatcherFixture(t)
	appPath := filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app")
	writeBundle(t, appPath, macdeploy.AppBundleID)
	fixture.writeRecord(t, appPath)
	fixture.start(t)
	fixture.waitForActiveTimer(t, watcherTestStart.Add(PollInterval))

	require.NoError(t, os.RemoveAll(appPath))
	fixture.clock.Advance(PollInterval)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(PollInterval+DeleteConfirmWait))
	fixture.clock.Advance(DeleteConfirmWait)
	fixture.expectConfirm(t)
}

func TestKqueueSourceSignalsWhenAppDirectoryIsRemoved(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("kqueue 只在 macOS 上可用")
	}

	root := t.TempDir()
	appPath := filepath.Join(root, "Applications", "DeskLink.app")
	writeBundle(t, appPath, macdeploy.AppBundleID)

	source := newEventSource(slog.New(slog.DiscardHandler))
	defer func() {
		require.NoError(t, source.Close())
	}()

	require.NoError(t, source.Watch(appPath))
	assert.Empty(t, source.Signals())

	require.NoError(t, os.RemoveAll(appPath))

	select {
	case <-source.Signals():
	case <-time.After(testWaitTimeout):
		t.Fatal("应用包被删除后没有收到 kqueue 信号")
	}

	require.NoError(t, source.Watch(filepath.Join(root, "Missing", "DeskLink.app")))
	require.NoError(t, source.Watch(""))
}

func TestKqueueSourceSignalsWhenAppIsCreatedInWatchedParent(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("kqueue 只在 macOS 上可用")
	}

	root := t.TempDir()
	appPath := filepath.Join(root, "Applications", "DeskLink.app")
	require.NoError(t, os.MkdirAll(filepath.Dir(appPath), 0o755))

	source := newEventSource(slog.New(slog.DiscardHandler))
	defer func() {
		require.NoError(t, source.Close())
	}()

	require.NoError(t, source.Watch(appPath))

	writeBundle(t, appPath, macdeploy.AppBundleID)

	select {
	case <-source.Signals():
	case <-time.After(testWaitTimeout):
		t.Fatal("父目录出现应用包后没有收到 kqueue 信号")
	}
}

func TestPollOnlySourceNeverSignals(t *testing.T) {
	source := pollOnlySource{}

	assert.Nil(t, source.Signals())
	require.NoError(t, source.Watch("/anything"))
	require.NoError(t, source.Close())
}

func TestWatcherPauseMarkerAtWaitExpiryCancelsWithoutFindingCopies(t *testing.T) {
	fixture := newWatcherFixture(t)
	fixture.writeRecord(t, filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app"))
	fixture.start(t)

	waitDeadline := watcherTestStart.Add(DeleteConfirmWait)
	fixture.waitForActiveTimer(t, waitDeadline)

	require.NoError(t, macdeploy.WritePauseMarker(fixture.layout, 10*time.Minute, fixture.clock.Now()))
	fixture.clock.Advance(DeleteConfirmWait)

	fixture.waitForActiveTimer(t, waitDeadline.Add(PollInterval))
	fixture.expectNoConfirm(t)
	assert.Equal(t, 0, fixture.finder.getCallCount(), "等待期满时处于暂停监视不得查找副本")

	fixture.stop(t)
}

func TestWatcherAppPutBackAtWaitExpiryWithoutEventDoesNotDelete(t *testing.T) {
	fixture := newWatcherFixture(t)
	appPath := filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app")
	fixture.writeRecord(t, appPath)
	fixture.start(t)

	waitDeadline := watcherTestStart.Add(DeleteConfirmWait)
	fixture.waitForActiveTimer(t, waitDeadline)

	writeBundle(t, appPath, macdeploy.AppBundleID)
	fixture.clock.Advance(DeleteConfirmWait)

	fixture.waitForActiveTimer(t, waitDeadline.Add(PollInterval))
	fixture.expectNoConfirm(t)
	assert.Equal(t, 0, fixture.finder.getCallCount(), "等待期满时应用包已放回不得查找副本")

	fixture.stop(t)
}

func TestWatcherBinaryInfoPlistIsTreatedAsPresent(t *testing.T) {
	fixture := newWatcherFixture(t)
	appPath := filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app")
	contentsDir := filepath.Join(appPath, "Contents")
	require.NoError(t, os.MkdirAll(contentsDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(contentsDir, "Info.plist"), []byte("bplist00\x00\x01\x02"), 0o644))
	fixture.writeRecord(t, appPath)
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(PollInterval))
	assert.False(t, fixture.clock.hasActiveTimerAt(watcherTestStart.Add(DeleteConfirmWait)), "无法解析 plist 时不得启动等待期")
	fixture.expectNoConfirm(t)

	fixture.stop(t)
}

func TestWatcherCorruptPauseMarkerIsTreatedAsNotPaused(t *testing.T) {
	fixture := newWatcherFixture(t)
	fixture.writeRecord(t, filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app"))
	require.NoError(t, os.MkdirAll(filepath.Dir(fixture.layout.PauseMarkerFile()), 0o755))
	require.NoError(t, os.WriteFile(fixture.layout.PauseMarkerFile(), []byte("{broken"), 0o644))
	fixture.start(t)

	fixture.waitForActiveTimer(t, watcherTestStart.Add(DeleteConfirmWait))
	fixture.clock.Advance(DeleteConfirmWait)

	fixture.expectConfirm(t)
}

func TestWatcherMaintenanceDoesNotWatchAppPath(t *testing.T) {
	fixture := newWatcherFixture(t)
	appPath := filepath.Join(fixture.layout.Root(), "Applications", "DeskLink.app")
	writeBundle(t, appPath, macdeploy.AppBundleID)
	fixture.writeRecord(t, appPath)

	watcher, err := NewWatcher(WatcherOptions{
		Layout: fixture.layout,
		Finder: fixture.finder,
		Clock:  fixture.clock,
		OnConfirmDelete: func(_ context.Context) error {
			return nil
		},
		EventSource: fixture.source,
	})
	require.NoError(t, err)

	require.NoError(t, watcher.RunMaintenance(context.Background()))
	assert.Empty(t, fixture.source.getWatched(), "维护检查只轮询，不打开受隐私保护的应用目录")
}

func TestWatcherLogsWatchFailureOncePerPath(t *testing.T) {
	var logBuffer bytes.Buffer
	source := newFakeEventSource()
	source.watchErr = errors.New("operation not permitted")
	watcher := &Watcher{
		logger:      slog.New(slog.NewTextHandler(&logBuffer, nil)),
		eventSource: source,
		appPath:     "/Users/test/Documents/DeskLink.app",
	}

	watcher.refreshEventSource()
	watcher.refreshEventSource()
	watcher.refreshEventSource()

	assert.Equal(t, 1, bytes.Count(logBuffer.Bytes(), []byte("切换事件监视路径失败")))
}
