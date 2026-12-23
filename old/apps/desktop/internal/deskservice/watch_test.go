// 节点状态监视、断线退避重连与服务关闭的单元测试
// 创建日期：2026-12-06
// 修改日期：2026-12-13

package deskservice

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// inFlightEmitHold 是推送被拦住后等待 ServiceShutdown 提前返回的时长，只影响修复前的复现率。
const inFlightEmitHold = 100 * time.Millisecond

// blockingEmitter 在第一次推送指定事件时停住，测试放行后才交给内层推送器记录。
type blockingEmitter struct {
	inner     EventEmitter
	eventName string
	entered   chan struct{}
	release   chan struct{}
	left      chan struct{}
	once      sync.Once
}

// newBlockingEmitter 创建在第一次推送 eventName 时停住的推送器。
func newBlockingEmitter(inner EventEmitter, eventName string) *blockingEmitter {
	return &blockingEmitter{
		inner:     inner,
		eventName: eventName,
		entered:   make(chan struct{}),
		release:   make(chan struct{}),
		left:      make(chan struct{}),
	}
}

func (emitter *blockingEmitter) Emit(name string, payloads ...any) bool {
	isBlocked := false

	if name == emitter.eventName {
		emitter.once.Do(func() {
			isBlocked = true
		})
	}

	if !isBlocked {
		return emitter.inner.Emit(name, payloads...)
	}

	close(emitter.entered)
	<-emitter.release

	isCancelled := emitter.inner.Emit(name, payloads...)
	close(emitter.left)

	return isCancelled
}

// waitForClosed 等待通道关闭，超过 testWait 时以 message 失败。
func waitForClosed(t *testing.T, channel <-chan struct{}, message string) {
	t.Helper()

	select {
	case <-channel:
	case <-time.After(testWait):
		t.Fatal(message)
	}
}

// applicationServiceOptions 返回 ServiceStartup 需要的空选项。
func applicationServiceOptions() application.ServiceOptions {
	return application.ServiceOptions{}
}

func TestWatchEmitsNodeStateForEveryMessage(t *testing.T) {
	fix := newFixture(t)
	stream := newFakeStream(context.Background())
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		return stream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_STARTING})
	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_NEEDS_LOGIN, AuthUrl: "https://login.example/a"})
	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_RUNNING, IsLoginFinished: true})
	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_STOPPED, ErrorMessage: "节点已停止"})
	fix.emitter.waitForCount(t, EventNodeState, 4)

	assert.Equal(t, []any{
		NodeStateEvent{State: "starting"},
		NodeStateEvent{State: "needs-login", AuthURL: "https://login.example/a"},
		NodeStateEvent{State: "running", IsLoginFinished: true},
		NodeStateEvent{State: "stopped", ErrorMessage: "节点已停止"},
	}, fix.emitter.getNamed(EventNodeState))
	assert.Empty(t, fix.emitter.getNamed(EventServiceStatus), "流正常时不推送服务状态")
}

func TestWatchStreamErrorEmitsUnavailableAndReconnects(t *testing.T) {
	fix := newFixture(t)
	secondStream := newFakeStream(context.Background())
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		if callCount == 1 {
			firstStream := newFakeStream(ctx)
			firstStream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_RUNNING})
			firstStream.finish(errors.New("连接被重置"))

			return firstStream, nil
		}

		secondStream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_RUNNING})

		return secondStream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))
	fix.emitter.waitForCount(t, EventNodeState, 2)

	assert.Equal(t, []string{
		EventNodeState,
		EventServiceStatus,
		EventServiceStatus,
		EventNodeState,
	}, fix.emitter.getNames())
	assert.Equal(t, []any{
		ServiceStatusEvent{IsAvailable: false, Message: unavailableMessage},
		ServiceStatusEvent{IsAvailable: true},
	}, fix.emitter.getNamed(EventServiceStatus))
	assert.Equal(t, []time.Duration{watchInitialBackoff}, fix.getDelays())
	assert.Equal(t, 2, fix.discoveryReads, "每次重连都重新读取发现文件")
}

func TestWatchNormalStreamEndEmitsUnavailable(t *testing.T) {
	fix := newFixture(t)
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		stream := newFakeStream(ctx)
		stream.finish(nil)

		return stream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))
	fix.emitter.waitForCount(t, EventServiceStatus, 1)

	assert.Equal(t, ServiceStatusEvent{IsAvailable: false, Message: unavailableMessage}, fix.emitter.getNamed(EventServiceStatus)[0])
}

func TestWatchBackoffDoublesAndCapsAtTenSeconds(t *testing.T) {
	fix := newFixture(t)
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		if callCount <= 7 {
			return nil, errors.New("连接被拒绝")
		}

		return newFakeStream(ctx), nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	require.Eventually(t, func() bool {
		return fix.local.getWatchCalls() >= 8
	}, testWait, testPollInterval)

	assert.Equal(t, []time.Duration{
		time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		10 * time.Second,
		10 * time.Second,
		10 * time.Second,
	}, fix.getDelays())
	assert.Len(t, fix.emitter.getNamed(EventServiceStatus), 1, "连续失败只在第一次推送不可用")
}

