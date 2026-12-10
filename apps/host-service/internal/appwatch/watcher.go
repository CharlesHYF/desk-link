// 应用包监视器，检测 DeskLink.app 被删除后在等待期满时触发清理回调
// 创建日期：2026-12-04
// 修改日期：2026-12-10

package appwatch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

// WatcherOptions 是监视器的依赖与回调。
type WatcherOptions struct {
	Layout macdeploy.Layout
	Finder CopyFinder
	// Clock 为 nil 时使用系统时钟，测试传入假时钟。
	Clock Clock
	// Logger 为 nil 时丢弃日志。
	Logger *slog.Logger
	// OnConfirmDelete 在确认应用包被删除后调用一次，返回后 Run 随之结束。
	OnConfirmDelete func(ctx context.Context) error
	// EventSource 为 nil 时在 Run 中创建平台默认的信号源，测试传入假信号源。
	EventSource EventSource
}

// Watcher 监视应用包，非并发安全，Run 只应调用一次。
type Watcher struct {
	options     WatcherOptions
	clock       Clock
	logger      *slog.Logger
	judge       *Judge
	eventSource EventSource
	record      macdeploy.InstallRecord
	appPath     string
	waitTimer   Timer
	// failedWatchPath 是最近一次监视失败的路径，同一路径重复失败不再记录告警。
	failedWatchPath string
}

// NewWatcher 校验选项并创建监视器。
func NewWatcher(options WatcherOptions) (*Watcher, error) {
	if options.Layout.Root() == "" {
		return nil, errors.New("监视器缺少部署布局")
	}

	if options.Finder == nil {
		return nil, errors.New("监视器缺少副本查找器")
	}

	if options.OnConfirmDelete == nil {
		return nil, errors.New("监视器缺少确认删除回调")
	}

	clock := options.Clock
	if clock == nil {
		clock = SystemClock{}
	}

	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	return &Watcher{
		options: options,
		clock:   clock,
		logger:  logger,
		judge:   NewJudge(),
	}, nil
}

// Run 启动时立即检查一次，之后由文件事件与轮询驱动，直到确认删除并完成回调或 ctx 取消；ctx 取消返回 nil。
func (watcher *Watcher) Run(ctx context.Context) error {
	return watcher.run(ctx, false)
}

// RunMaintenance 检查安装状态，应用在位或删除等待结束后返回。
func (watcher *Watcher) RunMaintenance(ctx context.Context) error {
	return watcher.run(ctx, true)
}

func (watcher *Watcher) run(ctx context.Context, isMaintenance bool) error {
	if err := watcher.loadRecord(isMaintenance); err != nil {
		return err
	}

	watcher.eventSource = watcher.options.EventSource
	if isMaintenance {
		// 维护检查由 launchd 定期唤醒，只轮询，避免每次打开受隐私保护的应用目录失败
		watcher.eventSource = pollOnlySource{}
	} else if watcher.eventSource == nil {
		watcher.eventSource = newEventSource(watcher.logger)
	}

	defer watcher.closeEventSource()

	watcher.refreshEventSource()

	pollTimer := watcher.clock.NewTimer(PollInterval)
	defer func() {
		pollTimer.Stop()
		watcher.stopWait()
	}()

	isDone, err := watcher.check(ctx)
	if err != nil || isDone || (isMaintenance && watcher.judge.State() != StateWaiting) {
		return err
	}

	for {
		var waitChannel <-chan time.Time
		if watcher.waitTimer != nil {
			waitChannel = watcher.waitTimer.Channel()
		}

		select {
		case <-ctx.Done():
			return nil
		case <-watcher.eventSource.Signals():
			isDone, err = watcher.check(ctx)
		case <-pollTimer.Channel():
			pollTimer = watcher.clock.NewTimer(PollInterval)
			isDone, err = watcher.check(ctx)
		case <-waitChannel:
			watcher.waitTimer = nil
			isDone, err = watcher.handleWaitExpired(ctx)
		}

		if err != nil || isDone || (isMaintenance && watcher.judge.State() != StateWaiting) {
			return err
		}
	}
}

// loadRecord 读取安装记录，无法核验文件归属时保留部署。
func (watcher *Watcher) loadRecord(isMaintenance bool) error {
	record, err := macdeploy.ReadTrustedInstallRecord(watcher.options.Layout)
	if errors.Is(err, macdeploy.ErrRecordUntrusted) || (isMaintenance && err != nil) {
		return err
	}

	if errors.Is(err, macdeploy.ErrRecordMissing) {
		watcher.logger.Warn("安装记录缺失，按应用包已消失处理")

		return nil
	}

	if err != nil {
		watcher.logger.Warn("安装记录无法读取，按应用包已消失处理", "error", err)

		return nil
	}

	watcher.record = record
	watcher.appPath = record.AppBundlePath

	return nil
}

// check 读取暂停标记与应用包状态，把结果交给状态机并执行动作。
func (watcher *Watcher) check(ctx context.Context) (bool, error) {
	if watcher.isPaused() {
		return watcher.execute(ctx, watcher.judge.Handle(Event{Kind: EventPauseOn}))
	}

	if watcher.judge.State() == StatePaused {
		_, err := watcher.execute(ctx, watcher.judge.Handle(Event{Kind: EventPauseOff}))
		if err != nil {
			return false, err
		}
	}

	eventKind := EventAppMissing
	if watcher.isAppPresent() {
		eventKind = EventAppPresent
	}

	return watcher.execute(ctx, watcher.judge.Handle(Event{Kind: eventKind}))
}

