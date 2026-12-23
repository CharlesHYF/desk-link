// DeskService 的剪贴板同步开关、状态查询与本地流装配
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package deskservice

import (
	"context"
	"errors"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/clipboard"
)

// errClipboardTransferMissing 表示当前客户端没有提供传输接口。
var errClipboardTransferMissing = errors.New("本机服务未提供剪贴板同步接口")

// buildClipboardAgent 按选项创建剪贴板 Agent，没有提供 ClipboardAccess 时返回 nil。
func (service *DeskService) buildClipboardAgent(options Options) *clipboard.Agent {
	if options.ClipboardAccess == nil {
		return nil
	}

	return clipboard.NewAgent(clipboard.Options{
		Access:     options.ClipboardAccess,
		OpenStream: service.openClipboardStream,
		Clock:      options.ClipboardClock,
		Logger:     service.logger,
		OnState: func(state clipboard.State) {
			service.emit(EventClipboardState, ClipboardStateEvent(state))
		},
		OnSynced: func(event clipboard.SyncedEvent) {
			service.emit(EventClipboardSynced, ClipboardSyncedEvent{
				Direction:   event.Direction,
				ContentType: event.ContentType,
				SizeBytes:   int64(event.SizeBytes),
			})
		},
		OnSkipped: func(event clipboard.SkippedEvent) {
			service.emit(EventClipboardSkipped, ClipboardSkippedEvent{
				ContentType: event.ContentType,
				SizeBytes:   int64(event.SizeBytes),
				Message:     event.Message,
			})
		},
	})
}

// startClipboard 在后台运行剪贴板 Agent，同一个 DeskService 只启动一次，ctx 取消后退出。
func (service *DeskService) startClipboard(ctx context.Context) {
	service.mutex.Lock()

	if service.clipboard == nil || service.isClipboardRunning {
		service.mutex.Unlock()

		return
	}

	service.isClipboardRunning = true
	service.tasks.Add(1)
	service.mutex.Unlock()

	go func() {
		defer service.tasks.Done()
		defer service.recoverTask("剪贴板同步")

		if err := service.clipboard.Run(ctx); err != nil {
			service.logger.Warn("剪贴板同步未运行", "error", err)
		}
	}()
}

// openClipboardStream 重新读取发现文件并创建剪贴板本地流，令牌或端口变化后重连时使用新值。
func (service *DeskService) openClipboardStream(ctx context.Context) (clipboard.LocalStream, error) {
	clients, err := service.provider.reload()

	if err != nil {
		return nil, err
	}

	if clients.Transfer == nil {
		return nil, errClipboardTransferMissing
	}

	return clients.Transfer.SyncClipboard(ctx)
}

// GetClipboardState 获取剪贴板同步的开关、会话与系统支持状态，当前系统不支持时三项都为 false。
func (service *DeskService) GetClipboardState() (ClipboardStateResponse, error) {
	if service.clipboard == nil {
		return ClipboardStateResponse{}, nil
	}

	return ClipboardStateResponse(service.clipboard.GetState()), nil
}

// SetClipboardSyncEnabled 设置剪贴板同步开关，只保存在进程内存，当前系统不支持时返回错误。
func (service *DeskService) SetClipboardSyncEnabled(isEnabled bool) error {
	if service.clipboard == nil {
		return clipboard.ErrUnsupported
	}

	service.clipboard.SetEnabled(isEnabled)

	return nil
}
