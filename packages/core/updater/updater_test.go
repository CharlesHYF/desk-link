// 校验更新状态机：定时检查、下载、会话中推迟安装、失败与取消
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testCurrentVersion = "1.0.0"
	testWaitTimeout    = 5 * time.Second
	testPollStep       = 5 * time.Millisecond

	testSessionPollInterval = 5 * time.Millisecond
)

// fakeSource 返回预设的 Release 或错误，并统计调用次数。
type fakeSource struct {
	mutex   sync.Mutex
	release Release
	err     error
	calls   int
}

func (source *fakeSource) GetLatestRelease(context.Context) (Release, error) {
	source.mutex.Lock()
	defer source.mutex.Unlock()

	source.calls++

	return source.release, source.err
}

func (source *fakeSource) set(release Release, err error) {
	source.mutex.Lock()
	defer source.mutex.Unlock()

	source.release = release
	source.err = err
}

func (source *fakeSource) callCount() int {
	source.mutex.Lock()
	defer source.mutex.Unlock()

	return source.calls
}

// fakeDownloader 在临时目录写出安装包文件，返回预设错误时不写文件。
type fakeDownloader struct {
	dir     string
	err     error
	release chan struct{}
	calls   int
}

func (downloader *fakeDownloader) Download(_ context.Context, selected Package, report ProgressFunc) (string, error) {
	downloader.calls++

	if downloader.release != nil {
		<-downloader.release
	}

	if downloader.err != nil {
		return "", downloader.err
	}

	report(50, 100)
	report(100, 100)

	path := filepath.Join(downloader.dir, selected.Installer.Name)
	if err := os.WriteFile(path, []byte("installer"), 0o644); err != nil {
		return "", err
	}

	return path, nil
}

// fakeInstaller 记录安装调用并返回预设错误。
type fakeInstaller struct {
	mutex sync.Mutex
	paths []string
	err   error
}

func (installer *fakeInstaller) Install(_ context.Context, packagePath string, _ Release) error {
	installer.mutex.Lock()
	defer installer.mutex.Unlock()

	installer.paths = append(installer.paths, packagePath)

	return installer.err
}

func (installer *fakeInstaller) installedPaths() []string {
	installer.mutex.Lock()
	defer installer.mutex.Unlock()

	return append([]string{}, installer.paths...)
}

// switchProbe 是可以在测试中切换的会话探测。
type switchProbe struct {
	mutex    sync.Mutex
	isActive bool
	err      error
}

func (probe *switchProbe) HasActiveSession(context.Context) (bool, error) {
	probe.mutex.Lock()
	defer probe.mutex.Unlock()

	return probe.isActive, probe.err
}

func (probe *switchProbe) setActive(isActive bool) {
	probe.mutex.Lock()
	defer probe.mutex.Unlock()

	probe.isActive = isActive
}

// memoryStore 是内存版 Store。
type memoryStore struct {
	mutex      sync.Mutex
	settings   Settings
	pending    *PendingInstall
	saveCalled int
}

func newMemoryStore() *memoryStore {
	return &memoryStore{settings: Settings{IsAutoCheckEnabled: true}}
}

func (store *memoryStore) LoadSettings() (Settings, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return store.settings, nil
}

func (store *memoryStore) SaveSettings(settings Settings) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.settings = settings
	store.saveCalled++

	return nil
}

func (store *memoryStore) LoadPending() (PendingInstall, bool, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	if store.pending == nil {
		return PendingInstall{}, false, nil
	}

	return *store.pending, true, nil
}

func (store *memoryStore) SavePending(pending PendingInstall) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.pending = &pending

	return nil
}

func (store *memoryStore) ClearPending() error {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	store.pending = nil

	return nil
}

func (store *memoryStore) getPending() *PendingInstall {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return store.pending
}

// fakeTimers 让测试手动触发 After 返回的通道。
type fakeTimers struct {
	mutex    sync.Mutex
	channels map[time.Duration][]chan time.Time
}

func newFakeTimers() *fakeTimers {
	return &fakeTimers{channels: map[time.Duration][]chan time.Time{}}
}

