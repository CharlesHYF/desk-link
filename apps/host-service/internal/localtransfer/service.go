// 本地接口 LocalTransferService 的服务端实现，转发剪贴板同步与文件上传并读写接收目录
// 创建日期：2026-12-08
// 修改日期：2026-12-08

// Package localtransfer 实现桌面端调用的剪贴板同步与文件传输本地接口。
package localtransfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connection"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/filerecv"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// ErrInvalidOptions 表示创建本地传输服务时依赖缺失。
var ErrInvalidOptions = errors.New("本地传输服务配置无效")

// SessionSource 提供设备的活动会话与对端文件客户端，由 *connection.Service 实现。
type SessionSource interface {
	GetActiveSession(deviceID string) (connection.ActiveSession, bool)
	NewFileClient(peer netip.Addr) desklinkv1connect.FileServiceClient
}

// ClipboardHub 把桌面端的剪贴板流挂到转发中枢，由 *clipboardsync.Hub 实现。
type ClipboardHub interface {
	ServeLocal(ctx context.Context, receive func() (*desklinkv1.SyncClipboardRequest, error), send func(*desklinkv1.SyncClipboardResponse) error) error
}

// DirectoryStore 读写本机文件接收目录，由 *filerecv.DirectoryStore 实现。
type DirectoryStore interface {
	Get() (string, error)
	Set(path string) error
}

// Options 是本地传输服务的依赖，Directory 为 nil 时接收目录的读写返回 FailedPrecondition。
type Options struct {
	Sessions  SessionSource
	Clipboard ClipboardHub
	Directory DirectoryStore
}

// Service 实现 desklinkv1connect.LocalTransferServiceHandler。
type Service struct {
	sessions  SessionSource
	clipboard ClipboardHub
	directory DirectoryStore
}

var _ desklinkv1connect.LocalTransferServiceHandler = (*Service)(nil)

// NewHandler 创建 LocalTransferService 的路由，单条消息读取上限取剪贴板接口的上限。
func NewHandler(options Options, handlerOptions ...connect.HandlerOption) (string, http.Handler, error) {
	if options.Sessions == nil || options.Clipboard == nil {
		return "", nil, fmt.Errorf("依赖 Sessions 与 Clipboard 不能为空: %w", ErrInvalidOptions)
	}

	service := &Service{
		sessions:  options.Sessions,
		clipboard: options.Clipboard,
		directory: options.Directory,
	}
	allOptions := append([]connect.HandlerOption{connect.WithReadMaxBytes(transferlimit.ClipboardReadMaxBytes)}, handlerOptions...)
	path, handler := desklinkv1connect.NewLocalTransferServiceHandler(service, allOptions...)

	return path, handler, nil
}

// SyncClipboard 把桌面端挂到转发中枢，阻塞到流结束、ctx 取消或被新的桌面端替换。
func (service *Service) SyncClipboard(ctx context.Context, stream *connect.BidiStream[desklinkv1.SyncClipboardRequest, desklinkv1.SyncClipboardResponse]) error {
	err := service.clipboard.ServeLocal(ctx, stream.Receive, stream.Send)

	if err == nil || errors.Is(err, context.Canceled) {
		return nil
	}

	var connectErr *connect.Error

	if errors.As(err, &connectErr) {
		return connectErr
	}

	return connect.NewError(connect.CodeInternal, err)
}

// PrepareFileUpload 带会话令牌调用对端预检，对端会话结束转为 FailedPrecondition，其余错误码原样透传。
func (service *Service) PrepareFileUpload(ctx context.Context, request *connect.Request[desklinkv1.PrepareFileUploadRequest]) (*connect.Response[desklinkv1.PrepareFileUploadResponse], error) {
	session, err := service.getSession(request.Msg.GetDeviceId())

	if err != nil {
		return nil, err
	}

	remoteRequest := connect.NewRequest(&desklinkv1.PrepareUploadRequest{
		SessionId:  session.SessionID,
		FileCount:  request.Msg.GetFileCount(),
		TotalBytes: request.Msg.GetTotalBytes(),
	})
	remoteRequest.Header().Set(remoteapi.SessionTokenHeader, session.SessionToken)

	response, err := service.sessions.NewFileClient(session.PeerAddress).PrepareUpload(ctx, remoteRequest)

	if err != nil {
		return nil, convertRemoteError(err)
	}

	return connect.NewResponse(&desklinkv1.PrepareFileUploadResponse{TransferId: response.Msg.GetTransferId()}), nil
}

// UploadFile 读取首条 header 后向对端打开 Upload 流，逐块转发文件内容，本地出错或取消时取消对端流。
func (service *Service) UploadFile(ctx context.Context, stream *connect.ClientStream[desklinkv1.UploadFileRequest]) (*connect.Response[desklinkv1.UploadFileResponse], error) {
	header, err := readUploadHeader(stream)

	if err != nil {
		return nil, err
	}

	session, err := service.getSession(header.GetDeviceId())

	if err != nil {
		return nil, err
	}

	uploadCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	upstream := service.sessions.NewFileClient(session.PeerAddress).Upload(uploadCtx)
	upstream.RequestHeader().Set(remoteapi.SessionTokenHeader, session.SessionToken)

	err = upstream.Send(&desklinkv1.UploadRequest{
		Payload: &desklinkv1.UploadRequest_FileInfo{FileInfo: header.GetFileInfo()},
	})

	if err == nil {
		err = forwardUploadChunks(ctx, stream, upstream)
	}

	if err != nil && !errors.Is(err, io.EOF) {
		cancel()

		return nil, err
	}

	response, closeErr := upstream.CloseAndReceive()

	if closeErr != nil {
		return nil, convertRemoteError(closeErr)
	}

	return connect.NewResponse(&desklinkv1.UploadFileResponse{SavedPath: response.Msg.GetSavedPath()}), nil
}

