// 订阅本机确认请求并维护供桌面窗口读取的当前请求状态
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package deskservice

import (
	"context"
	"errors"
	"sync"
	"time"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// ConnectRequestResponse 是当前等待本机用户确认的请求。
type ConnectRequestResponse struct {
	RequestID   string `json:"requestId"`
	SourceHost  string `json:"sourceHost"`
	ExpiresAtMS int64  `json:"expiresAtMs"`
}

// ConnectRequestsResponse 同时用于推送与主动读取，序号用于丢弃过时的状态。
type ConnectRequestsResponse struct {
	Revision       uint64                  `json:"revision"`
	Pending        *ConnectRequestResponse `json:"pending"`
	IsStateChanged bool                    `json:"isStateChanged"`
}

type connectRequestWatcher interface {
	WatchConnectRequests(context.Context, *connect.Request[desklinkv1.WatchConnectRequestsRequest]) (*connect.ServerStreamForClient[desklinkv1.WatchConnectRequestsResponse], error)
}

// EventConnectRequests 推送当前待确认请求及临时连接码的状态变化。
const EventConnectRequests = "desk:connect-requests"

var errConnectRequestWatchUnsupported = errors.New("本地客户端不支持订阅确认请求")

// AddConnectRequestListener 登记待确认请求变化的监听方。监听方必须及时返回。
func (service *DeskService) AddConnectRequestListener(listener func()) {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	service.connectRequestListeners = append(service.connectRequestListeners, listener)
}

// GetConnectRequests 获取当前待确认请求，供窗口启动或恢复时读取。
func (service *DeskService) GetConnectRequests() ConnectRequestsResponse {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	return service.getConnectRequestsLocked()
}

func (service *DeskService) getConnectRequestsLocked() ConnectRequestsResponse {
	response := ConnectRequestsResponse{Revision: service.connectRequestRevision}
	request := service.pendingConnectRequest

	if !service.isClosed && request.RequestID != "" && request.ExpiresAtMS > time.Now().UnixMilli() {
		response.Pending = &request
	}

	return response
}

// startConnectRequestWatch 复用首次发现的客户端，确认流有独立的重连过程。
func (service *DeskService) startConnectRequestWatch(ctx context.Context, watcher connectRequestWatcher) {
	service.mutex.Lock()

	if service.isClosed || service.isConnectWatchStarted || ctx.Err() != nil {
		service.mutex.Unlock()

		return
	}

	service.isConnectWatchStarted = true
	service.tasks.Add(1)
	service.mutex.Unlock()

	go func() {
		defer service.tasks.Done()
		defer service.recoverTask("确认请求订阅")

		service.runConnectRequestWatch(ctx, watcher)
	}()
}

// runConnectRequestWatch 循环订阅确认流，连接中断后清除旧请求并按退避间隔重连。
func (service *DeskService) runConnectRequestWatch(ctx context.Context, watcher connectRequestWatcher) {
	backoff := watchInitialBackoff

	for ctx.Err() == nil {
		isReceived, err := service.watchConnectRequestsOnce(ctx, watcher)
		watcher = nil

		if ctx.Err() != nil || errors.Is(err, errConnectRequestWatchUnsupported) {
			return
		}

		if err != nil {
			service.logger.Warn("确认请求订阅中断", "error", err)
		}

		service.publishConnectRequests(nil)

		if isReceived {
			backoff = watchInitialBackoff
		}

		if !service.sleep(ctx, backoff) {
			return
		}

		backoff = min(backoff*2, watchMaxBackoff)
	}
}

func (service *DeskService) watchConnectRequestsOnce(ctx context.Context, watcher connectRequestWatcher) (bool, error) {
	if watcher == nil {
		clients, err := service.provider.reload()

		if err != nil {
			return false, err
		}

		var isSupported bool

		watcher, isSupported = clients.Local.(connectRequestWatcher)

		if !isSupported {
			return false, errConnectRequestWatchUnsupported
		}
	}

	stream, err := watcher.WatchConnectRequests(ctx, connect.NewRequest(&desklinkv1.WatchConnectRequestsRequest{}))

	if err != nil {
		return false, err
	}

	closeStream := sync.OnceFunc(func() { _ = stream.Close() })
	stopClose := context.AfterFunc(ctx, closeStream)
	defer func() {
		stopClose()
		closeStream()
	}()

	isReceived := false

	for stream.Receive() {
		if ctx.Err() != nil {
			return isReceived, nil
		}

		isReceived = true
		service.publishConnectRequests(stream.Msg())
	}

	return isReceived, stream.Err()
}

// publishConnectRequests 推送最新状态。流结束时 message 为 nil，旧请求立即清除。
func (service *DeskService) publishConnectRequests(message *desklinkv1.WatchConnectRequestsResponse) {
	service.mutex.Lock()

	if service.isClosed {
		service.mutex.Unlock()

		return
	}

	previous := service.pendingConnectRequest
	service.applyPendingConnectRequest(message)
	hasRequestChanged := previous != service.pendingConnectRequest
	isStateChanged := message == nil || message.GetIsStateChanged() || message.GetIsResolved()

	if !hasRequestChanged && !isStateChanged {
		service.mutex.Unlock()

		return
	}

	service.connectRequestRevision++
	state := service.getConnectRequestsLocked()
	state.IsStateChanged = isStateChanged
	listeners := append([]func(){}, service.connectRequestListeners...)
	service.mutex.Unlock()

	service.emit(EventConnectRequests, state)

	if hasRequestChanged {
		for _, listener := range listeners {
			service.notifyConnectRequestListener(listener)
		}
	}
}

// applyPendingConnectRequest 更新当前请求，调用方需持有 mutex。
func (service *DeskService) applyPendingConnectRequest(message *desklinkv1.WatchConnectRequestsResponse) {
	if message == nil || (message.GetIsResolved() && service.pendingConnectRequest.RequestID == message.GetRequestId()) {
		service.pendingConnectRequest = ConnectRequestResponse{}

		return
	}

	if message.GetIsResolved() || message.GetIsStateChanged() || message.GetRequestId() == "" || message.GetExpiresAtUnixMs() <= time.Now().UnixMilli() {
		return
	}

	service.pendingConnectRequest = ConnectRequestResponse{
		RequestID:   message.GetRequestId(),
		SourceHost:  message.GetSourceHost(),
		ExpiresAtMS: message.GetExpiresAtUnixMs(),
	}
}

func (service *DeskService) notifyConnectRequestListener(listener func()) {
	defer service.recoverTask("确认请求监听方")

	listener()
}
