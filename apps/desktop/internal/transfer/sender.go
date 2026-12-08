// 发送一批文件：预检、逐个上传、取消与错误分类，并回调开始、进度与结束事件
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// ErrTransferBusy 表示已有一批文件正在传输，消息直接显示给用户。
var ErrTransferBusy = errors.New("正在传输文件，请等待完成或取消后再发送")

// 传输与单个文件的状态取值，直接作为界面事件载荷。
const (
	StatusRunning   = "running"
	StatusDone      = "done"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
	StatusRejected  = "rejected"
)

// 界面展示的结果文案。
const (
	messageRejectedNoSpace   = "对方磁盘剩余空间不足，已取消发送"
	messageUserCancelled     = "已取消发送"
	messageSkippedByAbort    = "已中止发送"
	messageFileChanged       = "文件在发送过程中被修改"
	messageAbortPrecondition = "会话已结束或对方未设置接收目录，已中止发送"
	messageAbortNotFound     = "传输已失效，已中止发送"
	messageAbortUnauthorized = "本机服务认证失效，已中止发送"
)

// UploadStream 是 UploadFile 客户端流，真实实现由 deskservice 适配 connect.ClientStreamForClient。
type UploadStream interface {
	Send(request *desklinkv1.UploadFileRequest) error
	CloseAndReceive() (*desklinkv1.UploadFileResponse, error)
}

// Client 是 Sender 依赖的本机服务接口。
type Client interface {
	PrepareFileUpload(ctx context.Context, request *desklinkv1.PrepareFileUploadRequest) (*desklinkv1.PrepareFileUploadResponse, error)
	UploadFile(ctx context.Context) (UploadStream, error)
}

// FileInfo 描述批次中的一个文件，fileId 在同一批内唯一。
type FileInfo struct {
	FileID       string
	Name         string
	RelativePath string
	SizeBytes    int64
}

// StartedEvent 在批次通过预检后回调，列出全部文件。
type StartedEvent struct {
	TransferID string
	DeviceID   string
	Files      []FileInfo
}

// ProgressEvent 回调单个文件的进度与状态，RemainingSeconds 为 -1 表示无法估算。
type ProgressEvent struct {
	TransferID       string
	FileID           string
	SentBytes        int64
	SizeBytes        int64
	BytesPerSecond   int64
	RemainingSeconds int64
	Status           string
	Message          string
}

// FinishedEvent 在整批结束时回调。
type FinishedEvent struct {
	TransferID  string
	Status      string
	Message     string
	FileCount   int
	FailedCount int
}

// Options 是 Sender 的依赖与回调，Now 为空时使用系统时间。
type Options struct {
	Client     Client
	Now        func() time.Time
	Logger     *slog.Logger
	OnStarted  func(event StartedEvent)
	OnProgress func(event ProgressEvent)
	OnFinished func(event FinishedEvent)
}

// Sender 同一时刻只发送一批文件。
type Sender struct {
	client     Client
	now        func() time.Time
	logger     *slog.Logger
	onStarted  func(event StartedEvent)
	onProgress func(event ProgressEvent)
	onFinished func(event FinishedEvent)

	mutex        sync.Mutex
	isBusy       bool
	current      *batch
	localCounter int
	tasks        sync.WaitGroup
}

// batch 是一批进行中的文件。
type batch struct {
	transferID string
	deviceID   string
	entries    []FileEntry
	ctx        context.Context
	cancel     context.CancelFunc

	mutex  sync.Mutex
	reason string
}

// fileResult 是单个文件的上传结果，isAborted 为 true 表示剩余文件不再发送。
type fileResult struct {
	status    string
	message   string
	isAborted bool
}

// NewSender 创建 Sender。
func NewSender(options Options) *Sender {
	if options.Now == nil {
		options.Now = time.Now
	}

	if options.Logger == nil {
		options.Logger = slog.Default()
	}

	return &Sender{
		client:     options.Client,
		now:        options.Now,
		logger:     options.Logger,
		onStarted:  options.OnStarted,
		onProgress: options.OnProgress,
		onFinished: options.OnFinished,
	}
}

