// 文件发送的单元测试，覆盖预检拒绝、顺序上传、单文件失败、取消、占用与会话中断
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package transfer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// testWait 是等待异步结果的上限，只在测试失败时才会耗尽。
const testWait = 2 * time.Second

// testPollInterval 是轮询异步结果的间隔。
const testPollInterval = 5 * time.Millisecond

// fakeUpload 记录一个文件的上传过程。
type fakeUpload struct {
	client       *fakeClient
	ctx          context.Context
	header       *desklinkv1.UploadFileHeader
	chunkSizes   []int
	isCancelled  bool
	isClosed     bool
	receivedSize int
}

func (upload *fakeUpload) Send(request *desklinkv1.UploadFileRequest) error {
	if upload.client.sendGate != nil && upload.header == nil {
		select {
		case <-upload.client.sendGate:
		case <-upload.ctx.Done():
			return upload.ctx.Err()
		}
	}

	upload.client.mutex.Lock()
	defer upload.client.mutex.Unlock()

	if header := request.GetHeader(); header != nil {
		upload.header = header

		return nil
	}

	upload.chunkSizes = append(upload.chunkSizes, len(request.GetChunk()))
	upload.receivedSize += len(request.GetChunk())

	return nil
}

func (upload *fakeUpload) CloseAndReceive() (*desklinkv1.UploadFileResponse, error) {
	upload.client.mutex.Lock()
	defer upload.client.mutex.Unlock()

	upload.isClosed = true
	upload.isCancelled = upload.ctx.Err() != nil

	if upload.header == nil {
		return nil, upload.ctx.Err()
	}

	if closeErr, hasErr := upload.client.closeErrors[upload.header.GetFileInfo().GetRelativePath()]; hasErr {
		return nil, closeErr
	}

	return &desklinkv1.UploadFileResponse{SavedPath: "/saved/" + upload.header.GetFileInfo().GetRelativePath()}, nil
}

// fakeClient 是可编排的假本机服务客户端。
type fakeClient struct {
	mutex           sync.Mutex
	prepareErr      error
	prepareRequests []*desklinkv1.PrepareFileUploadRequest
	beforePrepare   func()
	closeErrors     map[string]error
	sendGate        chan struct{}
	uploads         []*fakeUpload
}

func (client *fakeClient) PrepareFileUpload(ctx context.Context, request *desklinkv1.PrepareFileUploadRequest) (*desklinkv1.PrepareFileUploadResponse, error) {
	client.mutex.Lock()
	client.prepareRequests = append(client.prepareRequests, request)
	beforePrepare := client.beforePrepare
	prepareErr := client.prepareErr
	client.mutex.Unlock()

	if beforePrepare != nil {
		beforePrepare()
	}

	if prepareErr != nil {
		return nil, prepareErr
	}

	return &desklinkv1.PrepareFileUploadResponse{TransferId: "transfer-1"}, nil
}

func (client *fakeClient) UploadFile(ctx context.Context) (UploadStream, error) {
	upload := &fakeUpload{client: client, ctx: ctx}

	client.mutex.Lock()
	client.uploads = append(client.uploads, upload)
	client.mutex.Unlock()

	return upload, nil
}

func (client *fakeClient) getUploads() []*fakeUpload {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	return append([]*fakeUpload(nil), client.uploads...)
}

func (client *fakeClient) getPrepareCount() int {
	client.mutex.Lock()
	defer client.mutex.Unlock()

	return len(client.prepareRequests)
}

// senderFixture 汇集一个 Sender 及其记录到的事件。
type senderFixture struct {
	sender   *Sender
	client   *fakeClient
	mutex    sync.Mutex
	now      time.Time
	started  []StartedEvent
	progress []ProgressEvent
	finished []FinishedEvent
	onEvent  func(event ProgressEvent)
}

func newSenderFixture(t *testing.T) *senderFixture {
	t.Helper()

	fix := &senderFixture{client: &fakeClient{closeErrors: map[string]error{}}, now: time.Unix(1000, 0)}

	fix.sender = NewSender(Options{
		Client: fix.client,
		Now: func() time.Time {
			fix.mutex.Lock()
			defer fix.mutex.Unlock()

			return fix.now
		},
		OnStarted: func(event StartedEvent) {
			fix.mutex.Lock()
			defer fix.mutex.Unlock()

			fix.started = append(fix.started, event)
		},
		OnProgress: func(event ProgressEvent) {
			fix.mutex.Lock()
			fix.progress = append(fix.progress, event)
			onEvent := fix.onEvent
			fix.mutex.Unlock()

			if onEvent != nil {
				onEvent(event)
			}
		},
		OnFinished: func(event FinishedEvent) {
			fix.mutex.Lock()
			defer fix.mutex.Unlock()

			fix.finished = append(fix.finished, event)
		},
	})

	return fix
}

