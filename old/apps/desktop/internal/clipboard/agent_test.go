// 剪贴板 Agent 的去抖、大小限制、回环抑制、会话与开关控制、断线重连及位图转换的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-09

package clipboard

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// testWait 是等待异步结果的上限，只在测试失败时才会耗尽。
const testWait = 2 * time.Second

// testPollInterval 是轮询异步结果的间隔。
const testPollInterval = 5 * time.Millisecond

// fakeAccess 是内存中的假剪贴板，每次写入或外部变化都会递增计数。
type fakeAccess struct {
	mutex      sync.Mutex
	count      int64
	text       string
	hasText    bool
	png        []byte
	hasPNG     bool
	readCalls  int
	writtenLog []string
	writeErr   error
}

func (fake *fakeAccess) GetChangeCount() int64 {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.count
}

func (fake *fakeAccess) ReadText() (string, bool, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.readCalls++

	return fake.text, fake.hasText, nil
}

func (fake *fakeAccess) ReadPNG() ([]byte, bool, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.readCalls++

	return fake.png, fake.hasPNG, nil
}

func (fake *fakeAccess) WriteText(text string) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if fake.writeErr != nil {
		return fake.writeErr
	}

	fake.count++
	fake.text = text
	fake.hasText = true
	fake.png = nil
	fake.hasPNG = false
	fake.writtenLog = append(fake.writtenLog, "text")

	return nil
}

func (fake *fakeAccess) WritePNG(content []byte) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if fake.writeErr != nil {
		return fake.writeErr
	}

	fake.count++
	fake.png = content
	fake.hasPNG = true
	fake.text = ""
	fake.hasText = false
	fake.writtenLog = append(fake.writtenLog, "png")

	return nil
}

// copyText 模拟用户在本机复制一段文本。
func (fake *fakeAccess) copyText(text string) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.count++
	fake.text = text
	fake.hasText = true
	fake.png = nil
	fake.hasPNG = false
}

// copyPNG 模拟用户在本机复制一张图片。
func (fake *fakeAccess) copyPNG(content []byte) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.count++
	fake.png = content
	fake.hasPNG = true
	fake.text = ""
	fake.hasText = false
}

func (fake *fakeAccess) getReadCalls() int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.readCalls
}

func (fake *fakeAccess) getWrittenLog() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]string(nil), fake.writtenLog...)
}

// fakeClock 是手动推进的假时钟，轮询间隔的等待阻塞到 ctx 取消，其余等待记录时长后立即返回。
type fakeClock struct {
	mutex  sync.Mutex
	now    time.Time
	delays []time.Duration
}

func (fake *fakeClock) Now() time.Time {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.now
}

func (fake *fakeClock) Sleep(ctx context.Context, delay time.Duration) bool {
	if delay == transferlimit.ClipboardPollInterval {
		<-ctx.Done()

		return false
	}

	fake.mutex.Lock()
	fake.delays = append(fake.delays, delay)
	fake.mutex.Unlock()

	time.Sleep(time.Millisecond)

	return ctx.Err() == nil
}

// advance 把假时钟向前推进 delta。
func (fake *fakeClock) advance(delta time.Duration) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.now = fake.now.Add(delta)
}

func (fake *fakeClock) getDelays() []time.Duration {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]time.Duration(nil), fake.delays...)
}

// fakeStream 是可由测试推送消息的假本地流。
type fakeStream struct {
	ctx       context.Context
	responses chan *desklinkv1.SyncClipboardResponse
	mutex     sync.Mutex
	sent      []*desklinkv1.SyncClipboardRequest
	sendErr   error
	isClosed  bool
	isOpened  bool
}

func newFakeStream(ctx context.Context) *fakeStream {
	return &fakeStream{ctx: ctx, responses: make(chan *desklinkv1.SyncClipboardResponse, 16)}
}

func (stream *fakeStream) Send(request *desklinkv1.SyncClipboardRequest) error {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	if request == nil {
		stream.isOpened = true

		return nil
	}

	if stream.sendErr != nil {
		return stream.sendErr
	}

	stream.sent = append(stream.sent, request)

	return nil
}

func (stream *fakeStream) Receive() (*desklinkv1.SyncClipboardResponse, error) {
	select {
	case response, isOpen := <-stream.responses:
		if !isOpen {
			return nil, io.EOF
		}

		return response, nil
	case <-stream.ctx.Done():
		return nil, stream.ctx.Err()
	}
}

