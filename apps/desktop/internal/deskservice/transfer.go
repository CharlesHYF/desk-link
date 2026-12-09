// DeskService 的文件选择、发送、取消与拖放入口，并把传输事件推送给界面
// 创建日期：2026-12-08
// 修改日期：2026-12-09

package deskservice

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/transfer"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// errDeviceIDEmpty 表示发送文件时没有指定对端设备。
var errDeviceIDEmpty = errors.New("设备 ID 不能为空")

// dialogCancelledMessage 是 Wails 在 Windows 用户取消原生对话框时返回的错误文案，对应不可导入的 cfd.ErrorCancelled。
const dialogCancelledMessage = "cancelled by user"

// transferClient 按需读取服务客户端，让 Sender 复用重试与服务恢复逻辑。
type transferClient struct {
	provider *clientProvider
}

// buildSender 创建把事件推送给界面的文件发送器。
func (service *DeskService) buildSender() *transfer.Sender {
	return transfer.NewSender(transfer.Options{
		Client: transferClient{provider: service.provider},
		Logger: service.logger,
		OnStarted: func(event transfer.StartedEvent) {
			files := []TransferFileEvent{}

			for _, file := range event.Files {
				files = append(files, TransferFileEvent{
					FileID:       file.FileID,
					Name:         file.Name,
					RelativePath: file.RelativePath,
					SizeBytes:    file.SizeBytes,
				})
			}

			service.emit(EventTransferStarted, TransferStartedEvent{
				TransferID: event.TransferID,
				DeviceID:   event.DeviceID,
				Files:      files,
			})
		},
		OnProgress: func(event transfer.ProgressEvent) {
			service.emit(EventTransferProgress, TransferProgressEvent(event))
		},
		OnFinished: func(event transfer.FinishedEvent) {
			service.emit(EventTransferFinished, TransferFinishedEvent(event))
		},
	})
}

// PrepareFileUpload 向本机服务预检一批文件，令牌失效或服务重启时重新读取发现文件后重试。
func (client transferClient) PrepareFileUpload(ctx context.Context, request *desklinkv1.PrepareFileUploadRequest) (*desklinkv1.PrepareFileUploadResponse, error) {
	return callWithRetry(client.provider, func(clients Clients) (*desklinkv1.PrepareFileUploadResponse, error) {
		if clients.Transfer == nil {
			return nil, errTransferUnavailable
		}

		response, callErr := clients.Transfer.PrepareFileUpload(ctx, connect.NewRequest(request))

		if callErr != nil {
			return nil, callErr
		}

		return response.Msg, nil
	})
}

// UploadFile 用缓存的客户端创建上传流，读取不到发现文件时返回 ErrServiceUnavailable。
func (client transferClient) UploadFile(ctx context.Context) (transfer.UploadStream, error) {
	clients, err := client.provider.get()

	if err != nil {
		return nil, err
	}

	if clients.Transfer == nil {
		return nil, errTransferUnavailable
	}

	return clients.Transfer.UploadFile(ctx), nil
}

// isDialogCancelled 判断错误是否为用户取消原生对话框，Windows 取消时返回错误而不是空结果。
func isDialogCancelled(err error) bool {
	return err != nil && strings.Contains(err.Error(), dialogCancelledMessage)
}

// PickFilesToSend 弹出系统对话框选择待发送的文件或文件夹，用户取消时返回空切片。
func (service *DeskService) PickFilesToSend(isDirectory bool) ([]string, error) {
	if service.dialogs == nil {
		return []string{}, errNoDialogs
	}

	paths, err := service.dialogs.PickSendPaths(isDirectory)

	if isDialogCancelled(err) {
		return []string{}, nil
	}

	if err != nil {
		return []string{}, fmt.Errorf("选择文件失败: %w", err)
	}

	if paths == nil {
		return []string{}, nil
	}

	return paths, nil
}

// SendFiles 向 deviceID 发送文件与文件夹并返回 transferID，进度与结果经事件推送。
// 没有文件、文件过多或已有批次进行中时返回错误；对端拒绝时返回本地编号并推送 rejected 结果。
func (service *DeskService) SendFiles(deviceID string, paths []string) (string, error) {
	if deviceID == "" {
		return "", errDeviceIDEmpty
	}

	service.mutex.Lock()
	if service.isClosed {
		service.mutex.Unlock()

		return "", errDesktopClosing
	}

	lifecycleCtx := service.lifecycleCtx
	service.tasks.Add(1)
	service.mutex.Unlock()

	defer service.tasks.Done()

	return service.sender.Start(lifecycleCtx, deviceID, paths)
}

// CancelTransfer 取消 transferID 对应的整批文件，批次已结束或不存在时视为成功。
func (service *DeskService) CancelTransfer(transferID string) error {
	service.sender.Cancel(transferID)

	return nil
}

// HandleFilesDropped 处理拖放到窗口的文件，没有活动连接时忽略，发送失败时推送 rejected 结果。
func (service *DeskService) HandleFilesDropped(paths []string) {
	deviceID := service.getActiveDeviceID()

	if deviceID == "" || len(paths) == 0 {
		return
	}

	if _, err := service.SendFiles(deviceID, paths); err != nil {
		service.emit(EventTransferFinished, TransferFinishedEvent{
			Status:  transfer.StatusRejected,
			Message: err.Error(),
		})
	}
}

// getActiveDeviceID 获取已建立会话的对端设备 ID，没有活动连接时返回空字符串。
func (service *DeskService) getActiveDeviceID() string {
	service.mutex.Lock()
	attempt := service.attempt
	service.mutex.Unlock()

	if attempt == nil {
		return ""
	}

	attempt.mutex.Lock()
	defer attempt.mutex.Unlock()

	if attempt.active == nil || attempt.isCancelled {
		return ""
	}

	return attempt.deviceID
}
