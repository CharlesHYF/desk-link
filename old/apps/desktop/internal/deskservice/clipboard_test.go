// DeskService 剪贴板开关、状态与同步事件的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package deskservice

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/clipboard"
	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// fakeClipboardAccess 是内存中的假系统剪贴板。
type fakeClipboardAccess struct {
	mutex   sync.Mutex
	count   int64
	text    string
	hasText bool
}

func (fake *fakeClipboardAccess) GetChangeCount() int64 {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.count
}

func (fake *fakeClipboardAccess) ReadText() (string, bool, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.text, fake.hasText, nil
}

func (fake *fakeClipboardAccess) ReadPNG() ([]byte, bool, error) {
	return nil, false, nil
}

func (fake *fakeClipboardAccess) WriteText(text string) error {
	fake.copyText(text)

	return nil
}

func (fake *fakeClipboardAccess) WritePNG(content []byte) error {
	return nil
}

// copyText 模拟用户在本机复制文本。
func (fake *fakeClipboardAccess) copyText(text string) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.count++
	fake.text = text
	fake.hasText = true
}

func (fake *fakeClipboardAccess) getText() string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return fake.text
}

// newClipboardFixture 创建带假剪贴板的 DeskService 并启动，等待 Agent 建立本地流。
func newClipboardFixture(t *testing.T) (*fixture, *fakeClipboardAccess, *fakeClipboardStream) {
	t.Helper()

	access := &fakeClipboardAccess{}
	fix := newFixtureWithOptions(t, func(options *Options) {
		options.ClipboardAccess = access
	})

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))
	require.Eventually(t, func() bool {
		fix.transfer.mutex.Lock()
		defer fix.transfer.mutex.Unlock()

		return len(fix.transfer.clipboardStreams) == 1
	}, testWait, testPollInterval)

	return fix, access, fix.transfer.clipboardStreams[0]
}

// pushSessionState 经本地流推送会话状态并等待 desk:clipboard-state 事件。
func pushSessionState(t *testing.T, fix *fixture, stream *fakeClipboardStream, isActive bool, expectedCount int) {
	t.Helper()

	stream.responses <- &desklinkv1.SyncClipboardResponse{
		Payload: &desklinkv1.SyncClipboardResponse_SessionState{
			SessionState: &desklinkv1.ClipboardSessionState{IsSessionActive: isActive},
		},
	}

	fix.emitter.waitForCount(t, EventClipboardState, expectedCount)
}

func TestClipboardStateWhenUnsupported(t *testing.T) {
	fix := newFixture(t)

	state, err := fix.service.GetClipboardState()

	require.NoError(t, err)
	assert.Equal(t, ClipboardStateResponse{}, state)
	assert.ErrorIs(t, fix.service.SetClipboardSyncEnabled(false), clipboard.ErrUnsupported)
}

func TestClipboardStateAndSwitchEmitEvents(t *testing.T) {
	fix, _, stream := newClipboardFixture(t)

	state, err := fix.service.GetClipboardState()

	require.NoError(t, err)
	assert.Equal(t, ClipboardStateResponse{IsEnabled: true, IsSessionActive: false, IsSupported: true}, state)

	pushSessionState(t, fix, stream, true, 1)

	require.NoError(t, fix.service.SetClipboardSyncEnabled(false))
	fix.emitter.waitForCount(t, EventClipboardState, 2)

	assert.Equal(t, []any{
		ClipboardStateEvent{IsEnabled: true, IsSessionActive: true, IsSupported: true},
		ClipboardStateEvent{IsEnabled: false, IsSessionActive: true, IsSupported: true},
	}, fix.emitter.getNamed(EventClipboardState))

	state, err = fix.service.GetClipboardState()

	require.NoError(t, err)
	assert.Equal(t, ClipboardStateResponse{IsEnabled: false, IsSessionActive: true, IsSupported: true}, state)
}

func TestClipboardSyncsLocalChangeAndEmitsOutgoingEvent(t *testing.T) {
	fix, access, stream := newClipboardFixture(t)

	pushSessionState(t, fix, stream, true, 1)
	access.copyText("hello")
	fix.emitter.waitForCount(t, EventClipboardSynced, 1)

	assert.Equal(t, []any{ClipboardSyncedEvent{Direction: "outgoing", ContentType: "text", SizeBytes: 5}}, fix.emitter.getNamed(EventClipboardSynced))

	sent := stream.getSent()

	require.Len(t, sent, 1)
	assert.Equal(t, "hello", string(sent[0].GetContent()))
}

func TestClipboardWritesRemoteContentAndEmitsIncomingEvent(t *testing.T) {
	fix, access, stream := newClipboardFixture(t)

	stream.responses <- &desklinkv1.SyncClipboardResponse{
		Payload: &desklinkv1.SyncClipboardResponse_Content{
			Content: &desklinkv1.ClipboardContent{
				ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT,
				Content:     []byte("from-peer"),
			},
		},
	}
	fix.emitter.waitForCount(t, EventClipboardSynced, 1)

	assert.Equal(t, "from-peer", access.getText())
	assert.Equal(t, []any{ClipboardSyncedEvent{Direction: "incoming", ContentType: "text", SizeBytes: 9}}, fix.emitter.getNamed(EventClipboardSynced))
}

func TestClipboardEmitsSkippedEventForOversizeContent(t *testing.T) {
	fix, access, stream := newClipboardFixture(t)

	pushSessionState(t, fix, stream, true, 1)
	access.copyText(strings.Repeat("a", transferlimit.MaxClipboardTextBytes+1))
	fix.emitter.waitForCount(t, EventClipboardSkipped, 1)

	assert.Equal(t, []any{ClipboardSkippedEvent{
		ContentType: "text",
		SizeBytes:   transferlimit.MaxClipboardTextBytes + 1,
		Message:     "剪贴板内容过大，未同步",
	}}, fix.emitter.getNamed(EventClipboardSkipped))
	assert.Empty(t, stream.getSent())
}