func (stream *fakeStream) CloseRequest() error {
	return nil
}

func (stream *fakeStream) CloseResponse() error {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	stream.isClosed = true

	return nil
}

func (stream *fakeStream) getSent() []*desklinkv1.SyncClipboardRequest {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	return append([]*desklinkv1.SyncClipboardRequest(nil), stream.sent...)
}

// agentFixture 汇集一个 Agent 及其假依赖，Agent 已挂接假流并处于会话进行中。
type agentFixture struct {
	agent   *Agent
	access  *fakeAccess
	clock   *fakeClock
	stream  *fakeStream
	mutex   sync.Mutex
	states  []State
	synced  []SyncedEvent
	skipped []SkippedEvent
}

func newAgentFixture(t *testing.T) *agentFixture {
	t.Helper()

	fix := &agentFixture{
		access: &fakeAccess{},
		clock:  &fakeClock{now: time.Unix(1000, 0)},
		stream: newFakeStream(context.Background()),
	}

	fix.agent = NewAgent(Options{
		Access: fix.access,
		Clock:  fix.clock,
		OnState: func(state State) {
			fix.mutex.Lock()
			defer fix.mutex.Unlock()

			fix.states = append(fix.states, state)
		},
		OnSynced: func(event SyncedEvent) {
			fix.mutex.Lock()
			defer fix.mutex.Unlock()

			fix.synced = append(fix.synced, event)
		},
		OnSkipped: func(event SkippedEvent) {
			fix.mutex.Lock()
			defer fix.mutex.Unlock()

			fix.skipped = append(fix.skipped, event)
		},
	})

	fix.agent.stream = fix.stream
	fix.activateSession(true)

	return fix
}

// activateSession 模拟服务推送会话状态。
func (fix *agentFixture) activateSession(isActive bool) {
	fix.agent.handleResponse(&desklinkv1.SyncClipboardResponse{
		Payload: &desklinkv1.SyncClipboardResponse_SessionState{
			SessionState: &desklinkv1.ClipboardSessionState{IsSessionActive: isActive},
		},
	})
}

// receiveRemote 模拟服务推送对端剪贴板内容。
func (fix *agentFixture) receiveRemote(contentType desklinkv1.ClipboardContentType, content []byte) {
	fix.agent.handleResponse(&desklinkv1.SyncClipboardResponse{
		Payload: &desklinkv1.SyncClipboardResponse_Content{
			Content: &desklinkv1.ClipboardContent{ContentType: contentType, Content: content},
		},
	})
}

// settle 推进时钟越过去抖时间并轮询一次，使已稳定的变化被发送。
func (fix *agentFixture) settle() {
	fix.agent.poll()
	fix.clock.advance(transferlimit.ClipboardDebounce)
	fix.agent.poll()
}

func (fix *agentFixture) getSynced() []SyncedEvent {
	fix.mutex.Lock()
	defer fix.mutex.Unlock()

	return append([]SyncedEvent(nil), fix.synced...)
}

func (fix *agentFixture) getSkipped() []SkippedEvent {
	fix.mutex.Lock()
	defer fix.mutex.Unlock()

	return append([]SkippedEvent(nil), fix.skipped...)
}

func (fix *agentFixture) getStates() []State {
	fix.mutex.Lock()
	defer fix.mutex.Unlock()

	return append([]State(nil), fix.states...)
}

// buildTestPNG 生成一张纯色测试图片。
func buildTestPNG(t *testing.T, width int, height int) []byte {
	t.Helper()

	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))

	for row := 0; row < height; row++ {
		for column := 0; column < width; column++ {
			canvas.SetNRGBA(column, row, color.NRGBA{R: uint8(column), G: uint8(row), B: 7, A: 200})
		}
	}

	var buffer bytes.Buffer

	require.NoError(t, png.Encode(&buffer, canvas))

	return buffer.Bytes()
}

func TestPollDebouncesConsecutiveChanges(t *testing.T) {
	fix := newAgentFixture(t)

	fix.access.copyText("a")
	fix.agent.poll()
	fix.clock.advance(100 * time.Millisecond)
	fix.access.copyText("ab")
	fix.agent.poll()
	fix.clock.advance(100 * time.Millisecond)
	fix.access.copyText("abc")
	fix.agent.poll()
	fix.clock.advance(299 * time.Millisecond)
	fix.agent.poll()

	assert.Empty(t, fix.stream.getSent())

	fix.clock.advance(time.Millisecond)
	fix.agent.poll()

	sent := fix.stream.getSent()

	require.Len(t, sent, 1)
	assert.Equal(t, desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, sent[0].GetContentType())
	assert.Equal(t, "abc", string(sent[0].GetContent()))
	assert.Equal(t, []SyncedEvent{{Direction: DirectionOutgoing, ContentType: ContentTypeText, SizeBytes: 3}}, fix.getSynced())
}

