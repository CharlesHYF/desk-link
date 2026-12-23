// ClipboardService 服务端实现的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package remoteapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// clipboardWaitTimeout 是等待剪贴板消息到达转发器的上限。
const clipboardWaitTimeout = 3 * time.Second

// openClipboardStream 以会话令牌打开剪贴板流。
func openClipboardStream(t *testing.T, env *testEnv, token string) *connect.BidiStreamForClient[desklinkv1.SyncRequest, desklinkv1.SyncResponse] {
	t.Helper()

	stream := env.clipboardClient().Sync(context.Background())
	stream.RequestHeader().Set(SessionTokenHeader, token)
	t.Cleanup(func() {
		_ = stream.CloseRequest()
	})

	return stream
}

func textMessage(content string) *desklinkv1.SyncRequest {
	return &desklinkv1.SyncRequest{
		ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT,
		Content:     []byte(content),
	}
}

// requireRelayReceives 断言转发器在等待时间内收到一条消息并返回它。
func requireRelayReceives(t *testing.T, env *testEnv) *desklinkv1.SyncRequest {
	t.Helper()

	select {
	case request := <-env.clipboard.received:
		return request
	case <-time.After(clipboardWaitTimeout):
		t.Fatal("转发器没有收到剪贴板消息")

		return nil
	}
}

func TestSyncForwardsValidMessagesToRelay(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openClipboardStream(t, env, token)

	require.NoError(t, stream.Send(textMessage("hello")))
	require.NoError(t, stream.Send(&desklinkv1.SyncRequest{
		ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG,
		Content:     []byte("png-bytes"),
	}))

	first := requireRelayReceives(t, env)
	second := requireRelayReceives(t, env)

	assert.Equal(t, "hello", string(first.GetContent()))
	assert.Equal(t, desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG, second.GetContentType())
}

func TestSyncDropsOversizedTextAndKeepsStreamOpen(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openClipboardStream(t, env, token)

	require.NoError(t, stream.Send(textMessage(string(bytes.Repeat([]byte("a"), transferlimit.MaxClipboardTextBytes+1)))))
	require.NoError(t, stream.Send(textMessage("after")))

	request := requireRelayReceives(t, env)

	assert.Equal(t, "after", string(request.GetContent()))
	assert.Empty(t, env.clipboard.received, "超限消息不应转交转发器")
}

func TestSyncAcceptsTextAtLimit(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openClipboardStream(t, env, token)

	require.NoError(t, stream.Send(textMessage(string(bytes.Repeat([]byte("a"), transferlimit.MaxClipboardTextBytes)))))

	request := requireRelayReceives(t, env)

	assert.Len(t, request.GetContent(), transferlimit.MaxClipboardTextBytes)
}

func TestSyncDropsOversizedImageAndUnsupportedType(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openClipboardStream(t, env, token)

	require.NoError(t, stream.Send(&desklinkv1.SyncRequest{
		ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG,
		Content:     bytes.Repeat([]byte("p"), transferlimit.MaxClipboardPNGBytes+1),
	}))
	require.NoError(t, stream.Send(&desklinkv1.SyncRequest{
		ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_UNSPECIFIED,
		Content:     []byte("no type"),
	}))
	require.NoError(t, stream.Send(textMessage("valid")))

	request := requireRelayReceives(t, env)

	assert.Equal(t, "valid", string(request.GetContent()))
	assert.Empty(t, env.clipboard.received)
}

func TestSyncSendsRelayResponsesToClient(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	env.clipboard.toSend = []*desklinkv1.SyncResponse{{
		ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT,
		Content:     []byte("from host"),
	}}
	stream := openClipboardStream(t, env, token)

	require.NoError(t, stream.Send(textMessage("ping")))

	response, err := stream.Receive()

	require.NoError(t, err)
	assert.Equal(t, "from host", string(response.GetContent()))
}

func TestSyncEndsCleanlyWhenClientClosesStream(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openClipboardStream(t, env, token)

	require.NoError(t, stream.Send(textMessage("last")))
	require.NoError(t, stream.CloseRequest())
	requireRelayReceives(t, env)

	_, err := stream.Receive()

	assert.ErrorIs(t, err, io.EOF)
}

func TestSyncMapsRelayFailureToInternal(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	env.clipboard.serveError = errors.New("桌面端没有连接")
	stream := openClipboardStream(t, env, token)

	_ = stream.Send(textMessage("x"))
	_, err := stream.Receive()

	requireCode(t, err, connect.CodeInternal)
}

func TestSyncEndsUnauthenticatedWhenSessionEnds(t *testing.T) {
	env := newTestEnv(t, true)
	sessionID, token := env.openSession(t)
	stream := openClipboardStream(t, env, token)

	require.NoError(t, stream.Send(textMessage("before end")))
	requireRelayReceives(t, env)

	_, err := env.sessionClient().EndSession(context.Background(), withToken(&desklinkv1.EndSessionRequest{SessionId: sessionID}, token))
	require.NoError(t, err)

	done := make(chan error, 1)

	go func() {
		_, receiveErr := stream.Receive()
		done <- receiveErr
	}()

	select {
	case receiveErr := <-done:
		requireCode(t, receiveErr, connect.CodeUnauthenticated)
	case <-time.After(clipboardWaitTimeout):
		t.Fatal("会话结束后剪贴板流没有结束")
	}
}

func TestSyncEndsUnauthenticatedWhenLeaseExpires(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openClipboardStream(t, env, token)

	require.NoError(t, stream.Send(textMessage("alive")))
	requireRelayReceives(t, env)

	env.clock.Advance(31 * time.Second)

	done := make(chan error, 1)

	go func() {
		_, receiveErr := stream.Receive()
		done <- receiveErr
	}()

	select {
	case receiveErr := <-done:
		requireCode(t, receiveErr, connect.CodeUnauthenticated)
	case <-time.After(clipboardWaitTimeout):
		t.Fatal("租约到期后剪贴板流没有结束")
	}
}

func TestSyncRequiresToken(t *testing.T) {
	env := newTestEnv(t, true)
	stream := openClipboardStream(t, env, "")

	_ = stream.Send(textMessage("x"))
	_, err := stream.Receive()

	requireCode(t, err, connect.CodeUnauthenticated)
	assert.Empty(t, env.clipboard.received)
}

func TestClipboardReadLimitAllowsLargestPNG(t *testing.T) {
	env := newTestEnv(t, true)
	_, token := env.openSession(t)
	stream := openClipboardStream(t, env, token)

	require.NoError(t, stream.Send(&desklinkv1.SyncRequest{
		ContentType: desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG,
		Content:     bytes.Repeat([]byte("p"), transferlimit.MaxClipboardPNGBytes),
	}))

	request := requireRelayReceives(t, env)

	assert.Len(t, request.GetContent(), transferlimit.MaxClipboardPNGBytes)
}