func (fix *senderFixture) getProgress() []ProgressEvent {
	fix.mutex.Lock()
	defer fix.mutex.Unlock()

	return append([]ProgressEvent(nil), fix.progress...)
}

func (fix *senderFixture) getFinished() []FinishedEvent {
	fix.mutex.Lock()
	defer fix.mutex.Unlock()

	return append([]FinishedEvent(nil), fix.finished...)
}

// getFileStatuses 返回指定文件按顺序收到的状态。
func (fix *senderFixture) getFileStatuses(fileID string) []string {
	statuses := []string{}

	for _, event := range fix.getProgress() {
		if event.FileID == fileID {
			statuses = append(statuses, event.Status)
		}
	}

	return statuses
}

// createFiles 在临时目录创建文件并返回路径，内容长度由 sizes 指定。
func createFiles(t *testing.T, names []string, sizes []int) []string {
	t.Helper()

	root := t.TempDir()
	paths := []string{}

	for index, name := range names {
		path := filepath.Join(root, name)

		require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("x", sizes[index])), 0o644))

		paths = append(paths, path)
	}

	return paths
}

func TestSenderUploadsFilesSequentiallyInChunks(t *testing.T) {
	fix := newSenderFixture(t)
	chunkBytes := transferlimit.FileChunkBytes
	paths := createFiles(t, []string{"big.bin", "empty.txt"}, []int{2*chunkBytes + 10, 0})

	transferID, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	assert.Equal(t, "transfer-1", transferID)

	fix.sender.Wait()

	require.Len(t, fix.client.prepareRequests, 1)
	assert.Equal(t, "node-b", fix.client.prepareRequests[0].GetDeviceId())
	assert.Equal(t, uint32(2), fix.client.prepareRequests[0].GetFileCount())
	assert.Equal(t, uint64(2*chunkBytes+10), fix.client.prepareRequests[0].GetTotalBytes())

	uploads := fix.client.getUploads()

	require.Len(t, uploads, 2)
	assert.Equal(t, "node-b", uploads[0].header.GetDeviceId())
	assert.Equal(t, "big.bin", uploads[0].header.GetFileInfo().GetRelativePath())
	assert.Equal(t, "transfer-1", uploads[0].header.GetFileInfo().GetTransferId())
	assert.Equal(t, uint64(2*chunkBytes+10), uploads[0].header.GetFileInfo().GetSizeBytes())
	assert.Equal(t, []int{chunkBytes, chunkBytes, 10}, uploads[0].chunkSizes)
	assert.Equal(t, "empty.txt", uploads[1].header.GetFileInfo().GetRelativePath())
	assert.Empty(t, uploads[1].chunkSizes)

	require.Len(t, fix.started, 1)
	assert.Equal(t, "transfer-1", fix.started[0].TransferID)
	assert.Equal(t, []FileInfo{
		{FileID: "f1", Name: "big.bin", RelativePath: "big.bin", SizeBytes: int64(2*chunkBytes + 10)},
		{FileID: "f2", Name: "empty.txt", RelativePath: "empty.txt", SizeBytes: 0},
	}, fix.started[0].Files)
	assert.Equal(t, []string{StatusRunning, StatusDone}, fix.getFileStatuses("f1"), "时间不前进时中间进度被节流，只保留状态变化")
	assert.Equal(t, []string{StatusRunning, StatusDone}, fix.getFileStatuses("f2"))
	assert.Equal(t, []FinishedEvent{{TransferID: "transfer-1", Status: StatusDone, FileCount: 2}}, fix.getFinished())
}

func TestSenderEmitsThrottledProgressWithSpeed(t *testing.T) {
	fix := newSenderFixture(t)
	chunkBytes := transferlimit.FileChunkBytes
	paths := createFiles(t, []string{"big.bin"}, []int{4 * chunkBytes})

	fix.onEvent = func(event ProgressEvent) {
		fix.mutex.Lock()
		fix.now = fix.now.Add(time.Second)
		fix.mutex.Unlock()
	}

	_, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	fix.sender.Wait()

	var lastRunning ProgressEvent

	for _, event := range fix.getProgress() {
		if event.Status == StatusRunning && event.SentBytes > 0 {
			lastRunning = event
		}
	}

	assert.Equal(t, int64(4*chunkBytes), lastRunning.SizeBytes)
	assert.Greater(t, lastRunning.BytesPerSecond, int64(0))
	assert.GreaterOrEqual(t, lastRunning.RemainingSeconds, int64(0))
}

