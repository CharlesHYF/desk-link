// DeskService 的接收目录读取、选择与启动时的默认目录设置
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package deskservice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// receiveDirectoryTimeout 是接收目录读写调用的超时时间。
const receiveDirectoryTimeout = 10 * time.Second

// defaultReceiveDirectoryMode 是创建默认接收目录时使用的权限位。
const defaultReceiveDirectoryMode = 0o755

// errNoDialogs 表示没有注入选择对话框实现。
var errNoDialogs = errors.New("没有可用的文件选择对话框")

// errTransferUnavailable 表示当前客户端没有提供传输接口。
var errTransferUnavailable = errors.New("本机服务未提供文件传输接口")

// newCallContext 创建随应用生命周期取消并带超时的调用上下文。
func (service *DeskService) newCallContext() (context.Context, context.CancelFunc) {
	service.mutex.Lock()
	lifecycleCtx := service.lifecycleCtx
	service.mutex.Unlock()

	return context.WithTimeout(lifecycleCtx, receiveDirectoryTimeout)
}

// GetReceiveDirectory 获取本机的文件接收目录，未设置时返回空字符串。
func (service *DeskService) GetReceiveDirectory() (string, error) {
	ctx, cancel := service.newCallContext()
	defer cancel()

	return service.queryReceiveDirectory(ctx)
}

// PickReceiveDirectory 弹出系统对话框选择接收目录并保存，用户取消时保持原目录不变并返回当前目录。
func (service *DeskService) PickReceiveDirectory() (string, error) {
	if service.dialogs == nil {
		return "", errNoDialogs
	}

	picked, err := service.dialogs.PickDirectory("选择文件接收目录")

	if isDialogCancelled(err) {
		picked = ""
		err = nil
	}

	if err != nil {
		return "", fmt.Errorf("选择接收目录失败: %w", err)
	}

	ctx, cancel := service.newCallContext()
	defer cancel()

	if picked == "" {
		return service.queryReceiveDirectory(ctx)
	}

	if err := service.saveReceiveDirectory(ctx, picked); err != nil {
		return "", err
	}

	return picked, nil
}

// ensureReceiveDirectory 在接收目录为空时设置默认的 下载/DeskLink，失败只记录日志。
func (service *DeskService) ensureReceiveDirectory(ctx context.Context) {
	if !service.hasTransferClient() {
		return
	}

	callCtx, cancel := context.WithTimeout(ctx, receiveDirectoryTimeout)
	defer cancel()

	current, err := service.queryReceiveDirectory(callCtx)

	if err != nil {
		service.logger.Warn("读取接收目录失败", "error", err)

		return
	}

	if current != "" {
		return
	}

	defaultDirectory, err := service.buildDefaultReceiveDirectory()

	if err != nil {
		service.logger.Warn("获取默认接收目录失败", "error", err)

		return
	}

	if err := os.MkdirAll(defaultDirectory, defaultReceiveDirectoryMode); err != nil {
		service.logger.Warn("创建默认接收目录失败", "error", err, "path", defaultDirectory)

		return
	}

	if err := service.saveReceiveDirectory(callCtx, defaultDirectory); err != nil {
		service.logger.Warn("设置默认接收目录失败", "error", err, "path", defaultDirectory)
	}
}

// buildDefaultReceiveDirectory 组装默认接收目录：系统下载文件夹下的 DeskLink。
func (service *DeskService) buildDefaultReceiveDirectory() (string, error) {
	downloads, err := service.downloadsDir()

	if err != nil {
		return "", fmt.Errorf("获取下载文件夹失败: %w", err)
	}

	return filepath.Join(downloads, "DeskLink"), nil
}

// newDownloadsDirResolver 创建下载文件夹解析函数，优先取系统登记的下载文件夹，取不到时降级为主目录下的 Downloads。
func newDownloadsDirResolver(knownDir ResolveDownloadsDirFunc, homeDir ResolveHomeDirFunc) ResolveDownloadsDirFunc {
	return func() (string, error) {
		known, knownErr := knownDir()

		if knownErr == nil && known != "" {
			return known, nil
		}

		home, homeErr := homeDir()

		if homeErr != nil {
			return "", fmt.Errorf("获取用户主目录失败: %w", homeErr)
		}

		return filepath.Join(home, "Downloads"), nil
	}
}

// hasTransferClient 判断当前是否有可用的传输接口，没有可用服务时按未提供处理。
func (service *DeskService) hasTransferClient() bool {
	clients, err := service.provider.get()

	return err == nil && clients.Transfer != nil
}

// queryReceiveDirectory 向本机服务查询接收目录。
func (service *DeskService) queryReceiveDirectory(ctx context.Context) (string, error) {
	message, err := callWithRetry(service.provider, func(clients Clients) (*desklinkv1.GetReceiveDirectoryResponse, error) {
		if clients.Transfer == nil {
			return nil, errTransferUnavailable
		}

		response, callErr := clients.Transfer.GetReceiveDirectory(ctx, connect.NewRequest(&desklinkv1.GetReceiveDirectoryRequest{}))

		if callErr != nil {
			return nil, callErr
		}

		return response.Msg, nil
	})

	if err != nil {
		return "", err
	}

	return message.GetPath(), nil
}

// saveReceiveDirectory 向本机服务保存接收目录。
func (service *DeskService) saveReceiveDirectory(ctx context.Context, path string) error {
	_, err := callWithRetry(service.provider, func(clients Clients) (struct{}, error) {
		if clients.Transfer == nil {
			return struct{}{}, errTransferUnavailable
		}

		_, callErr := clients.Transfer.SetReceiveDirectory(ctx, connect.NewRequest(&desklinkv1.SetReceiveDirectoryRequest{Path: path}))

		return struct{}{}, callErr
	})

	return err
}