func TestPollSendsAfterDebounceWithoutNewChange(t *testing.T) {
	fix := newAgentFixture(t)

	fix.access.copyText("hello")
	fix.settle()

	sent := fix.stream.getSent()

	require.Len(t, sent, 1)
	assert.Equal(t, "hello", string(sent[0].GetContent()))

	fix.clock.advance(time.Second)
	fix.agent.poll()

	assert.Len(t, fix.stream.getSent(), 1, "没有新变化时不重复发送")
}

func TestPollPrefersImageOverText(t *testing.T) {
	fix := newAgentFixture(t)
	pngContent := buildTestPNG(t, 4, 4)

	fix.access.copyPNG(pngContent)
	fix.access.mutex.Lock()
	fix.access.text = "alt"
	fix.access.hasText = true
	fix.access.mutex.Unlock()
	fix.settle()

	sent := fix.stream.getSent()

	require.Len(t, sent, 1)
	assert.Equal(t, desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG, sent[0].GetContentType())
	assert.Equal(t, pngContent, sent[0].GetContent())
	assert.Equal(t, ContentTypeImage, fix.getSynced()[0].ContentType)
}

func TestPollSkipsOversizeContent(t *testing.T) {
	testCases := []struct {
		name         string
		copy         func(fix *agentFixture)
		expectedType string
		expectedSize int
	}{
		{
			name: "文本超过 1 MiB",
			copy: func(fix *agentFixture) {
				fix.access.copyText(strings.Repeat("a", transferlimit.MaxClipboardTextBytes+1))
			},
			expectedType: ContentTypeText,
			expectedSize: transferlimit.MaxClipboardTextBytes + 1,
		},
		{
			name: "PNG 超过 16 MiB",
			copy: func(fix *agentFixture) {
				fix.access.copyPNG(make([]byte, transferlimit.MaxClipboardPNGBytes+1))
			},
			expectedType: ContentTypeImage,
			expectedSize: transferlimit.MaxClipboardPNGBytes + 1,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fix := newAgentFixture(t)

			testCase.copy(fix)
			fix.settle()

			assert.Empty(t, fix.stream.getSent())
			assert.Equal(t, []SkippedEvent{{
				ContentType: testCase.expectedType,
				SizeBytes:   testCase.expectedSize,
				Message:     "剪贴板内容过大，未同步",
			}}, fix.getSkipped())
		})
	}
}

func TestPollSendsContentAtExactLimit(t *testing.T) {
	fix := newAgentFixture(t)

	fix.access.copyText(strings.Repeat("a", transferlimit.MaxClipboardTextBytes))
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 1)
	assert.Empty(t, fix.getSkipped())
}

func TestPollIgnoresEmptyClipboard(t *testing.T) {
	fix := newAgentFixture(t)

	fix.access.copyText("")
	fix.settle()

	assert.Empty(t, fix.stream.getSent())
}

func TestPollDoesNotSendRemoteContentBack(t *testing.T) {
	fix := newAgentFixture(t)

	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("from-remote"))
	fix.settle()

	assert.Equal(t, []string{"text"}, fix.access.getWrittenLog())
	assert.Empty(t, fix.stream.getSent())
	assert.Equal(t, []SyncedEvent{{Direction: DirectionIncoming, ContentType: ContentTypeText, SizeBytes: 11}}, fix.getSynced())

	fix.access.copyText("from-remote")
	fix.settle()

	assert.Empty(t, fix.stream.getSent(), "本地复制与远端写入相同的内容时不回传")

	fix.access.copyText("local-new")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 1)
}

func TestPollResendsRecopiedContent(t *testing.T) {
	fix := newAgentFixture(t)

	fix.access.copyText("same")
	fix.settle()
	fix.access.copyText("same")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 2, "本端已发送的内容再次复制仍发送")

	fix.access.copyText("other")
	fix.settle()
	fix.access.copyText("same")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 4)
}

