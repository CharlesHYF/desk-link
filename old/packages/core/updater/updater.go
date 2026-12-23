// 更新状态机与调度器：定时检查、下载校验、会话结束后安装
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"time"
)

const (
	// DefaultInterval 是自动检查更新的间隔。
	DefaultInterval = 24 * time.Hour

	// DefaultSessionPollInterval 是等待会话结束时的探测间隔。
	DefaultSessionPollInterval = 5 * time.Second
)

// State 是更新流程所处的阶段。
type State string

const (
	// StateIdle 表示没有进行中的更新流程。
	StateIdle State = "idle"

	// StateChecking 表示正在检查最新版本。
	StateChecking State = "checking"

	// StateAvailable 表示发现新版本，等待用户确认下载并安装。
	StateAvailable State = "available"

	// StateDownloading 表示正在下载并校验安装包。
	StateDownloading State = "downloading"

	// StateWaitingSession 表示安装包已就绪，等会话结束后自动安装。
	StateWaitingSession State = "waiting-session"

	// StateInstalling 表示正在安装。
	StateInstalling State = "installing"

	// StateFailed 表示下载或安装失败，旧版本继续运行。
	StateFailed State = "failed"
)

var (
	// ErrBusy 表示已有检查、下载或安装在进行。
	ErrBusy = errors.New("更新正在进行")

	// ErrNoUpdate 表示当前没有可安装的新版本。
	ErrNoUpdate = errors.New("没有可安装的新版本")

	// ErrClosed 表示退出已取消更新服务及其后台任务。
	ErrClosed = errors.New("更新服务已关闭")
)

// Status 是展示给界面的更新状态快照。
type Status struct {
	State              State     `json:"state"`
	CurrentVersion     string    `json:"currentVersion"`
	LatestVersion      string    `json:"latestVersion"`
	ReleaseNotes       string    `json:"releaseNotes"`
	ReleaseURL         string    `json:"releaseUrl"`
	DownloadedBytes    int64     `json:"downloadedBytes"`
	TotalBytes         int64     `json:"totalBytes"`
	LastCheckedAt      time.Time `json:"lastCheckedAt"`
	IsAutoCheckEnabled bool      `json:"isAutoCheckEnabled"`
	Message            string    `json:"message"`
	ErrorMessage       string    `json:"errorMessage"`

	// InstallResultMessage 是启动时核对上次安装得到的结果提示，不受检查流程影响，只由关闭提示或下一次安装成功清除。
	InstallResultMessage string `json:"installResultMessage"`

	// IsInstallResultFailed 表示上次安装未完成，InstallResultMessage 是失败提示。
	IsInstallResultFailed bool `json:"isInstallResultFailed"`
}

// Options 是创建 Updater 时注入的依赖与可调参数。
type Options struct {
	CurrentVersion string
	GOOS           string
	Source         ReleaseSource
	Downloader     PackageDownloader
	Installer      Installer
	Probe          SessionProbe
	Store          Store
	Logger         *slog.Logger

	// Interval 是自动检查间隔，为 0 时取 DefaultInterval。
	Interval time.Duration

	// SessionPollInterval 是等待会话结束的探测间隔，为 0 时取 DefaultSessionPollInterval。
	SessionPollInterval time.Duration

	// After 返回指定时长后触发的通道，为空时用 time.After，测试注入以控制时间。
	After func(duration time.Duration) <-chan time.Time

	// Now 返回当前时间，为空时用 time.Now。
	Now func() time.Time

	// OnChange 在状态变化时同步调用，实现里不得再调用 Updater 的方法。
	OnChange func(status Status)

	// QuitApp 在安装成功后调用，用于退出当前进程，可为空。
	QuitApp func()
}

// Updater 串联检查、下载、会话等待与安装，同一时刻只有一个流程。
type Updater struct {
	options Options
	logger  *slog.Logger

	baseCtx    context.Context
	cancelBase context.CancelFunc
	tasks      sync.WaitGroup

	mutex           sync.Mutex
	status          Status
	selected        Package
	lastPercent     int64
	isScheduleStart bool
	isClosed        bool
}

