// 被控会话订阅的单元测试，覆盖事件推送、监听方通知、断线重连与降级
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package deskservice

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// fakeSessionStream 是可由测试推送消息的假被控会话流。
type fakeSessionStream struct {
	ctx      context.Context
	messages chan *desklinkv1.WatchActiveSessionResponse
	mutex    sync.Mutex
	current  *desklinkv1.WatchActiveSessionResponse
	err      error
}

// newFakeSessionStream 创建在 ctx 取消时结束的假流。
func newFakeSessionStream(ctx context.Context) *fakeSessionStream {
	return &fakeSessionStream{
		ctx:      ctx,
		messages: make(chan *desklinkv1.WatchActiveSessionResponse, 16),
	}
}

func (stream *fakeSessionStream) Receive() bool {
	select {
	case message, isOpen := <-stream.messages:
		if !isOpen {
			return false
		}

		stream.mutex.Lock()
		stream.current = message
		stream.mutex.Unlock()

		return true
	case <-stream.ctx.Done():
		stream.mutex.Lock()
		stream.err = stream.ctx.Err()
		stream.mutex.Unlock()

		return false
	}
}

func (stream *fakeSessionStream) Msg() *desklinkv1.WatchActiveSessionResponse {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	return stream.current
}

func (stream *fakeSessionStream) Err() error {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	return stream.err
}

func (stream *fakeSessionStream) Close() error {
	return nil
}

// push 向流推送一条消息。
func (stream *fakeSessionStream) push(message *desklinkv1.WatchActiveSessionResponse) {
	stream.messages <- message
}

// finish 以 err 结束流。
func (stream *fakeSessionStream) finish(err error) {
	stream.mutex.Lock()
	stream.err = err
	stream.mutex.Unlock()

	close(stream.messages)
}

// sessionLocal 在 fakeLocal 之上增加被控会话订阅能力。
type sessionLocal struct {
	*fakeLocal
	sessionMutex sync.Mutex
	sessionCalls int
	openStream   func(ctx context.Context, callCount int) (ActiveSessionStream, error)
}

func (fake *sessionLocal) WatchActiveSession(ctx context.Context, request *connect.Request[desklinkv1.WatchActiveSessionRequest]) (ActiveSessionStream, error) {
	fake.sessionMutex.Lock()
	fake.sessionCalls++
	callCount := fake.sessionCalls
	fake.sessionMutex.Unlock()

	return fake.openStream(ctx, callCount)
}

// getSessionCalls 返回订阅被控会话的调用次数。
func (fake *sessionLocal) getSessionCalls() int {
	fake.sessionMutex.Lock()
	defer fake.sessionMutex.Unlock()

	return fake.sessionCalls
}

// sessionRecorder 记录监听方收到的状态。
type sessionRecorder struct {
	mutex  sync.Mutex
	states []ActiveSessionState
}

func (recorder *sessionRecorder) record(state ActiveSessionState) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()

	recorder.states = append(recorder.states, state)
}

// getStates 返回已记录状态的副本。
func (recorder *sessionRecorder) getStates() []ActiveSessionState {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()

	return append([]ActiveSessionState(nil), recorder.states...)
}

// sessionFixture 汇集启用会话订阅的 DeskService 及其假依赖。
type sessionFixture struct {
	service        *DeskService
	emitter        *fakeEmitter
	local          *sessionLocal
	mutex          sync.Mutex
	discoveryReads int
	discoveryError error
	sleepDelays    []time.Duration
}

// newSessionFixture 创建 DeskService，重连等待立即返回。
func newSessionFixture(t *testing.T) *sessionFixture {
	t.Helper()

	fix := &sessionFixture{
		emitter: &fakeEmitter{},
		local:   &sessionLocal{fakeLocal: &fakeLocal{}},
	}

	fix.service = NewDeskService(Options{
		Emitter: fix.emitter,
		ReadDiscovery: func() (localapi.Discovery, error) {
			fix.mutex.Lock()
			defer fix.mutex.Unlock()

			fix.discoveryReads++

			if fix.discoveryError != nil {
				return localapi.Discovery{}, fix.discoveryError
			}

			return localapi.Discovery{Address: "127.0.0.1:1", Token: "token"}, nil
		},
		NewClients: func(discovery localapi.Discovery) Clients {
			return Clients{Local: fix.local, Connection: &fakeConnection{}}
		},
		Sleep: func(ctx context.Context, delay time.Duration) bool {
			fix.mutex.Lock()
			fix.sleepDelays = append(fix.sleepDelays, delay)
			fix.mutex.Unlock()

			time.Sleep(time.Millisecond)

			return ctx.Err() == nil
		},
		GOOS: "darwin",
	})

	t.Cleanup(func() {
		_ = fix.service.ServiceShutdown()
	})

	return fix
}

