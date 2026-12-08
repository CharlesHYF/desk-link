// 剪贴板转发中枢，在桌面端本地流与对端远程流之间双向转发剪贴板内容
// 创建日期：2026-12-08
// 修改日期：2026-12-08

// Package clipboardsync 在 desk-link 服务内转发桌面端与对端之间的剪贴板内容。
package clipboardsync

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// maxQueuedItems 是每个端点待发送剪贴板内容的队列上限，队列满时丢弃新内容。
const maxQueuedItems = 4

// remoteRole 表示远端流所属的角色，每个角色同一时刻至多一个远端。
type remoteRole int

const (
	roleHost remoteRole = iota + 1
	roleController
)

// ErrReplaced 表示端点被同类的新端点替换。
var ErrReplaced = errors.New("连接已被新的连接替换")

var _ remoteapi.ClipboardRelay = (*Hub)(nil)

// clipboardItem 是一次剪贴板内容。
type clipboardItem struct {
	contentType desklinkv1.ClipboardContentType
	content     []byte
}

// sendQueue 是发送队列，保存端点待发送的内容与会话状态，会话状态只保留最新值。
type sendQueue struct {
	mutex sync.Mutex
	items []clipboardItem
	state *bool
	wake  chan struct{}
}

// newSendQueue 创建空的发送队列。
func newSendQueue() *sendQueue {
	return &sendQueue{wake: make(chan struct{}, 1)}
}

// pushItem 追加待发送内容，队列已满时返回 false。
func (queue *sendQueue) pushItem(item clipboardItem) bool {
	queue.mutex.Lock()

	if len(queue.items) >= maxQueuedItems {
		queue.mutex.Unlock()

		return false
	}

	queue.items = append(queue.items, item)
	queue.mutex.Unlock()
	queue.notify()

	return true
}

// setState 记录最新的会话状态。
func (queue *sendQueue) setState(isActive bool) {
	queue.mutex.Lock()
	queue.state = &isActive
	queue.mutex.Unlock()
	queue.notify()
}

// pop 先取出会话状态，再按顺序取出内容，都没有时 isFound 为 false。
func (queue *sendQueue) pop() (*clipboardItem, *bool, bool) {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()

	if queue.state != nil {
		state := queue.state
		queue.state = nil

		return nil, state, true
	}

	if len(queue.items) == 0 {
		return nil, nil, false
	}

	item := queue.items[0]
	queue.items = queue.items[1:]

	return &item, nil, true
}

// notify 唤醒发送协程。
func (queue *sendQueue) notify() {
	select {
	case queue.wake <- struct{}{}:
	default:
	}
}

// endpoint 是接入中枢的一个端，替换时关闭 replaced 通知它退出。
type endpoint struct {
	queue    *sendQueue
	replaced chan struct{}
}

// newEndpoint 创建端点。
func newEndpoint() *endpoint {
	return &endpoint{queue: newSendQueue(), replaced: make(chan struct{})}
}

// receiveResult 是读取协程送出的一次读取结果。
type receiveResult struct {
	item clipboardItem
	err  error
}

// Hub 同一时刻至多连接一个本地端与每个角色一个远端，在两侧之间转发剪贴板内容。
type Hub struct {
	logger *slog.Logger

	mutex   sync.Mutex
	local   *endpoint
	remotes map[remoteRole]*endpoint
}

// NewHub 创建转发中枢，logger 为 nil 时丢弃日志。
func NewHub(logger *slog.Logger) *Hub {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	return &Hub{
		logger:  logger,
		remotes: make(map[remoteRole]*endpoint),
	}
}

// ServeLocal 处理桌面端的剪贴板流，新的本地端会替换旧的并使旧流以 Aborted 结束。
// receive 读到流结束时返回 io.EOF，send 向桌面端发送对端内容或会话状态，ctx 取消时返回。
func (hub *Hub) ServeLocal(ctx context.Context, receive func() (*desklinkv1.SyncClipboardRequest, error), send func(*desklinkv1.SyncClipboardResponse) error) error {
	local := newEndpoint()

	hub.mutex.Lock()

	if hub.local != nil {
		close(hub.local.replaced)
	}

	hub.local = local
	local.queue.setState(len(hub.remotes) > 0)
	hub.mutex.Unlock()

	defer hub.removeLocal(local)

	return hub.runEndpoint(ctx, local, func() (clipboardItem, error) {
		request, err := receive()

		if err != nil {
			return clipboardItem{}, err
		}

		return clipboardItem{contentType: request.GetContentType(), content: request.GetContent()}, nil
	}, func(item *clipboardItem, state *bool) error {
		if state != nil {
			return send(&desklinkv1.SyncClipboardResponse{
				Payload: &desklinkv1.SyncClipboardResponse_SessionState{
					SessionState: &desklinkv1.ClipboardSessionState{IsSessionActive: *state},
				},
			})
		}

		return send(&desklinkv1.SyncClipboardResponse{
			Payload: &desklinkv1.SyncClipboardResponse_Content{
				Content: &desklinkv1.ClipboardContent{ContentType: item.contentType, Content: item.content},
			},
		})
	}, hub.forwardToRemotes)
}