func TestSenderRejectsTooManyFilesBeforePrepare(t *testing.T) {
	fix := newSenderFixture(t)
	folder := filepath.Join(t.TempDir(), "many")

	require.NoError(t, os.MkdirAll(folder, 0o755))

	for index := 0; index < transferlimit.MaxFilesPerTransfer+1; index++ {
		require.NoError(t, os.WriteFile(filepath.Join(folder, "f"+strconv.Itoa(index)), []byte("x"), 0o644))
	}

	_, err := fix.sender.Start(context.Background(), "node-b", []string{folder})

	assert.ErrorIs(t, err, ErrTooManyFiles)
	assert.Equal(t, 0, fix.client.getPrepareCount())

	_, secondErr := fix.sender.Start(context.Background(), "node-b", nil)

	assert.ErrorIs(t, secondErr, ErrNoFiles, "校验失败后释放占用")
	assert.Equal(t, 0, fix.client.getPrepareCount())
}

func TestSenderRejectsBatchWhenPeerHasNoSpace(t *testing.T) {
	fix := newSenderFixture(t)
	paths := createFiles(t, []string{"a.txt", "b.txt"}, []int{3, 4})

	fix.client.prepareErr = connect.NewError(connect.CodeResourceExhausted, errors.New("disk full"))

	transferID, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	assert.Equal(t, "local-1", transferID)
	assert.Empty(t, fix.client.getUploads())
	assert.Equal(t, []FinishedEvent{{
		TransferID: "local-1",
		Status:     StatusRejected,
		Message:    "对方磁盘剩余空间不足，已取消发送",
		FileCount:  2,
	}}, fix.getFinished())
	require.Len(t, fix.started, 1)
	assert.Len(t, fix.started[0].Files, 2)

	_, nextErr := fix.sender.Start(context.Background(), "node-b", paths)

	assert.NoError(t, nextErr, "拒绝后可以再次发送")
}

func TestSenderReportsFailureWhenPrepareFails(t *testing.T) {
	fix := newSenderFixture(t)
	paths := createFiles(t, []string{"a.txt"}, []int{3})

	fix.client.prepareErr = connect.NewError(connect.CodeFailedPrecondition, errors.New("对方未设置接收目录"))

	_, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	assert.Equal(t, []FinishedEvent{{
		TransferID: "local-1",
		Status:     StatusFailed,
		Message:    "对方未设置接收目录",
		FileCount:  1,
	}}, fix.getFinished())
	assert.Empty(t, fix.client.getUploads())
}

func TestSenderContinuesAfterLocalReadFailure(t *testing.T) {
	fix := newSenderFixture(t)
	paths := createFiles(t, []string{"a.txt", "b.txt", "c.txt"}, []int{3, 4, 5})

	fix.client.beforePrepare = func() {
		require.NoError(t, os.Remove(paths[1]))
	}

	_, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	fix.sender.Wait()

	uploads := fix.client.getUploads()

	require.Len(t, uploads, 2)
	assert.Equal(t, "a.txt", uploads[0].header.GetFileInfo().GetRelativePath())
	assert.Equal(t, "c.txt", uploads[1].header.GetFileInfo().GetRelativePath())
	assert.Equal(t, []string{StatusFailed}, fix.getFileStatuses("f2"))
	assert.Equal(t, []string{StatusRunning, StatusDone}, fix.getFileStatuses("f3"))

	finished := fix.getFinished()

	require.Len(t, finished, 1)
	assert.Equal(t, StatusFailed, finished[0].Status)
	assert.Equal(t, 1, finished[0].FailedCount)
	assert.Equal(t, "1 个文件发送失败", finished[0].Message)
}