// handleWaitExpired 在等待期结束时先复查，再查找副本，查找失败不删除而是重新等待。
func (watcher *Watcher) handleWaitExpired(ctx context.Context) (bool, error) {
	if watcher.judge.State() != StateWaiting {
		return false, nil
	}

	if watcher.isPaused() {
		return watcher.execute(ctx, watcher.judge.Handle(Event{Kind: EventPauseOn}))
	}

	if watcher.isAppPresent() {
		return watcher.execute(ctx, watcher.judge.Handle(Event{Kind: EventAppPresent}))
	}

	copies, err := watcher.options.Finder.FindCopies(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return false, nil
		}

		watcher.logger.Error("查找应用副本失败，不执行清理并重新等待", "error", err)
		watcher.startWait()

		return false, nil
	}

	return watcher.execute(ctx, watcher.judge.Handle(Event{Kind: EventWaitExpired, Copies: copies}))
}

// execute 依次执行状态机输出的动作，确认删除时返回 true。
func (watcher *Watcher) execute(ctx context.Context, actions []Action) (bool, error) {
	for _, action := range actions {
		switch action.Kind {
		case ActionStartWait:
			watcher.logger.Warn("应用包已消失，开始等待期", "path", watcher.appPath, "wait", DeleteConfirmWait)
			watcher.startWait()
		case ActionCancelWait:
			watcher.logger.Info("应用包恢复或暂停监视，取消等待期")
			watcher.stopWait()
			watcher.refreshEventSource()
		case ActionRewatch:
			watcher.rewatch(action.NewPath)
		case ActionRecheck:
			watcher.logger.Info("暂停监视结束，立即重新检查应用包")
			watcher.refreshEventSource()
		case ActionConfirmDelete:
			watcher.logger.Warn("等待期满且没有找到副本，确认应用包已被删除，开始清理")

			err := watcher.options.OnConfirmDelete(ctx)
			if err != nil {
				return true, fmt.Errorf("执行清理失败: %w", err)
			}

			return true, nil
		}
	}

	return false, nil
}

// rewatch 改为监视新路径，并把新路径写回安装记录。
func (watcher *Watcher) rewatch(newPath string) {
	watcher.logger.Info("找到应用副本，改为监视新路径", "from", watcher.appPath, "to", newPath)

	watcher.appPath = newPath
	watcher.record.AppBundlePath = newPath

	if watcher.record.InstalledAt.IsZero() {
		watcher.record.InstalledAt = watcher.clock.Now()
	}

	err := macdeploy.WriteInstallRecord(watcher.options.Layout, watcher.record)
	if err != nil {
		watcher.logger.Error("写回安装记录失败", "error", err)
	}

	watcher.refreshEventSource()
}

// startWait 启动等待期计时，已有计时时先停止。
func (watcher *Watcher) startWait() {
	watcher.stopWait()
	watcher.waitTimer = watcher.clock.NewTimer(DeleteConfirmWait)
}

// stopWait 停止等待期计时。
func (watcher *Watcher) stopWait() {
	if watcher.waitTimer == nil {
		return
	}

	watcher.waitTimer.Stop()
	watcher.waitTimer = nil
}

// refreshEventSource 让信号源重新监视当前应用包路径，失败由轮询兜底，同一路径只记录一次告警。
func (watcher *Watcher) refreshEventSource() {
	err := watcher.eventSource.Watch(watcher.appPath)
	if err == nil {
		watcher.failedWatchPath = ""

		return
	}

	if watcher.failedWatchPath == watcher.appPath {
		watcher.logger.Debug("切换事件监视路径仍失败，继续轮询", "path", watcher.appPath, "error", err)

		return
	}

	watcher.failedWatchPath = watcher.appPath
	watcher.logger.Warn("切换事件监视路径失败，由轮询兜底", "path", watcher.appPath, "error", err)
}

// closeEventSource 关闭信号源，失败只记日志。
func (watcher *Watcher) closeEventSource() {
	err := watcher.eventSource.Close()
	if err != nil {
		watcher.logger.Warn("关闭事件信号源失败", "error", err)
	}
}

// isPaused 读取暂停标记，标记损坏时记日志并按未暂停处理。
func (watcher *Watcher) isPaused() bool {
	isPaused, err := macdeploy.IsWatchPaused(watcher.options.Layout, watcher.clock.Now())
	if err != nil {
		watcher.logger.Warn("暂停标记无法读取，按未暂停处理", "error", err)
	}

	return isPaused
}

// isAppPresent 判断应用包在位：路径存在、不在废纸篓内且 Info.plist 的应用标识正确。
// 无法确认时（plist 格式不支持、读取出错）按在位处理，避免误判删除。
func (watcher *Watcher) isAppPresent() bool {
	if watcher.appPath == "" || hasTrashSegment(watcher.appPath) {
		return false
	}

	identifier, err := ReadBundleIdentifier(watcher.appPath)
	if errors.Is(err, os.ErrNotExist) {
		return false
	}

	if err != nil {
		watcher.logger.Warn("无法确认应用标识，按应用包在位处理", "path", watcher.appPath, "error", err)

		return true
	}

	return identifier == macdeploy.AppBundleID
}