// ServeRemote 处理被控角色下控制端打开的剪贴板流，实现 remoteapi.ClipboardRelay。
func (hub *Hub) ServeRemote(ctx context.Context, receive func() (*desklinkv1.SyncRequest, error), send func(*desklinkv1.SyncResponse) error) error {
	return hub.serveRemote(ctx, roleHost, func() (clipboardItem, error) {
		request, err := receive()

		if err != nil {
			return clipboardItem{}, err
		}

		return clipboardItem{contentType: request.GetContentType(), content: request.GetContent()}, nil
	}, func(item *clipboardItem, _ *bool) error {
		return send(&desklinkv1.SyncResponse{ContentType: item.contentType, Content: item.content})
	})
}

// ServeController 处理控制角色下本机向对端打开的剪贴板流，receive 读取对端内容，send 向对端发送本机内容。
func (hub *Hub) ServeController(ctx context.Context, receive func() (*desklinkv1.SyncResponse, error), send func(*desklinkv1.SyncRequest) error) error {
	return hub.serveRemote(ctx, roleController, func() (clipboardItem, error) {
		response, err := receive()

		if err != nil {
			return clipboardItem{}, err
		}

		return clipboardItem{contentType: response.GetContentType(), content: response.GetContent()}, nil
	}, func(item *clipboardItem, _ *bool) error {
		return send(&desklinkv1.SyncRequest{ContentType: item.contentType, Content: item.content})
	})
}

// serveRemote 把端点登记为 role 的远端，替换同角色旧远端，并在远端集合空与非空切换时通知本地端。
func (hub *Hub) serveRemote(ctx context.Context, role remoteRole, receive func() (clipboardItem, error), deliver func(*clipboardItem, *bool) error) error {
	remote := newEndpoint()

	hub.mutex.Lock()
	previous := hub.remotes[role]

	if previous != nil {
		close(previous.replaced)
	}

	hub.remotes[role] = remote
	hub.publishSessionState(previous == nil && len(hub.remotes) == 1)
	hub.mutex.Unlock()

	defer hub.removeRemote(role, remote)

	return hub.runEndpoint(ctx, remote, receive, deliver, hub.forwardToLocal)
}

// removeLocal 摘除本地端，已被新本地端替换时不处理。
func (hub *Hub) removeLocal(local *endpoint) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()

	if hub.local == local {
		hub.local = nil
	}
}

// removeRemote 摘除远端，已被同角色新远端替换时不处理，集合变空时通知本地端。
func (hub *Hub) removeRemote(role remoteRole, remote *endpoint) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()

	if hub.remotes[role] != remote {
		return
	}

	delete(hub.remotes, role)
	hub.publishSessionState(len(hub.remotes) == 0)
}

// publishSessionState 在远端集合空与非空发生切换时向本地端推送当前状态，调用方必须持有 hub.mutex。
func (hub *Hub) publishSessionState(isChanged bool) {
	if !isChanged || hub.local == nil {
		return
	}

	hub.local.queue.setState(len(hub.remotes) > 0)
}

// forwardToRemotes 把本地端内容放入全部远端的发送队列，没有远端时丢弃。
func (hub *Hub) forwardToRemotes(item clipboardItem) {
	hub.mutex.Lock()
	targets := make([]*endpoint, 0, len(hub.remotes))

	for _, remote := range hub.remotes {
		targets = append(targets, remote)
	}

	hub.mutex.Unlock()

	for _, target := range targets {
		if !target.queue.pushItem(item) {
			hub.logger.Debug("远端发送队列已满，丢弃剪贴板内容")
		}
	}
}

// forwardToLocal 把远端内容放入本地端的发送队列，本地端不在时丢弃。
func (hub *Hub) forwardToLocal(item clipboardItem) {
	hub.mutex.Lock()
	target := hub.local
	hub.mutex.Unlock()

	if target == nil {
		return
	}

	if !target.queue.pushItem(item) {
		hub.logger.Debug("本地发送队列已满，丢弃剪贴板内容")
	}
}

// runEndpoint 在读取协程里接收端点消息并转发，同时发送队列中的内容，直到流结束、ctx 取消或被替换。
func (hub *Hub) runEndpoint(ctx context.Context, current *endpoint, receive func() (clipboardItem, error), deliver func(*clipboardItem, *bool) error, forward func(clipboardItem)) error {
	incoming := make(chan receiveResult)
	stop := make(chan struct{})

	defer close(stop)

	go func() {
		for {
			item, err := receive()

			select {
			case incoming <- receiveResult{item: item, err: err}:
			case <-stop:
				return
			}

			if err != nil {
				return
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-current.replaced:
			return connect.NewError(connect.CodeAborted, ErrReplaced)
		case <-current.queue.wake:
			if err := hub.flush(current, deliver); err != nil {
				return err
			}
		case result := <-incoming:
			if errors.Is(result.err, io.EOF) {
				return nil
			}

			if result.err != nil {
				return result.err
			}

			err := transferlimit.ValidateClipboardSize(result.item.contentType, len(result.item.content))

			if err != nil {
				hub.logger.Debug("丢弃不合法的剪贴板内容", "content_type", result.item.contentType.String(), "size", len(result.item.content), "error", err)

				continue
			}

			forward(result.item)
		}
	}
}

// flush 发送端点队列里的全部内容与会话状态，发送失败时返回错误。
func (hub *Hub) flush(current *endpoint, deliver func(*clipboardItem, *bool) error) error {
	for {
		item, state, isFound := current.queue.pop()

		if !isFound {
			return nil
		}

		if err := deliver(item, state); err != nil {
			return err
		}
	}
}
