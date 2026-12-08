// 控制端活动会话的查询与建立、释放事件订阅
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package connection

import (
	"context"
	"net/netip"
	"sync"
)

// SessionEventKind 表示会话事件的类型。
type SessionEventKind int

const (
	// SessionEstablished 表示与被控端的会话已建立。
	SessionEstablished SessionEventKind = iota + 1
	// SessionReleased 表示与被控端的会话已释放。
	SessionReleased
)

// ActiveSession 是控制端与一台被控端之间进行中的会话。
type ActiveSession struct {
	DeviceID     string
	PeerAddress  netip.Addr
	SessionID    string
	SessionToken string
	// PeerFingerprint 是建立会话时用户核对过的对端证书指纹，大写十六进制，tailnet 会话为空。
	PeerFingerprint string
}

// SessionEvent 是一次会话建立或释放的通知。
type SessionEvent struct {
	Kind    SessionEventKind
	Session ActiveSession
}

// sessionWatcher 保存一个订阅者尚未送出的事件，事件队列不设上限以免丢失释放通知。
type sessionWatcher struct {
	mutex   sync.Mutex
	pending []SessionEvent
	wake    chan struct{}
}

// push 追加一个事件并唤醒转发协程。
func (watcher *sessionWatcher) push(event SessionEvent) {
	watcher.mutex.Lock()
	watcher.pending = append(watcher.pending, event)
	watcher.mutex.Unlock()

	select {
	case watcher.wake <- struct{}{}:
	default:
	}
}

// pop 取出最早的事件，没有事件时返回 false。
func (watcher *sessionWatcher) pop() (SessionEvent, bool) {
	watcher.mutex.Lock()
	defer watcher.mutex.Unlock()

	if len(watcher.pending) == 0 {
		return SessionEvent{}, false
	}

	event := watcher.pending[0]
	watcher.pending = watcher.pending[1:]

	return event, true
}

// GetActiveSession 返回设备当前的活动会话，没有进行中的连接时返回 false。
func (service *Service) GetActiveSession(deviceID string) (ActiveSession, bool) {
	conn := service.getConnection(deviceID)

	if conn == nil {
		return ActiveSession{}, false
	}

	return conn.toActiveSession(), true
}

// WatchSessions 订阅会话建立与释放事件，不重放订阅之前的事件，ctx 取消后关闭返回的通道。
func (service *Service) WatchSessions(ctx context.Context) <-chan SessionEvent {
	watcher := &sessionWatcher{wake: make(chan struct{}, 1)}
	events := make(chan SessionEvent)

	service.mutex.Lock()
	service.watchers[watcher] = struct{}{}
	service.mutex.Unlock()

	go func() {
		defer close(events)
		defer service.removeWatcher(watcher)

		for {
			for {
				event, isFound := watcher.pop()

				if !isFound {
					break
				}

				select {
				case events <- event:
				case <-ctx.Done():
					return
				}
			}

			select {
			case <-watcher.wake:
			case <-ctx.Done():
				return
			}
		}
	}()

	return events
}

// removeWatcher 取消订阅者的登记。
func (service *Service) removeWatcher(watcher *sessionWatcher) {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	delete(service.watchers, watcher)
}

// publishSessionEvent 把事件放入全部订阅者的队列。
func (service *Service) publishSessionEvent(kind SessionEventKind, conn *connection) {
	event := SessionEvent{Kind: kind, Session: conn.toActiveSession()}

	service.mutex.Lock()
	watchers := make([]*sessionWatcher, 0, len(service.watchers))

	for watcher := range service.watchers {
		watchers = append(watchers, watcher)
	}

	service.mutex.Unlock()

	for _, watcher := range watchers {
		watcher.push(event)
	}
}

// toActiveSession 把连接转换为对外的活动会话。
func (conn *connection) toActiveSession() ActiveSession {
	return ActiveSession{
		DeviceID:        conn.deviceID,
		PeerAddress:     conn.peerAddress,
		SessionID:       conn.sessionID,
		SessionToken:    conn.sessionToken,
		PeerFingerprint: conn.peerFingerprint,
	}
}