func (timers *fakeTimers) after(duration time.Duration) <-chan time.Time {
	timers.mutex.Lock()
	defer timers.mutex.Unlock()

	channel := make(chan time.Time, 1)
	timers.channels[duration] = append(timers.channels[duration], channel)

	return channel
}

func (timers *fakeTimers) pendingCount(duration time.Duration) int {
	timers.mutex.Lock()
	defer timers.mutex.Unlock()

	return len(timers.channels[duration])
}

func (timers *fakeTimers) fire(duration time.Duration) {
	timers.mutex.Lock()
	defer timers.mutex.Unlock()

	for _, channel := range timers.channels[duration] {
		channel <- time.Time{}
	}

	timers.channels[duration] = nil
}

// updaterFixture 汇集一个 Updater 与它的全部假依赖。
type updaterFixture struct {
	updater    *Updater
	source     *fakeSource
	downloader *fakeDownloader
	installer  *fakeInstaller
	probe      *switchProbe
	store      *memoryStore
	timers     *fakeTimers
	quitCount  int
	statuses   []Status
	mutex      sync.Mutex
}

func newUpdaterFixture(t *testing.T, mutate func(options *Options, fixture *updaterFixture)) *updaterFixture {
	fixture := &updaterFixture{
		source:     &fakeSource{},
		downloader: &fakeDownloader{dir: t.TempDir()},
		installer:  &fakeInstaller{},
		probe:      &switchProbe{},
		store:      newMemoryStore(),
		timers:     newFakeTimers(),
	}

	fixture.source.set(buildTestRelease("1.1.0", "DeskLink-Setup-1.1.0-windows-x64.exe", "SHA256SUMS"), nil)

	options := Options{
		CurrentVersion:      testCurrentVersion,
		GOOS:                PlatformWindows,
		Source:              fixture.source,
		Downloader:          fixture.downloader,
		Installer:           fixture.installer,
		Probe:               fixture.probe,
		Store:               fixture.store,
		Interval:            24 * time.Hour,
		SessionPollInterval: testSessionPollInterval,
		After: func(duration time.Duration) <-chan time.Time {
			if duration == testSessionPollInterval {
				return time.After(duration)
			}

			return fixture.timers.after(duration)
		},
		OnChange: func(status Status) {
			fixture.mutex.Lock()
			defer fixture.mutex.Unlock()

			fixture.statuses = append(fixture.statuses, status)
		},
		QuitApp: func() {
			fixture.mutex.Lock()
			defer fixture.mutex.Unlock()

			fixture.quitCount++
		},
	}

	if mutate != nil {
		mutate(&options, fixture)
	}

	updater, err := New(options)
	require.NoError(t, err)

	fixture.updater = updater
	t.Cleanup(updater.Close)

	return fixture
}

func (fixture *updaterFixture) getQuitCount() int {
	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()

	return fixture.quitCount
}

func (fixture *updaterFixture) getSeenStates() []State {
	fixture.mutex.Lock()
	defer fixture.mutex.Unlock()

	states := []State{}

	for _, status := range fixture.statuses {
		if len(states) == 0 || states[len(states)-1] != status.State {
			states = append(states, status.State)
		}
	}

	return states
}

// waitForState 等待状态变为 expected。
func waitForState(t *testing.T, updater *Updater, expected State) Status {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)

	for time.Now().Before(deadline) {
		status := updater.GetStatus()
		if status.State == expected {
			return status
		}

		time.Sleep(testPollStep)
	}

	require.Failf(t, "等待状态超时", "期望 %s，实际 %s", expected, updater.GetStatus().State)

	return Status{}
}

// waitUntil 等待条件成立。
func waitUntil(t *testing.T, description string, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(testWaitTimeout)

	for time.Now().Before(deadline) {
		if condition() {
			return
		}

		time.Sleep(testPollStep)
	}

	require.Failf(t, "等待超时", "%s", description)
}

func TestNewRejectsMissingDependencies(t *testing.T) {
	_, err := New(Options{CurrentVersion: testCurrentVersion})
	assert.Error(t, err)
}