func TestSenderExcludesFailedFileBytesFromRemainingSeconds(t *testing.T) {
	fix := newSenderFixture(t)
	chunkBytes := transferlimit.FileChunkBytes
	paths := createFiles(t, []string{"a.bin", "b.bin"}, []int{chunkBytes, chunkBytes})

	fix.client.beforePrepare = func() {
		require.NoError(t, os.Remove(paths[0]))
	}
	fix.onEvent = func(event ProgressEvent) {
		fix.mutex.Lock()
		fix.now = fix.now.Add(time.Second)
		fix.mutex.Unlock()
	}

	_, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	fix.sender.Wait()

	assert.Equal(t, []string{StatusFailed}, fix.getFileStatuses("f1"))

	var doneEvent ProgressEvent

	for _, event := range fix.getProgress() {
		if event.FileID == "f2" && event.Status == StatusDone {
			doneEvent = event
		}
	}

	assert.Equal(t, int64(chunkBytes), doneEvent.SentBytes)
	assert.Equal(t, int64(0), doneEvent.RemainingSeconds, "失败文件未发送的字节不计入剩余，整批结束剩余时间为 0")
}

func TestSenderFailsFileWhenSizeChangesDuringUpload(t *testing.T) {
	fix := newSenderFixture(t)
	paths := createFiles(t, []string{"a.txt", "b.txt"}, []int{10, 4})

	fix.client.beforePrepare = func() {
		require.NoError(t, os.WriteFile(paths[0], []byte("xx"), 0o644))
	}

	_, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	fix.sender.Wait()

	uploads := fix.client.getUploads()

	require.Len(t, uploads, 2)
	assert.True(t, uploads[0].isCancelled, "文件被修改后取消该文件的流让对端删除未完成部分")

	progress := fix.getProgress()

	assert.Equal(t, "文件在发送过程中被修改", progress[1].Message)
	assert.Equal(t, []string{StatusRunning, StatusDone}, fix.getFileStatuses("f2"))
}

func TestSenderContinuesAfterPeerRejectsOneFile(t *testing.T) {
	fix := newSenderFixture(t)
	paths := createFiles(t, []string{"a.txt", "b.txt"}, []int{3, 4})

	fix.client.closeErrors["a.txt"] = connect.NewError(connect.CodeInvalidArgument, errors.New("实收字节不符"))

	_, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	fix.sender.Wait()

	assert.Len(t, fix.client.getUploads(), 2)
	assert.Equal(t, []string{StatusRunning, StatusFailed}, fix.getFileStatuses("f1"))
	assert.Equal(t, []string{StatusRunning, StatusDone}, fix.getFileStatuses("f2"))
	assert.Equal(t, StatusFailed, fix.getFinished()[0].Status)
}

func TestSenderAbortsRemainingFilesOnSessionErrors(t *testing.T) {
	testCases := []struct {
		name            string
		code            connect.Code
		expectedMessage string
	}{
		{name: "会话结束或未设置接收目录", code: connect.CodeFailedPrecondition, expectedMessage: "会话已结束或对方未设置接收目录，已中止发送"},
		{name: "传输标识失效", code: connect.CodeNotFound, expectedMessage: "传输已失效，已中止发送"},
		{name: "本机令牌失效", code: connect.CodeUnauthenticated, expectedMessage: "本机服务认证失效，已中止发送"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fix := newSenderFixture(t)
			paths := createFiles(t, []string{"a.txt", "b.txt", "c.txt"}, []int{3, 4, 5})

			fix.client.closeErrors["a.txt"] = connect.NewError(testCase.code, errors.New("peer error"))

			_, err := fix.sender.Start(context.Background(), "node-b", paths)

			require.NoError(t, err)
			fix.sender.Wait()

			assert.Len(t, fix.client.getUploads(), 1)
			assert.Equal(t, []string{StatusCancelled}, fix.getFileStatuses("f2"))
			assert.Equal(t, []string{StatusCancelled}, fix.getFileStatuses("f3"))
			assert.Equal(t, []FinishedEvent{{
				TransferID:  "transfer-1",
				Status:      StatusFailed,
				Message:     testCase.expectedMessage,
				FileCount:   3,
				FailedCount: 1,
			}}, fix.getFinished())
		})
	}
}

func TestSenderAbortsRemainingFilesWhenPeerDiskFull(t *testing.T) {
	fix := newSenderFixture(t)
	paths := createFiles(t, []string{"a.txt", "b.txt", "c.txt"}, []int{3, 4, 5})

	fix.client.closeErrors["a.txt"] = connect.NewError(connect.CodeResourceExhausted, errors.New("no space left on device"))

	_, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	fix.sender.Wait()

	assert.Len(t, fix.client.getUploads(), 1)
	assert.Equal(t, []string{StatusRunning, StatusFailed}, fix.getFileStatuses("f1"))
	assert.Equal(t, []string{StatusCancelled}, fix.getFileStatuses("f2"))
	assert.Equal(t, []string{StatusCancelled}, fix.getFileStatuses("f3"))
	assert.Equal(t, []FinishedEvent{{
		TransferID:  "transfer-1",
		Status:      StatusFailed,
		Message:     "对方磁盘剩余空间不足，已取消发送",
		FileCount:   3,
		FailedCount: 1,
	}}, fix.getFinished())
}

