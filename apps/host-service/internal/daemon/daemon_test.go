// desk-link 后台服务运行主流程的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-10

package daemon

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeTailnetNode 记录启停调用并推送预设的状态事件。
type fakeTailnetNode struct {
	mu         sync.Mutex
	startErr   error
	watchErr   error
	stopErr    error
	events     chan tailnet.StateEvent
	startCount int
	stopCount  int
	// watchCalled 在首次调用 WatchState 时关闭，Run 在被控端串流启动流程结束后才订阅状态
	watchCalled chan struct{}
	watchOnce   sync.Once
}

func newFakeTailnetNode() *fakeTailnetNode {
	return &fakeTailnetNode{
		events:      make(chan tailnet.StateEvent, 8),
		watchCalled: make(chan struct{}),
	}
}

func (node *fakeTailnetNode) Start(_ context.Context) error {
	node.mu.Lock()
	defer node.mu.Unlock()

	node.startCount++

	return node.startErr
}

func (node *fakeTailnetNode) Stop() error {
	node.mu.Lock()
	defer node.mu.Unlock()

	node.stopCount++

	return node.stopErr
}

func (node *fakeTailnetNode) WatchState(_ context.Context) (<-chan tailnet.StateEvent, error) {
	node.watchOnce.Do(func() {
		close(node.watchCalled)
	})

	if node.watchErr != nil {
		return nil, node.watchErr
	}

	return node.events, nil
}

func (node *fakeTailnetNode) getStopCount() int {
	node.mu.Lock()
	defer node.mu.Unlock()

	return node.stopCount
}

func newTestOptions(node *fakeTailnetNode, capturedConfig *tailnet.Config) Options {
	return Options{
		TailnetConfig: tailnet.Config{Hostname: "work-mac", StateDir: "/tmp/desklink/tailnet"},
		NewTailnetNode: func(config tailnet.Config) (TailnetNode, error) {
			if capturedConfig != nil {
				*capturedConfig = config
			}

			return node, nil
		},
	}
}

func runUntilCanceled(t *testing.T, node *fakeTailnetNode, output *bytes.Buffer, prepare func()) {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(output, nil))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- Run(ctx, logger, newTestOptions(node, nil))
	}()

	if prepare != nil {
		prepare()
	}

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("取消 ctx 后 Run 没有在 2 秒内退出")
	}
}

func TestRunStopsWhenContextCanceled(t *testing.T) {
	var output bytes.Buffer
	node := newFakeTailnetNode()

	runUntilCanceled(t, node, &output, nil)

	assert.Contains(t, output.String(), "desk-link 服务已启动")
	assert.Contains(t, output.String(), "desk-link 服务已停止")
	assert.Equal(t, 1, node.startCount)
	assert.Equal(t, 1, node.getStopCount())
}

func TestRunPassesConfigAndLoggerToTailnetNode(t *testing.T) {
	var output bytes.Buffer
	var capturedConfig tailnet.Config
	node := newFakeTailnetNode()
	logger := slog.New(slog.NewTextHandler(&output, nil))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, Run(ctx, logger, newTestOptions(node, &capturedConfig)))

	assert.Equal(t, "work-mac", capturedConfig.Hostname)
	assert.Equal(t, "/tmp/desklink/tailnet", capturedConfig.StateDir)
	assert.Same(t, logger, capturedConfig.Logger)
}

func TestRunLogsTailnetStateWithoutLoginURL(t *testing.T) {
	var output bytes.Buffer
	node := newFakeTailnetNode()
	secretURL := "https://login.tailscale.com/a/secret-token"

	runUntilCanceled(t, node, &output, func() {
		node.events <- tailnet.StateEvent{State: tailnet.LoginStateNeedsLogin}
		node.events <- tailnet.StateEvent{AuthURL: secretURL}
		node.events <- tailnet.StateEvent{IsLoginFinished: true}
		node.events <- tailnet.StateEvent{State: tailnet.LoginStateRunning}
		node.events <- tailnet.StateEvent{ErrMessage: "控制服务器拒绝"}

		deadline := time.Now().Add(2 * time.Second)

		for len(node.events) > 0 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}

		time.Sleep(20 * time.Millisecond)
	})

	assert.Contains(t, output.String(), "state=needs-login")
	assert.Contains(t, output.String(), "state=running")
	assert.Contains(t, output.String(), "tailnet 需要登录")
	assert.Contains(t, output.String(), "tailnet 登录完成")
	assert.Contains(t, output.String(), "控制服务器拒绝")
	assert.NotContains(t, output.String(), secretURL)
	assert.NotContains(t, output.String(), "secret-token")
}

