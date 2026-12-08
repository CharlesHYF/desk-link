// 控制角色的剪贴板转发控制器，会话建立后向对端打开 Sync 流并挂到转发中枢
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package clipboardsync

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connection"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

const (
	// defaultMinBackoff 是打开对端 Sync 流失败后的首次重试间隔。
	defaultMinBackoff = time.Second
	// defaultMaxBackoff 是重试间隔的上限。
	defaultMaxBackoff = 10 * time.Second
)

// SessionSource 提供会话变化通知与对端剪贴板客户端，由 *connection.Service 实现。
type SessionSource interface {
	WatchSessions(ctx context.Context) <-chan connection.SessionEvent
	NewClipboardClient(peer netip.Addr) desklinkv1connect.ClipboardServiceClient
}

// ControllerOptions 是控制器的依赖与可调参数。
type ControllerOptions struct {
	Hub      *Hub
	Sessions SessionSource
	Logger   *slog.Logger
	// MinBackoff 与 MaxBackoff 是重试间隔的起点与上限，为 0 时取 1 秒与 10 秒。
	MinBackoff time.Duration
	MaxBackoff time.Duration
}

// sessionWorker 是一个会话的剪贴板流协程，cancel 使它退出，done 在退出后关闭。
type sessionWorker struct {
	sessionID string
	cancel    context.CancelFunc
	done      chan struct{}
}

// Controller 在控制角色下为每个活动会话维护一条到被控端的剪贴板流。
type Controller struct {
	hub        *Hub
	sessions   SessionSource
	logger     *slog.Logger
	minBackoff time.Duration
	maxBackoff time.Duration

	mutex     sync.Mutex
	cancel    context.CancelFunc
	waitGroup sync.WaitGroup
	workers   map[string]*sessionWorker
}

// NewController 创建控制器，Hub 与 Sessions 不能为空。
func NewController(options ControllerOptions) *Controller {
	logger := options.Logger

	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	minBackoff := options.MinBackoff

	if minBackoff <= 0 {
		minBackoff = defaultMinBackoff
	}

	maxBackoff := options.MaxBackoff

	if maxBackoff <= 0 {
		maxBackoff = defaultMaxBackoff
	}

	return &Controller{
		hub:        options.Hub,
		sessions:   options.Sessions,
		logger:     logger,
		minBackoff: minBackoff,
		maxBackoff: maxBackoff,
		workers:    make(map[string]*sessionWorker),
	}
}

// Start 订阅会话变化并开始处理，ctx 取消或调用 Stop 后停止。
func (controller *Controller) Start(parentCtx context.Context) {
	ctx, cancel := context.WithCancel(parentCtx)
	events := controller.sessions.WatchSessions(ctx)

	controller.mutex.Lock()
	controller.cancel = cancel
	controller.mutex.Unlock()

	controller.waitGroup.Add(1)

	go func() {
		defer controller.waitGroup.Done()
		defer controller.stopAllWorkers()

		controller.handleEvents(ctx, events)
	}()
}

// Stop 关闭全部剪贴板流并等待协程退出。
func (controller *Controller) Stop() {
	controller.mutex.Lock()
	cancel := controller.cancel
	controller.mutex.Unlock()

	if cancel != nil {
		cancel()
	}

	controller.waitGroup.Wait()
}

// handleEvents 按会话事件启动或停止对应设备的剪贴板流。
func (controller *Controller) handleEvents(ctx context.Context, events <-chan connection.SessionEvent) {
	for {
		select {
		case <-ctx.Done():
			return
		case event, isOpen := <-events:
			if !isOpen {
				return
			}

			switch event.Kind {
			case connection.SessionEstablished:
				controller.startWorker(ctx, event.Session)
			case connection.SessionReleased:
				controller.stopWorker(event.Session)
			}
		}
	}
}

// startWorker 为会话启动剪贴板流协程，同一设备已有旧协程时先停止它。
func (controller *Controller) startWorker(ctx context.Context, session connection.ActiveSession) {
	controller.stopWorker(connection.ActiveSession{DeviceID: session.DeviceID})

	workerCtx, cancel := context.WithCancel(ctx)
	worker := &sessionWorker{sessionID: session.SessionID, cancel: cancel, done: make(chan struct{})}

	controller.mutex.Lock()
	controller.workers[session.DeviceID] = worker
	controller.mutex.Unlock()

	controller.waitGroup.Add(1)

	go func() {
		defer controller.waitGroup.Done()
		defer close(worker.done)

		controller.runSession(workerCtx, session)
	}()
}

// stopWorker 停止设备的剪贴板流协程并等待退出，session.SessionID 非空时只停止同一会话的协程。
func (controller *Controller) stopWorker(session connection.ActiveSession) {
	controller.mutex.Lock()
	worker := controller.workers[session.DeviceID]

	if worker == nil || (session.SessionID != "" && worker.sessionID != session.SessionID) {
		controller.mutex.Unlock()

		return
	}

	delete(controller.workers, session.DeviceID)
	controller.mutex.Unlock()

	worker.cancel()
	<-worker.done
}

// stopAllWorkers 停止全部剪贴板流协程。
func (controller *Controller) stopAllWorkers() {
	controller.mutex.Lock()
	workers := make([]*sessionWorker, 0, len(controller.workers))

	for deviceID, worker := range controller.workers {
		workers = append(workers, worker)

		delete(controller.workers, deviceID)
	}

	controller.mutex.Unlock()

	for _, worker := range workers {
		worker.cancel()
		<-worker.done
	}
}

// runSession 反复向对端打开 Sync 流并挂到转发中枢，失败按退避重试，对端未实现该接口时停止。
func (controller *Controller) runSession(ctx context.Context, session connection.ActiveSession) {
	backoff := controller.minBackoff

	for {
		startedAt := time.Now()
		err := controller.serveStream(ctx, session)

		if ctx.Err() != nil {
			return
		}

		if connect.CodeOf(err) == connect.CodeUnimplemented {
			controller.logger.Info("对端不支持剪贴板同步，停止重试", "device_id", session.DeviceID)

			return
		}

		controller.logger.Warn("剪贴板流中断，稍后重试", "device_id", session.DeviceID, "error", err)

		if time.Since(startedAt) > controller.maxBackoff {
			backoff = controller.minBackoff
		}

		timer := time.NewTimer(backoff)

		select {
		case <-ctx.Done():
			timer.Stop()

			return
		case <-timer.C:
		}

		backoff = min(backoff*2, controller.maxBackoff)
	}
}

// serveStream 带会话令牌向对端打开一条 Sync 流并挂到转发中枢，流结束后关闭并返回原因。
func (controller *Controller) serveStream(parentCtx context.Context, session connection.ActiveSession) error {
	ctx, cancel := context.WithCancel(parentCtx)
	defer cancel()

	stream := controller.sessions.NewClipboardClient(session.PeerAddress).Sync(ctx)
	stream.RequestHeader().Set(remoteapi.SessionTokenHeader, session.SessionToken)

	defer func() {
		_ = stream.CloseRequest()
		_ = stream.CloseResponse()
	}()

	// 双向流在首次 Send 前不会发出请求，Send(nil) 只发送请求头，失败原因由随后的 Receive 返回。
	_ = stream.Send(nil)

	err := controller.hub.ServeController(ctx, stream.Receive, func(request *desklinkv1.SyncRequest) error {
		return stream.Send(request)
	})

	if err == nil {
		return errors.New("对端关闭了剪贴板流")
	}

	return err
}