// Start 扫描路径并向对端预检，通过后在后台逐个上传并返回 transferID。
// 路径无文件、文件过多或已有批次进行中时返回错误；预检被拒绝时用本地编号回调开始与结束事件，不返回错误。
func (sender *Sender) Start(ctx context.Context, deviceID string, paths []string) (string, error) {
	sender.mutex.Lock()

	if sender.isBusy {
		sender.mutex.Unlock()

		return "", ErrTransferBusy
	}

	sender.isBusy = true
	sender.mutex.Unlock()

	entries, err := Scan(paths)

	if err != nil {
		sender.releaseBusy()

		return "", err
	}

	var totalBytes int64

	for _, entry := range entries {
		totalBytes += entry.SizeBytes
	}

	response, err := sender.client.PrepareFileUpload(ctx, &desklinkv1.PrepareFileUploadRequest{
		DeviceId:   deviceID,
		FileCount:  uint32(len(entries)),
		TotalBytes: uint64(totalBytes),
	})

	if err != nil {
		return sender.reportPrepareFailure(deviceID, entries, err), nil
	}

	batchCtx, cancel := context.WithCancel(ctx)
	current := &batch{
		transferID: response.GetTransferId(),
		deviceID:   deviceID,
		entries:    entries,
		ctx:        batchCtx,
		cancel:     cancel,
	}

	sender.mutex.Lock()
	sender.current = current
	sender.tasks.Add(1)
	sender.mutex.Unlock()

	go func() {
		defer sender.tasks.Done()
		defer sender.releaseBusy()
		defer cancel()
		defer func() {
			if recovered := recover(); recovered != nil {
				sender.logger.Error("文件发送协程异常退出", "panic", recovered)
			}
		}()

		sender.runBatch(current)
	}()

	return current.transferID, nil
}

// Cancel 取消 transferID 对应的整批文件，transferID 不是当前批次时不做任何事。
func (sender *Sender) Cancel(transferID string) {
	sender.mutex.Lock()
	current := sender.current
	sender.mutex.Unlock()

	if current == nil || current.transferID != transferID {
		return
	}

	current.interrupt(messageUserCancelled)
}

// Interrupt 以 reason 为结束文案中断当前批次，返回是否存在进行中的批次。
func (sender *Sender) Interrupt(reason string) bool {
	sender.mutex.Lock()
	current := sender.current
	sender.mutex.Unlock()

	if current == nil {
		return false
	}

	current.interrupt(reason)

	return true
}

// Wait 等待进行中的批次结束。
func (sender *Sender) Wait() {
	sender.tasks.Wait()
}

// interrupt 记录首个中断原因并取消批次。
func (current *batch) interrupt(reason string) {
	current.mutex.Lock()

	if current.reason == "" {
		current.reason = reason
	}

	current.mutex.Unlock()
	current.cancel()
}

// getReason 获取中断原因，没有记录原因时（如应用退出取消上下文）使用取消文案。
func (current *batch) getReason() string {
	current.mutex.Lock()
	defer current.mutex.Unlock()

	if current.reason == "" {
		return messageUserCancelled
	}

	return current.reason
}

// releaseBusy 释放批次占用。
func (sender *Sender) releaseBusy() {
	sender.mutex.Lock()
	sender.isBusy = false
	sender.current = nil
	sender.mutex.Unlock()
}

// buildFileInfos 为清单中的文件分配批内唯一的 fileId。
func buildFileInfos(entries []FileEntry) []FileInfo {
	files := []FileInfo{}

	for index, entry := range entries {
		files = append(files, FileInfo{
			FileID:       "f" + strconv.Itoa(index+1),
			Name:         entry.Name,
			RelativePath: entry.RelativePath,
			SizeBytes:    entry.SizeBytes,
		})
	}

	return files
}

// reportPrepareFailure 把预检失败转换为开始与结束事件，返回本地编号，同时释放批次占用。
func (sender *Sender) reportPrepareFailure(deviceID string, entries []FileEntry, err error) string {
	status := StatusFailed
	message := describeError(err)

	if connect.CodeOf(err) == connect.CodeResourceExhausted {
		status = StatusRejected
		message = messageRejectedNoSpace
	}

	sender.mutex.Lock()
	sender.localCounter++
	transferID := "local-" + strconv.Itoa(sender.localCounter)
	sender.mutex.Unlock()

	if sender.onStarted != nil {
		sender.onStarted(StartedEvent{TransferID: transferID, DeviceID: deviceID, Files: buildFileInfos(entries)})
	}

	if sender.onFinished != nil {
		sender.onFinished(FinishedEvent{TransferID: transferID, Status: status, Message: message, FileCount: len(entries)})
	}

	sender.releaseBusy()

	return transferID
}

