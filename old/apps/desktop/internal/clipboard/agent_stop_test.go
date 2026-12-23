// 剪贴板 Agent 在真实明文 HTTP/2 双向流上取消退出的回归测试
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package clipboard

import (
	"context"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// stopWait 是取消后等待 Agent.Run 退出的上限，修复后通常在毫秒级返回。
const stopWait = 2 * time.Second

// largeTextBytes 是发送中场景使用的文本大小，超过 HTTP/2 流控窗口且不超过 1 MiB 上限。
const largeTextBytes = 1024 * 1024

// stalledSendDelay 是等待发送卡在流控窗口上的时长，覆盖一次去抖与轮询。
const stalledSendDelay = 500 * time.Millisecond

// serverMode 描述测试服务端处理 SyncClipboard 的方式。
type serverMode int

const (
	// modeIdle 先推送会话状态，再空闲等待请求，不再发送任何内容。
	modeIdle serverMode = iota
	// modeSilent 不推送任何内容，客户端一直等不到首个响应。
	modeSilent
	// modeStalled 推送会话状态后不再读取请求，让客户端发送卡在流控窗口。
	modeStalled
	// modeBreakFirst 第一条流推送会话状态后立即结束，之后的流按 modeIdle 处理。
	modeBreakFirst
)

// syncServer 是真实的明文 HTTP/2 本地传输服务，按 mode 处理 SyncClipboard。
type syncServer struct {
	desklinkv1connect.UnimplementedLocalTransferServiceHandler
	mode        serverMode
	openedCount atomic.Int32
	closedCount atomic.Int32
}

// stalledStream 包装 LocalStream，记录发送是否已进入与是否已返回。
type stalledStream struct {
	LocalStream
	isSending  atomic.Bool
	isReturned atomic.Bool
}

// blockingStream 是忽略 ctx 的假流，Receive 只在请求端或响应端被关闭后返回，并统计各端关闭次数。
type blockingStream struct {
	closed          chan struct{}
	closedOnce      sync.Once
	closeRequestN   atomic.Int32
	closeResponseN  atomic.Int32
	isReceiveCalled chan struct{}
	receiveOnce     sync.Once
}

// watchCountingContext 自管取消通道并实现 AfterFunc 方法，context.AfterFunc 会改用它登记监听，用于统计监听的登记与待触发数。
type watchCountingContext struct {
	context.Context
	mutex           sync.Mutex
	doneChannel     chan struct{}
	cancelErr       error
	watchers        map[int]func()
	nextWatcherID   int
	registeredCount atomic.Int32
	pendingCount    atomic.Int32
}

// stopFixture 汇集真实服务端、产品同款 HTTP 客户端与待测 Agent。
type stopFixture struct {
	server     *http.Server
	listener   net.Listener
	syncServer *syncServer
	access     *fakeAccess
	agent      *Agent
	cancel     context.CancelFunc
	done       chan error
	openedLock sync.Mutex
	opened     []*stalledStream
}

func (handler *syncServer) SyncClipboard(ctx context.Context, stream *connect.BidiStream[desklinkv1.SyncClipboardRequest, desklinkv1.SyncClipboardResponse]) error {
	attempt := handler.openedCount.Add(1)
	defer handler.closedCount.Add(1)

	if handler.mode == modeSilent {
		<-ctx.Done()

		return ctx.Err()
	}

	err := stream.Send(&desklinkv1.SyncClipboardResponse{
		Payload: &desklinkv1.SyncClipboardResponse_SessionState{
			SessionState: &desklinkv1.ClipboardSessionState{IsSessionActive: true},
		},
	})

	if err != nil {
		return err
	}

	if handler.mode == modeBreakFirst && attempt == 1 {
		return nil
	}

	if handler.mode == modeStalled {
		<-ctx.Done()

		return ctx.Err()
	}

	for {
		if _, receiveErr := stream.Receive(); receiveErr != nil {
			return receiveErr
		}
	}
}

func (stream *stalledStream) Send(request *desklinkv1.SyncClipboardRequest) error {
	if request != nil {
		stream.isSending.Store(true)
		defer stream.isReturned.Store(true)
	}

	return stream.LocalStream.Send(request)
}

// startSyncServer 启动监听回环端口的明文 HTTP/2 服务，测试结束自动关闭。
func startSyncServer(t *testing.T, mode serverMode) (*syncServer, net.Listener, *http.Server) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	handler := &syncServer{mode: mode}
	protocols := new(http.Protocols)

	protocols.SetUnencryptedHTTP2(true)

	_, rpcHandler := desklinkv1connect.NewLocalTransferServiceHandler(handler)
	server := &http.Server{Handler: rpcHandler, Protocols: protocols}

	go func() {
		_ = server.Serve(listener)
	}()

	t.Cleanup(func() {
		_ = server.Close()
	})

	return handler, listener, server
}

