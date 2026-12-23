// FileService 服务端实现的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package remoteapi

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fileErrorCases 是接收器的错误与约定的 Connect 错误码。
var fileErrorCases = []struct {
	name     string
	err      error
	wantCode connect.Code
}{
	{name: "上传无效", err: fmt.Errorf("文件数量不对: %w", ErrUploadInvalid), wantCode: connect.CodeInvalidArgument},
	{name: "空间不足", err: fmt.Errorf("需要 10 字节: %w", ErrInsufficientSpace), wantCode: connect.CodeResourceExhausted},
	{name: "未设置接收目录", err: ErrReceiveDirectoryNotSet, wantCode: connect.CodeFailedPrecondition},
	{name: "传输不存在", err: fmt.Errorf("已过期: %w", ErrTransferNotFound), wantCode: connect.CodeNotFound},
	{name: "其他错误", err: errors.New("磁盘损坏"), wantCode: connect.CodeInternal},
}

// openUpload 以会话令牌打开上传流并发送首条消息，返回流。
func openUpload(t *testing.T, env *testEnv, token string) *connect.ClientStreamForClient[desklinkv1.UploadRequest, desklinkv1.UploadResponse] {
	t.Helper()

	stream := env.fileClient().Upload(context.Background())
	stream.RequestHeader().Set(SessionTokenHeader, token)

	return stream
}

func fileInfoMessage(transferID string, relativePath string, sizeBytes uint64) *desklinkv1.UploadRequest {
	return &desklinkv1.UploadRequest{Payload: &desklinkv1.UploadRequest_FileInfo{FileInfo: &desklinkv1.FileInfo{
		RelativePath: relativePath,
		SizeBytes:    sizeBytes,
		TransferId:   transferID,
	}}}
}

func chunkMessage(content string) *desklinkv1.UploadRequest {
	return &desklinkv1.UploadRequest{Payload: &desklinkv1.UploadRequest_Chunk{Chunk: []byte(content)}}
}

func TestPrepareUploadRejectsMismatchedSessionID(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)

	_, err := env.fileClient().PrepareUpload(context.Background(), withToken(&desklinkv1.PrepareUploadRequest{
		SessionId:  "other-session",
		FileCount:  1,
		TotalBytes: 10,
	}, token))

	requireCode(t, err, connect.CodePermissionDenied)
	assert.Empty(t, env.files.lastSessionID, "会话不符时不应调用接收器")
}

func TestPrepareUploadForwardsToReceiver(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)

	response, err := env.fileClient().PrepareUpload(context.Background(), withToken(&desklinkv1.PrepareUploadRequest{
		SessionId:  sessionID,
		FileCount:  3,
		TotalBytes: 4096,
	}, token))

	require.NoError(t, err)
	assert.Equal(t, "transfer-1", response.Msg.GetTransferId())
	assert.Equal(t, sessionID, env.files.lastSessionID)
	assert.Equal(t, uint32(3), env.files.lastFileCount)
	assert.Equal(t, uint64(4096), env.files.lastTotalBytes)
}

func TestPrepareUploadMapsReceiverErrors(t *testing.T) {
	for _, testCase := range fileErrorCases {
		t.Run(testCase.name, func(t *testing.T) {
			env := newTestEnv(t, true)
			sessionID, token := env.openSession(t)
			env.files.prepareErr = testCase.err

			_, err := env.fileClient().PrepareUpload(context.Background(), withToken(&desklinkv1.PrepareUploadRequest{
				SessionId: sessionID,
				FileCount: 1,
			}, token))

			requireCode(t, err, testCase.wantCode)
		})
	}
}

func TestPrepareUploadReportsFixedMessageWhenDirectoryNotSet(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)
	env.files.prepareErr = fmt.Errorf("内部细节: %w", ErrReceiveDirectoryNotSet)

	_, err := env.fileClient().PrepareUpload(context.Background(), withToken(&desklinkv1.PrepareUploadRequest{SessionId: sessionID, FileCount: 1}, token))

	requireCode(t, err, connect.CodeFailedPrecondition)
	assert.Contains(t, err.Error(), "被控端尚未设置文件接收目录")
	assert.NotContains(t, err.Error(), "内部细节")
}

