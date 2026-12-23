// ClipboardService 的服务端实现，校验控制端发来的剪贴板内容并转交转发器
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package remoteapi

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// clipboardService 实现 ClipboardService，把合法内容交给 ClipboardRelay。
type clipboardService struct {
	relay  ClipboardRelay
	logger *slog.Logger
}

// incomingMessage 是读取协程送出的一条控制端消息或读取错误。
type incomingMessage struct {
	request *desklinkv1.SyncRequest
	err     error
}

// Sync 在独立协程里读取控制端消息，使会话结束取消 ctx 时处理器能立即返回。
func (service *clipboardService) Sync(ctx context.Context, stream *connect.BidiStream[desklinkv1.SyncRequest, desklinkv1.SyncResponse]) error {
	incoming := make(chan incomingMessage)

	go readClipboardMessages(ctx, stream, incoming)

	var sendMutex sync.Mutex

	receive := func() (*desklinkv1.SyncRequest, error) {
		return service.receiveValidMessage(ctx, incoming)
	}
	send := func(response *desklinkv1.SyncResponse) error {
		sendMutex.Lock()
		defer sendMutex.Unlock()

		return stream.Send(response)
	}

	err := service.relay.ServeRemote(ctx, receive, send)

	if err == nil || errors.Is(err, context.Canceled) {
		return nil
	}

	var connectErr *connect.Error

	if errors.As(err, &connectErr) {
		return connectErr
	}

	return connect.NewError(connect.CodeInternal, err)
}

// readClipboardMessages 持续读取控制端消息并送入 incoming，读取出错或 ctx 取消后退出。
func readClipboardMessages(ctx context.Context, stream *connect.BidiStream[desklinkv1.SyncRequest, desklinkv1.SyncResponse], incoming chan<- incomingMessage) {
	for {
		request, err := stream.Receive()
		message := incomingMessage{request: request, err: err}

		select {
		case incoming <- message:
		case <-ctx.Done():
			return
		}

		if err != nil {
			return
		}
	}
}

// receiveValidMessage 返回下一条合法的剪贴板消息，超限或类型非法的消息记录调试日志后丢弃，不断开流。
func (service *clipboardService) receiveValidMessage(ctx context.Context, incoming <-chan incomingMessage) (*desklinkv1.SyncRequest, error) {
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case message := <-incoming:
			if message.err != nil {
				return nil, message.err
			}

			err := transferlimit.ValidateClipboardSize(message.request.GetContentType(), len(message.request.GetContent()))

			if err != nil {
				service.logger.Debug("丢弃不合法的剪贴板消息", "content_type", message.request.GetContentType().String(), "size", len(message.request.GetContent()), "error", err)

				continue
			}

			return message.request, nil
		}
	}
}