// GetReceiveDirectory 读取本机接收目录，未设置时 path 为空。
func (service *Service) GetReceiveDirectory(_ context.Context, _ *connect.Request[desklinkv1.GetReceiveDirectoryRequest]) (*connect.Response[desklinkv1.GetReceiveDirectoryResponse], error) {
	if service.directory == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("本机没有配置接收目录存储"))
	}

	path, err := service.directory.Get()

	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("读取接收目录失败: %w", err))
	}

	return connect.NewResponse(&desklinkv1.GetReceiveDirectoryResponse{Path: path}), nil
}

// SetReceiveDirectory 保存本机接收目录，路径为空、不是绝对路径或不允许由服务写入返回 InvalidArgument。
func (service *Service) SetReceiveDirectory(_ context.Context, request *connect.Request[desklinkv1.SetReceiveDirectoryRequest]) (*connect.Response[desklinkv1.SetReceiveDirectoryResponse], error) {
	if service.directory == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("本机没有配置接收目录存储"))
	}

	path := request.Msg.GetPath()

	if path == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("接收目录不能为空"))
	}

	if err := service.directory.Set(path); err != nil {
		if errors.Is(err, filerecv.ErrDirectoryNotAbsolute) || errors.Is(err, filerecv.ErrDirectoryNotAllowed) {
			return nil, connect.NewError(connect.CodeInvalidArgument, err)
		}

		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("保存接收目录失败: %w", err))
	}

	return connect.NewResponse(&desklinkv1.SetReceiveDirectoryResponse{}), nil
}

// getSession 返回设备的活动会话，没有时返回 FailedPrecondition。
func (service *Service) getSession(deviceID string) (connection.ActiveSession, error) {
	if deviceID == "" {
		return connection.ActiveSession{}, connect.NewError(connect.CodeInvalidArgument, errors.New("device_id 不能为空"))
	}

	session, isFound := service.sessions.GetActiveSession(deviceID)

	if !isFound {
		return connection.ActiveSession{}, connect.NewError(connect.CodeFailedPrecondition, errors.New("没有与该设备的会话"))
	}

	return session, nil
}

// readUploadHeader 读取上传流的首条消息，必须是带 device_id 与 file_info 的 header。
func readUploadHeader(stream *connect.ClientStream[desklinkv1.UploadFileRequest]) (*desklinkv1.UploadFileHeader, error) {
	if !stream.Receive() {
		if err := stream.Err(); err != nil {
			return nil, err
		}

		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("首条消息必须是 header"))
	}

	header := stream.Msg().GetHeader()

	if header == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("首条消息必须是 header"))
	}

	if header.GetDeviceId() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("device_id 不能为空"))
	}

	if header.GetFileInfo() == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("file_info 不能为空"))
	}

	return header, nil
}

// forwardUploadChunks 逐块把本地流的分块转发给对端，本地流结束返回 nil，对端提前关闭返回 io.EOF。
func forwardUploadChunks(ctx context.Context, stream *connect.ClientStream[desklinkv1.UploadFileRequest], upstream *connect.ClientStreamForClient[desklinkv1.UploadRequest, desklinkv1.UploadResponse]) error {
	for stream.Receive() {
		if err := ctx.Err(); err != nil {
			return err
		}

		chunk, isChunk := stream.Msg().GetPayload().(*desklinkv1.UploadFileRequest_Chunk)

		if !isChunk {
			return connect.NewError(connect.CodeInvalidArgument, errors.New("header 之后只能发送分块"))
		}

		if len(chunk.Chunk) > transferlimit.FileReadMaxBytes {
			return connect.NewError(connect.CodeInvalidArgument, errors.New("文件分块超过大小上限"))
		}

		err := upstream.Send(&desklinkv1.UploadRequest{
			Payload: &desklinkv1.UploadRequest_Chunk{Chunk: chunk.Chunk},
		})

		if err != nil {
			return err
		}
	}

	if err := stream.Err(); err != nil {
		return err
	}

	return ctx.Err()
}

// convertRemoteError 把对端的 Unauthenticated 与 PermissionDenied 转为 FailedPrecondition，其余 connect 错误码不变，非 connect 错误按 Unavailable 处理。
func convertRemoteError(err error) error {
	var remoteError *connect.Error

	if errors.As(err, &remoteError) {
		if remoteError.Code() == connect.CodeUnauthenticated || remoteError.Code() == connect.CodePermissionDenied {
			return connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("与对端的会话已结束或令牌失效: %w", remoteError))
		}

		return remoteError
	}

	return connect.NewError(connect.CodeUnavailable, fmt.Errorf("访问对端失败: %w", err))
}
