// 剪贴板转发中枢的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package clipboardsync

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

const (
	waitTimeout   = 2 * time.Second
	silenceWindow = 150 * time.Millisecond
	textType      = desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT
)

// localStream 是假的桌面端流，requests 由测试写入，responses 收集中枢推送的消息。
type localStream struct {
	closing   sync.Once
	requests  chan *desklinkv1.SyncClipboardRequest
	responses chan *desklinkv1.SyncClipboardResponse
	done      chan error
}

// hostStream 是假的控制端流（被控角色），按 SyncRequest 与 SyncResponse 收发。
type hostStream struct {
	closing   sync.Once
	requests  chan *desklinkv1.SyncRequest
	responses chan *desklinkv1.SyncResponse
	done      chan error
}

// controllerStream 是假的对端流（控制角色），按 SyncResponse 接收、SyncRequest 发送。
type controllerStream struct {
	closing  sync.Once
	incoming chan *desklinkv1.SyncResponse
	sent     chan *desklinkv1.SyncRequest
	done     chan error
}

func startLocal(t *testing.T, hub *Hub) *localStream {
	t.Helper()

	stream := &localStream{
		requests:  make(chan *desklinkv1.SyncClipboardRequest, 16),
		responses: make(chan *desklinkv1.SyncClipboardResponse, 16),
		done:      make(chan error, 1),
	}
	ctx, cancel := context.WithCancel(context.Background())

	t.Cleanup(func() {
		cancel()
		stream.closeInput()
	})

	go func() {
		stream.done <- hub.ServeLocal(ctx, func() (*desklinkv1.SyncClipboardRequest, error) {
			request, isOpen := <-stream.requests

			if !isOpen {
				return nil, io.EOF
			}

			return request, nil
		}, func(response *desklinkv1.SyncClipboardResponse) error {
			stream.responses <- response

			return nil
		})
	}()

	return stream
}

func startHost(t *testing.T, hub *Hub) *hostStream {
	t.Helper()

	stream := &hostStream{
		requests:  make(chan *desklinkv1.SyncRequest, 16),
		responses: make(chan *desklinkv1.SyncResponse, 16),
		done:      make(chan error, 1),
	}
	ctx, cancel := context.WithCancel(context.Background())

	t.Cleanup(func() {
		cancel()
		stream.closeInput()
	})

	go func() {
		stream.done <- hub.ServeRemote(ctx, func() (*desklinkv1.SyncRequest, error) {
			request, isOpen := <-stream.requests

			if !isOpen {
				return nil, io.EOF
			}

			return request, nil
		}, func(response *desklinkv1.SyncResponse) error {
			stream.responses <- response

			return nil
		})
	}()

	return stream
}

func startController(t *testing.T, hub *Hub) *controllerStream {
	t.Helper()

	stream := &controllerStream{
		incoming: make(chan *desklinkv1.SyncResponse, 16),
		sent:     make(chan *desklinkv1.SyncRequest, 16),
		done:     make(chan error, 1),
	}
	ctx, cancel := context.WithCancel(context.Background())

	t.Cleanup(func() {
		cancel()
		stream.closeInput()
	})

	go func() {
		stream.done <- hub.ServeController(ctx, func() (*desklinkv1.SyncResponse, error) {
			response, isOpen := <-stream.incoming

			if !isOpen {
				return nil, io.EOF
			}

			return response, nil
		}, func(request *desklinkv1.SyncRequest) error {
			stream.sent <- request

			return nil
		})
	}()

	return stream
}

// expectState 等待本地端收到会话状态并断言取值。
func expectState(t *testing.T, stream *localStream, isActive bool) {
	t.Helper()

	select {
	case response := <-stream.responses:
		require.NotNil(t, response.GetSessionState(), "应收到会话状态")
		assert.Equal(t, isActive, response.GetSessionState().GetIsSessionActive())
	case <-time.After(waitTimeout):
		t.Fatal("没有收到会话状态")
	}
}

// expectNoLocalMessage 断言一段时间内本地端没有收到任何消息。
func expectNoLocalMessage(t *testing.T, stream *localStream) {
	t.Helper()

	select {
	case response := <-stream.responses:
		t.Fatalf("不应收到消息: %v", response)
	case <-time.After(silenceWindow):
	}
}

