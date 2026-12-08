// DeskService 文件发送、取消、选择对话框、拖放与会话结束中断的单元测试及传输假客户端
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package deskservice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/clipboard"
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/transfer"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// fakeUploadStream 记录一个文件的上传过程。
type fakeUploadStream struct {
	transfer *fakeTransfer
	ctx      context.Context
	header   *desklinkv1.UploadFileHeader
	received int
}

func (stream *fakeUploadStream) Send(request *desklinkv1.UploadFileRequest) error {
	if stream.transfer.uploadGate != nil && stream.header == nil {
		select {
		case <-stream.transfer.uploadGate:
		case <-stream.ctx.Done():
			return stream.ctx.Err()
		}
	}

	stream.transfer.mutex.Lock()
	defer stream.transfer.mutex.Unlock()

	if header := request.GetHeader(); header != nil {
		stream.header = header

		return nil
	}

	stream.received += len(request.GetChunk())

	return nil
}

func (stream *fakeUploadStream) CloseAndReceive() (*desklinkv1.UploadFileResponse, error) {
	if stream.header == nil {
		return nil, stream.ctx.Err()
	}

	return &desklinkv1.UploadFileResponse{SavedPath: "/saved/" + stream.header.GetFileInfo().GetRelativePath()}, nil
}

// fakeClipboardStream 是可由测试推送消息的假剪贴板本地流。
type fakeClipboardStream struct {
	ctx       context.Context
	responses chan *desklinkv1.SyncClipboardResponse
	mutex     sync.Mutex
	sent      []*desklinkv1.SyncClipboardRequest
}

func (stream *fakeClipboardStream) Send(request *desklinkv1.SyncClipboardRequest) error {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	if request == nil {
		return nil
	}

	stream.sent = append(stream.sent, request)

	return nil
}

func (stream *fakeClipboardStream) Receive() (*desklinkv1.SyncClipboardResponse, error) {
	select {
	case response := <-stream.responses:
		return response, nil
	case <-stream.ctx.Done():
		return nil, stream.ctx.Err()
	}
}

func (stream *fakeClipboardStream) CloseRequest() error {
	return nil
}

func (stream *fakeClipboardStream) CloseResponse() error {
	return nil
}

func (stream *fakeClipboardStream) getSent() []*desklinkv1.SyncClipboardRequest {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	return append([]*desklinkv1.SyncClipboardRequest(nil), stream.sent...)
}

// fakeTransfer 是可编排的假 LocalTransferService 客户端。
type fakeTransfer struct {
	mutex            sync.Mutex
	prepareFunc      func(callCount int) error
	prepareRequests  []*desklinkv1.PrepareFileUploadRequest
	uploads          []*fakeUploadStream
	uploadGate       chan struct{}
	receiveDirectory string
	getDirectoryErr  error
	setDirectoryErr  error
	savedDirectories []string
	clipboardStreams []*fakeClipboardStream
}

func (fake *fakeTransfer) SyncClipboard(ctx context.Context) (clipboard.LocalStream, error) {
	stream := &fakeClipboardStream{ctx: ctx, responses: make(chan *desklinkv1.SyncClipboardResponse, 16)}

	fake.mutex.Lock()
	fake.clipboardStreams = append(fake.clipboardStreams, stream)
	fake.mutex.Unlock()

	return stream, nil
}

func (fake *fakeTransfer) PrepareFileUpload(ctx context.Context, request *connect.Request[desklinkv1.PrepareFileUploadRequest]) (*connect.Response[desklinkv1.PrepareFileUploadResponse], error) {
	fake.mutex.Lock()
	fake.prepareRequests = append(fake.prepareRequests, request.Msg)
	callCount := len(fake.prepareRequests)
	prepareFunc := fake.prepareFunc
	fake.mutex.Unlock()

	if prepareFunc != nil {
		if err := prepareFunc(callCount); err != nil {
			return nil, err
		}
	}

	return connect.NewResponse(&desklinkv1.PrepareFileUploadResponse{TransferId: "transfer-1"}), nil
}

func (fake *fakeTransfer) UploadFile(ctx context.Context) transfer.UploadStream {
	stream := &fakeUploadStream{transfer: fake, ctx: ctx}

	fake.mutex.Lock()
	fake.uploads = append(fake.uploads, stream)
	fake.mutex.Unlock()

	return stream
}

