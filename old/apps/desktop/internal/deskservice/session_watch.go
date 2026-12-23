// 后台订阅本机被控会话状态，向界面推送事件并通知 Go 侧监听方
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package deskservice

import (
	"context"
	"errors"
	"sync"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// errActiveSessionUnsupported 表示本地客户端没有被控会话订阅能力，重连也不会恢复。
var errActiveSessionUnsupported = errors.New("本地客户端不支持订阅被控会话")

// StartSessionWatch 在后台开始订阅本机被控会话，返回的函数取消订阅并等待后台任务退出。
// 与 ServiceStartup 的节点状态监视相互独立，调用方在应用退出前调用返回的函数。
func StartSessionWatch(service *DeskService) func() {
	ctx, cancel := context.WithCancel(context.Background())

	var tasks sync.WaitGroup

	tasks.Add(1)

	go func() {
		defer tasks.Done()
		defer service.recoverTask("被控会话监视")

		service.runSessionWatchLoop(ctx)
	}()

	return func() {
		cancel()
		tasks.Wait()
	}
}

// AddActiveSessionListener 登记被控会话状态监听方，每次状态变化按登记顺序调用一次，调用发生在监视 goroutine 中。
func (service *DeskService) AddActiveSessionListener(listener func(ActiveSessionState)) {
	extension := getServiceExtension(service)
	extension.mutex.Lock()
	defer extension.mutex.Unlock()

	extension.sessionListeners = append(extension.sessionListeners, listener)
}

// runSessionWatchLoop 循环订阅被控会话，断开时按无会话处理并按退避重连，ctx 取消时退出。
func (service *DeskService) runSessionWatchLoop(ctx context.Context) {
	backoff := watchInitialBackoff

	for {
		isReceived, err := service.watchActiveSessionOnce(ctx)

		if ctx.Err() != nil {
			return
		}

		if errors.Is(err, errActiveSessionUnsupported) {
			service.logger.Error("无法订阅被控会话", "error", err)

			return
		}

		if err != nil {
			service.logger.Warn("被控会话流中断", "error", err)
		}

		if isReceived {
			backoff = watchInitialBackoff
		}

		service.publishActiveSession(ActiveSessionState{})

		if !service.sleep(ctx, backoff) {
			return
		}

		backoff = min(backoff*2, watchMaxBackoff)
	}
}

// watchActiveSessionOnce 重新读取发现文件并订阅一次被控会话流，返回是否收到过消息。
func (service *DeskService) watchActiveSessionOnce(ctx context.Context) (bool, error) {
	clients, err := service.provider.reload()

	if err != nil {
		return false, err
	}

	watcher, isSupported := clients.Local.(ActiveSessionWatcher)

	if !isSupported {
		return false, errActiveSessionUnsupported
	}

	stream, err := watcher.WatchActiveSession(ctx, connect.NewRequest(&desklinkv1.WatchActiveSessionRequest{}))

	if err != nil {
		return false, err
	}

	defer func() { _ = stream.Close() }()

	isReceived := false

	for stream.Receive() {
		if ctx.Err() != nil {
			return isReceived, nil
		}

		isReceived = true
		message := stream.Msg()

		service.publishActiveSession(ActiveSessionState{
			HasActiveSession: message.GetHasActiveSession(),
			ClientName:       message.GetClientName(),
			SessionID:        message.GetSessionId(),
		})
	}

	return isReceived, stream.Err()
}

// publishActiveSession 在状态与上次推送不同时推送 desk:active-session 事件并通知监听方，首次状态总是推送。
func (service *DeskService) publishActiveSession(state ActiveSessionState) {
	extension := getServiceExtension(service)
	extension.mutex.Lock()

	if extension.isSessionPublished && extension.lastActiveSession == state {
		extension.mutex.Unlock()

		return
	}

	extension.isSessionPublished = true
	extension.lastActiveSession = state
	listeners := append([]func(ActiveSessionState){}, extension.sessionListeners...)
	extension.mutex.Unlock()

	service.emit(EventActiveSession, state)

	for _, listener := range listeners {
		service.notifyActiveSessionListener(listener, state)
	}
}

// notifyActiveSessionListener 调用一个监听方，监听方 panic 时记录日志，不影响其他监听方与监视循环。
func (service *DeskService) notifyActiveSessionListener(listener func(ActiveSessionState), state ActiveSessionState) {
	defer service.recoverTask("被控会话监听方")

	listener(state)
}
