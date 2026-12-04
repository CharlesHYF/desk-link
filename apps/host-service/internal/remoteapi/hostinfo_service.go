// HostInfoService 的服务端实现
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package remoteapi

import (
	"context"
	"fmt"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// hostInfoService 把设备信息提供者暴露为 HostInfoService。
type hostInfoService struct {
	source HostInfoSource
}

func (service *hostInfoService) GetHostInfo(ctx context.Context, _ *connect.Request[desklinkv1.GetHostInfoRequest]) (*connect.Response[desklinkv1.GetHostInfoResponse], error) {
	hostInfo, err := service.source.GetHostInfo(ctx)

	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("读取设备信息失败: %w", err))
	}

	return connect.NewResponse(&desklinkv1.GetHostInfoResponse{HostInfo: hostInfo}), nil
}

// WatchHostInfo 先推送当前快照，之后每次收到变化通知推送一次，调用方取消或服务停止时结束。
func (service *hostInfoService) WatchHostInfo(ctx context.Context, _ *connect.Request[desklinkv1.WatchHostInfoRequest], stream *connect.ServerStream[desklinkv1.WatchHostInfoResponse]) error {
	changes := service.source.WatchChanges(ctx)

	for {
		hostInfo, err := service.source.GetHostInfo(ctx)

		if err != nil {
			return connect.NewError(connect.CodeInternal, fmt.Errorf("读取设备信息失败: %w", err))
		}

		if err := stream.Send(&desklinkv1.WatchHostInfoResponse{HostInfo: hostInfo}); err != nil {
			return err
		}

		select {
		case _, isOpen := <-changes:
			if !isOpen {
				return nil
			}
		case <-ctx.Done():
			return nil
		}
	}
}
