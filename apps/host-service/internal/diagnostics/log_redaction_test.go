// 验证日志脱敏结果复用的边界、并发与输出一致性
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package diagnostics

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/redact"
)

type redactionTestResult struct {
	output string
	err    error
}

type redactionWaitContext struct {
	context.Context
	waiting chan struct{}
	once    sync.Once
}

func (ctx *redactionWaitContext) Done() <-chan struct{} {
	ctx.once.Do(func() {
		close(ctx.waiting)
	})

	return ctx.Context.Done()
}

func TestLogRedactionCacheCombinesIdenticalRequests(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	cache := newLogRedactionCache()
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() {
			close(releaseFirst)
		})
	}
	defer release()
	var calls atomic.Int32
	cache.redactText = func(content string) string {
		if calls.Add(1) == 1 {
			close(firstStarted)

			select {
			case <-releaseFirst:
			case <-ctx.Done():
			}
		}

		return redact.RedactText(content)
	}

	content := []byte("device=work-mac code=654321 owner@example.com")
	expected := redact.RedactText(string(content))
	first := requestTestRedaction(cache, ctx, content)
	awaitRedactionSignal(t, ctx, firstStarted)
	followerCtx := &redactionWaitContext{Context: ctx, waiting: make(chan struct{})}
	second := requestTestRedaction(cache, followerCtx, content)
	awaitRedactionSignal(t, ctx, followerCtx.waiting)
	assert.EqualValues(t, 1, calls.Load())

	release()

	for _, result := range []<-chan redactionTestResult{first, second} {
		redacted := receiveTestRedaction(t, ctx, result)
		require.NoError(t, redacted.err)
		assert.Equal(t, expected, redacted.output)
	}

	assert.EqualValues(t, 1, calls.Load())
}

func TestLogRedactionCacheCancelsWithoutRetainingUnfinishedResults(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	leaderCtx, cancelLeader := context.WithCancel(ctx)
	defer cancelLeader()

	cache := newLogRedactionCache()
	cache.maxPending = 1
	firstStarted := make(chan struct{})
	var calls atomic.Int32
	cache.redactText = func(content string) string {
		if calls.Add(1) == 1 {
			close(firstStarted)
			<-leaderCtx.Done()
		}

		return redact.RedactText(content)
	}

	content := []byte("pin=123456")
	first := requestTestRedaction(cache, leaderCtx, content)
	awaitRedactionSignal(t, ctx, firstStarted)

	waitCtx, cancelWait := context.WithCancel(ctx)
	defer cancelWait()

	waiting := &redactionWaitContext{Context: waitCtx, waiting: make(chan struct{})}
	different := requestTestRedaction(cache, waiting, []byte("token=abcdefgh"))
	awaitRedactionSignal(t, ctx, waiting.waiting)

	cache.mutex.Lock()
	pendingCount := len(cache.pendingRedactions)
	cache.mutex.Unlock()
	require.Equal(t, 1, pendingCount)

	cancelWait()
	assert.ErrorIs(t, receiveTestRedaction(t, ctx, different).err, context.Canceled)
	assert.EqualValues(t, 1, calls.Load())

	cancelLeader()
	assert.ErrorIs(t, receiveTestRedaction(t, ctx, first).err, context.Canceled)
	require.Empty(t, cache.pendingRedactions)
	require.Empty(t, cache.cachedRedactions)

	output, err := cache.getRedactedLog(ctx, content)
	require.NoError(t, err)
	assert.Equal(t, "pin=***", output)
	assert.EqualValues(t, 2, calls.Load())
}

func TestLogRedactionCacheReleasesFlightAfterFailedComputation(t *testing.T) {
	cache := newLogRedactionCache()
	cache.redactText = func(string) string {
		panic("测试脱敏失败")
	}
	content := []byte("token=abcdefgh")

	require.Panics(t, func() {
		_, _ = cache.getRedactedLog(t.Context(), content)
	})

	require.Empty(t, cache.pendingRedactions)
	require.Empty(t, cache.cachedRedactions)

	cache.redactText = redact.RedactText
	output, err := cache.getRedactedLog(t.Context(), content)
	require.NoError(t, err)
	assert.Equal(t, "token=***", output)
}