func TestSenderCancelStopsCurrentStreamAndMarksRemainingCancelled(t *testing.T) {
	fix := newSenderFixture(t)
	chunkBytes := transferlimit.FileChunkBytes
	paths := createFiles(t, []string{"a.bin", "b.txt", "c.txt"}, []int{3 * chunkBytes, 4, 5})

	fix.onEvent = func(event ProgressEvent) {
		if event.FileID == "f1" && event.Status == StatusRunning {
			fix.sender.Cancel("transfer-1")
		}
	}

	_, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	fix.sender.Wait()

	uploads := fix.client.getUploads()

	require.Len(t, uploads, 1, "取消后不再为排队文件建立上传流")
	assert.True(t, uploads[0].isCancelled, "当前文件的流被取消")
	assert.Equal(t, StatusCancelled, fix.getFileStatuses("f1")[len(fix.getFileStatuses("f1"))-1])
	assert.Equal(t, []string{StatusCancelled}, fix.getFileStatuses("f2"))
	assert.Equal(t, []string{StatusCancelled}, fix.getFileStatuses("f3"))
	assert.Equal(t, []FinishedEvent{{
		TransferID: "transfer-1",
		Status:     StatusCancelled,
		Message:    "已取消发送",
		FileCount:  3,
	}}, fix.getFinished())
}

func TestSenderRejectsSecondBatchWhileBusyAndCancelsBlockedUpload(t *testing.T) {
	fix := newSenderFixture(t)
	paths := createFiles(t, []string{"a.txt"}, []int{3})

	fix.client.sendGate = make(chan struct{})

	_, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return len(fix.client.getUploads()) == 1
	}, testWait, testPollInterval)

	_, busyErr := fix.sender.Start(context.Background(), "node-b", paths)

	assert.ErrorIs(t, busyErr, ErrTransferBusy)
	assert.Equal(t, "正在传输文件，请等待完成或取消后再发送", busyErr.Error())
	assert.Equal(t, 1, fix.client.getPrepareCount())

	fix.sender.Cancel("unknown-transfer")

	assert.Empty(t, fix.getFinished(), "取消未知批次不影响进行中的批次")

	fix.sender.Cancel("transfer-1")
	fix.sender.Wait()

	assert.Equal(t, StatusCancelled, fix.getFinished()[0].Status)
	assert.True(t, fix.client.getUploads()[0].isCancelled)

	fix.client.sendGate = nil

	_, nextErr := fix.sender.Start(context.Background(), "node-b", paths)

	assert.NoError(t, nextErr, "批次结束后可以再次发送")

	fix.sender.Wait()
}

func TestSenderInterruptUsesReasonAsFinishMessage(t *testing.T) {
	fix := newSenderFixture(t)
	paths := createFiles(t, []string{"a.txt", "b.txt"}, []int{3, 4})

	fix.client.sendGate = make(chan struct{})

	assert.False(t, fix.sender.Interrupt("无传输"))

	_, err := fix.sender.Start(context.Background(), "node-b", paths)

	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return len(fix.client.getUploads()) == 1
	}, testWait, testPollInterval)

	assert.True(t, fix.sender.Interrupt("会话已结束，传输中断"))
	fix.sender.Wait()

	assert.Equal(t, []FinishedEvent{{
		TransferID: "transfer-1",
		Status:     StatusCancelled,
		Message:    "会话已结束，传输中断",
		FileCount:  2,
	}}, fix.getFinished())
	assert.Equal(t, []string{StatusCancelled}, fix.getFileStatuses("f2"))
}

func TestSenderStopsWhenParentContextCancelled(t *testing.T) {
	fix := newSenderFixture(t)
	paths := createFiles(t, []string{"a.txt"}, []int{3})
	ctx, cancel := context.WithCancel(context.Background())

	fix.client.sendGate = make(chan struct{})

	_, err := fix.sender.Start(ctx, "node-b", paths)

	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return len(fix.client.getUploads()) == 1
	}, testWait, testPollInterval)

	cancel()
	fix.sender.Wait()

	assert.Equal(t, StatusCancelled, fix.getFinished()[0].Status)
}