// New 创建 Updater 并读取设置与待确认的安装记录，缺少必填依赖时返回错误。
func New(options Options) (*Updater, error) {
	if options.CurrentVersion == "" || options.Source == nil || options.Downloader == nil ||
		options.Installer == nil || options.Probe == nil || options.Store == nil {
		return nil, errors.New("创建更新器缺少必填依赖")
	}

	if options.GOOS == "" {
		options.GOOS = runtime.GOOS
	}

	if options.Interval <= 0 {
		options.Interval = DefaultInterval
	}

	if options.SessionPollInterval <= 0 {
		options.SessionPollInterval = DefaultSessionPollInterval
	}

	if options.After == nil {
		options.After = time.After
	}

	if options.Now == nil {
		options.Now = time.Now
	}

	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	baseCtx, cancelBase := context.WithCancel(context.Background())
	updater := &Updater{options: options, logger: logger, baseCtx: baseCtx, cancelBase: cancelBase}
	updater.status = Status{State: StateIdle, CurrentVersion: options.CurrentVersion, IsAutoCheckEnabled: true}

	settings, err := options.Store.LoadSettings()
	if err != nil {
		logger.Warn("读取更新设置失败，使用默认设置", "error", err)
	}

	updater.status.IsAutoCheckEnabled = settings.IsAutoCheckEnabled
	updater.reconcilePending()

	return updater, nil
}

// GetStatus 获取当前状态快照。
func (updater *Updater) GetStatus() Status {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()

	return updater.status
}

// Start 启动后台调度：先检查一次，之后按间隔检查，自动检查关闭时只等待不检查，重复调用无效。
func (updater *Updater) Start() {
	updater.mutex.Lock()
	if updater.isScheduleStart || updater.isClosed {
		updater.mutex.Unlock()

		return
	}

	updater.isScheduleStart = true
	updater.tasks.Add(1)
	updater.mutex.Unlock()

	go updater.runSchedule()
}

// Close 取消后台任务并等待其结束。
func (updater *Updater) Close() {
	updater.Cancel()
	updater.tasks.Wait()
}

// Cancel 取消正在运行的更新任务，无需等待任务退出。
func (updater *Updater) Cancel() {
	updater.mutex.Lock()
	updater.isClosed = true
	updater.mutex.Unlock()

	updater.cancelBase()
}

// SetAutoCheck 设置是否自动检查并保存，保存失败时返回错误但内存中的开关已生效。
func (updater *Updater) SetAutoCheck(isEnabled bool) error {
	updater.apply(func(status *Status) {
		status.IsAutoCheckEnabled = isEnabled
	})

	if err := updater.options.Store.SaveSettings(Settings{IsAutoCheckEnabled: isEnabled}); err != nil {
		return fmt.Errorf("保存自动检查设置失败: %w", err)
	}

	return nil
}

// DismissInstallResult 关闭启动时核对上次安装得到的结果提示。
func (updater *Updater) DismissInstallResult() {
	updater.apply(func(status *Status) {
		status.InstallResultMessage = ""
		status.IsInstallResultFailed = false
	})
}

// CheckNow 立即检查一次，不受自动检查开关影响，已有流程进行时返回 ErrBusy。
func (updater *Updater) CheckNow(ctx context.Context) (Status, error) {
	updater.mutex.Lock()
	if updater.isClosed {
		status := updater.status
		updater.mutex.Unlock()

		return status, ErrClosed
	}

	updater.tasks.Add(1)
	updater.mutex.Unlock()
	defer updater.tasks.Done()

	checkCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	stopCancel := context.AfterFunc(updater.baseCtx, cancel)
	defer stopCancel()

	err := updater.check(checkCtx)

	return updater.GetStatus(), err
}

// StartUpdate 在后台下载并安装已发现的新版本，会话进行中时下载完成后等待会话结束。
func (updater *Updater) StartUpdate() error {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()

	if updater.isClosed {
		return ErrClosed
	}

	isRetryable := updater.status.State == StateFailed && updater.selected.Installer.Name != ""
	if updater.status.State != StateAvailable && !isRetryable {
		if updater.isBusyState() {
			return ErrBusy
		}

		return ErrNoUpdate
	}

	updater.status.State = StateDownloading
	updater.status.DownloadedBytes = 0
	updater.status.TotalBytes = updater.selected.Installer.Size
	updater.status.ErrorMessage = ""
	updater.status.Message = "正在下载更新"
	updater.lastPercent = -1
	updater.notifyLocked()

	updater.tasks.Add(1)

	go updater.runUpdate(updater.selected)

	return nil
}

// runSchedule 先检查一次再按间隔检查，直到 Close。
func (updater *Updater) runSchedule() {
	defer updater.tasks.Done()

	for {
		if updater.GetStatus().IsAutoCheckEnabled {
			if err := updater.check(updater.baseCtx); err != nil && !errors.Is(err, ErrBusy) && !errors.Is(err, ErrClosed) {
				updater.logger.Warn("自动检查更新失败", "error", err)
			}
		}

		select {
		case <-updater.baseCtx.Done():
			return
		case <-updater.options.After(updater.options.Interval):
		}
	}
}