// startWatch 启动节点状态监视与被控会话订阅，测试结束时停止。
func (fix *sessionFixture) startWatch(t *testing.T) {
	t.Helper()

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	stopSessionWatch := StartSessionWatch(fix.service)
	t.Cleanup(stopSessionWatch)
}

// getDelays 返回已记录的重连等待时长。
func (fix *sessionFixture) getDelays() []time.Duration {
	fix.mutex.Lock()
	defer fix.mutex.Unlock()

	return append([]time.Duration(nil), fix.sleepDelays...)
}

// startedMessage 返回一条会话开始的流消息。
func startedMessage(sessionID string, clientName string) *desklinkv1.WatchActiveSessionResponse {
	return &desklinkv1.WatchActiveSessionResponse{
		HasActiveSession: true,
		ClientName:       clientName,
		SessionId:        sessionID,
	}
}

func TestSessionWatchPushesStartAndEndToListenersAndEvents(t *testing.T) {
	fix := newSessionFixture(t)
	stream := newFakeSessionStream(context.Background())
	fix.local.openStream = func(ctx context.Context, callCount int) (ActiveSessionStream, error) {
		stream.ctx = ctx

		return stream, nil
	}

	recorder := &sessionRecorder{}
	fix.service.AddActiveSessionListener(recorder.record)
	fix.startWatch(t)

	stream.push(startedMessage("session-1", "Alice 的 MacBook"))
	stream.push(&desklinkv1.WatchActiveSessionResponse{})
	fix.emitter.waitForCount(t, EventActiveSession, 2)

	expectedStates := []ActiveSessionState{
		{HasActiveSession: true, ClientName: "Alice 的 MacBook", SessionID: "session-1"},
		{},
	}
	assert.Equal(t, expectedStates, recorder.getStates())
	assert.Equal(t, []any{expectedStates[0], expectedStates[1]}, fix.emitter.getNamed(EventActiveSession))
}

func TestActiveSessionEventPayloadJSONFieldNames(t *testing.T) {
	payload, err := jsonMarshalForTest(ActiveSessionState{HasActiveSession: true, ClientName: "控制端", SessionID: "s1"})

	require.NoError(t, err)
	assert.JSONEq(t, `{"hasActiveSession":true,"clientName":"控制端","sessionId":"s1"}`, payload)
}

func TestSessionWatchSkipsRepeatedState(t *testing.T) {
	fix := newSessionFixture(t)
	stream := newFakeSessionStream(context.Background())
	fix.local.openStream = func(ctx context.Context, callCount int) (ActiveSessionStream, error) {
		stream.ctx = ctx

		return stream, nil
	}

	fix.startWatch(t)

	stream.push(startedMessage("session-1", "控制端"))
	stream.push(startedMessage("session-1", "控制端"))
	stream.push(startedMessage("session-2", "控制端"))
	fix.emitter.waitForCount(t, EventActiveSession, 2)

	time.Sleep(50 * time.Millisecond)
	assert.Len(t, fix.emitter.getNamed(EventActiveSession), 2, "相同状态不重复推送，会话替换会推送")
}

func TestSessionWatchReconnectsAfterStreamEnds(t *testing.T) {
	fix := newSessionFixture(t)
	firstStream := newFakeSessionStream(context.Background())
	secondStream := newFakeSessionStream(context.Background())
	fix.local.openStream = func(ctx context.Context, callCount int) (ActiveSessionStream, error) {
		if callCount == 1 {
			firstStream.ctx = ctx

			return firstStream, nil
		}

		secondStream.ctx = ctx

		return secondStream, nil
	}

	recorder := &sessionRecorder{}
	fix.service.AddActiveSessionListener(recorder.record)
	fix.startWatch(t)

	firstStream.push(startedMessage("session-1", "控制端"))
	fix.emitter.waitForCount(t, EventActiveSession, 1)

	firstStream.finish(errors.New("连接被重置"))
	fix.emitter.waitForCount(t, EventActiveSession, 2)
	require.Eventually(t, func() bool {
		return fix.local.getSessionCalls() >= 2
	}, testWait, testPollInterval, "断开后重新订阅")

	secondStream.push(startedMessage("session-2", "另一台控制端"))
	fix.emitter.waitForCount(t, EventActiveSession, 3)

	assert.Equal(t, []ActiveSessionState{
		{HasActiveSession: true, ClientName: "控制端", SessionID: "session-1"},
		{},
		{HasActiveSession: true, ClientName: "另一台控制端", SessionID: "session-2"},
	}, recorder.getStates(), "断开按无会话处理")
	assert.Equal(t, []time.Duration{watchInitialBackoff}, fix.getDelays()[:1])
}

