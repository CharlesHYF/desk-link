// FileService 的服务端实现，预检与接收控制端上传的文件
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package remoteapi

import (
	"context"
	"errors"
	"fmt"
	"io"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// fileService 实现 FileService 的上传方向，Download 沿用未实现的默认处理。
type fileService struct {
	desklinkv1connect.UnimplementedFileServiceHandler

	receiver FileReceiver
}

func (service *fileService) PrepareUpload(ctx context.Context, request *connect.Request[desklinkv1.PrepareUploadRequest]) (*connect.Response[desklinkv1.PrepareUploadResponse], error) {
	message := request.Msg

	if err := requireOwnSession(ctx, message.GetSessionId()); err != nil {
		return nil, err
	}

	transferID, err := service.receiver.PrepareUpload(ctx, message.GetSessionId(), message.GetFileCount(), message.GetTotalBytes())

	if err != nil {
		return nil, convertFileError(err)
	}

	return connect.NewResponse(&desklinkv1.PrepareUploadResponse{TransferId: transferID}), nil
}

// Upload 读取首条 file_info 后把其余分块交给接收器，一次调用只接收一个文件。
func (service *fileService) Upload(ctx context.Context, stream *connect.ClientStream[desklinkv1.UploadRequest]) (*connect.Response[desklinkv1.UploadResponse], error) {
	info, err := readUploadFileInfo(stream)

	if err != nil {
		return nil, err
	}

	activeSession := getCaller(ctx).Session

	if activeSession == nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("需要有效的会话令牌"))
	}

	savedPath, err := service.receiver.ReceiveFile(ctx, activeSession.ID, info, func() ([]byte, error) {
		return readUploadChunk(stream)
	})

	if err != nil {
		return nil, convertFileError(err)
	}

	return connect.NewResponse(&desklinkv1.UploadResponse{SavedPath: savedPath}), nil
}

// readUploadFileInfo 读取上传流的首条消息，必须是带 transfer_id 的 file_info。
func readUploadFileInfo(stream *connect.ClientStream[desklinkv1.UploadRequest]) (*desklinkv1.FileInfo, error) {
	if !stream.Receive() {
		if err := stream.Err(); err != nil {
			return nil, err
		}

		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("首条消息必须是 file_info"))
	}

	info := stream.Msg().GetFileInfo()

	if info == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("首条消息必须是 file_info"))
	}

	if info.GetTransferId() == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("transfer_id 不能为空"))
	}

	return info, nil
}

// readUploadChunk 读取上传流的下一个分块，流结束返回 io.EOF，收到非分块消息返回 InvalidArgument。
func readUploadChunk(stream *connect.ClientStream[desklinkv1.UploadRequest]) ([]byte, error) {
	if !stream.Receive() {
		if err := stream.Err(); err != nil {
			return nil, err
		}

		return nil, io.EOF
	}

	chunk, isChunk := stream.Msg().GetPayload().(*desklinkv1.UploadRequest_Chunk)

	if !isChunk {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("file_info 之后只能发送分块"))
	}

	return chunk.Chunk, nil
}

// convertFileError 把接收器的错误转换为约定的 Connect 错误码，已经是 Connect 错误的原样返回。
func convertFileError(err error) error {
	var connectErr *connect.Error

	switch {
	case errors.As(err, &connectErr):
		return connectErr
	case errors.Is(err, ErrUploadInvalid):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, ErrInsufficientSpace):
		return connect.NewError(connect.CodeResourceExhausted, err)
	case errors.Is(err, ErrReceiveDirectoryNotSet):
		return connect.NewError(connect.CodeFailedPrecondition, errors.New("被控端尚未设置文件接收目录"))
	case errors.Is(err, ErrTransferNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, context.Canceled):
		return connect.NewError(connect.CodeCanceled, err)
	case errors.Is(err, context.DeadlineExceeded):
		return connect.NewError(connect.CodeDeadlineExceeded, err)
	default:
		return connect.NewError(connect.CodeInternal, fmt.Errorf("接收文件失败: %w", err))
	}
}