// runBatch 顺序上传批次中的文件并在结束时回调结果。
func (sender *Sender) runBatch(current *batch) {
	files := buildFileInfos(current.entries)

	if sender.onStarted != nil {
		sender.onStarted(StartedEvent{TransferID: current.transferID, DeviceID: current.deviceID, Files: files})
	}

	var totalBytes int64

	for _, entry := range current.entries {
		totalBytes += entry.SizeBytes
	}

	reporter := &progressReporter{
		sender:     sender,
		transferID: current.transferID,
		totalBytes: totalBytes,
		meter:      NewSpeedMeter(SpeedWindow),
		throttle:   NewProgressThrottle(ProgressInterval),
	}

	reporter.meter.Record(sender.now(), 0)

	doneCount := 0
	failedCount := 0
	cancelledCount := 0
	abortMessage := ""

	for index, entry := range current.entries {
		file := files[index]

		if abortMessage != "" || current.ctx.Err() != nil {
			cancelMessage := messageSkippedByAbort

			if abortMessage == "" {
				cancelMessage = current.getReason()
			}

			reporter.report(file, 0, StatusCancelled, cancelMessage, true)

			cancelledCount++

			continue
		}

		result := sender.uploadFile(current, reporter, file, entry)

		switch result.status {
		case StatusDone:
			doneCount++
		case StatusCancelled:
			cancelledCount++
		default:
			failedCount++
		}

		if result.isAborted {
			abortMessage = result.message
		}
	}

	if sender.onFinished == nil {
		return
	}

	finished := FinishedEvent{TransferID: current.transferID, FileCount: len(current.entries), FailedCount: failedCount}

	switch {
	case abortMessage != "":
		finished.Status = StatusFailed
		finished.Message = abortMessage
	case cancelledCount > 0:
		finished.Status = StatusCancelled
		finished.Message = current.getReason()
	case failedCount > 0:
		finished.Status = StatusFailed
		finished.Message = fmt.Sprintf("%d 个文件发送失败", failedCount)
	default:
		finished.Status = StatusDone
	}

	sender.onFinished(finished)
}

// uploadFile 上传一个文件：发送 header 后按分块大小顺序发送内容。
func (sender *Sender) uploadFile(current *batch, reporter *progressReporter, file FileInfo, entry FileEntry) fileResult {
	source, err := os.Open(entry.AbsolutePath)

	if err != nil {
		reporter.report(file, 0, StatusFailed, "读取文件失败: "+describeError(err), true)

		return fileResult{status: StatusFailed}
	}

	defer func() { _ = source.Close() }()

	fileCtx, cancelFile := context.WithCancel(current.ctx)
	defer cancelFile()

	stream, err := sender.client.UploadFile(fileCtx)

	if err != nil {
		return sender.finishWithError(current, reporter, file, 0, err)
	}

	header := &desklinkv1.UploadFileRequest{
		Payload: &desklinkv1.UploadFileRequest_Header{
			Header: &desklinkv1.UploadFileHeader{
				DeviceId: current.deviceID,
				FileInfo: &desklinkv1.FileInfo{
					RelativePath: entry.RelativePath,
					SizeBytes:    uint64(entry.SizeBytes),
					TransferId:   current.transferID,
				},
			},
		},
	}

	if sendErr := stream.Send(header); sendErr != nil {
		return sender.finishWithStreamError(current, reporter, file, 0, stream, sendErr)
	}

	reporter.report(file, 0, StatusRunning, "", true)

	reader := io.LimitReader(source, entry.SizeBytes)
	buffer := make([]byte, transferlimit.FileChunkBytes)

	var sentBytes int64

	for {
		if current.ctx.Err() != nil {
			cancelFile()
			_, _ = stream.CloseAndReceive()
			reporter.report(file, sentBytes, StatusCancelled, current.getReason(), true)

			return fileResult{status: StatusCancelled}
		}

		readCount, readErr := reader.Read(buffer)

		if readCount > 0 {
			chunk := &desklinkv1.UploadFileRequest{Payload: &desklinkv1.UploadFileRequest_Chunk{Chunk: buffer[:readCount]}}

			if sendErr := stream.Send(chunk); sendErr != nil {
				return sender.finishWithStreamError(current, reporter, file, sentBytes, stream, sendErr)
			}

			sentBytes += int64(readCount)

			reporter.report(file, sentBytes, StatusRunning, "", false)
		}

		if errors.Is(readErr, io.EOF) {
			break
		}

		if readErr != nil {
			cancelFile()
			_, _ = stream.CloseAndReceive()
			reporter.report(file, sentBytes, StatusFailed, "读取文件失败: "+describeError(readErr), true)

			return fileResult{status: StatusFailed}
		}
	}

	if sentBytes != entry.SizeBytes {
		cancelFile()
		_, _ = stream.CloseAndReceive()
		reporter.report(file, sentBytes, StatusFailed, messageFileChanged, true)

		return fileResult{status: StatusFailed}
	}

	if _, closeErr := stream.CloseAndReceive(); closeErr != nil {
		return sender.finishWithError(current, reporter, file, sentBytes, closeErr)
	}

	reporter.report(file, sentBytes, StatusDone, "", true)

	return fileResult{status: StatusDone}
}