// newStopFixture 创建使用产品同款 H2C 客户端连接真实服务端的 Agent，Run 尚未启动。
func newStopFixture(t *testing.T, mode serverMode) *stopFixture {
	t.Helper()

	handler, listener, server := startSyncServer(t, mode)
	client := localapi.NewTransferClient(localapi.NewH2CHTTPClient(), localapi.Discovery{Address: listener.Addr().String()})

	fix := &stopFixture{
		server:     server,
		listener:   listener,
		syncServer: handler,
		access:     &fakeAccess{},
	}

	fix.agent = NewAgent(Options{
		Access: fix.access,
		OpenStream: func(ctx context.Context) (LocalStream, error) {
			spy := &stalledStream{LocalStream: client.SyncClipboard(ctx)}

			fix.openedLock.Lock()
			fix.opened = append(fix.opened, spy)
			fix.openedLock.Unlock()

			return spy, nil
		},
	})

	return fix
}

// run 在后台启动 Agent.Run，返回可取消的 ctx 对应的取消函数已保存到 fixture。
func (fix *stopFixture) run(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())

	fix.cancel = cancel
	fix.done = make(chan error, 1)

	go func() {
		fix.done <- fix.agent.Run(ctx)
	}()

	t.Cleanup(func() {
		cancel()
		_ = fix.server.Close()
	})

	return ctx
}

// waitSessionActive 等待服务推送的会话状态已被 Agent 接收。
func (fix *stopFixture) waitSessionActive(t *testing.T) {
	t.Helper()

	require.Eventually(t, func() bool {
		return fix.agent.GetState().IsSessionActive
	}, testWait, testPollInterval, "未收到服务推送的会话状态")
}

// requireStopped 要求取消后 Run 在 stopWait 内返回 nil。
func (fix *stopFixture) requireStopped(t *testing.T) {
	t.Helper()

	select {
	case err := <-fix.done:
		assert.NoError(t, err)
	case <-time.After(stopWait):
		t.Fatalf("取消 %s 后 Agent.Run 仍未返回，Receive 或发送被真实 HTTP/2 流阻塞", stopWait)
	}
}

// getOpenedCount 获取已创建的本地流数量。
func (fix *stopFixture) getOpenedCount() int {
	fix.openedLock.Lock()
	defer fix.openedLock.Unlock()

	return len(fix.opened)
}

func TestRunStopsWhenReceiveIsIdleOnRealStream(t *testing.T) {
	fix := newStopFixture(t, modeIdle)

	fix.run(t)
	fix.waitSessionActive(t)

	fix.cancel()

	fix.requireStopped(t)
	assert.False(t, fix.agent.GetState().IsSessionActive, "停止后会话状态复位")
	assert.Nil(t, fix.agent.stream, "停止后不再持有本地流")
}

func TestRunStopsBeforeInitialStateOnRealStream(t *testing.T) {
	fix := newStopFixture(t, modeSilent)

	fix.run(t)

	require.Eventually(t, func() bool {
		return fix.syncServer.openedCount.Load() == 1
	}, testWait, testPollInterval, "服务端未收到本地流")

	fix.cancel()

	fix.requireStopped(t)
}

func TestRunStopsWhileSendingOnRealStream(t *testing.T) {
	fix := newStopFixture(t, modeStalled)

	fix.run(t)
	fix.waitSessionActive(t)
	fix.access.copyText(string(make([]byte, largeTextBytes)))

	require.Eventually(t, func() bool {
		fix.openedLock.Lock()
		defer fix.openedLock.Unlock()

		return len(fix.opened) == 1 && fix.opened[0].isSending.Load()
	}, testWait, testPollInterval, "未进入发送")
	time.Sleep(stalledSendDelay)

	fix.openedLock.Lock()
	isReturned := fix.opened[0].isReturned.Load()
	fix.openedLock.Unlock()

	require.False(t, isReturned, "发送应卡在流控窗口，测试前提不成立")

	fix.cancel()

	fix.requireStopped(t)
}