func TestUploadReceivesFileAndReturnsSavedPath(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)
	stream := openUpload(t, env, token)

	require.NoError(t, stream.Send(fileInfoMessage("transfer-1", "photos/a.txt", 11)))
	require.NoError(t, stream.Send(chunkMessage("hello ")))
	require.NoError(t, stream.Send(chunkMessage("world")))

	response, err := stream.CloseAndReceive()

	require.NoError(t, err)
	assert.Equal(t, "/receive/a.txt", response.Msg.GetSavedPath())
	assert.Equal(t, "hello world", env.files.getReceivedContent())
	assert.Equal(t, sessionID, env.files.receiveSession)
	assert.Equal(t, "photos/a.txt", env.files.receivedInfo.GetRelativePath())
	assert.Equal(t, "transfer-1", env.files.receivedInfo.GetTransferId())
	assert.Equal(t, uint64(11), env.files.receivedInfo.GetSizeBytes())
}

func TestUploadAcceptsEmptyFileWithoutChunks(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openUpload(t, env, token)

	require.NoError(t, stream.Send(fileInfoMessage("transfer-1", "empty.txt", 0)))

	_, err := stream.CloseAndReceive()

	assert.NoError(t, err)
}

func TestUploadRejectsFirstMessageThatIsNotFileInfo(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openUpload(t, env, token)

	_ = stream.Send(chunkMessage("data"))
	_, err := stream.CloseAndReceive()

	requireCode(t, err, connect.CodeInvalidArgument)
	assert.Nil(t, env.files.receivedInfo)
}

func TestUploadRejectsEmptyTransferID(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openUpload(t, env, token)

	_ = stream.Send(fileInfoMessage("", "a.txt", 1))
	_, err := stream.CloseAndReceive()

	requireCode(t, err, connect.CodeInvalidArgument)
	assert.Nil(t, env.files.receivedInfo)
}

func TestUploadRejectsEmptyStream(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openUpload(t, env, token)

	_, err := stream.CloseAndReceive()

	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestUploadRejectsFileInfoAfterFirstMessage(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openUpload(t, env, token)

	require.NoError(t, stream.Send(fileInfoMessage("transfer-1", "a.txt", 4)))
	_ = stream.Send(fileInfoMessage("transfer-1", "b.txt", 4))
	_, err := stream.CloseAndReceive()

	requireCode(t, err, connect.CodeInvalidArgument)
}

func TestUploadMapsReceiverErrors(t *testing.T) {
	for _, testCase := range fileErrorCases {
		t.Run(testCase.name, func(t *testing.T) {
			env := newTestEnv(t, true)
			_, token := env.openSession(t)
			env.files.receiveErr = testCase.err
			stream := openUpload(t, env, token)

			_ = stream.Send(fileInfoMessage("transfer-1", "a.txt", 1))
			_, err := stream.CloseAndReceive()

			requireCode(t, err, testCase.wantCode)
		})
	}
}

func TestUploadRequiresToken(t *testing.T) {
	env := newTestEnv(t, true)
	stream := openUpload(t, env, "")

	_ = stream.Send(fileInfoMessage("transfer-1", "a.txt", 1))
	_, err := stream.CloseAndReceive()

	requireCode(t, err, connect.CodeUnauthenticated)
	assert.Nil(t, env.files.receivedInfo)
}

func TestFileServiceIsUnimplementedWithoutReceiver(t *testing.T) {
	env := newTestEnv(t, false)
	sessionID, token := env.openSession(t)

	_, err := env.fileClient().PrepareUpload(context.Background(), withToken(&desklinkv1.PrepareUploadRequest{SessionId: sessionID, FileCount: 1}, token))
	requireCode(t, err, connect.CodeUnimplemented)

	stream := openUpload(t, env, token)
	_ = stream.Send(fileInfoMessage("transfer-1", "a.txt", 1))
	_, err = stream.CloseAndReceive()
	requireCode(t, err, connect.CodeUnimplemented)
}

func TestDownloadStaysUnimplementedWithReceiver(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)

	request := connect.NewRequest(&desklinkv1.DownloadRequest{RelativePath: "a.txt"})
	request.Header().Set(SessionTokenHeader, token)
	stream, err := env.fileClient().Download(context.Background(), request)
	require.NoError(t, err)

	assert.False(t, stream.Receive())
	requireCode(t, stream.Err(), connect.CodeUnimplemented)
}

func TestConvertFileErrorKeepsConnectErrorsAndMapsContext(t *testing.T) {
	original := connect.NewError(connect.CodeInvalidArgument, errors.New("file_info 之后只能发送分块"))

	requireCode(t, convertFileError(fmt.Errorf("读取失败: %w", original)), connect.CodeInvalidArgument)
	requireCode(t, convertFileError(fmt.Errorf("接收已取消: %w", context.Canceled)), connect.CodeCanceled)
	requireCode(t, convertFileError(fmt.Errorf("超时: %w", context.DeadlineExceeded)), connect.CodeDeadlineExceeded)
}