func (fake *fakeTransfer) GetReceiveDirectory(ctx context.Context, request *connect.Request[desklinkv1.GetReceiveDirectoryRequest]) (*connect.Response[desklinkv1.GetReceiveDirectoryResponse], error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if fake.getDirectoryErr != nil {
		return nil, fake.getDirectoryErr
	}

	return connect.NewResponse(&desklinkv1.GetReceiveDirectoryResponse{Path: fake.receiveDirectory}), nil
}

func (fake *fakeTransfer) SetReceiveDirectory(ctx context.Context, request *connect.Request[desklinkv1.SetReceiveDirectoryRequest]) (*connect.Response[desklinkv1.SetReceiveDirectoryResponse], error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if fake.setDirectoryErr != nil {
		return nil, fake.setDirectoryErr
	}

	fake.receiveDirectory = request.Msg.GetPath()
	fake.savedDirectories = append(fake.savedDirectories, request.Msg.GetPath())

	return connect.NewResponse(&desklinkv1.SetReceiveDirectoryResponse{}), nil
}

func (fake *fakeTransfer) getPrepareRequests() []*desklinkv1.PrepareFileUploadRequest {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]*desklinkv1.PrepareFileUploadRequest(nil), fake.prepareRequests...)
}

func (fake *fakeTransfer) getUploadCount() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return len(fake.uploads)
}

func (fake *fakeTransfer) getSavedDirectories() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]string(nil), fake.savedDirectories...)
}

// fakeDialogs 是假的系统选择对话框，记录最近一次调用参数。
type fakeDialogs struct {
	mutex       sync.Mutex
	paths       []string
	directory   string
	err         error
	isDirectory bool
}

func (fake *fakeDialogs) PickSendPaths(isDirectory bool) ([]string, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.isDirectory = isDirectory

	return fake.paths, fake.err
}

func (fake *fakeDialogs) PickDirectory(title string) (string, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.directory, fake.err
}

// createTransferFiles 在临时目录创建指定内容的文件并返回路径。
func createTransferFiles(t *testing.T, contents map[string]string, order []string) []string {
	t.Helper()

	root := t.TempDir()
	paths := []string{}

	for _, name := range order {
		path := filepath.Join(root, name)

		require.NoError(t, os.WriteFile(path, []byte(contents[name]), 0o644))

		paths = append(paths, path)
	}

	return paths
}

// waitForTransferFinished 等待 desk:transfer-finished 事件并返回第一条载荷。
func (fix *fixture) waitForTransferFinished(t *testing.T) TransferFinishedEvent {
	t.Helper()

	fix.emitter.waitForCount(t, EventTransferFinished, 1)

	event, isEvent := fix.emitter.getNamed(EventTransferFinished)[0].(TransferFinishedEvent)

	require.True(t, isEvent)

	return event
}

func TestSendFilesForwardsToLocalServiceAndEmitsEvents(t *testing.T) {
	fix := newFixture(t)
	paths := createTransferFiles(t, map[string]string{"a.txt": "hello", "b.txt": "hi"}, []string{"a.txt", "b.txt"})

	transferID, err := fix.service.SendFiles(testDeviceID, paths)

	require.NoError(t, err)
	assert.Equal(t, "transfer-1", transferID)

	finished := fix.waitForTransferFinished(t)

	assert.Equal(t, TransferFinishedEvent{TransferID: "transfer-1", Status: "done", FileCount: 2}, finished)

	requests := fix.transfer.getPrepareRequests()

	require.Len(t, requests, 1)
	assert.Equal(t, testDeviceID, requests[0].GetDeviceId())
	assert.Equal(t, uint32(2), requests[0].GetFileCount())
	assert.Equal(t, uint64(7), requests[0].GetTotalBytes())
	assert.Equal(t, 2, fix.transfer.getUploadCount())

	assert.Equal(t, []any{
		TransferStartedEvent{
			TransferID: "transfer-1",
			DeviceID:   testDeviceID,
			Files: []TransferFileEvent{
				{FileID: "f1", Name: "a.txt", RelativePath: "a.txt", SizeBytes: 5},
				{FileID: "f2", Name: "b.txt", RelativePath: "b.txt", SizeBytes: 2},
			},
		},
	}, fix.emitter.getNamed(EventTransferStarted))

	progress := fix.emitter.getNamed(EventTransferProgress)

	require.NotEmpty(t, progress)

	lastEvent, isEvent := progress[len(progress)-1].(TransferProgressEvent)

	require.True(t, isEvent)
	assert.Equal(t, "transfer-1", lastEvent.TransferID)
	assert.Equal(t, "f2", lastEvent.FileID)
	assert.Equal(t, "done", lastEvent.Status)
	assert.Equal(t, int64(2), lastEvent.SentBytes)
	assert.Equal(t, int64(2), lastEvent.SizeBytes)
}