func TestWatchBackoffResetsAfterMessageReceived(t *testing.T) {
	fix := newFixture(t)
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		switch callCount {
		case 1, 2:
			return nil, errors.New("连接被拒绝")
		case 3:
			stream := newFakeStream(ctx)
			stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_RUNNING})
			stream.finish(errors.New("连接被重置"))

			return stream, nil
		default:
			return newFakeStream(ctx), nil
		}
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	require.Eventually(t, func() bool {
		return fix.local.getWatchCalls() >= 4
	}, testWait, testPollInterval)

	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second, time.Second}, fix.getDelays())
}

func TestWatchWithoutDiscoveryEmitsUnavailableThenRecovers(t *testing.T) {
	fix := newFixture(t)
	fix.discoveryError = errors.New("文件不存在")
	stream := newFakeStream(context.Background())
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		return stream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))
	fix.emitter.waitForCount(t, EventServiceStatus, 1)

	fix.mutex.Lock()
	fix.discoveryError = nil
	fix.mutex.Unlock()

	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_RUNNING})
	fix.emitter.waitForCount(t, EventServiceStatus, 2)

	assert.Equal(t, []any{
		ServiceStatusEvent{IsAvailable: false, Message: unavailableMessage},
		ServiceStatusEvent{IsAvailable: true},
	}, fix.emitter.getNamed(EventServiceStatus))
}

func TestServiceShutdownStopsLoopAndSuppressesEvents(t *testing.T) {
	fix := newFixture(t)
	stream := newFakeStream(context.Background())
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		return stream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_RUNNING})
	fix.emitter.waitForCount(t, EventNodeState, 1)

	done := make(chan error, 1)

	go func() {
		done <- fix.service.ServiceShutdown()
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(testWait):
		t.Fatal("ServiceShutdown 没有在限定时间内返回")
	}

	eventCount := len(fix.emitter.getEvents())
	watchCalls := fix.local.getWatchCalls()

	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_STOPPED})
	time.Sleep(50 * time.Millisecond)

	assert.Equal(t, eventCount, len(fix.emitter.getEvents()), "关闭后不再推送")
	assert.Equal(t, watchCalls, fix.local.getWatchCalls(), "关闭后不再重连")
}

func TestServiceShutdownDuringBackoffDoesNotEmit(t *testing.T) {
	fix := newFixture(t)
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		return nil, errors.New("连接被拒绝")
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))
	fix.emitter.waitForCount(t, EventServiceStatus, 1)

	require.NoError(t, fix.service.ServiceShutdown())

	eventCount := len(fix.emitter.getEvents())
	watchCalls := fix.local.getWatchCalls()
	time.Sleep(50 * time.Millisecond)

	assert.Equal(t, eventCount, len(fix.emitter.getEvents()))
	assert.Equal(t, watchCalls, fix.local.getWatchCalls())
}

func TestServiceShutdownWaitsForInFlightEmit(t *testing.T) {
	var emitter *blockingEmitter

	fix := newFixtureWithOptions(t, func(options *Options) {
		emitter = newBlockingEmitter(options.Emitter, EventNodeState)
		options.Emitter = emitter
	})
	stream := newFakeStream(context.Background())
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		return stream, nil
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	stream.push(&desklinkv1.WatchNodeStateResponse{State: desklinkv1.NodeState_NODE_STATE_RUNNING})
	waitForClosed(t, emitter.entered, "节点状态事件没有开始推送")

	shutdownDone := make(chan struct{})

	go func() {
		_ = fix.service.ServiceShutdown()
		close(shutdownDone)
	}()

	var eventCount int

	select {
	case <-shutdownDone:
		eventCount = len(fix.emitter.getEvents())
		close(emitter.release)
	case <-time.After(inFlightEmitHold):
		close(emitter.release)
		waitForClosed(t, shutdownDone, "推送放行后 ServiceShutdown 没有返回")
		eventCount = len(fix.emitter.getEvents())
	}

	waitForClosed(t, emitter.left, "被拦住的推送没有结束")

	assert.Equal(t, eventCount, len(fix.emitter.getEvents()), "ServiceShutdown 返回后不再推送事件")
}

func TestServiceStartupContextCancelStopsLoop(t *testing.T) {
	fix := newFixture(t)
	startupCtx, cancel := context.WithCancel(context.Background())

	require.NoError(t, fix.service.ServiceStartup(startupCtx, applicationServiceOptions()))
	require.Eventually(t, func() bool {
		return fix.local.getWatchCalls() >= 1
	}, testWait, testPollInterval)

	cancel()

	done := make(chan struct{})

	go func() {
		fix.service.tasks.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("应用上下文取消后监视循环没有退出")
	}
}

func TestWatchLoopRecoversFromPanic(t *testing.T) {
	fix := newFixture(t)
	fix.local.watchFunc = func(ctx context.Context, callCount int) (NodeStateStream, error) {
		panic("流实现异常")
	}

	require.NoError(t, fix.service.ServiceStartup(context.Background(), applicationServiceOptions()))

	done := make(chan struct{})

	go func() {
		fix.service.tasks.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(testWait):
		t.Fatal("panic 后监视任务没有结束")
	}
}