func TestCheckNowFindsNewerRelease(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)

	status, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)

	assert.Equal(t, StateAvailable, status.State)
	assert.Equal(t, "1.1.0", status.LatestVersion)
	assert.Equal(t, "更新说明", status.ReleaseNotes)
	assert.Equal(t, "https://example.test/releases/v1.1.0", status.ReleaseURL)
	assert.Equal(t, "有新版本 1.1.0", status.Message)
	assert.False(t, status.LastCheckedAt.IsZero())
	assert.Equal(t, testCurrentVersion, status.CurrentVersion)
}

func TestCheckNowIgnoresSameOrOlderRelease(t *testing.T) {
	for _, version := range []string{"1.0.0", "0.9.9"} {
		fixture := newUpdaterFixture(t, nil)
		fixture.source.set(buildTestRelease(version, "DeskLink-Setup-"+version+"-windows-x64.exe", "SHA256SUMS"), nil)

		status, err := fixture.updater.CheckNow(context.Background())
		require.NoError(t, err)

		assert.Equal(t, StateIdle, status.State, version)
		assert.Equal(t, "当前已是最新版本", status.Message)
	}
}

func TestCheckNowTreatsMissingReleaseAsUpToDate(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)
	fixture.source.set(Release{}, ErrNoRelease)

	status, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)

	assert.Equal(t, StateIdle, status.State)
	assert.Equal(t, "当前已是最新版本", status.Message)
}

func TestCheckNowReportsSourceFailureWithoutPromptingUpdate(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)
	fixture.source.set(Release{}, errors.New("网络不可达"))

	status, err := fixture.updater.CheckNow(context.Background())
	require.Error(t, err)

	assert.Equal(t, StateIdle, status.State)
	assert.Contains(t, status.ErrorMessage, "检查更新失败")
	assert.Contains(t, status.ErrorMessage, "网络不可达")
}

func TestCheckNowKeepsAvailableUpdateWhenRecheckFails(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)

	fixture.source.set(Release{}, errors.New("网络不可达"))

	status, err := fixture.updater.CheckNow(context.Background())
	require.Error(t, err)
	assert.Equal(t, StateAvailable, status.State)
	assert.Equal(t, "1.1.0", status.LatestVersion)
	assert.NoError(t, fixture.updater.StartUpdate(), "已发现的新版本仍可更新")
}

func TestCheckNowReportsMissingPlatformAssets(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)
	fixture.source.set(buildTestRelease("1.1.0", "SHA256SUMS"), nil)

	status, err := fixture.updater.CheckNow(context.Background())

	require.ErrorIs(t, err, ErrAssetMissing)
	assert.Equal(t, StateIdle, status.State)
	assert.Contains(t, status.ErrorMessage, "SHA256SUMS")
}

func TestCheckNowSkipsDevelopmentBuilds(t *testing.T) {
	fixture := newUpdaterFixture(t, func(options *Options, _ *updaterFixture) {
		options.CurrentVersion = DevVersion
	})

	status, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)

	assert.Equal(t, StateIdle, status.State)
	assert.Equal(t, 0, fixture.source.callCount())
}

func TestStartChecksImmediatelyThenEveryInterval(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)

	fixture.updater.Start()
	fixture.updater.Start()

	waitUntil(t, "启动时检查一次", func() bool { return fixture.source.callCount() == 1 })
	waitUntil(t, "登记 24 小时定时", func() bool { return fixture.timers.pendingCount(24*time.Hour) == 1 })

	fixture.updater.mutex.Lock()
	fixture.updater.status.State = StateIdle
	fixture.updater.mutex.Unlock()

	fixture.timers.fire(24 * time.Hour)

	waitUntil(t, "24 小时后再检查一次", func() bool { return fixture.source.callCount() == 2 })
}

func TestStartSkipsChecksWhenAutoCheckIsDisabled(t *testing.T) {
	fixture := newUpdaterFixture(t, func(_ *Options, fixture *updaterFixture) {
		fixture.store.settings = Settings{IsAutoCheckEnabled: false}
	})

	fixture.updater.Start()

	waitUntil(t, "登记 24 小时定时", func() bool { return fixture.timers.pendingCount(24*time.Hour) == 1 })
	fixture.timers.fire(24 * time.Hour)
	waitUntil(t, "再次登记 24 小时定时", func() bool { return fixture.timers.pendingCount(24*time.Hour) == 1 })

	assert.Equal(t, 0, fixture.source.callCount())
	assert.False(t, fixture.updater.GetStatus().IsAutoCheckEnabled)

	status, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	assert.Equal(t, StateAvailable, status.State, "立即检查不受自动检查开关影响")
}

