// 轮询本机剪贴板变化并经本地流与 desk-link 服务双向同步，带去抖、回环抑制与断线重连
// 创建日期：2026-12-08
// 修改日期：2026-12-09

package clipboard

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"sync"
	"time"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"

	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
)

// 同步事件的方向与内容类型取值，直接作为界面事件载荷。
const (
	DirectionIncoming = "incoming"
	DirectionOutgoing = "outgoing"
	ContentTypeText   = "text"
	ContentTypeImage  = "image"
)

// SkippedMessage 是内容超过大小上限时显示给用户的文案。
const SkippedMessage = "剪贴板内容过大，未同步"

// 本地流断开后的重连等待，从初始值起每次翻倍直到上限。
const (
	reconnectInitialBackoff = time.Second
	reconnectMaxBackoff     = 10 * time.Second
)

// State 是界面展示的剪贴板同步状态。
type State struct {
	IsEnabled       bool
	IsSessionActive bool
	IsSupported     bool
}

// SyncedEvent 描述一次已完成的同步。
type SyncedEvent struct {
	Direction   string
	ContentType string
	SizeBytes   int
}

// SkippedEvent 描述一次因超过大小上限而未同步的内容。
type SkippedEvent struct {
	ContentType string
	SizeBytes   int
	Message     string
}

// LocalStream 是 SyncClipboard 双向流，真实实现为 connect.BidiStreamForClient。
type LocalStream interface {
	Send(request *desklinkv1.SyncClipboardRequest) error
	Receive() (*desklinkv1.SyncClipboardResponse, error)
	CloseRequest() error
	CloseResponse() error
}

// OpenStreamFunc 创建一条 SyncClipboard 本地流，流随 ctx 取消而结束。
type OpenStreamFunc func(ctx context.Context) (LocalStream, error)

// Clock 提供当前时间与可取消的等待，便于测试替换。
type Clock interface {
	Now() time.Time
	// Sleep 等待 delay 后返回 true，ctx 取消时提前返回 false。
	Sleep(ctx context.Context, delay time.Duration) bool
}

// Options 是 Agent 的依赖与回调，Access 为空表示当前系统不支持剪贴板。
type Options struct {
	Access     Access
	OpenStream OpenStreamFunc
	Clock      Clock
	Logger     *slog.Logger
	OnState    func(state State)
	OnSynced   func(event SyncedEvent)
	OnSkipped  func(event SkippedEvent)
}

// Agent 监测本机剪贴板并与本机服务同步，开关只保存在进程内存，默认开启。
type Agent struct {
	access     Access
	openStream OpenStreamFunc
	clock      Clock
	logger     *slog.Logger
	onState    func(state State)
	onSynced   func(event SyncedEvent)
	onSkipped  func(event SkippedEvent)

	mutex             sync.Mutex
	isEnabled         bool
	isSessionActive   bool
	stream            LocalStream
	lastCount         int64
	hasPending        bool
	pendingSince      time.Time
	hasRemoteWritten  bool
	remoteWrittenHash [sha256.Size]byte
}

// closableStream 包装本地流，请求端与响应端各只关闭一次，取消监听与正常退出可以并发关闭。
type closableStream struct {
	LocalStream
	closeRequestOnce  sync.Once
	closeResponseOnce sync.Once
	closeRequestErr   error
	closeResponseErr  error
}

// systemClock 是基于系统时间的 Clock。
type systemClock struct{}

// NewAgent 创建 Agent，未提供的时钟与日志使用默认实现。
func NewAgent(options Options) *Agent {
	if options.Clock == nil {
		options.Clock = systemClock{}
	}

	if options.Logger == nil {
		options.Logger = slog.Default()
	}

	agent := &Agent{
		access:     options.Access,
		openStream: options.OpenStream,
		clock:      options.Clock,
		logger:     options.Logger,
		onState:    options.OnState,
		onSynced:   options.OnSynced,
		onSkipped:  options.OnSkipped,
		isEnabled:  true,
	}

	if agent.access != nil {
		agent.lastCount = agent.access.GetChangeCount()
	}

	return agent
}