func TestPollResendsSameContentAfterSessionRestart(t *testing.T) {
	fix := newAgentFixture(t)

	fix.access.copyText("X")
	fix.settle()

	fix.activateSession(false)
	fix.activateSession(true)
	fix.access.copyText("X")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 2, "会话重启后再次复制同一内容仍发送")
}

func TestPollResendsSameContentInSameSession(t *testing.T) {
	fix := newAgentFixture(t)

	fix.access.copyText("X")
	fix.settle()
	fix.access.copyText("X")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 2)
}

func TestPollSendsRemoteWrittenContentAfterSessionRestart(t *testing.T) {
	fix := newAgentFixture(t)

	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("Y"))
	fix.activateSession(false)
	fix.activateSession(true)
	fix.access.copyText("Y")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 1, "会话状态变化后清除回环记录，复制对端写入过的内容直接发送")
}

func TestPollSuppressesRemoteLoopbackOnlyOnce(t *testing.T) {
	fix := newAgentFixture(t)

	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("Y"))
	fix.access.copyText("Y")
	fix.settle()

	assert.Empty(t, fix.stream.getSent(), "对端写入后立即读到相同内容时跳过")

	fix.access.copyText("Y")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 1, "回环记录只抑制一次")
}

func TestPollClearsRemoteLoopbackWhenDifferentContentRead(t *testing.T) {
	fix := newAgentFixture(t)

	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("Y"))
	fix.access.copyText("local")
	fix.settle()
	fix.access.copyText("Y")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 2, "读取到不同内容后回环记录已清除")
}

func TestPollClearsRemoteLoopbackWhenOversizeContentRead(t *testing.T) {
	fix := newAgentFixture(t)

	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("Y"))
	fix.access.copyText(strings.Repeat("a", transferlimit.MaxClipboardTextBytes+1))
	fix.settle()
	fix.access.copyText("Y")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 1, "读取到超限内容后回环记录已清除")
}

func TestPollClearsRemoteLoopbackWhenEmptyContentRead(t *testing.T) {
	fix := newAgentFixture(t)

	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("Y"))
	fix.access.copyText("")
	fix.settle()
	fix.access.copyText("Y")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 1, "读取到空内容后回环记录已清除")
}

func TestPollSendsRemoteWrittenContentAfterSwitchToggle(t *testing.T) {
	fix := newAgentFixture(t)

	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("Y"))
	fix.agent.SetEnabled(false)
	fix.agent.SetEnabled(true)
	fix.access.copyText("Y")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 1, "开关变化后清除回环记录")
}

func TestPollResendsSentContentAfterLocalStreamReconnect(t *testing.T) {
	fix := newAgentFixture(t)

	fix.access.copyText("X")
	fix.settle()

	fix.agent.releaseStream(fix.stream)

	reconnected := newFakeStream(context.Background())

	fix.agent.stream = reconnected
	fix.activateSession(true)
	fix.access.copyText("X")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 1)
	assert.Len(t, reconnected.getSent(), 1, "本地流重连后再次复制同一内容仍发送")
}

func TestPollClearsRemoteLoopbackWhenStreamReleased(t *testing.T) {
	fix := newAgentFixture(t)

	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("Y"))
	fix.agent.releaseStream(fix.stream)

	reconnected := newFakeStream(context.Background())

	fix.agent.stream = reconnected
	fix.activateSession(true)
	fix.access.copyText("Y")
	fix.settle()

	assert.Len(t, reconnected.getSent(), 1, "本地流断开后清除回环记录")
}

func TestPollAllowsSendingAfterRemoteContentReplacesSentContent(t *testing.T) {
	fix := newAgentFixture(t)

	fix.access.copyText("mine")
	fix.settle()
	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("theirs"))
	fix.access.copyText("mine")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 2, "对端内容覆盖后再次复制自己的旧内容仍需发送")
}

func TestPollSkipsReadingWithoutActiveSession(t *testing.T) {
	fix := newAgentFixture(t)

	fix.activateSession(false)
	fix.access.copyText("secret")
	fix.settle()

	assert.Equal(t, 0, fix.access.getReadCalls())
	assert.Empty(t, fix.stream.getSent())

	fix.activateSession(true)
	fix.settle()

	assert.Empty(t, fix.stream.getSent(), "会话开始前复制的内容不补发")
	assert.Equal(t, 0, fix.access.getReadCalls())
}