func TestSetAutoCheckPersistsAndTakesEffectOnNextTick(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)

	require.NoError(t, fixture.updater.SetAutoCheck(false))
	assert.False(t, fixture.updater.GetStatus().IsAutoCheckEnabled)
	assert.False(t, fixture.store.settings.IsAutoCheckEnabled)

	fixture.updater.Start()
	waitUntil(t, "登记 24 小时定时", func() bool { return fixture.timers.pendingCount(24*time.Hour) == 1 })
	assert.Equal(t, 0, fixture.source.callCount())

	require.NoError(t, fixture.updater.SetAutoCheck(true))
	fixture.timers.fire(24 * time.Hour)

	waitUntil(t, "重新开启后下一次定时检查", func() bool { return fixture.source.callCount() == 1 })
}

func TestInstallInvokesQuitAppWhileUpdaterStaysClosable(t *testing.T) {
	closeFinished := make(chan struct{})

	var fixture *updaterFixture

	fixture = newUpdaterFixture(t, func(options *Options, _ *updaterFixture) {
		options.QuitApp = func() {
			fixture.updater.Close()
			close(closeFinished)
		}
	})

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())

	select {
	case <-closeFinished:
	case <-time.After(testWaitTimeout):
		require.Fail(t, "QuitApp 内同步调用 Close 未返回，runUpdate 协程在 tasks 中等待自身")
	}
}

func TestStartUpdateDownloadsAndInstallsWhenNoSession(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())

	waitUntil(t, "调用安装器", func() bool { return len(fixture.installer.installedPaths()) == 1 })
	waitUntil(t, "安装成功后退出应用", func() bool { return fixture.getQuitCount() == 1 })

	installedPath := fixture.installer.installedPaths()[0]
	assert.Equal(t, filepath.Join(fixture.downloader.dir, "DeskLink-Setup-1.1.0-windows-x64.exe"), installedPath)

	pending := fixture.store.getPending()
	require.NotNil(t, pending, "安装前必须登记待确认记录")
	assert.Equal(t, "1.1.0", pending.TargetVersion)

	status := fixture.updater.GetStatus()
	assert.Equal(t, StateInstalling, status.State)
	assert.Equal(t, int64(100), status.DownloadedBytes)

	states := fixture.getSeenStates()
	assert.Equal(t, []State{StateChecking, StateAvailable, StateDownloading, StateInstalling}, states)
}

func TestInstallWaitsWhileSessionIsActive(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)
	fixture.probe.setActive(true)

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())

	status := waitForState(t, fixture.updater, StateWaitingSession)
	assert.Equal(t, "会话结束后将自动安装更新", status.Message)
	assert.Equal(t, 1, fixture.downloader.calls, "会话中下载照常进行")

	time.Sleep(50 * time.Millisecond)
	assert.Empty(t, fixture.installer.installedPaths(), "会话结束前不得安装")
	assert.Equal(t, StateWaitingSession, fixture.updater.GetStatus().State)
	assert.Equal(t, 0, fixture.getQuitCount())

	fixture.probe.setActive(false)

	waitUntil(t, "会话结束后安装", func() bool { return len(fixture.installer.installedPaths()) == 1 })
	waitUntil(t, "会话结束后退出应用", func() bool { return fixture.getQuitCount() == 1 })
}

func TestInstallTreatsProbeErrorAsNoSession(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)
	fixture.probe.err = errors.New("本机服务不可达")

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())

	waitUntil(t, "探测出错时仍然安装", func() bool { return len(fixture.installer.installedPaths()) == 1 })
}

func TestCloseStopsWaitingForSession(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)
	fixture.probe.setActive(true)

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())
	waitForState(t, fixture.updater, StateWaitingSession)

	fixture.updater.Close()

	assert.Empty(t, fixture.installer.installedPaths())
}