func TestRunReturnsErrorWhenNodeCreationFails(t *testing.T) {
	createErr := errors.New("状态目录无效")
	options := Options{
		NewTailnetNode: func(_ tailnet.Config) (TailnetNode, error) {
			return nil, createErr
		},
	}

	err := Run(context.Background(), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), options)

	require.ErrorIs(t, err, createErr)
	assert.Contains(t, err.Error(), "创建 tailnet 节点失败")
}

func TestRunReturnsErrorWhenNodeStartFails(t *testing.T) {
	node := newFakeTailnetNode()
	node.startErr = errors.New("tsnet 启动失败")

	err := Run(context.Background(), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), newTestOptions(node, nil))

	require.ErrorIs(t, err, node.startErr)
	assert.Equal(t, 0, node.getStopCount())
}

func TestRunStopsNodeWhenWatchStateFails(t *testing.T) {
	node := newFakeTailnetNode()
	node.watchErr = errors.New("订阅失败")

	err := Run(context.Background(), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), newTestOptions(node, nil))

	require.ErrorIs(t, err, node.watchErr)
	assert.Equal(t, 1, node.getStopCount())
}

func TestRunLogsStopFailureAndStillReturnsNil(t *testing.T) {
	var output bytes.Buffer
	node := newFakeTailnetNode()
	node.stopErr = errors.New("关闭超时")

	runUntilCanceled(t, node, &output, nil)

	assert.Contains(t, output.String(), "停止 tailnet 节点失败")
}

func TestRunWaitsForCancelWhenEventStreamEnds(t *testing.T) {
	var output bytes.Buffer
	node := newFakeTailnetNode()
	logger := slog.New(slog.NewTextHandler(&output, nil))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- Run(ctx, logger, newTestOptions(node, nil))
	}()

	close(node.events)

	select {
	case err := <-done:
		t.Fatalf("事件流结束后 Run 不应在 ctx 取消前退出，返回: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("取消 ctx 后 Run 没有退出")
	}
}

// fakeAppWatch 记录启动与退出，Run 阻塞到 ctx 取消或返回预设错误。
type fakeAppWatch struct {
	mu       sync.Mutex
	runErr   error
	started  chan struct{}
	exited   bool
	runCount int
}

func newFakeAppWatch(runErr error) *fakeAppWatch {
	return &fakeAppWatch{runErr: runErr, started: make(chan struct{}, 1)}
}

func (watch *fakeAppWatch) Run(ctx context.Context) error {
	watch.mu.Lock()
	watch.runCount++
	watch.mu.Unlock()

	watch.started <- struct{}{}

	defer func() {
		watch.mu.Lock()
		watch.exited = true
		watch.mu.Unlock()
	}()

	if watch.runErr != nil {
		return watch.runErr
	}

	<-ctx.Done()

	return nil
}

func (watch *fakeAppWatch) hasExited() bool {
	watch.mu.Lock()
	defer watch.mu.Unlock()

	return watch.exited
}

func TestRunStartsAppWatchAndWaitsForItToExit(t *testing.T) {
	var output bytes.Buffer
	node := newFakeTailnetNode()
	watch := newFakeAppWatch(nil)
	options := newTestOptions(node, nil)
	options.AppWatch = watch
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- Run(ctx, slog.New(slog.NewTextHandler(&output, nil)), options)
	}()

	select {
	case <-watch.started:
	case <-time.After(2 * time.Second):
		t.Fatal("Run 没有启动应用包监视")
	}

	assert.False(t, watch.hasExited())

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("取消 ctx 后 Run 没有退出")
	}

	assert.True(t, watch.hasExited())
}

func TestRunKeepsRunningWhenAppWatchFails(t *testing.T) {
	var output bytes.Buffer
	node := newFakeTailnetNode()
	watch := newFakeAppWatch(errors.New("监视失败"))
	options := newTestOptions(node, nil)
	options.AppWatch = watch
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	logger := slog.New(slog.NewTextHandler(&syncWriter{buffer: &output}, nil))

	go func() {
		done <- Run(ctx, logger, options)
	}()

	<-watch.started

	select {
	case err := <-done:
		t.Fatalf("监视返回错误后 Run 不应退出，返回: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("取消 ctx 后 Run 没有退出")
	}

	assert.Contains(t, output.String(), "应用包监视异常退出，服务继续运行")
	assert.Equal(t, 1, node.getStopCount())
}

func TestRunWithoutAppWatchStartsNothing(t *testing.T) {
	var output bytes.Buffer
	node := newFakeTailnetNode()

	runUntilCanceled(t, node, &output, nil)

	assert.Contains(t, output.String(), "desk-link 服务已启动")
}

// syncWriter 串行化写入，避免日志 goroutine 与测试读取竞争。
type syncWriter struct {
	mu     sync.Mutex
	buffer *bytes.Buffer
}

func (writer *syncWriter) Write(content []byte) (int, error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()

	return writer.buffer.Write(content)
}