func TestRunStopsAfterReconnectOnRealStream(t *testing.T) {
	fix := newStopFixture(t, modeBreakFirst)

	fix.run(t)

	require.Eventually(t, func() bool {
		return fix.getOpenedCount() == 2 && fix.agent.GetState().IsSessionActive
	}, 5*time.Second, testPollInterval, "未重连并收到第二条流的会话状态")

	fix.cancel()

	fix.requireStopped(t)
	assert.Equal(t, 2, fix.getOpenedCount(), "取消后不再重连")
}

func TestRunStopsWhenServiceDisconnectsOnRealStream(t *testing.T) {
	fix := newStopFixture(t, modeIdle)

	fix.run(t)
	fix.waitSessionActive(t)

	require.NoError(t, fix.server.Close())
	require.Eventually(t, func() bool {
		return !fix.agent.GetState().IsSessionActive
	}, testWait, testPollInterval, "服务断开后会话状态未复位")

	fix.cancel()

	fix.requireStopped(t)
}

func TestRunStopsRepeatedlyOnRealStream(t *testing.T) {
	fix := newStopFixture(t, modeIdle)

	fix.run(t)
	fix.waitSessionActive(t)

	fix.cancel()
	fix.cancel()

	fix.requireStopped(t)

	openedBefore := fix.getOpenedCount()
	cancelledCtx, cancel := context.WithCancel(context.Background())

	cancel()

	secondDone := make(chan error, 1)

	go func() {
		secondDone <- fix.agent.Run(cancelledCtx)
	}()

	select {
	case err := <-secondDone:
		assert.NoError(t, err)
	case <-time.After(stopWait):
		t.Fatal("对已取消的 ctx 再次 Run 未立即返回")
	}

	assert.Equal(t, openedBefore, fix.getOpenedCount(), "已取消的 ctx 不应再建立本地流")
}

func newBlockingStream() *blockingStream {
	return &blockingStream{
		closed:          make(chan struct{}),
		isReceiveCalled: make(chan struct{}),
	}
}

func (stream *blockingStream) Send(_ *desklinkv1.SyncClipboardRequest) error {
	return nil
}

func (stream *blockingStream) Receive() (*desklinkv1.SyncClipboardResponse, error) {
	stream.receiveOnce.Do(func() {
		close(stream.isReceiveCalled)
	})

	<-stream.closed

	return nil, context.Canceled
}

func (stream *blockingStream) CloseRequest() error {
	stream.closeRequestN.Add(1)
	stream.closedOnce.Do(func() {
		close(stream.closed)
	})

	return nil
}

func (stream *blockingStream) CloseResponse() error {
	stream.closeResponseN.Add(1)

	return nil
}

func newWatchCountingContext() *watchCountingContext {
	return &watchCountingContext{
		Context:     context.Background(),
		doneChannel: make(chan struct{}),
		watchers:    make(map[int]func()),
	}
}

func (watchContext *watchCountingContext) Done() <-chan struct{} {
	return watchContext.doneChannel
}

func (watchContext *watchCountingContext) Err() error {
	watchContext.mutex.Lock()
	defer watchContext.mutex.Unlock()

	return watchContext.cancelErr
}

// cancel 取消 Context 并在独立协程中触发全部尚未停止的监听。
func (watchContext *watchCountingContext) cancel() {
	watchContext.mutex.Lock()

	if watchContext.cancelErr != nil {
		watchContext.mutex.Unlock()

		return
	}

	watchContext.cancelErr = context.Canceled
	close(watchContext.doneChannel)

	callbacks := make([]func(), 0, len(watchContext.watchers))

	for watcherID, callback := range watchContext.watchers {
		callbacks = append(callbacks, callback)
		delete(watchContext.watchers, watcherID)
	}

	watchContext.mutex.Unlock()

	for _, callback := range callbacks {
		watchContext.pendingCount.Add(-1)
		go callback()
	}
}