func TestChecksumMismatchFailsWithoutInstalling(t *testing.T) {
	fixture := newUpdaterFixture(t, func(_ *Options, fixture *updaterFixture) {
		fixture.downloader.err = ErrChecksumMismatch
	})

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())

	status := waitForState(t, fixture.updater, StateFailed)
	assert.Equal(t, "下载的更新文件校验失败，已删除，请稍后重试", status.Message)
	assert.Equal(t, "下载的更新文件校验失败，已删除，请稍后重试", status.ErrorMessage)
	assert.Empty(t, fixture.installer.installedPaths())
	assert.Nil(t, fixture.store.getPending())
}

func TestDownloadFailurePointsToReleasesPage(t *testing.T) {
	fixture := newUpdaterFixture(t, func(_ *Options, fixture *updaterFixture) {
		fixture.downloader.err = errors.New("连接中断")
	})

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())

	status := waitForState(t, fixture.updater, StateFailed)
	assert.Contains(t, status.ErrorMessage, "连接中断")
	assert.Contains(t, status.Message, "https://example.test/releases/v1.1.0")
}

func TestFailedUpdateCanBeRetried(t *testing.T) {
	fixture := newUpdaterFixture(t, func(_ *Options, fixture *updaterFixture) {
		fixture.downloader.err = errors.New("连接中断")
	})

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())
	waitForState(t, fixture.updater, StateFailed)

	fixture.downloader.err = nil

	require.NoError(t, fixture.updater.StartUpdate())
	waitUntil(t, "重试后安装", func() bool { return len(fixture.installer.installedPaths()) == 1 })
}

func TestInstallFailureKeepsOldVersionAndClearsPending(t *testing.T) {
	fixture := newUpdaterFixture(t, func(_ *Options, fixture *updaterFixture) {
		fixture.installer.err = errors.New("安装器退出码 1")
	})

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())

	status := waitForState(t, fixture.updater, StateFailed)
	assert.Contains(t, status.ErrorMessage, "安装更新失败")
	assert.Contains(t, status.Message, "当前版本继续运行")
	assert.Contains(t, status.Message, "https://example.test/releases/v1.1.0")
	assert.Nil(t, fixture.store.getPending())
	assert.Equal(t, 0, fixture.getQuitCount(), "安装失败不得退出应用")

	_, statErr := os.Stat(filepath.Join(fixture.downloader.dir, "DeskLink-Setup-1.1.0-windows-x64.exe"))
	assert.True(t, os.IsNotExist(statErr), "失败后清理安装包")
}

func TestInstallCancelReturnsToAvailable(t *testing.T) {
	fixture := newUpdaterFixture(t, func(_ *Options, fixture *updaterFixture) {
		fixture.installer.err = ErrInstallCanceled
	})

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())

	waitUntil(t, "取消授权后回到可更新", func() bool {
		return fixture.updater.GetStatus().Message == ErrInstallCanceled.Error()
	})

	assert.Equal(t, StateAvailable, fixture.updater.GetStatus().State)
	assert.Equal(t, 0, fixture.getQuitCount())
	assert.NoError(t, fixture.updater.StartUpdate(), "取消后可以再次更新")
}

func TestStartUpdateRequiresAvailableUpdate(t *testing.T) {
	fixture := newUpdaterFixture(t, nil)

	assert.ErrorIs(t, fixture.updater.StartUpdate(), ErrNoUpdate)
}

func TestOnlyOneUpdateFlowRunsAtATime(t *testing.T) {
	release := make(chan struct{})
	fixture := newUpdaterFixture(t, func(_ *Options, fixture *updaterFixture) {
		fixture.downloader.release = release
	})

	_, err := fixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	require.NoError(t, fixture.updater.StartUpdate())

	assert.ErrorIs(t, fixture.updater.StartUpdate(), ErrBusy)

	_, err = fixture.updater.CheckNow(context.Background())
	assert.ErrorIs(t, err, ErrBusy)

	close(release)
	waitUntil(t, "下载结束后安装", func() bool { return len(fixture.installer.installedPaths()) == 1 })
	assert.Equal(t, 1, fixture.downloader.calls)
}