func TestLogRedactionCacheLimitsEntriesAndBytes(t *testing.T) {
	for _, scenario := range []struct {
		name       string
		maxEntries int
		maxBytes   int
	}{
		{
			name:       "条数",
			maxEntries: 1,
			maxBytes:   20,
		},

		{
			name:       "字节",
			maxEntries: 3,
			maxBytes:   6,
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			cache := newLogRedactionCache()
			cache.maxEntries = scenario.maxEntries
			cache.maxBytes = scenario.maxBytes
			var calls int
			cache.redactText = func(content string) string {
				calls++

				return content
			}

			for _, content := range []string{"first", "second", "second", "first"} {
				output, err := cache.getRedactedLog(t.Context(), []byte(content))
				require.NoError(t, err)
				assert.Equal(t, content, output)
				assert.LessOrEqual(t, len(cache.cachedRedactions), scenario.maxEntries)
				assert.LessOrEqual(t, cache.retainedBytes, scenario.maxBytes)
			}

			assert.Equal(t, 3, calls)
		})
	}
}

func TestLogRedactionCacheSkipsOversizedInputOrOutput(t *testing.T) {
	cache := newLogRedactionCache()
	cache.maxEntryBytes = 6
	cache.redactText = redact.RedactText

	for _, content := range []string{"pin=123456", "pin=x"} {
		output, err := cache.getRedactedLog(t.Context(), []byte(content))
		require.NoError(t, err)
		assert.Equal(t, "pin=***", output)
		assert.Empty(t, cache.cachedRedactions)
		assert.Empty(t, cache.pendingRedactions)
	}
}

func FuzzLogRedactionCacheMatchesWholeInput(fuzz *testing.F) {
	for _, example := range []string{
		"code=654321 owner@example.com 100.64.1.23 fd7a:115c:a1e0::1234 127.0.0.1:47980",
		"-----BEGIN PRIVATE KEY-----\nsynthetic key\n-----END PRIVATE KEY-----\ncontinue",
		"prefix \xff\x00 pin=\"first\\\"second\"\ntoken=next",
		"-----BEGIN PRIVATE KEY-----\nunterminated",
		"\r\n127.0.0.1:47980 code=654321\r\n",
		"",
	} {
		fuzz.Add(example)
	}

	fuzz.Fuzz(func(t *testing.T, content string) {
		const maximumFuzzBytes = 8 << 10
		if len(content) > maximumFuzzBytes {
			t.Skip("限定传给日志脱敏的模糊输入大小")
		}

		cache := newLogRedactionCache()
		expected := redact.RedactText(content)
		for range 2 {
			output, err := cache.getRedactedLog(t.Context(), []byte(content))
			require.NoError(t, err)
			require.Equal(t, expected, output)
		}
	})
}

func requestTestRedaction(cache *logRedactionCache, ctx context.Context, content []byte) <-chan redactionTestResult {
	result := make(chan redactionTestResult, 1)
	go func() {
		output, err := cache.getRedactedLog(ctx, content)
		result <- redactionTestResult{output: output, err: err}
	}()

	return result
}

func awaitRedactionSignal(t *testing.T, ctx context.Context, signal <-chan struct{}) {
	t.Helper()

	select {
	case <-signal:
	case <-ctx.Done():
		t.Fatal("未收到脱敏请求的同步信号")
	}
}

func receiveTestRedaction(t *testing.T, ctx context.Context, result <-chan redactionTestResult) redactionTestResult {
	t.Helper()

	select {
	case completed := <-result:
		return completed
	case <-ctx.Done():
		t.Fatal("未收到脱敏结果")

		return redactionTestResult{}
	}
}