// CloseRequest 关闭请求端，重复与并发调用只执行一次，其余调用等待首次关闭完成并返回同一结果。
func (stream *closableStream) CloseRequest() error {
	stream.closeRequestOnce.Do(func() {
		stream.closeRequestErr = stream.LocalStream.CloseRequest()
	})

	return stream.closeRequestErr
}

// CloseResponse 关闭响应端，重复与并发调用只执行一次，其余调用等待首次关闭完成并返回同一结果。
func (stream *closableStream) CloseResponse() error {
	stream.closeResponseOnce.Do(func() {
		stream.closeResponseErr = stream.LocalStream.CloseResponse()
	})

	return stream.closeResponseErr
}

func (systemClock) Now() time.Time {
	return time.Now()
}

func (systemClock) Sleep(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// GetState 获取当前开关、会话与系统支持状态。
func (agent *Agent) GetState() State {
	agent.mutex.Lock()
	defer agent.mutex.Unlock()

	return agent.getStateLocked()
}

// SetEnabled 设置同步开关，状态变化时清除回环记录并回调 OnState，关闭期间的剪贴板变化不会在重新开启后补发。
func (agent *Agent) SetEnabled(isEnabled bool) {
	agent.mutex.Lock()

	if agent.isEnabled == isEnabled {
		agent.mutex.Unlock()

		return
	}

	agent.isEnabled = isEnabled
	agent.hasRemoteWritten = false
	state := agent.getStateLocked()
	agent.mutex.Unlock()

	agent.notifyState(state)
}

// Run 阻塞运行轮询与本地流重连，ctx 取消后退出；当前系统不支持剪贴板时直接返回 ErrUnsupported。
func (agent *Agent) Run(ctx context.Context) error {
	if agent.access == nil || agent.openStream == nil {
		return ErrUnsupported
	}

	var group sync.WaitGroup

	group.Add(1)

	go func() {
		defer group.Done()
		defer agent.recoverPanic("剪贴板本地流")

		agent.runConnection(ctx)
	}()

	defer group.Wait()
	defer agent.recoverPanic("剪贴板轮询")

	for {
		agent.poll()

		if !agent.clock.Sleep(ctx, transferlimit.ClipboardPollInterval) {
			return nil
		}
	}
}

// getStateLocked 组装状态，调用方必须持有 mutex。
func (agent *Agent) getStateLocked() State {
	return State{
		IsEnabled:       agent.isEnabled,
		IsSessionActive: agent.isSessionActive,
		IsSupported:     agent.access != nil,
	}
}

// notifyState 回调状态变化，调用方不得持有 mutex。
func (agent *Agent) notifyState(state State) {
	if agent.onState != nil {
		agent.onState(state)
	}
}

// recoverPanic 捕获协程 panic 并记录，避免拖垮整个进程。
func (agent *Agent) recoverPanic(name string) {
	if recovered := recover(); recovered != nil {
		agent.logger.Error("剪贴板协程异常退出", "task", name, "panic", recovered)
	}
}

// runConnection 循环建立本地流，断开后按退避重连，ctx 取消时退出。
func (agent *Agent) runConnection(ctx context.Context) {
	backoff := reconnectInitialBackoff

	for ctx.Err() == nil {
		isReceived := agent.serveStream(ctx)

		if ctx.Err() != nil {
			return
		}

		if isReceived {
			backoff = reconnectInitialBackoff
		}

		if !agent.clock.Sleep(ctx, backoff) {
			return
		}

		backoff = min(backoff*2, reconnectMaxBackoff)
	}
}

// serveStream 建立一条本地流并处理其消息直到断开，返回是否收到过消息。
// ctx 取消时主动关闭流两端，Receive 与发送阻塞在 HTTP/2 上时仅取消 ctx 不会返回。
func (agent *Agent) serveStream(ctx context.Context) bool {
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	openedStream, err := agent.openStream(streamCtx)

	if err != nil {
		agent.logger.Warn("建立剪贴板本地流失败", "error", err)

		return false
	}

	stream := &closableStream{LocalStream: openedStream}

	agent.mutex.Lock()
	agent.stream = stream
	agent.mutex.Unlock()

	defer agent.releaseStream(stream)

	stopWatching := context.AfterFunc(ctx, func() {
		closeStreamEnds(stream)
	})
	defer stopWatching()

	// 发送空消息让 ConnectRPC 立即发出请求头，否则服务端要等到首次发送内容后才推送会话状态。
	if err := stream.Send(nil); err != nil {
		agent.logger.Warn("打开剪贴板本地流失败", "error", err)

		return false
	}

	isReceived := false

	for {
		response, receiveErr := stream.Receive()

		if receiveErr != nil {
			if ctx.Err() == nil {
				agent.logger.Warn("剪贴板本地流中断", "error", receiveErr)
			}

			return isReceived
		}

		isReceived = true

		agent.handleResponse(response)
	}
}

// releaseStream 关闭本地流，仅当 Agent 仍持有该流时清除回环记录并把会话状态置为无会话，旧流不影响新流。
func (agent *Agent) releaseStream(stream LocalStream) {
	agent.mutex.Lock()

	isCurrent := agent.stream == stream

	if isCurrent {
		agent.stream = nil
		agent.hasRemoteWritten = false
	}

	agent.mutex.Unlock()

	closeStreamEnds(stream)

	if isCurrent {
		agent.setSessionActive(false)
	}
}

// closeStreamEnds 先关闭请求端再关闭响应端，不得在持有 mutex 时调用。
func closeStreamEnds(stream LocalStream) {
	_ = stream.CloseRequest()
	_ = stream.CloseResponse()
}

// handleResponse 处理服务推送的会话状态或对端剪贴板内容。
func (agent *Agent) handleResponse(response *desklinkv1.SyncClipboardResponse) {
	if state := response.GetSessionState(); state != nil {
		agent.setSessionActive(state.GetIsSessionActive())

		return
	}

	if content := response.GetContent(); content != nil {
		agent.writeRemoteContent(content.GetContentType(), content.GetContent())
	}
}

// setSessionActive 更新会话状态，变化时清除回环记录并回调 OnState。
func (agent *Agent) setSessionActive(isActive bool) {
	agent.mutex.Lock()

	if agent.isSessionActive == isActive {
		agent.mutex.Unlock()

		return
	}

	agent.isSessionActive = isActive
	agent.hasRemoteWritten = false
	state := agent.getStateLocked()
	agent.mutex.Unlock()

	agent.notifyState(state)
}

// writeRemoteContent 开关开启时把对端内容写入本地剪贴板，并记录回环哈希与写入后的变化计数。
func (agent *Agent) writeRemoteContent(contentType desklinkv1.ClipboardContentType, content []byte) {
	if transferlimit.ValidateClipboardSize(contentType, len(content)) != nil {
		agent.logger.Warn("丢弃无效的对端剪贴板内容", "type", contentType.String(), "size", len(content))

		return
	}

	agent.mutex.Lock()

	if !agent.isEnabled || agent.access == nil {
		agent.mutex.Unlock()

		return
	}

	var writeErr error
	eventType := ContentTypeText

	if contentType == desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG {
		eventType = ContentTypeImage
		writeErr = agent.access.WritePNG(content)
	} else {
		writeErr = agent.access.WriteText(string(content))
	}

	if writeErr != nil {
		agent.mutex.Unlock()
		agent.logger.Warn("写入本地剪贴板失败", "error", writeErr)

		return
	}

	agent.remoteWrittenHash = hashContent(contentType, content)
	agent.hasRemoteWritten = true
	agent.lastCount = agent.access.GetChangeCount()
	agent.hasPending = false
	agent.mutex.Unlock()

	if agent.onSynced != nil {
		agent.onSynced(SyncedEvent{Direction: DirectionIncoming, ContentType: eventType, SizeBytes: len(content)})
	}
}

// poll 检查一次剪贴板变化计数，变化稳定超过去抖时间后读取并发送一次。
func (agent *Agent) poll() {
	now := agent.clock.Now()

	agent.mutex.Lock()

	count := agent.access.GetChangeCount()

	if count != agent.lastCount {
		agent.lastCount = count
		agent.pendingSince = now
		agent.hasPending = true
	}

	if !agent.isEnabled || !agent.isSessionActive {
		agent.hasPending = false
		agent.mutex.Unlock()

		return
	}

	if !agent.hasPending || now.Sub(agent.pendingSince) < transferlimit.ClipboardDebounce {
		agent.mutex.Unlock()

		return
	}

	agent.hasPending = false
	request, skipped := agent.readCurrentLocked()
	stream := agent.stream
	agent.mutex.Unlock()

	if skipped != nil && agent.onSkipped != nil {
		agent.onSkipped(*skipped)
	}

	if request == nil || stream == nil {
		return
	}

	agent.sendRequest(stream, request)
}

// readCurrentLocked 优先读取图片再读取文本，返回待发送请求或超限提示，内容为空或命中回环记录时两者都为 nil。
// 每次读取结束都清除回环记录，超限、空内容与非文本内容同样清除。
func (agent *Agent) readCurrentLocked() (*desklinkv1.SyncClipboardRequest, *SkippedEvent) {
	defer func() {
		agent.hasRemoteWritten = false
	}()

	imageType := desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG
	textType := desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT

	pngContent, isImage, err := agent.access.ReadPNG()

	if err != nil {
		agent.logger.Warn("读取剪贴板图片失败", "error", err)
	}

	if err == nil && isImage {
		return agent.buildRequestLocked(imageType, ContentTypeImage, pngContent)
	}

	text, isText, err := agent.access.ReadText()

	if err != nil {
		agent.logger.Warn("读取剪贴板文本失败", "error", err)

		return nil, nil
	}

	if !isText || text == "" {
		return nil, nil
	}

	return agent.buildRequestLocked(textType, ContentTypeText, []byte(text))
}

// buildRequestLocked 校验大小后对比回环记录，命中时跳过，未命中时组装请求。
func (agent *Agent) buildRequestLocked(contentType desklinkv1.ClipboardContentType, eventType string, content []byte) (*desklinkv1.SyncClipboardRequest, *SkippedEvent) {
	if transferlimit.ValidateClipboardSize(contentType, len(content)) != nil {
		return nil, &SkippedEvent{ContentType: eventType, SizeBytes: len(content), Message: SkippedMessage}
	}

	contentHash := hashContent(contentType, content)

	if agent.hasRemoteWritten && agent.remoteWrittenHash == contentHash {
		return nil, nil
	}

	return &desklinkv1.SyncClipboardRequest{ContentType: contentType, Content: content}, nil
}

// sendRequest 经本地流发送内容，失败时只记录日志，不回调 synced。
func (agent *Agent) sendRequest(stream LocalStream, request *desklinkv1.SyncClipboardRequest) {
	if err := stream.Send(request); err != nil {
		agent.logger.Warn("发送剪贴板内容失败", "error", err)

		return
	}

	if agent.onSynced == nil {
		return
	}

	eventType := ContentTypeText

	if request.GetContentType() == desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG {
		eventType = ContentTypeImage
	}

	agent.onSynced(SyncedEvent{Direction: DirectionOutgoing, ContentType: eventType, SizeBytes: len(request.GetContent())})
}

// hashContent 计算内容类型与字节的哈希，用于识别刚由对端写入的内容。
func hashContent(contentType desklinkv1.ClipboardContentType, content []byte) [sha256.Size]byte {
	hasher := sha256.New()

	hasher.Write([]byte{byte(contentType)})
	hasher.Write(content)

	var contentHash [sha256.Size]byte

	copy(contentHash[:], hasher.Sum(nil))

	return contentHash
}