func TestDisabledAgentNeitherSendsNorWrites(t *testing.T) {
	fix := newAgentFixture(t)

	fix.agent.SetEnabled(false)
	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("remote"))
	fix.access.copyText("local")
	fix.settle()

	assert.Empty(t, fix.access.getWrittenLog())
	assert.Equal(t, 0, fix.access.getReadCalls())
	assert.Empty(t, fix.stream.getSent())

	fix.agent.SetEnabled(true)
	fix.settle()

	assert.Empty(t, fix.stream.getSent(), "关闭期间复制的内容开启后不补发")

	fix.access.copyText("after")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 1)
}

func TestWriteRemoteContentHandlesImagesAndInvalidInput(t *testing.T) {
	fix := newAgentFixture(t)
	pngContent := buildTestPNG(t, 2, 2)

	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG, pngContent)
	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_UNSPECIFIED, []byte("x"))
	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte(strings.Repeat("a", transferlimit.MaxClipboardTextBytes+1)))

	assert.Equal(t, []string{"png"}, fix.access.getWrittenLog())
	assert.Equal(t, []SyncedEvent{{Direction: DirectionIncoming, ContentType: ContentTypeImage, SizeBytes: len(pngContent)}}, fix.getSynced())
}

func TestWriteRemoteContentIgnoresWriteFailure(t *testing.T) {
	fix := newAgentFixture(t)

	fix.access.writeErr = errors.New("剪贴板被占用")
	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("remote"))

	assert.Empty(t, fix.getSynced())
}

func TestSendFailureAllowsResendingSameContent(t *testing.T) {
	fix := newAgentFixture(t)

	fix.stream.sendErr = errors.New("流已断开")
	fix.access.copyText("again")
	fix.settle()

	assert.Empty(t, fix.getSynced())

	fix.stream.sendErr = nil
	fix.access.copyText("again")
	fix.settle()

	assert.Len(t, fix.stream.getSent(), 1)
}

func TestSetEnabledAndSessionNotifyState(t *testing.T) {
	fix := newAgentFixture(t)

	assert.Equal(t, State{IsEnabled: true, IsSessionActive: true, IsSupported: true}, fix.agent.GetState())

	fix.agent.SetEnabled(false)
	fix.agent.SetEnabled(false)
	fix.activateSession(false)

	assert.Equal(t, []State{
		{IsEnabled: true, IsSessionActive: true, IsSupported: true},
		{IsEnabled: false, IsSessionActive: true, IsSupported: true},
		{IsEnabled: false, IsSessionActive: false, IsSupported: true},
	}, fix.getStates())
}

func TestRunReturnsUnsupportedWithoutAccess(t *testing.T) {
	agent := NewAgent(Options{})

	assert.False(t, agent.GetState().IsSupported)
	assert.ErrorIs(t, agent.Run(context.Background()), ErrUnsupported)
}

func TestRunReconnectsWithBackoffAfterStreamBreaks(t *testing.T) {
	access := &fakeAccess{}
	clock := &fakeClock{now: time.Unix(1000, 0)}
	activeStream := make(chan *fakeStream, 1)
	var openMutex sync.Mutex
	openCalls := 0

	agent := NewAgent(Options{
		Access: access,
		Clock:  clock,
		OpenStream: func(ctx context.Context) (LocalStream, error) {
			openMutex.Lock()
			openCalls++
			callCount := openCalls
			openMutex.Unlock()

			switch callCount {
			case 1:
				return nil, errors.New("服务未启动")
			case 2:
				broken := newFakeStream(ctx)

				close(broken.responses)

				return broken, nil
			default:
				stream := newFakeStream(ctx)

				stream.responses <- &desklinkv1.SyncClipboardResponse{
					Payload: &desklinkv1.SyncClipboardResponse_SessionState{
						SessionState: &desklinkv1.ClipboardSessionState{IsSessionActive: true},
					},
				}
				activeStream <- stream

				return stream, nil
			}
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- agent.Run(ctx)
	}()

	var stream *fakeStream

	select {
	case stream = <-activeStream:
	case <-time.After(testWait):
		t.Fatal("等待重连后的本地流超时")
	}

	require.Eventually(t, func() bool {
		return agent.GetState().IsSessionActive
	}, testWait, testPollInterval)
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second}, clock.getDelays())

	cancel()

	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(testWait):
		t.Fatal("等待 Run 退出超时")
	}

	assert.True(t, stream.isClosed)
	assert.True(t, stream.isOpened, "建流后先发送空消息发出请求头")
	assert.False(t, agent.GetState().IsSessionActive, "本地流断开后会话状态复位")
}