// check 请求最新 Release 并更新状态，开发构建与忙碌状态不发请求。
func (updater *Updater) check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if updater.options.CurrentVersion == DevVersion {
		updater.apply(func(status *Status) {
			status.Message = "开发构建不检查更新"
		})

		return nil
	}

	updater.mutex.Lock()
	if updater.isClosed {
		updater.mutex.Unlock()

		return ErrClosed
	}

	if updater.isBusyState() {
		updater.mutex.Unlock()

		return ErrBusy
	}

	previousState := updater.status.State
	updater.status.State = StateChecking
	updater.status.ErrorMessage = ""
	updater.notifyLocked()
	updater.mutex.Unlock()

	release, err := updater.options.Source.GetLatestRelease(ctx)

	return updater.finishCheck(previousState, release, err)
}

// finishCheck 把检查结果写入状态：没有新版本、检查失败或发现新版本。
// 检查失败时回到检查前的状态，已发现的新版本与失败重试入口不因一次网络错误丢失。
func (updater *Updater) finishCheck(previousState State, release Release, sourceErr error) error {
	failedState := StateIdle
	if previousState == StateAvailable || previousState == StateFailed {
		failedState = previousState
	}

	checkedAt := updater.options.Now()

	if errors.Is(sourceErr, ErrNoRelease) {
		sourceErr = nil
		release = Release{}
	}

	if sourceErr != nil {
		updater.apply(func(status *Status) {
			status.State = failedState
			status.LastCheckedAt = checkedAt
			status.ErrorMessage = "检查更新失败：" + sourceErr.Error()
		})

		return sourceErr
	}

	current, err := ParseVersion(updater.options.CurrentVersion)
	if err != nil {
		updater.apply(func(status *Status) {
			status.State = failedState
			status.ErrorMessage = "检查更新失败：" + err.Error()
		})

		return err
	}

	if release.Tag == "" || CompareVersions(release.Version, current) <= 0 {
		updater.apply(func(status *Status) {
			status.State = StateIdle
			status.LastCheckedAt = checkedAt
			status.LatestVersion = ""
			status.Message = "当前已是最新版本"
		})

		return nil
	}

	selected, err := SelectPackage(release, updater.options.GOOS)
	if err != nil {
		updater.apply(func(status *Status) {
			status.State = failedState
			status.LastCheckedAt = checkedAt
			status.ErrorMessage = "检查更新失败：" + err.Error()
		})

		return err
	}

	updater.mutex.Lock()
	updater.selected = selected
	updater.status.State = StateAvailable
	updater.status.LastCheckedAt = checkedAt
	updater.status.LatestVersion = release.Version.String()
	updater.status.ReleaseNotes = release.Notes
	updater.status.ReleaseURL = release.PageURL
	updater.status.Message = "有新版本 " + release.Version.String()
	updater.notifyLocked()
	updater.mutex.Unlock()

	return nil
}

// runUpdate 依次下载、等待会话结束、安装，任何一步失败都落到失败状态。
func (updater *Updater) runUpdate(selected Package) {
	defer updater.tasks.Done()

	packagePath, err := updater.options.Downloader.Download(updater.baseCtx, selected, updater.reportDownload)
	if err != nil {
		updater.failUpdate(selected, "下载更新失败：", err)

		return
	}

	if err := updater.waitForSessionEnd(); err != nil {
		return
	}

	updater.install(selected, packagePath)
}

// reportDownload 记录下载进度，百分比变化才通知界面。
func (updater *Updater) reportDownload(downloadedBytes int64, totalBytes int64) {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()

	updater.status.DownloadedBytes = downloadedBytes
	updater.status.TotalBytes = totalBytes

	percent := int64(-1)
	if totalBytes > 0 {
		percent = downloadedBytes * 100 / totalBytes
	}

	if percent == updater.lastPercent && percent >= 0 {
		return
	}

	updater.lastPercent = percent
	updater.notifyLocked()
}