func textRequest(text string) *desklinkv1.SyncClipboardRequest {
	return &desklinkv1.SyncClipboardRequest{ContentType: textType, Content: []byte(text)}
}

func TestHubForwardsLocalContentToHostAndControllerRemotes(t *testing.T) {
	hub := NewHub(nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	host := startHost(t, hub)

	expectState(t, local, true)

	controller := startController(t, hub)

	waitRemoteCount(t, hub, 2)

	local.requests <- textRequest("from-local")

	select {
	case response := <-host.responses:
		assert.Equal(t, "from-local", string(response.GetContent()))
		assert.Equal(t, textType, response.GetContentType())
	case <-time.After(waitTimeout):
		t.Fatal("被控角色远端没有收到内容")
	}

	select {
	case request := <-controller.sent:
		assert.Equal(t, "from-local", string(request.GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("控制角色远端没有收到内容")
	}
}

func TestHubForwardsRemoteContentToLocal(t *testing.T) {
	hub := NewHub(nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	host := startHost(t, hub)

	expectState(t, local, true)

	host.requests <- &desklinkv1.SyncRequest{ContentType: textType, Content: []byte("from-host")}

	select {
	case response := <-local.responses:
		require.NotNil(t, response.GetContent())
		assert.Equal(t, "from-host", string(response.GetContent().GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("本地端没有收到被控角色内容")
	}

	controller := startController(t, hub)

	waitRemoteCount(t, hub, 2)

	controller.incoming <- &desklinkv1.SyncResponse{ContentType: textType, Content: []byte("from-controller")}

	select {
	case response := <-local.responses:
		assert.Equal(t, "from-controller", string(response.GetContent().GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("本地端没有收到控制角色内容")
	}
}

func TestHubDropsContentWhenPeerIsAbsent(t *testing.T) {
	hub := NewHub(nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	for range 20 {
		local.requests <- textRequest("nobody-listens")
	}

	require.Eventually(t, func() bool { return len(local.requests) == 0 }, waitTimeout, time.Millisecond)
	time.Sleep(silenceWindow)

	host := startHost(t, hub)

	expectState(t, local, true)

	select {
	case response := <-host.responses:
		t.Fatalf("远端接入前的内容不应被缓存: %v", response)
	case <-time.After(silenceWindow):
	}

	host.requests <- &desklinkv1.SyncRequest{ContentType: textType, Content: []byte("x")}

	select {
	case <-local.responses:
	case <-time.After(waitTimeout):
		t.Fatal("本地端没有收到内容")
	}
}

func TestHubDropsRemoteContentWhenLocalIsAbsent(t *testing.T) {
	hub := NewHub(nil)
	host := startHost(t, hub)

	waitRemoteCount(t, hub, 1)

	host.requests <- &desklinkv1.SyncRequest{ContentType: textType, Content: []byte("early")}

	time.Sleep(silenceWindow)

	local := startLocal(t, hub)

	expectState(t, local, true)
	expectNoLocalMessage(t, local)
}

func TestHubPushesSessionStateOnRemoteSetChange(t *testing.T) {
	hub := NewHub(nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	host := startHost(t, hub)

	expectState(t, local, true)

	controller := startController(t, hub)

	waitRemoteCount(t, hub, 2)
	expectNoLocalMessage(t, local)

	host.closeInput()
	require.NoError(t, <-host.done)

	expectNoLocalMessage(t, local)

	controller.closeInput()
	require.NoError(t, <-controller.done)

	expectState(t, local, false)
}

func TestHubPushesCurrentStateWhenLocalAttaches(t *testing.T) {
	hub := NewHub(nil)
	startHost(t, hub)
	waitRemoteCount(t, hub, 1)

	local := startLocal(t, hub)

	expectState(t, local, true)
}

func TestHubReplacesLocalAndAbortsOldStream(t *testing.T) {
	hub := NewHub(nil)
	oldLocal := startLocal(t, hub)

	expectState(t, oldLocal, false)

	newLocal := startLocal(t, hub)

	expectState(t, newLocal, false)

	select {
	case err := <-oldLocal.done:
		assert.Equal(t, connect.CodeAborted, connect.CodeOf(err))
	case <-time.After(waitTimeout):
		t.Fatal("旧本地端没有结束")
	}

	host := startHost(t, hub)

	expectState(t, newLocal, true)

	host.requests <- &desklinkv1.SyncRequest{ContentType: textType, Content: []byte("to-new")}

	select {
	case response := <-newLocal.responses:
		assert.Equal(t, "to-new", string(response.GetContent().GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("新本地端没有收到内容")
	}
}

func TestHubReplacesSameRoleRemoteWithoutStateChange(t *testing.T) {
	hub := NewHub(nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	oldHost := startHost(t, hub)

	expectState(t, local, true)

	newHost := startHost(t, hub)

	select {
	case err := <-oldHost.done:
		assert.Equal(t, connect.CodeAborted, connect.CodeOf(err))
	case <-time.After(waitTimeout):
		t.Fatal("旧远端没有结束")
	}

	expectNoLocalMessage(t, local)

	local.requests <- textRequest("to-new-host")

	select {
	case response := <-newHost.responses:
		assert.Equal(t, "to-new-host", string(response.GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("新远端没有收到内容")
	}

	select {
	case response := <-oldHost.responses:
		t.Fatalf("旧远端不应收到内容: %v", response)
	case <-time.After(silenceWindow):
	}
}

func TestHubDropsOversizedAndUntypedContent(t *testing.T) {
	hub := NewHub(nil)
	local := startLocal(t, hub)

	expectState(t, local, false)

	host := startHost(t, hub)

	expectState(t, local, true)

	local.requests <- &desklinkv1.SyncClipboardRequest{ContentType: textType, Content: make([]byte, transferlimit.MaxClipboardTextBytes+1)}
	local.requests <- &desklinkv1.SyncClipboardRequest{Content: []byte("no-type")}
	local.requests <- textRequest("ok")

	select {
	case response := <-host.responses:
		assert.Equal(t, "ok", string(response.GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("合法内容没有送达")
	}

	host.requests <- &desklinkv1.SyncRequest{ContentType: textType, Content: make([]byte, transferlimit.MaxClipboardTextBytes+1)}
	host.requests <- &desklinkv1.SyncRequest{ContentType: textType, Content: []byte("remote-ok")}

	select {
	case response := <-local.responses:
		assert.Equal(t, "remote-ok", string(response.GetContent().GetContent()))
	case <-time.After(waitTimeout):
		t.Fatal("合法的远端内容没有送达")
	}

	expectNoLocalMessage(t, local)
}

func TestHubServeLocalReturnsWhenContextCanceled(t *testing.T) {
	hub := NewHub(nil)
	ctx, cancel := context.WithCancel(context.Background())
	blocker := make(chan struct{})
	done := make(chan error, 1)

	t.Cleanup(func() { close(blocker) })

	go func() {
		done <- hub.ServeLocal(ctx, func() (*desklinkv1.SyncClipboardRequest, error) {
			<-blocker

			return nil, io.EOF
		}, func(*desklinkv1.SyncClipboardResponse) error {
			return nil
		})
	}()

	cancel()

	select {
	case err := <-done:
		assert.ErrorIs(t, err, context.Canceled)
	case <-time.After(waitTimeout):
		t.Fatal("取消 ctx 后 ServeLocal 没有返回")
	}
}

// closeInput 关闭输入通道，重复调用无副作用。
func (stream *localStream) closeInput() {
	stream.closing.Do(func() {
		close(stream.requests)
	})
}

// closeInput 关闭输入通道，重复调用无副作用。
func (stream *hostStream) closeInput() {
	stream.closing.Do(func() {
		close(stream.requests)
	})
}

// closeInput 关闭输入通道，重复调用无副作用。
func (stream *controllerStream) closeInput() {
	stream.closing.Do(func() {
		close(stream.incoming)
	})
}

// waitRemoteCount 等待中枢登记的远端数量达到 expected。
func waitRemoteCount(t *testing.T, hub *Hub, expected int) {
	t.Helper()

	require.Eventually(t, func() bool {
		hub.mutex.Lock()
		defer hub.mutex.Unlock()

		return len(hub.remotes) == expected
	}, waitTimeout, 5*time.Millisecond)
}
