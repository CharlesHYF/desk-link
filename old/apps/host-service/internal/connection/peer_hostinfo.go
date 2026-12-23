// 控制端本地代理：经 tailnet 读取、订阅对端设备信息并转交切换显示器请求
// 创建日期：2026-12-07
// 修改日期：2026-12-10

package connection

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// GetPeerHostInfo 读取对端设备信息快照，有活动连接时附带会话令牌。
func (service *Service) GetPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.GetPeerHostInfoRequest]) (*connect.Response[desklinkv1.GetPeerHostInfoResponse], error) {
	client, sessionToken, err := service.preparePeerHostInfoClient(ctx, request.Msg.GetDeviceId())

	if err != nil {
		return nil, err
	}

	if request.Msg.GetRequireActiveSession() {
		if err := service.verifyActiveSession(strings.TrimSpace(request.Msg.GetDeviceId())); err != nil {
			return nil, err
		}
	}

	callContext, cancel := context.WithTimeout(ctx, service.remoteTimeout)
	defer cancel()

	remoteRequest := connect.NewRequest(&desklinkv1.GetHostInfoRequest{})
	setSessionToken(remoteRequest, sessionToken)

	response, err := client.GetHostInfo(callContext, remoteRequest)

	if err != nil {
		return nil, mapPeerHostInfoError(ctx, err)
	}

	return connect.NewResponse(&desklinkv1.GetPeerHostInfoResponse{HostInfo: response.Msg.GetHostInfo()}), nil
}

// WatchPeerHostInfo 转发对端设备信息的快照与后续更新，调用方取消或对端流结束时返回。
func (service *Service) WatchPeerHostInfo(ctx context.Context, request *connect.Request[desklinkv1.WatchPeerHostInfoRequest], stream *connect.ServerStream[desklinkv1.WatchPeerHostInfoResponse]) error {
	client, sessionToken, err := service.preparePeerHostInfoClient(ctx, request.Msg.GetDeviceId())

	if err != nil {
		return err
	}

	remoteRequest := connect.NewRequest(&desklinkv1.WatchHostInfoRequest{})
	setSessionToken(remoteRequest, sessionToken)

	remoteStream, err := client.WatchHostInfo(ctx, remoteRequest)

	if err != nil {
		return mapPeerHostInfoError(ctx, err)
	}

	defer func() {
		_ = remoteStream.Close()
	}()

	for remoteStream.Receive() {
		if err := stream.Send(&desklinkv1.WatchPeerHostInfoResponse{HostInfo: remoteStream.Msg().GetHostInfo()}); err != nil {
			return err
		}
	}

	if err := remoteStream.Err(); err != nil && ctx.Err() == nil {
		return mapPeerHostInfoError(ctx, err)
	}

	return nil
}

// SwitchPeerDisplay 要求对端切换串流显示器，该设备没有活动连接时返回 FailedPrecondition。
func (service *Service) SwitchPeerDisplay(ctx context.Context, request *connect.Request[desklinkv1.SwitchPeerDisplayRequest]) (*connect.Response[desklinkv1.SwitchPeerDisplayResponse], error) {
	deviceID := strings.TrimSpace(request.Msg.GetDeviceId())
	displayID := strings.TrimSpace(request.Msg.GetDisplayId())

	if deviceID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("device_id 不能为空"))
	}

	if displayID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("display_id 不能为空"))
	}

	conn := service.getConnection(deviceID)

	if conn == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("该设备没有活动连接"))
	}

	// 被控端切换显示器会重启 Sunshine，超时取显示器切换上限。
	callContext, cancel := context.WithTimeout(ctx, service.displaySwitchTimeout)
	defer cancel()

	remoteRequest := connect.NewRequest(&desklinkv1.SwitchDisplayRequest{
		SessionId: conn.sessionID,
		DisplayId: displayID,
	})
	setSessionToken(remoteRequest, conn.sessionToken)

	if _, err := conn.client.SwitchDisplay(callContext, remoteRequest); err != nil {
		return nil, mapPeerHostInfoError(ctx, err)
	}

	return connect.NewResponse(&desklinkv1.SwitchPeerDisplayResponse{}), nil
}

// preparePeerHostInfoClient 校验设备 ID、确认对端在线并创建设备信息客户端，返回有活动连接时的会话令牌。
func (service *Service) preparePeerHostInfoClient(ctx context.Context, rawDeviceID string) (desklinkv1connect.HostInfoServiceClient, string, error) {
	deviceID := strings.TrimSpace(rawDeviceID)

	if deviceID == "" {
		return nil, "", connect.NewError(connect.CodeInvalidArgument, errors.New("device_id 不能为空"))
	}

	if service.getIsClosed() {
		return nil, "", connect.NewError(connect.CodeUnavailable, errors.New("连接服务已关闭"))
	}

	peer, err := service.getReachablePeer(ctx, deviceID)

	if err != nil {
		return nil, "", err
	}

	sessionToken := ""
	conn := service.getConnection(deviceID)

	if conn != nil {
		sessionToken = conn.sessionToken
	}

	return service.newHostInfoClient(peer.Address), sessionToken, nil
}

// verifyActiveSession 向被控端发送一次心跳核验会话仍然有效，被控端已结束会话时释放连接。
// 被控端结束会话后设备信息改报主屏，调用方据此判断显示器切换会把主动结束误当作切换。
func (service *Service) verifyActiveSession(deviceID string) error {
	conn := service.getConnection(deviceID)

	if conn == nil {
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("与该设备没有进行中的会话"))
	}

	_, err := service.sendHeartbeat(conn)

	if isSessionGoneError(err) {
		service.logger.Info("核验会话时被控端已结束会话，清理连接", "device_id", deviceID)

		if service.getConnection(deviceID) == conn {
			service.releaseConnection(context.Background(), conn, releaseByHeartbeat)
		}

		return connect.NewError(connect.CodeFailedPrecondition, errors.New("被控端已结束会话"))
	}

	if err != nil {
		return connect.NewError(connect.CodeUnavailable, fmt.Errorf("核验会话失败: %w", err))
	}

	return nil
}

// mapPeerHostInfoError 把对端调用失败转换为 connect 错误：对端经线路返回的错误保留原错误码，拨号失败、连接中断等客户端生成的错误按对端离线处理。
func mapPeerHostInfoError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return connect.NewError(connect.CodeCanceled, ctx.Err())
	}

	var remoteError *connect.Error

	if errors.As(err, &remoteError) && connect.IsWireError(err) {
		return connect.NewError(remoteError.Code(), fmt.Errorf("对端返回错误: %w", err))
	}

	return newConnectFailureError(connect.CodeUnavailable, desklinkv1.ConnectFailureReason_CONNECT_FAILURE_REASON_PEER_OFFLINE, "", err)
}