func TestRunResetsBackoffAfterReceivingMessage(t *testing.T) {
	access := &fakeAccess{}
	clock := &fakeClock{now: time.Unix(1000, 0)}
	var openMutex sync.Mutex
	openCalls := 0
	thirdOpened := make(chan struct{})

	agent := NewAgent(Options{
		Access: access,
		Clock:  clock,
		OpenStream: func(ctx context.Context) (LocalStream, error) {
			openMutex.Lock()
			openCalls++
			callCount := openCalls
			openMutex.Unlock()

			if callCount == 1 {
				return nil, errors.New("服务未启动")
			}

			stream := newFakeStream(ctx)

			if callCount == 2 {
				stream.responses <- &desklinkv1.SyncClipboardResponse{
					Payload: &desklinkv1.SyncClipboardResponse_SessionState{
						SessionState: &desklinkv1.ClipboardSessionState{IsSessionActive: true},
					},
				}

				close(stream.responses)
			}

			if callCount == 3 {
				close(thirdOpened)
			}

			return stream, nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- agent.Run(ctx)
	}()

	select {
	case <-thirdOpened:
	case <-time.After(testWait):
		t.Fatal("等待第三次建流超时")
	}

	cancel()
	require.NoError(t, <-done)

	assert.Equal(t, []time.Duration{time.Second, time.Second}, clock.getDelays()[:2])
}

func TestConvertPNGToDIBRoundTrip(t *testing.T) {
	original := buildTestPNG(t, 5, 3)

	dib, err := ConvertPNGToDIB(original)

	require.NoError(t, err)
	assert.Equal(t, uint32(40), binary.LittleEndian.Uint32(dib[0:4]))
	assert.Equal(t, uint16(32), binary.LittleEndian.Uint16(dib[14:16]))

	restored, err := ConvertDIBToPNG(dib)

	require.NoError(t, err)

	originalImage, err := png.Decode(bytes.NewReader(original))

	require.NoError(t, err)

	restoredImage, err := png.Decode(bytes.NewReader(restored))

	require.NoError(t, err)

	for row := 0; row < 3; row++ {
		for column := 0; column < 5; column++ {
			assert.Equal(t, color.NRGBAModel.Convert(originalImage.At(column, row)), color.NRGBAModel.Convert(restoredImage.At(column, row)))
		}
	}
}

func TestConvertDIBToPNGHandlesOpaque24BitAndTopDown(t *testing.T) {
	buildDIB := func(height int32) []byte {
		header := make([]byte, 40)

		binary.LittleEndian.PutUint32(header[0:4], 40)
		binary.LittleEndian.PutUint32(header[4:8], 1)
		binary.LittleEndian.PutUint32(header[8:12], uint32(height))
		binary.LittleEndian.PutUint16(header[12:14], 1)
		binary.LittleEndian.PutUint16(header[14:16], 24)

		rowTop := []byte{0, 0, 255, 0}
		rowBottom := []byte{255, 0, 0, 0}

		return append(append(header, rowTop...), rowBottom...)
	}

	testCases := []struct {
		name        string
		height      int32
		expectedTop color.NRGBA
	}{
		{name: "自下而上第一行在底部", height: 2, expectedTop: color.NRGBA{B: 255, A: 255}},
		{name: "自上而下第一行在顶部", height: -2, expectedTop: color.NRGBA{R: 255, A: 255}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			content, err := ConvertDIBToPNG(buildDIB(testCase.height))

			require.NoError(t, err)

			decoded, err := png.Decode(bytes.NewReader(content))

			require.NoError(t, err)
			assert.Equal(t, testCase.expectedTop, color.NRGBAModel.Convert(decoded.At(0, 0)))
		})
	}
}

func TestConvertDIBToPNGRejectsUnsupportedInput(t *testing.T) {
	_, shortErr := ConvertDIBToPNG([]byte{1, 2, 3})
	indexed := make([]byte, 44)

	binary.LittleEndian.PutUint32(indexed[0:4], 40)
	binary.LittleEndian.PutUint32(indexed[4:8], 1)
	binary.LittleEndian.PutUint32(indexed[8:12], 1)
	binary.LittleEndian.PutUint16(indexed[14:16], 8)

	_, indexedErr := ConvertDIBToPNG(indexed)
	_, invalidPNGErr := ConvertPNGToDIB([]byte("not png"))

	assert.Error(t, shortErr)
	assert.Error(t, indexedErr)
	assert.Error(t, invalidPNGErr)
}