func TestSessionWatchBacksOffWhileServiceUnavailable(t *testing.T) {
	fix := newSessionFixture(t)
	fix.discoveryError = errors.New("发现文件不存在")
	stream := newFakeSessionStream(context.Background())
	fix.local.openStream = func(ctx context.Context, callCount int) (ActiveSessionStream, error) {
		stream.ctx = ctx

		return stream, nil
	}

	fix.startWatch(t)

	require.Eventually(t, func() bool {
		return slices.Contains(fix.getDelays(), 8*time.Second)
	}, testWait, testPollInterval, "等待时长逐次翻倍，节点状态订阅与会话订阅共用同一个等待函数")
	assert.Contains(t, fix.getDelays(), 4*time.Second)
	assert.Zero(t, fix.local.getSessionCalls())

	fix.mutex.Lock()
	fix.discoveryError = nil
	fix.mutex.Unlock()

	require.Eventually(t, func() bool {
		return fix.local.getSessionCalls() >= 1
	}, testWait, testPollInterval, "服务恢复后订阅成功")
}

func TestSessionWatchKeepsPublishingAfterListenerPanic(t *testing.T) {
	fix := newSessionFixture(t)
	stream := newFakeSessionStream(context.Background())
	fix.local.openStream = func(ctx context.Context, callCount int) (ActiveSessionStream, error) {
		stream.ctx = ctx

		return stream, nil
	}

	recorder := &sessionRecorder{}
	fix.service.AddActiveSessionListener(func(ActiveSessionState) {
		panic("监听方故障")
	})
	fix.service.AddActiveSessionListener(recorder.record)
	fix.startWatch(t)

	stream.push(startedMessage("session-1", "控制端"))
	stream.push(&desklinkv1.WatchActiveSessionResponse{})
	fix.emitter.waitForCount(t, EventActiveSession, 2)

	require.Eventually(t, func() bool {
		return len(recorder.getStates()) == 2
	}, testWait, testPollInterval)
}

func TestSessionWatchStopsWhenClientCannotWatch(t *testing.T) {
	fix := newFixture(t)
	fix.service = NewDeskService(Options{
		Emitter: fix.emitter,
		ReadDiscovery: func() (localapi.Discovery, error) {
			fix.mutex.Lock()
			defer fix.mutex.Unlock()

			fix.discoveryReads++

			return localapi.Discovery{Address: "127.0.0.1:1", Token: "token"}, nil
		},
		NewClients: func(discovery localapi.Discovery) Clients {
			return Clients{Local: fix.local, Connection: fix.connection}
		},
		Sleep: func(ctx context.Context, delay time.Duration) bool {
			time.Sleep(time.Millisecond)

			return ctx.Err() == nil
		},
	})

	stopSessionWatch := StartSessionWatch(fix.service)
	stopSessionWatch()

	assert.Empty(t, fix.emitter.getNamed(EventActiveSession))
}

func TestServiceStartupDoesNotStartSessionWatch(t *testing.T) {
	fix := newSessionFixture(t)
	fix.local.openStream = func(ctx context.Context, callCount int) (ActiveSessionStream, error) {
		return newFakeSessionStream(ctx), nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))
	require.Eventually(t, func() bool {
		return fix.local.getWatchCalls() >= 1
	}, testWait, testPollInterval, "节点状态订阅照常启动")

	assert.Zero(t, fix.local.getSessionCalls())
}

func TestSessionWatchStopsPublishingAfterShutdown(t *testing.T) {
	fix := newSessionFixture(t)
	stream := newFakeSessionStream(context.Background())
	fix.local.openStream = func(ctx context.Context, callCount int) (ActiveSessionStream, error) {
		stream.ctx = ctx

		return stream, nil
	}

	fix.startWatch(t)

	stream.push(startedMessage("session-1", "控制端"))
	fix.emitter.waitForCount(t, EventActiveSession, 1)

	require.NoError(t, fix.service.ServiceShutdown())
	assert.Len(t, fix.emitter.getNamed(EventActiveSession), 1, "退出时的断开不再推送事件")
}

// jsonMarshalForTest 把值编码为 JSON 文本。
func jsonMarshalForTest(value any) (string, error) {
	content, err := json.Marshal(value)

	return string(content), err
}