func TestStartupReportsSuccessfulPreviousInstall(t *testing.T) {
	fixture := newUpdaterFixture(t, func(options *Options, fixture *updaterFixture) {
		options.CurrentVersion = "1.1.0"
		fixture.store.pending = &PendingInstall{TargetVersion: "1.1.0"}
	})

	status := fixture.updater.GetStatus()
	assert.Equal(t, "已更新到 1.1.0", status.InstallResultMessage)
	assert.False(t, status.IsInstallResultFailed)
	assert.Empty(t, status.ErrorMessage)
	assert.Nil(t, fixture.store.getPending())
}

func TestStartupReportsIncompletePreviousInstall(t *testing.T) {
	fixture := newUpdaterFixture(t, func(_ *Options, fixture *updaterFixture) {
		fixture.store.pending = &PendingInstall{TargetVersion: "1.1.0"}
	})

	status := fixture.updater.GetStatus()
	assert.True(t, status.IsInstallResultFailed)
	assert.Contains(t, status.InstallResultMessage, "上次更新到 1.1.0 没有完成")
	assert.Contains(t, status.InstallResultMessage, "已保留当前版本")
	assert.Contains(t, status.InstallResultMessage, DefaultReleasesPageURL)
	assert.Nil(t, fixture.store.getPending(), "只提示一次")
}

func TestInstallResultSurvivesStartupCheck(t *testing.T) {
	testCases := []struct {
		name             string
		pendingTarget    string
		currentVersion   string
		latestVersion    string
		expectedState    State
		expectedMessage  string
		isFailedExpected bool
	}{
		{"未完成且有新版本", "1.1.0", "1.0.0", "1.2.0", StateAvailable, "上次更新到 1.1.0 没有完成", true},
		{"未完成且无新版本", "1.1.0", "1.0.0", "1.0.0", StateIdle, "上次更新到 1.1.0 没有完成", true},
		{"成功且有新版本", "1.1.0", "1.1.0", "1.2.0", StateAvailable, "已更新到 1.1.0", false},
		{"成功且无新版本", "1.1.0", "1.1.0", "1.1.0", StateIdle, "已更新到 1.1.0", false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newUpdaterFixture(t, func(options *Options, fixture *updaterFixture) {
				options.CurrentVersion = testCase.currentVersion
				fixture.store.pending = &PendingInstall{TargetVersion: testCase.pendingTarget}
				fixture.source.set(buildTestRelease(testCase.latestVersion, "DeskLink-Setup-"+testCase.latestVersion+"-windows-x64.exe", "SHA256SUMS"), nil)
			})

			fixture.updater.Start()
			defer fixture.updater.Close()

			waitUntil(t, "首次检查完成", func() bool {
				return !fixture.updater.GetStatus().LastCheckedAt.IsZero()
			})

			status := fixture.updater.GetStatus()
			assert.Equal(t, testCase.expectedState, status.State)
			assert.Contains(t, status.InstallResultMessage, testCase.expectedMessage)
			assert.Equal(t, testCase.isFailedExpected, status.IsInstallResultFailed)
			assert.Empty(t, status.ErrorMessage)
		})
	}
}

func TestInstallResultIsClearedByDismissAndSuccessfulInstall(t *testing.T) {
	fixture := newUpdaterFixture(t, func(_ *Options, fixture *updaterFixture) {
		fixture.store.pending = &PendingInstall{TargetVersion: "1.1.0"}
	})

	fixture.updater.DismissInstallResult()

	status := fixture.updater.GetStatus()
	assert.Empty(t, status.InstallResultMessage)
	assert.False(t, status.IsInstallResultFailed)

	retryFixture := newUpdaterFixture(t, func(_ *Options, fixture *updaterFixture) {
		fixture.store.pending = &PendingInstall{TargetVersion: "1.1.0"}
	})

	_, err := retryFixture.updater.CheckNow(context.Background())
	require.NoError(t, err)
	assert.NotEmpty(t, retryFixture.updater.GetStatus().InstallResultMessage)

	require.NoError(t, retryFixture.updater.StartUpdate())
	waitUntil(t, "安装完成", func() bool { return len(retryFixture.installer.installedPaths()) == 1 })
	waitUntil(t, "提示被清除", func() bool { return retryFixture.updater.GetStatus().InstallResultMessage == "" })
}
