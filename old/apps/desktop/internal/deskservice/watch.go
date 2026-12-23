// 后台监视本机节点状态，向界面推送状态事件并在服务断开后按退避重连
// 创建日期：2026-12-06
// 修改日期：2026-12-13

package deskservice

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"
	"github.com/wailsapp/wails/v3/pkg/application"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// watchInitialBackoff 是首次重连等待时长，之后每次翻倍。
const watchInitialBackoff = time.Second

// watchMaxBackoff 是重连等待时长上限，避免服务长时间不可用时等待过久。
const watchMaxBackoff = 10 * time.Second

var errDesktopClosing = errors.New("DeskLink 正在退出")

// ServiceStartup 在应用启动时开始监视节点状态与待确认请求，ctx 在应用退出前取消。
func (service *DeskService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	service.mutex.Lock()
	service.cancelLifecycle()
	service.lifecycleCtx, service.cancelLifecycle = context.WithCancel(ctx)
	service.isClosed = false
	service.isConnectWatchStarted = false
	watchCtx := service.lifecycleCtx
	service.tasks.Add(1)
	service.mutex.Unlock()

	service.startClipboard(watchCtx)

	go func() {
		defer service.tasks.Done()
		defer service.recoverTask("节点状态监视")

		service.runWatchLoop(watchCtx)
	}()

	return nil
}

// ServiceShutdown 取消本地任务并等待进行中的事件推送结束，Wails 主线程无需等待后台停止。
func (service *DeskService) ServiceShutdown() error {
	service.beginShutdown(context.Background(), false, false)

	return nil
}

// PrepareQuit 在后台等待桌面资源释放并返回真实结果。
func PrepareQuit(ctx context.Context, service *DeskService, hasVerifiedCoreStop bool) error {
	done := service.beginShutdown(ctx, true, hasVerifiedCoreStop)

	select {
	case <-done:
		service.mutex.Lock()
		defer service.mutex.Unlock()

		return service.shutdownErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (service *DeskService) beginShutdown(ctx context.Context, isNativeQuit bool, hasVerifiedCoreStop bool) <-chan struct{} {
	service.emitMutex.Lock()
	defer service.emitMutex.Unlock()

	service.mutex.Lock()
	isRetry := service.shutdownDone != nil
	if isRetry {
		select {
		case <-service.shutdownDone:
			if !isNativeQuit || service.shutdownErr == nil {
				defer service.mutex.Unlock()

				return service.shutdownDone
			}
		default:
			defer service.mutex.Unlock()

			return service.shutdownDone
		}
	}

	service.isClosed = true

	// 明确退出仍可能保留窗口，需用新序号关闭已经显示的确认提示。
	shouldClearConnectRequests := isNativeQuit && !isRetry
	service.pendingConnectRequest = ConnectRequestResponse{}
	var clearedRequests ConnectRequestsResponse
	var requestListeners []func()

	if shouldClearConnectRequests {
		service.connectRequestRevision++
		clearedRequests = service.getConnectRequestsLocked()
		requestListeners = append(requestListeners, service.connectRequestListeners...)
	}

	if service.shutdownAttempt == nil {
		service.shutdownAttempt = service.attempt
	}

	cancelLifecycle := service.cancelLifecycle
	attempt := service.shutdownAttempt
	done := make(chan struct{})
	service.shutdownDone = done
	service.mutex.Unlock()

	cancelLifecycle()

	go func() {
		if shouldClearConnectRequests {
			if service.emitter != nil {
				service.emitter.Emit(EventConnectRequests, clearedRequests)
			}

			for _, listener := range requestListeners {
				service.notifyConnectRequestListener(listener)
			}
		}

		var stopErr error
		var hadActive bool
		if attempt != nil {
			if isNativeQuit {
				hadActive, stopErr = attempt.stopForQuit(ctx, isRetry, hasVerifiedCoreStop)
			} else {
				stopErr = attempt.stop()
			}
		}

		service.tasks.Wait()
		service.sender.Wait()

		if isNativeQuit && attempt != nil && !hadActive {
			_, stopErr = attempt.stopForQuit(ctx, isRetry, hasVerifiedCoreStop)
		}

		service.mutex.Lock()
		service.shutdownErr = stopErr
		close(done)
		service.mutex.Unlock()
	}()

	return done
}

// recoverTask 捕获后台任务的 panic 并记录，避免拖垮整个进程。
func (service *DeskService) recoverTask(name string) {
	if recovered := recover(); recovered != nil {
		service.logger.Error("后台任务异常退出", "task", name, "panic", recovered)
	}
}

// runWatchLoop 循环订阅节点状态，断开时推送服务不可用并按退避重连，ctx 取消时退出。
func (service *DeskService) runWatchLoop(ctx context.Context) {
	backoff := watchInitialBackoff
	isAvailable := true

	for {
		isReceived, err := service.watchOnce(ctx, func() {
			if !isAvailable {
				isAvailable = true

				service.emit(EventServiceStatus, ServiceStatusEvent{IsAvailable: true})
			}

			service.ensureReceiveDirectory(ctx)
		})

		if ctx.Err() != nil {
			return
		}

		if err != nil {
			service.logger.Warn("节点状态流中断", "error", err)
		}

		if isReceived {
			backoff = watchInitialBackoff
		}

		if isAvailable {
			isAvailable = false

			service.emit(EventServiceStatus, ServiceStatusEvent{
				IsAvailable: false,
				Message:     ErrServiceUnavailable.Error(),
			})
		}

		if !service.sleep(ctx, backoff) {
			return
		}

		backoff = min(backoff*2, watchMaxBackoff)
	}
}

// watchOnce 重新读取发现文件并订阅一次节点状态流，收到第一条消息时调用 onFirstMessage。
// 返回是否收到过消息，流因 ctx 取消以外的原因结束时返回对应错误。
func (service *DeskService) watchOnce(ctx context.Context, onFirstMessage func()) (bool, error) {
	clients, err := service.provider.reload()

	if err != nil {
		return false, err
	}

	if watcher, isSupported := clients.Local.(connectRequestWatcher); isSupported {
		service.startConnectRequestWatch(ctx, watcher)
	}

	stream, err := clients.Local.WatchNodeState(ctx, connect.NewRequest(&desklinkv1.WatchNodeStateRequest{}))

	if err != nil {
		return false, err
	}

	defer func() { _ = stream.Close() }()

	isReceived := false

	for stream.Receive() {
		if ctx.Err() != nil {
			return isReceived, nil
		}

		if !isReceived {
			isReceived = true

			onFirstMessage()
		}

		service.handleNodeState(stream.Msg())
	}

	return isReceived, stream.Err()
}

// handleNodeState 记录最近的登录链接，必要时自动打开浏览器，并推送节点状态事件。
func (service *DeskService) handleNodeState(message *desklinkv1.WatchNodeStateResponse) {
	authURL := message.GetAuthUrl()
	isOpenNeeded := false

	if authURL != "" {
		service.mutex.Lock()
		service.lastAuthURL = authURL
		isOpenNeeded = service.isLoginOpenPending
		service.isLoginOpenPending = false
		service.mutex.Unlock()
	}

	service.emit(EventNodeState, NodeStateEvent{
		State:           convertNodeState(message.GetState()),
		AuthURL:         authURL,
		IsLoginFinished: message.GetIsLoginFinished(),
		ErrorMessage:    message.GetErrorMessage(),
	})

	if !isOpenNeeded {
		return
	}

	if err := service.openURL(authURL); err != nil {
		service.logger.Warn("打开登录页面失败", "error", err)
	}
}