// finishWithStreamError 在 Send 失败后取回流的真实错误并按错误分类收尾。
func (sender *Sender) finishWithStreamError(current *batch, reporter *progressReporter, file FileInfo, sentBytes int64, stream UploadStream, sendErr error) fileResult {
	_, closeErr := stream.CloseAndReceive()

	if closeErr != nil {
		sendErr = closeErr
	}

	return sender.finishWithError(current, reporter, file, sentBytes, sendErr)
}

// finishWithError 按错误分类回调文件状态：批次已取消记为取消，会话或传输失效与对方磁盘不足中止剩余文件，其余记为该文件失败。
func (sender *Sender) finishWithError(current *batch, reporter *progressReporter, file FileInfo, sentBytes int64, err error) fileResult {
	if current.ctx.Err() != nil {
		reporter.report(file, sentBytes, StatusCancelled, current.getReason(), true)

		return fileResult{status: StatusCancelled}
	}

	abortMessage := ""

	switch connect.CodeOf(err) {
	case connect.CodeFailedPrecondition:
		abortMessage = messageAbortPrecondition
	case connect.CodeNotFound:
		abortMessage = messageAbortNotFound
	case connect.CodeUnauthenticated:
		abortMessage = messageAbortUnauthorized
	case connect.CodeResourceExhausted:
		abortMessage = messageRejectedNoSpace
	}

	if abortMessage != "" {
		reporter.report(file, sentBytes, StatusFailed, abortMessage, true)

		return fileResult{status: StatusFailed, message: abortMessage, isAborted: true}
	}

	reporter.report(file, sentBytes, StatusFailed, "发送失败: "+describeError(err), true)

	return fileResult{status: StatusFailed}
}

// describeError 提取错误的可读文案，连接错误只取服务端消息。
func describeError(err error) string {
	var connectErr *connect.Error

	if errors.As(err, &connectErr) {
		return connectErr.Message()
	}

	return err.Error()
}

// progressReporter 汇总整批已发送字节，计算速度与剩余时间并按节流规则回调进度，失败或取消文件未发送的字节不计入剩余。
type progressReporter struct {
	sender      *Sender
	transferID  string
	totalBytes  int64
	meter       *SpeedMeter
	throttle    *ProgressThrottle
	completed   int64
	abandoned   int64
	currentSent int64
}

// report 回调 file 的进度，sentBytes 是该文件已发送字节，isStatusChange 为 true 时不受节流限制。
func (reporter *progressReporter) report(file FileInfo, sentBytes int64, status string, message string, isStatusChange bool) {
	now := reporter.sender.now()

	reporter.currentSent = sentBytes

	if status == StatusDone {
		reporter.completed += file.SizeBytes
		reporter.currentSent = 0
	}

	if status == StatusFailed || status == StatusCancelled {
		reporter.completed += sentBytes
		reporter.abandoned += file.SizeBytes - sentBytes
		reporter.currentSent = 0
	}

	totalSent := reporter.completed + reporter.currentSent

	reporter.meter.Record(now, totalSent)

	if reporter.sender.onProgress == nil || !reporter.throttle.ShouldEmit(file.FileID, now, isStatusChange) {
		return
	}

	bytesPerSecond := reporter.meter.GetBytesPerSecond(now)

	reporter.sender.onProgress(ProgressEvent{
		TransferID:       reporter.transferID,
		FileID:           file.FileID,
		SentBytes:        sentBytes,
		SizeBytes:        file.SizeBytes,
		BytesPerSecond:   bytesPerSecond,
		RemainingSeconds: CalculateRemainingSeconds(reporter.totalBytes-reporter.abandoned-totalSent, bytesPerSecond),
		Status:           status,
		Message:          message,
	})
}