func TestSendFilesRetriesWhenTokenExpired(t *testing.T) {
	fix := newFixture(t)
	paths := createTransferFiles(t, map[string]string{"a.txt": "hello"}, []string{"a.txt"})

	fix.transfer.prepareFunc = func(callCount int) error {
		if callCount == 1 {
			return connect.NewError(connect.CodeUnauthenticated, errors.New("令牌失效"))
		}

		return nil
	}

	_, err := fix.service.SendFiles(testDeviceID, paths)

	require.NoError(t, err)
	assert.Equal(t, "done", fix.waitForTransferFinished(t).Status)
	assert.Len(t, fix.transfer.getPrepareRequests(), 2)
}

func TestSendFilesRejectsWhenPeerHasNoSpace(t *testing.T) {
	fix := newFixture(t)
	paths := createTransferFiles(t, map[string]string{"a.txt": "hello"}, []string{"a.txt"})

	fix.transfer.prepareFunc = func(callCount int) error {
		return connect.NewError(connect.CodeResourceExhausted, errors.New("no space"))
	}

	_, err := fix.service.SendFiles(testDeviceID, paths)

	require.NoError(t, err)
	assert.Equal(t, TransferFinishedEvent{
		TransferID: "local-1",
		Status:     "rejected",
		Message:    "对方磁盘剩余空间不足，已取消发送",
		FileCount:  1,
	}, fix.waitForTransferFinished(t))
	assert.Equal(t, 0, fix.transfer.getUploadCount())
}

func TestSendFilesReturnsUnavailableWithoutService(t *testing.T) {
	fix := newFixture(t)
	paths := createTransferFiles(t, map[string]string{"a.txt": "hello"}, []string{"a.txt"})

	fix.discoveryError = errors.New("发现文件不存在")

	_, err := fix.service.SendFiles(testDeviceID, paths)

	require.NoError(t, err)
	assert.Equal(t, TransferFinishedEvent{
		TransferID: "local-1",
		Status:     "failed",
		Message:    ErrServiceUnavailable.Error(),
		FileCount:  1,
	}, fix.waitForTransferFinished(t))
}

func TestSendFilesValidatesInput(t *testing.T) {
	fix := newFixture(t)
	emptyFolder := t.TempDir()

	_, emptyDeviceErr := fix.service.SendFiles("", []string{emptyFolder})
	_, noFilesErr := fix.service.SendFiles(testDeviceID, []string{emptyFolder})
	_, nilErr := fix.service.SendFiles(testDeviceID, nil)

	assert.Error(t, emptyDeviceErr)
	assert.ErrorIs(t, noFilesErr, transfer.ErrNoFiles)
	assert.ErrorIs(t, nilErr, transfer.ErrNoFiles)
	assert.Empty(t, fix.transfer.getPrepareRequests())
}

func TestSendFilesRejectsSecondBatchWhileBusy(t *testing.T) {
	fix := newFixture(t)
	paths := createTransferFiles(t, map[string]string{"a.txt": "hello"}, []string{"a.txt"})

	fix.transfer.uploadGate = make(chan struct{})

	_, err := fix.service.SendFiles(testDeviceID, paths)

	require.NoError(t, err)

	_, busyErr := fix.service.SendFiles(testDeviceID, paths)

	assert.ErrorIs(t, busyErr, transfer.ErrTransferBusy)

	require.NoError(t, fix.service.CancelTransfer("transfer-1"))
	assert.Equal(t, "cancelled", fix.waitForTransferFinished(t).Status)
}

func TestCancelTransferCancelsWholeBatch(t *testing.T) {
	fix := newFixture(t)
	paths := createTransferFiles(t, map[string]string{"a.txt": "hello", "b.txt": "hi"}, []string{"a.txt", "b.txt"})

	fix.transfer.uploadGate = make(chan struct{})

	transferID, err := fix.service.SendFiles(testDeviceID, paths)

	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return fix.transfer.getUploadCount() == 1
	}, testWait, testPollInterval)

	require.NoError(t, fix.service.CancelTransfer(transferID))
	require.NoError(t, fix.service.CancelTransfer("unknown"), "取消不存在的批次视为成功")

	assert.Equal(t, TransferFinishedEvent{
		TransferID: "transfer-1",
		Status:     "cancelled",
		Message:    "已取消发送",
		FileCount:  2,
	}, fix.waitForTransferFinished(t))
	assert.Equal(t, 1, fix.transfer.getUploadCount())
}