// waitForSessionEnd 在有会话时进入等待状态并按间隔探测，没有会话立即返回，被取消时返回错误。
func (updater *Updater) waitForSessionEnd() error {
	isWaiting := false

	for {
		isActive, err := updater.options.Probe.HasActiveSession(updater.baseCtx)
		if err != nil {
			updater.logger.Warn("查询会话状态失败，按没有会话处理", "error", err)

			isActive = false
		}

		if !isActive {
			return nil
		}

		if !isWaiting {
			isWaiting = true

			updater.apply(func(status *Status) {
				status.State = StateWaitingSession
				status.Message = "会话结束后将自动安装更新"
			})
		}

		select {
		case <-updater.baseCtx.Done():
			return updater.baseCtx.Err()
		case <-updater.options.After(updater.options.SessionPollInterval):
		}
	}
}

// install 写入待确认记录后调用平台安装器，按结果更新状态。
func (updater *Updater) install(selected Package, packagePath string) {
	updater.apply(func(status *Status) {
		status.State = StateInstalling
		status.Message = "正在安装更新"
	})

	pending := PendingInstall{TargetVersion: selected.Release.Version.String(), StartedAt: updater.options.Now()}
	if err := updater.options.Store.SavePending(pending); err != nil {
		updater.logger.Warn("保存待确认的安装记录失败", "error", err)
	}

	err := updater.options.Installer.Install(updater.baseCtx, packagePath, selected.Release)
	if err == nil {
		updater.apply(func(status *Status) {
			status.InstallResultMessage = ""
			status.IsInstallResultFailed = false
			status.Message = "更新已安装，DeskLink 即将重启"
		})

		if updater.options.QuitApp != nil {
			// 退出链路会调用 Close 等待 tasks，必须脱离当前已计入 tasks 的协程，否则等待自身造成死锁
			go updater.options.QuitApp()
		}

		return
	}

	_ = updater.options.Store.ClearPending()
	_ = os.Remove(packagePath)

	if errors.Is(err, ErrInstallCanceled) {
		updater.apply(func(status *Status) {
			status.State = StateAvailable
			status.Message = ErrInstallCanceled.Error()
		})

		return
	}

	updater.failUpdate(selected, "安装更新失败：", err)
}

// failUpdate 记录失败原因并提示到 Releases 手动下载，校验失败使用固定文案。
func (updater *Updater) failUpdate(selected Package, prefix string, err error) {
	updater.logger.Error("更新失败", "version", selected.Release.Version.String(), "error", err)

	releaseURL := selected.Release.PageURL
	if releaseURL == "" {
		releaseURL = DefaultReleasesPageURL
	}

	reason := prefix + err.Error()
	message := "更新安装失败，当前版本继续运行，请到 " + releaseURL + " 手动下载"

	if errors.Is(err, ErrChecksumMismatch) {
		reason = err.Error()
		message = err.Error()
	}

	updater.apply(func(status *Status) {
		status.State = StateFailed
		status.ErrorMessage = reason
		status.Message = message
	})
}

// reconcilePending 启动时核对上次的安装记录：版本已变为目标版本提示成功，否则提示未完成，结果存入独立字段。
func (updater *Updater) reconcilePending() {
	pending, isFound, err := updater.options.Store.LoadPending()
	if err != nil {
		updater.logger.Warn("读取待确认的安装记录失败", "error", err)

		return
	}

	if !isFound {
		return
	}

	if err := updater.options.Store.ClearPending(); err != nil {
		updater.logger.Warn("清除待确认的安装记录失败", "error", err)
	}

	target, targetErr := ParseVersion(pending.TargetVersion)
	current, currentErr := ParseVersion(updater.options.CurrentVersion)

	if targetErr == nil && currentErr == nil && CompareVersions(current, target) >= 0 {
		updater.status.InstallResultMessage = "已更新到 " + updater.options.CurrentVersion

		return
	}

	updater.status.IsInstallResultFailed = true
	updater.status.InstallResultMessage = "上次更新到 " + pending.TargetVersion + " 没有完成，已保留当前版本，请到 " +
		DefaultReleasesPageURL + " 手动下载"
}

// isBusyState 判断当前是否处于检查、下载、等待或安装中，调用时必须已持有锁。
func (updater *Updater) isBusyState() bool {
	switch updater.status.State {
	case StateChecking, StateDownloading, StateWaitingSession, StateInstalling:
		return true
	}

	return false
}

// apply 在锁内修改状态并通知变化。
func (updater *Updater) apply(change func(status *Status)) {
	updater.mutex.Lock()
	defer updater.mutex.Unlock()

	change(&updater.status)
	updater.notifyLocked()
}

// notifyLocked 向 OnChange 发送状态快照，调用时必须已持有锁。
func (updater *Updater) notifyLocked() {
	if updater.options.OnChange != nil {
		updater.options.OnChange(updater.status)
	}
}