// AfterFunc 登记监听并统计，返回的停止函数在监听尚未触发时移除它并返回 true。
func (watchContext *watchCountingContext) AfterFunc(callback func()) func() bool {
	watchContext.registeredCount.Add(1)
	watchContext.mutex.Lock()

	if watchContext.cancelErr != nil {
		watchContext.mutex.Unlock()
		go callback()

		return func() bool {
			return false
		}
	}

	watchContext.pendingCount.Add(1)

	watcherID := watchContext.nextWatcherID
	watchContext.nextWatcherID++
	watchContext.watchers[watcherID] = callback
	watchContext.mutex.Unlock()

	return func() bool {
		watchContext.mutex.Lock()
		defer watchContext.mutex.Unlock()

		if _, isPending := watchContext.watchers[watcherID]; !isPending {
			return false
		}

		delete(watchContext.watchers, watcherID)
		watchContext.pendingCount.Add(-1)

		return true
	}
}

// runWithBlockingStream 用一条忽略 ctx 的假流启动 Run，等 Receive 阻塞后返回取消函数与完成通道。
func runWithBlockingStream(t *testing.T, stream *blockingStream) (context.CancelFunc, chan error) {
	t.Helper()

	agent := NewAgent(Options{
		Access:     &fakeAccess{},
		Clock:      &fakeClock{now: time.Unix(1000, 0)},
		OpenStream: func(_ context.Context) (LocalStream, error) { return stream, nil },
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- agent.Run(ctx)
	}()

	select {
	case <-stream.isReceiveCalled:
	case <-time.After(testWait):
		t.Fatal("等待 Receive 阻塞超时")
	}

	t.Cleanup(cancel)

	return cancel, done
}

func TestRunClosesStreamEndsOnceWhenReceiveIgnoresContext(t *testing.T) {
	stream := newBlockingStream()
	cancel, done := runWithBlockingStream(t, stream)

	cancel()

	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(stopWait):
		t.Fatal("忽略 ctx 的 Receive 未被主动关闭解除")
	}

	assert.EqualValues(t, 1, stream.closeRequestN.Load(), "取消监听与退出清理并发关闭，请求端只关闭一次")
	assert.EqualValues(t, 1, stream.closeResponseN.Load(), "响应端只关闭一次")
}

func TestRunLeavesNoCancelWatcherAfterNormalExit(t *testing.T) {
	access := &fakeAccess{}
	clock := &fakeClock{now: time.Unix(1000, 0)}
	firstStream := newBlockingStream()
	secondStream := newBlockingStream()
	var openCount atomic.Int32

	agent := NewAgent(Options{
		Access: access,
		Clock:  clock,
		OpenStream: func(_ context.Context) (LocalStream, error) {
			if openCount.Add(1) == 1 {
				return firstStream, nil
			}

			return secondStream, nil
		},
	})
	watchContext := newWatchCountingContext()
	done := make(chan error, 1)

	t.Cleanup(watchContext.cancel)

	go func() {
		done <- agent.Run(watchContext)
	}()

	select {
	case <-firstStream.isReceiveCalled:
	case <-time.After(testWait):
		t.Fatal("等待旧流 Receive 阻塞超时")
	}

	pendingDuringFirst := watchContext.pendingCount.Load()

	assert.Positive(t, pendingDuringFirst, "单流在线时存在待触发的取消监听")
	require.NoError(t, firstStream.CloseRequest())

	select {
	case <-secondStream.isReceiveCalled:
	case <-time.After(testWait):
		t.Fatal("等待新流 Receive 阻塞超时")
	}

	assert.Greater(t, watchContext.registeredCount.Load(), pendingDuringFirst, "新流重新登记了取消监听")
	assert.Equal(t, pendingDuringFirst, watchContext.pendingCount.Load(), "旧流正常退出后其取消监听已停止，待触发数与单流在线时相同")

	watchContext.cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(testWait):
		t.Fatal("取消后 Run 未退出")
	}

	assert.EqualValues(t, 0, watchContext.pendingCount.Load(), "Run 退出后没有遗留监听")
}

func TestReleaseStreamKeepsNewerStream(t *testing.T) {
	fix := newAgentFixture(t)
	newer := newFakeStream(context.Background())

	fix.agent.stream = newer
	fix.receiveRemote(desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT, []byte("Y"))
	fix.agent.releaseStream(fix.stream)

	assert.True(t, fix.stream.isClosed, "旧流仍被关闭")
	assert.Same(t, newer, fix.agent.stream, "旧流退出不清除新流")
	assert.True(t, fix.agent.GetState().IsSessionActive, "旧流退出不复位新流的会话状态")
	assert.True(t, fix.agent.hasRemoteWritten, "旧流退出不清除新流的回环记录")
}