func TestPickFilesToSendReturnsSelection(t *testing.T) {
	fix := newFixture(t)

	fix.dialogs.paths = []string{"/a/b.txt", "/a/c.txt"}

	paths, err := fix.service.PickFilesToSend(false)

	require.NoError(t, err)
	assert.Equal(t, []string{"/a/b.txt", "/a/c.txt"}, paths)
	assert.False(t, fix.dialogs.isDirectory)

	_, err = fix.service.PickFilesToSend(true)

	require.NoError(t, err)
	assert.True(t, fix.dialogs.isDirectory)
}

func TestPickFilesToSendReturnsEmptySliceWhenCancelled(t *testing.T) {
	fix := newFixture(t)

	paths, err := fix.service.PickFilesToSend(false)

	require.NoError(t, err)
	assert.NotNil(t, paths)
	assert.Empty(t, paths)
}

func TestPickFilesToSendReturnsEmptySliceWhenWindowsDialogCancelled(t *testing.T) {
	fix := newFixture(t)

	fix.dialogs.err = fmt.Errorf("取消: %w", errors.New("cancelled by user"))

	paths, err := fix.service.PickFilesToSend(false)

	require.NoError(t, err)
	assert.NotNil(t, paths)
	assert.Empty(t, paths)
}

func TestPickFilesToSendReportsDialogErrors(t *testing.T) {
	fix := newFixture(t)

	fix.dialogs.err = errors.New("对话框崩溃")

	_, err := fix.service.PickFilesToSend(false)

	assert.ErrorContains(t, err, "对话框崩溃")

	noDialogs := newFixtureWithOptions(t, func(options *Options) {
		options.Dialogs = nil
	})

	_, noDialogsErr := noDialogs.service.PickFilesToSend(false)

	assert.ErrorIs(t, noDialogsErr, errNoDialogs)
}

func TestHandleFilesDroppedIgnoredWithoutActiveConnection(t *testing.T) {
	fix := newFixture(t)
	paths := createTransferFiles(t, map[string]string{"a.txt": "hello"}, []string{"a.txt"})

	fix.service.HandleFilesDropped(paths)

	assert.Empty(t, fix.transfer.getPrepareRequests())
	assert.Empty(t, fix.emitter.getNamed(EventTransferFinished))
}

func TestHandleFilesDroppedSendsToActiveDevice(t *testing.T) {
	fix := newFixture(t)
	paths := createTransferFiles(t, map[string]string{"a.txt": "hello"}, []string{"a.txt"})

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	fix.service.HandleFilesDropped(paths)

	assert.Equal(t, "done", fix.waitForTransferFinished(t).Status)

	requests := fix.transfer.getPrepareRequests()

	require.Len(t, requests, 1)
	assert.Equal(t, testDeviceID, requests[0].GetDeviceId())
}

func TestHandleFilesDroppedReportsRejectedWhenNoFiles(t *testing.T) {
	fix := newFixture(t)

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	fix.service.HandleFilesDropped([]string{t.TempDir()})

	assert.Equal(t, TransferFinishedEvent{Status: "rejected", Message: "没有可发送的文件"}, fix.waitForTransferFinished(t))
}

func TestSessionEndedInterruptsTransfer(t *testing.T) {
	fix := newFixture(t)
	paths := createTransferFiles(t, map[string]string{"a.txt": "hello", "b.txt": "hi"}, []string{"a.txt", "b.txt"})

	fix.transfer.uploadGate = make(chan struct{})

	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)

	_, err := fix.service.SendFiles(testDeviceID, paths)

	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return fix.transfer.getUploadCount() == 1
	}, testWait, testPollInterval)

	fix.waitForHandle(t, 0).exit(nil)
	fix.emitter.waitForCount(t, EventSessionEnded, 1)

	assert.Equal(t, TransferFinishedEvent{
		TransferID: "transfer-1",
		Status:     "cancelled",
		Message:    "会话已结束，传输中断",
		FileCount:  2,
	}, fix.waitForTransferFinished(t))
}
