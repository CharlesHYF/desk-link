// 串行自动配对提交器的单元测试
// 创建日期：2026-12-05
// 修改日期：2026-12-11

package pairing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
)

// testWait 是等待异步结果的上限，只在测试失败时才会耗尽。
const testWait = 2 * time.Second

// shortWait 用于确认某件事在这段时间内没有发生。
const shortWait = 50 * time.Millisecond

// testSessionID 是测试中默认使用的会话编号。
const testSessionID = "session-1"

// fakeSunshine 是可编排的假 Sunshine 客户端，记录调用与并发数。
type fakeSunshine struct {
	mu            sync.Mutex
	listCallCount int
	submitted     []sunshine.SubmitPinRequest
	activeCount   int
	maxActive     int
	listFunc      func(callIndex int) ([]sunshine.PendingPairing, error)
	isListBlocked bool
	// blockFromCall 大于 0 时，从该次查询起阻塞到 ctx 结束，模拟超时瞬间仍在进行的查询。
	blockFromCall int
	submitFunc    func(ctx context.Context, request sunshine.SubmitPinRequest) error
}

func (fake *fakeSunshine) ListPendingPairings(ctx context.Context) ([]sunshine.PendingPairing, error) {
	fake.mu.Lock()
	fake.listCallCount++
	callIndex := fake.listCallCount
	listFunc := fake.listFunc
	isListBlocked := fake.isListBlocked || (fake.blockFromCall > 0 && callIndex >= fake.blockFromCall)
	fake.mu.Unlock()

	if isListBlocked {
		<-ctx.Done()

		return nil, ctx.Err()
	}

	if listFunc == nil {
		return nil, nil
	}

	return listFunc(callIndex)
}

func (fake *fakeSunshine) SubmitPin(ctx context.Context, request sunshine.SubmitPinRequest) error {
	fake.mu.Lock()
	fake.activeCount++
	if fake.activeCount > fake.maxActive {
		fake.maxActive = fake.activeCount
	}
	fake.submitted = append(fake.submitted, request)
	fake.mu.Unlock()

	defer func() {
		fake.mu.Lock()
		fake.activeCount--
		fake.mu.Unlock()
	}()

	if fake.submitFunc == nil {
		return nil
	}

	return fake.submitFunc(ctx, request)
}

func (fake *fakeSunshine) getListCallCount() int {
	fake.mu.Lock()
	defer fake.mu.Unlock()

	return fake.listCallCount
}

func (fake *fakeSunshine) getSubmitted() []sunshine.SubmitPinRequest {
	fake.mu.Lock()
	defer fake.mu.Unlock()

	return append([]sunshine.SubmitPinRequest(nil), fake.submitted...)
}

func (fake *fakeSunshine) getMaxActive() int {
	fake.mu.Lock()
	defer fake.mu.Unlock()

	return fake.maxActive
}

func newTestSubmitter(fake *fakeSunshine, timeout time.Duration) *Submitter {
	return NewSubmitter(func() (SunshineClient, error) {
		return fake, nil
	}, Options{Timeout: timeout, PollInterval: time.Millisecond})
}

func pendingOf(pairingIDs ...string) []sunshine.PendingPairing {
	pairings := make([]sunshine.PendingPairing, 0, len(pairingIDs))
	for _, pairingID := range pairingIDs {
		pairings = append(pairings, sunshine.PendingPairing{PairingID: pairingID})
	}

	return pairings
}

// recordBaseline 以指定的已有 pairing_id 为会话记录基线，记录后恢复假 Sunshine 的查询编排与计数。
func recordBaseline(submitter *Submitter, fake *fakeSunshine, sessionID string, existingIDs ...string) {
	fake.mu.Lock()
	originalListFunc := fake.listFunc
	fake.listFunc = func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf(existingIDs...), nil
	}
	fake.mu.Unlock()

	submitter.RecordExistingPairings(context.Background(), sessionID)

	fake.mu.Lock()
	fake.listFunc = originalListFunc
	fake.listCallCount = 0
	fake.mu.Unlock()
}

func TestNewSubmitterUsesDefaultOptions(t *testing.T) {
	submitter := NewSubmitter(nil, Options{})

	assert.Equal(t, 30*time.Second, submitter.timeout)
	assert.Equal(t, 500*time.Millisecond, submitter.pollInterval)

	custom := NewSubmitter(nil, Options{Timeout: time.Second, PollInterval: time.Millisecond})
	assert.Equal(t, time.Second, custom.timeout)
	assert.Equal(t, time.Millisecond, custom.pollInterval)
}

func TestSubmitPairingPinRejectsInvalidRequest(t *testing.T) {
	testCases := []struct {
		name       string
		pin        string
		clientName string
	}{
		{name: "PIN 为空", pin: "", clientName: "Control Mac"},
		{name: "PIN 3 位", pin: "123", clientName: "Control Mac"},
		{name: "PIN 5 位", pin: "12345", clientName: "Control Mac"},
		{name: "PIN 含字母", pin: "12a4", clientName: "Control Mac"},
		{name: "PIN 含空白", pin: " 123", clientName: "Control Mac"},
		{name: "PIN 为全角数字", pin: "１２３４", clientName: "Control Mac"},
		{name: "客户端名为空", pin: "1234", clientName: ""},
		{name: "客户端名只有空白", pin: "1234", clientName: " \t "},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fake := &fakeSunshine{}
			submitter := newTestSubmitter(fake, time.Second)

			err := submitter.SubmitPairingPin(context.Background(), testSessionID, testCase.pin, testCase.clientName, "")

			require.ErrorIs(t, err, ErrInvalidPairingRequest)
			assert.Zero(t, fake.getListCallCount())
		})
	}
}

func TestSubmitPairingPinReturnsUnavailableWhenSourceFails(t *testing.T) {
	sourceErr := errors.New("sunshine 未启动")
	submitter := NewSubmitter(func() (SunshineClient, error) {
		return nil, sourceErr
	}, Options{Timeout: time.Second, PollInterval: time.Millisecond})

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.ErrorIs(t, err, ErrSunshineUnavailable)
	assert.ErrorIs(t, err, sourceErr)

	// 失败后锁已释放，换成可用客户端后能继续配对。
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("p1"), nil
	}}
	submitter.source = func() (SunshineClient, error) {
		return fake, nil
	}
	recordBaseline(submitter, fake, testSessionID)
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", ""))
}

func TestSubmitPairingPinReturnsUnavailableWhenSourceMissing(t *testing.T) {
	missing := NewSubmitter(nil, Options{})
	require.ErrorIs(t, missing.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", ""), ErrSunshineUnavailable)

	nilClient := NewSubmitter(func() (SunshineClient, error) {
		return nil, nil
	}, Options{})
	require.ErrorIs(t, nilClient.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", ""), ErrSunshineUnavailable)
}

func TestSubmitPairingPinSubmitsWhenPairingAppearsOnNthPoll(t *testing.T) {
	const appearOnCall = 4
	fake := &fakeSunshine{listFunc: func(callIndex int) ([]sunshine.PendingPairing, error) {
		if callIndex < appearOnCall {
			return nil, nil
		}

		return pendingOf("pairing-1"), nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "4321", "  Control Mac  ", "")

	require.NoError(t, err)
	assert.Equal(t, appearOnCall, fake.getListCallCount())
	assert.Equal(t, []sunshine.SubmitPinRequest{{PairingID: "pairing-1", PIN: "4321", Name: "Control Mac"}}, fake.getSubmitted())
}

func TestSubmitPairingPinSkipsSubmittedPairingIDs(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("pairing-1"), nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), testSessionID, "1111", "Control Mac", ""))

	// 第二次列表里仍有被放弃的 pairing-1，只有 pairing-2 出现后才提交。
	recordBaseline(submitter, fake, testSessionID)
	fake.mu.Lock()
	fake.listCallCount = 0
	fake.listFunc = func(callIndex int) ([]sunshine.PendingPairing, error) {
		if callIndex < 3 {
			return pendingOf("pairing-1"), nil
		}

		return pendingOf("pairing-1", "pairing-2"), nil
	}
	fake.mu.Unlock()

	require.NoError(t, submitter.SubmitPairingPin(context.Background(), testSessionID, "2222", "Control Mac", ""))

	submitted := fake.getSubmitted()
	require.Len(t, submitted, 2)
	assert.Equal(t, "pairing-1", submitted[0].PairingID)
	assert.Equal(t, "pairing-2", submitted[1].PairingID)
	assert.Equal(t, 3, fake.getListCallCount())
}

func TestSubmitPairingPinPicksLastPendingPairing(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("old-1", "old-2", "latest"), nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)

	require.NoError(t, submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", ""))

	submitted := fake.getSubmitted()
	require.Len(t, submitted, 1)
	assert.Equal(t, "latest", submitted[0].PairingID)
}

func TestSubmitPairingPinIgnoresEmptyPairingID(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("pairing-1", ""), nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)

	require.NoError(t, submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", ""))

	assert.Equal(t, "pairing-1", fake.getSubmitted()[0].PairingID)
}

func TestSubmitPairingPinRetriesTransientListErrors(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(callIndex int) ([]sunshine.PendingPairing, error) {
		if callIndex < 3 {
			return nil, errors.New("连接被拒绝")
		}

		return pendingOf("pairing-1"), nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)

	require.NoError(t, submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", ""))

	assert.Equal(t, 3, fake.getListCallCount())
}

func TestSubmitPairingPinReturnsSubmitError(t *testing.T) {
	submitErr := errors.New("sunshine 拒绝了 PIN")
	fake := &fakeSunshine{
		listFunc: func(int) ([]sunshine.PendingPairing, error) {
			return pendingOf("pairing-1"), nil
		},
		submitFunc: func(context.Context, sunshine.SubmitPinRequest) error {
			return submitErr
		},
	}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.ErrorIs(t, err, submitErr)
	assert.NotErrorIs(t, err, ErrPairingTimeout)
	assert.Len(t, fake.getSubmitted(), 1)

	// 失败后锁已释放，且失败的 pairing_id 不再被选中。
	fake.mu.Lock()
	fake.submitFunc = nil
	fake.listFunc = func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("pairing-1", "pairing-2"), nil
	}
	fake.mu.Unlock()
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", ""))
	assert.Equal(t, "pairing-2", fake.getSubmitted()[1].PairingID)
}

func TestSubmitPairingPinTimesOutWhenNoPairingAppears(t *testing.T) {
	listErr := errors.New("连接被拒绝")
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return nil, listErr
	}}
	submitter := newTestSubmitter(fake, 50*time.Millisecond)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.ErrorIs(t, err, ErrPairingTimeout)
	assert.ErrorIs(t, err, listErr)
	assert.Empty(t, fake.getSubmitted())

	// 超时后锁已释放，下一次配对不会被卡住。
	fake.mu.Lock()
	fake.listFunc = func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("pairing-1"), nil
	}
	fake.mu.Unlock()
	recordBaseline(submitter, fake, testSessionID)
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", ""))
}

func TestSubmitPairingPinKeepsListErrorWhenInFlightQueryIsCancelled(t *testing.T) {
	listErr := errors.New("接口返回失败")
	fake := &fakeSunshine{
		blockFromCall: 2,
		listFunc: func(int) ([]sunshine.PendingPairing, error) {
			return nil, listErr
		},
	}
	submitter := newTestSubmitter(fake, 50*time.Millisecond)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.ErrorIs(t, err, ErrPairingTimeout)
	require.ErrorIs(t, err, listErr)
	assert.NotErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, fake.getSubmitted())
}

func TestSubmitPairingPinTimesOutWhenSubmitHangs(t *testing.T) {
	fake := &fakeSunshine{
		listFunc: func(int) ([]sunshine.PendingPairing, error) {
			return pendingOf("pairing-1"), nil
		},
		submitFunc: func(ctx context.Context, _ sunshine.SubmitPinRequest) error {
			<-ctx.Done()

			return ctx.Err()
		},
	}
	submitter := newTestSubmitter(fake, 50*time.Millisecond)
	recordBaseline(submitter, fake, testSessionID)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.ErrorIs(t, err, ErrPairingTimeout)
}

func TestSubmitPairingPinReturnsCancelWhenCallerCancelsWhilePolling(t *testing.T) {
	fake := &fakeSunshine{}
	submitter := newTestSubmitter(fake, testWait)
	ctx, cancel := context.WithCancel(context.Background())
	resultCh := make(chan error, 1)

	go func() {
		resultCh <- submitter.SubmitPairingPin(ctx, testSessionID, "1234", "Control Mac", "")
	}()

	require.Eventually(t, func() bool {
		return fake.getListCallCount() > 0
	}, testWait, time.Millisecond)
	cancel()

	select {
	case err := <-resultCh:
		require.ErrorIs(t, err, context.Canceled)
		assert.NotErrorIs(t, err, ErrPairingTimeout)
	case <-time.After(testWait):
		t.Fatal("取消后没有及时返回")
	}
}

func TestSubmitPairingPinSerializesConcurrentRequests(t *testing.T) {
	firstEntered := make(chan struct{})
	secondEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	var submitCount atomic.Int32

	fake := &fakeSunshine{
		listFunc: func(int) ([]sunshine.PendingPairing, error) {
			return pendingOf("pairing-1", "pairing-2"), nil
		},
		submitFunc: func(_ context.Context, request sunshine.SubmitPinRequest) error {
			if submitCount.Add(1) == 1 {
				close(firstEntered)
				<-releaseFirst

				return nil
			}

			close(secondEntered)

			return nil
		},
	}
	submitter := newTestSubmitter(fake, testWait)
	firstResultCh := make(chan error, 1)
	secondResultCh := make(chan error, 1)
	recordBaseline(submitter, fake, "session-a")

	go func() {
		firstResultCh <- submitter.SubmitPairingPin(context.Background(), "session-a", "1111", "Mac A", "")
	}()
	<-firstEntered

	// 第一个请求持锁期间申请第二个会话，记录基线不等待配对锁。
	recordBaseline(submitter, fake, "session-b")

	go func() {
		secondResultCh <- submitter.SubmitPairingPin(context.Background(), "session-b", "2222", "Mac B", "")
	}()

	// 第一个请求持锁期间，第二个请求既不进入提交阶段，也不查询待配对。
	listCallCountBefore := fake.getListCallCount()
	select {
	case <-secondEntered:
		t.Fatal("第二个请求在第一个完成前进入了提交阶段")
	case <-time.After(shortWait):
	}
	assert.Equal(t, listCallCountBefore, fake.getListCallCount())

	close(releaseFirst)
	require.NoError(t, <-firstResultCh)
	select {
	case <-secondEntered:
	case <-time.After(testWait):
		t.Fatal("第一个请求完成后第二个请求没有继续")
	}
	require.NoError(t, <-secondResultCh)

	assert.Equal(t, 1, fake.getMaxActive())
	submitted := fake.getSubmitted()
	require.Len(t, submitted, 2)
	assert.Equal(t, "Mac A", submitted[0].Name)
	assert.Equal(t, "Mac B", submitted[1].Name)
}

func TestSubmitPairingPinReturnsImmediatelyWhenQueuedContextCanceled(t *testing.T) {
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	var submitCount atomic.Int32

	fake := &fakeSunshine{
		listFunc: func(int) ([]sunshine.PendingPairing, error) {
			return pendingOf("pairing-1", "pairing-2", "pairing-3"), nil
		},
		submitFunc: func(context.Context, sunshine.SubmitPinRequest) error {
			if submitCount.Add(1) == 1 {
				close(firstEntered)
				<-releaseFirst
			}

			return nil
		},
	}
	submitter := newTestSubmitter(fake, testWait)
	firstResultCh := make(chan error, 1)
	recordBaseline(submitter, fake, "session-a")

	go func() {
		firstResultCh <- submitter.SubmitPairingPin(context.Background(), "session-a", "1111", "Mac A", "")
	}()
	<-firstEntered

	queuedCtx, cancelQueued := context.WithCancel(context.Background())
	queuedResultCh := make(chan error, 1)
	go func() {
		queuedResultCh <- submitter.SubmitPairingPin(queuedCtx, testSessionID, "2222", "Mac B", "")
	}()

	// 等排队请求阻塞在锁上，再取消它。
	time.Sleep(shortWait)
	listCallCountBefore := fake.getListCallCount()
	cancelQueued()

	select {
	case err := <-queuedResultCh:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(testWait):
		t.Fatal("排队请求取消后没有立即返回")
	}
	assert.Equal(t, listCallCountBefore, fake.getListCallCount())

	// 被取消的排队请求不占锁，后续请求在第一个完成后正常提交。
	close(releaseFirst)
	require.NoError(t, <-firstResultCh)
	recordBaseline(submitter, fake, "session-c")
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), "session-c", "3333", "Mac C", ""))

	submitted := fake.getSubmitted()
	require.Len(t, submitted, 2)
	assert.Equal(t, "Mac A", submitted[0].Name)
	assert.Equal(t, "Mac C", submitted[1].Name)
}

func TestSubmitPairingPinRejectsCanceledContextEvenWhenLockIsFree(t *testing.T) {
	fake := &fakeSunshine{}
	submitter := newTestSubmitter(fake, testWait)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := submitter.SubmitPairingPin(ctx, testSessionID, "1234", "Control Mac", "")

	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, fake.getListCallCount())
}

// listStaleThenFresh 返回前 staleCallCount 次只有 stale、之后同时有 stale 与 fresh 的查询编排。
func listStaleThenFresh(staleCallCount int) func(int) ([]sunshine.PendingPairing, error) {
	return func(callIndex int) ([]sunshine.PendingPairing, error) {
		if callIndex <= staleCallCount {
			return pendingOf("stale"), nil
		}

		return pendingOf("stale", "fresh"), nil
	}
}

func TestSubmitPairingPinSkipsPairingExistingBeforeSession(t *testing.T) {
	fake := &fakeSunshine{listFunc: listStaleThenFresh(2)}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID, "stale")

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.NoError(t, err)
	assert.Equal(t, []sunshine.SubmitPinRequest{{PairingID: "fresh", PIN: "1234", Name: "Control Mac"}}, fake.getSubmitted())
	assert.Equal(t, 3, fake.getListCallCount())
}

func TestSubmitPairingPinSubmitsFreshOnFirstQueryWhenBaselineEmpty(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("fresh"), nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.NoError(t, err)
	assert.Equal(t, 1, fake.getListCallCount())
	assert.Equal(t, "fresh", fake.getSubmitted()[0].PairingID)
}

func TestSubmitPairingPinUsesFirstQueryAsBaselineWhenRecordFailed(t *testing.T) {
	recordErr := errors.New("连接被拒绝")
	fake := &fakeSunshine{listFunc: func(callIndex int) ([]sunshine.PendingPairing, error) {
		if callIndex == 1 {
			return nil, recordErr
		}

		return listStaleThenFresh(3)(callIndex)
	}}
	submitter := newTestSubmitter(fake, testWait)

	submitter.RecordExistingPairings(context.Background(), testSessionID)
	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.NoError(t, err)
	assert.Equal(t, 4, fake.getListCallCount())
	assert.Equal(t, []sunshine.SubmitPinRequest{{PairingID: "fresh", PIN: "1234", Name: "Control Mac"}}, fake.getSubmitted())
}

func TestSubmitPairingPinUsesFirstQueryAsBaselineWhenClientMissingAtRecord(t *testing.T) {
	fake := &fakeSunshine{listFunc: listStaleThenFresh(1)}
	isSourceAvailable := false
	submitter := NewSubmitter(func() (SunshineClient, error) {
		if !isSourceAvailable {
			return nil, errors.New("sunshine 未启动")
		}

		return fake, nil
	}, Options{Timeout: testWait, PollInterval: time.Millisecond})

	submitter.RecordExistingPairings(context.Background(), testSessionID)
	isSourceAvailable = true
	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.NoError(t, err)
	assert.Equal(t, "fresh", fake.getSubmitted()[0].PairingID)
}

func TestSubmitPairingPinUsesFirstQueryAsBaselineWhenSessionMismatch(t *testing.T) {
	fake := &fakeSunshine{listFunc: listStaleThenFresh(2)}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, "session-old")

	err := submitter.SubmitPairingPin(context.Background(), "session-new", "1234", "Control Mac", "")

	require.NoError(t, err)
	assert.Equal(t, []sunshine.SubmitPinRequest{{PairingID: "fresh", PIN: "1234", Name: "Control Mac"}}, fake.getSubmitted())
}

func TestSubmitPairingPinTimesOutWhenOnlyBaselinePairingRemains(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("stale"), nil
	}}
	submitter := newTestSubmitter(fake, 50*time.Millisecond)
	recordBaseline(submitter, fake, testSessionID, "stale")

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.ErrorIs(t, err, ErrPairingTimeout)
	assert.Empty(t, fake.getSubmitted())
}

func TestSubmitPairingPinTimesOutWhenBaselineMissingAndNoNewPairing(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("stale"), nil
	}}
	submitter := newTestSubmitter(fake, 50*time.Millisecond)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.ErrorIs(t, err, ErrPairingTimeout)
	assert.Empty(t, fake.getSubmitted())
}

func TestSubmitPairingPinClearsBaselineAfterSuccess(t *testing.T) {
	fake := &fakeSunshine{listFunc: listStaleThenFresh(0)}
	submitter := newTestSubmitter(fake, 50*time.Millisecond)
	recordBaseline(submitter, fake, testSessionID, "stale")
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", ""))

	assert.Nil(t, submitter.getBaseline(testSessionID))

	// 基线已清除，同一会话再次提交时以第一次查询为基线，没有新请求就超时。
	err := submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", "")

	require.ErrorIs(t, err, ErrPairingTimeout)
	assert.Len(t, fake.getSubmitted(), 1)
}

func TestSubmitPairingPinKeepsBaselineAfterSubmitFailure(t *testing.T) {
	fake := &fakeSunshine{
		listFunc: listStaleThenFresh(0),
		submitFunc: func(context.Context, sunshine.SubmitPinRequest) error {
			return errors.New("sunshine 拒绝了 PIN")
		},
	}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID, "stale")

	require.Error(t, submitter.SubmitPairingPin(context.Background(), testSessionID, "1234", "Control Mac", ""))

	assert.Contains(t, submitter.getBaseline(testSessionID), "stale")
}

func TestRecordExistingPairingsKeepsOnlyLatestSession(t *testing.T) {
	fake := &fakeSunshine{}
	submitter := newTestSubmitter(fake, testWait)

	recordBaseline(submitter, fake, "session-old", "stale-old")
	recordBaseline(submitter, fake, "session-new", "stale-new")

	assert.Nil(t, submitter.getBaseline("session-old"))
	assert.Contains(t, submitter.getBaseline("session-new"), "stale-new")
	assert.NotContains(t, submitter.getBaseline("session-new"), "stale-old")
}

func TestRecordExistingPairingsDoesNotWaitForPairingLock(t *testing.T) {
	fake := &fakeSunshine{}
	submitter := newTestSubmitter(fake, testWait)
	require.NoError(t, submitter.acquireLock(context.Background()))
	defer submitter.releaseLock()
	doneCh := make(chan struct{})

	go func() {
		recordBaseline(submitter, fake, testSessionID, "stale")
		close(doneCh)
	}()

	select {
	case <-doneCh:
	case <-time.After(testWait):
		t.Fatal("记录基线被配对锁阻塞")
	}
	assert.Contains(t, submitter.getBaseline(testSessionID), "stale")
}

func TestRecordExistingPairingsReturnsWhenQueryHangs(t *testing.T) {
	fake := &fakeSunshine{isListBlocked: true}
	submitter := newTestSubmitter(fake, testWait)
	ctx, cancel := context.WithTimeout(context.Background(), shortWait)
	defer cancel()
	doneCh := make(chan struct{})

	go func() {
		submitter.RecordExistingPairings(ctx, testSessionID)
		close(doneCh)
	}()

	select {
	case <-doneCh:
	case <-time.After(testWait):
		t.Fatal("查询无响应时记录基线没有按超时返回")
	}
	assert.Nil(t, submitter.getBaseline(testSessionID))
}

func TestRecordSubmittedKeepsLatestEntries(t *testing.T) {
	const extraCount = 5
	submitter := NewSubmitter(nil, Options{})

	for index := 0; index < maxSubmittedCount+extraCount; index++ {
		submitter.recordSubmitted(fmt.Sprintf("pairing-%d", index))
	}

	assert.Len(t, submitter.submittedOrder, maxSubmittedCount)
	assert.Len(t, submitter.submittedSet, maxSubmittedCount)
	assert.NotContains(t, submitter.submittedSet, "pairing-0")
	assert.NotContains(t, submitter.submittedSet, "pairing-4")
	assert.Contains(t, submitter.submittedSet, "pairing-5")
	assert.Contains(t, submitter.submittedSet, fmt.Sprintf("pairing-%d", maxSubmittedCount+extraCount-1))
}

// clientUniqueIDA 与 clientUniqueIDB 是两台控制端 Moonlight 的 uniqueid，两者的客户端名都是 roth。
const (
	clientUniqueIDA = "c10cd87664bb3d6c"
	clientUniqueIDB = "7e3a90b1d24f5c08"
)

// uniquePIN 是绑定测试提交的 PIN，日志断言据此确认 PIN 没有被写出。
const uniquePIN = "7395"

// pendingFor 创建带客户端 uniqueid 的 Moonlight 待配对请求，名称固定为 Moonlight v6.2.0 发送的 roth。
func pendingFor(pairingID string, uniqueID string) sunshine.PendingPairing {
	return sunshine.PendingPairing{PairingID: pairingID, Name: "roth", Address: "100.64.0.9", UniqueID: uniqueID}
}

// pendingQueue 模拟 Sunshine 的待配对列表，PIN 提交后对应请求从列表中消失。
type pendingQueue struct {
	mu       sync.Mutex
	pairings []sunshine.PendingPairing
}

func (queue *pendingQueue) set(pairings ...sunshine.PendingPairing) {
	queue.mu.Lock()
	defer queue.mu.Unlock()

	queue.pairings = append([]sunshine.PendingPairing(nil), pairings...)
}

func (queue *pendingQueue) list(int) ([]sunshine.PendingPairing, error) {
	queue.mu.Lock()
	defer queue.mu.Unlock()

	return append([]sunshine.PendingPairing(nil), queue.pairings...), nil
}

func (queue *pendingQueue) remove(_ context.Context, request sunshine.SubmitPinRequest) error {
	queue.mu.Lock()
	defer queue.mu.Unlock()

	var remaining []sunshine.PendingPairing
	for _, pending := range queue.pairings {
		if pending.PairingID == request.PairingID {
			continue
		}

		remaining = append(remaining, pending)
	}
	queue.pairings = remaining

	return nil
}

// captureLogs 把默认日志改写到缓冲区，测试结束时恢复。
func captureLogs(t *testing.T) *lockedLogBuffer {
	t.Helper()

	buffer := &lockedLogBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buffer, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})

	return buffer
}

// lockedLogBuffer 是可并发写入的日志缓冲区。
type lockedLogBuffer struct {
	mu     sync.Mutex
	buffer strings.Builder
}

func (locked *lockedLogBuffer) Write(content []byte) (int, error) {
	locked.mu.Lock()
	defer locked.mu.Unlock()

	return locked.buffer.Write(content)
}

func (locked *lockedLogBuffer) String() string {
	locked.mu.Lock()
	defer locked.mu.Unlock()

	return locked.buffer.String()
}

func TestSubmitPairingPinBindsConcurrentClientsByUniqueID(t *testing.T) {
	queue := &pendingQueue{}
	fake := &fakeSunshine{listFunc: queue.list, submitFunc: queue.remove}
	submitter := newTestSubmitter(fake, testWait)
	firstResultCh := make(chan error, 1)
	secondResultCh := make(chan error, 1)

	recordBaseline(submitter, fake, "session-a")
	go func() {
		firstResultCh <- submitter.SubmitPairingPin(context.Background(), "session-a", "1111", "Mac A", clientUniqueIDA)
	}()
	require.Eventually(t, func() bool {
		return fake.getListCallCount() > 0
	}, testWait, time.Millisecond)

	recordBaseline(submitter, fake, "session-b")
	go func() {
		secondResultCh <- submitter.SubmitPairingPin(context.Background(), "session-b", "2222", "Mac B", clientUniqueIDB)
	}()

	// B 的请求排在最后，按旧规则 A 会错拿 B 的请求。
	queue.set(pendingFor("pairing-a", clientUniqueIDA), pendingFor("pairing-b", clientUniqueIDB))

	require.NoError(t, <-firstResultCh)
	require.NoError(t, <-secondResultCh)
	assert.ElementsMatch(t, []sunshine.SubmitPinRequest{
		{PairingID: "pairing-a", PIN: "1111", Name: "Mac A"},
		{PairingID: "pairing-b", PIN: "2222", Name: "Mac B"},
	}, fake.getSubmitted())
}

func TestSubmitPairingPinSkipsBaselineRequestOfSameClient(t *testing.T) {
	queue := &pendingQueue{}
	queue.set(pendingFor("stale-a", clientUniqueIDA))
	fake := &fakeSunshine{listFunc: queue.list, submitFunc: queue.remove}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID, "stale-a")
	resultCh := make(chan error, 1)

	go func() {
		resultCh <- submitter.SubmitPairingPin(context.Background(), testSessionID, uniquePIN, "Control Mac", clientUniqueIDA)
	}()
	require.Eventually(t, func() bool {
		return fake.getListCallCount() > 2
	}, testWait, time.Millisecond)
	assert.Empty(t, fake.getSubmitted())

	queue.set(pendingFor("fresh-a", clientUniqueIDA), pendingFor("stale-a", clientUniqueIDA))

	require.NoError(t, <-resultCh)
	assert.Equal(t, []sunshine.SubmitPinRequest{{PairingID: "fresh-a", PIN: uniquePIN, Name: "Control Mac"}}, fake.getSubmitted())
}

func TestSubmitPairingPinSelectsSameUniqueIDAmongSameNamedClients(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return []sunshine.PendingPairing{
			pendingFor("pairing-b1", clientUniqueIDB),
			pendingFor("pairing-a", clientUniqueIDA),
			pendingFor("pairing-b2", clientUniqueIDB),
		}, nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, uniquePIN, "Control Mac", clientUniqueIDA)

	require.NoError(t, err)
	assert.Equal(t, []sunshine.SubmitPinRequest{{PairingID: "pairing-a", PIN: uniquePIN, Name: "Control Mac"}}, fake.getSubmitted())
}

func TestSubmitPairingPinNeverFallsBackToOtherClientRequest(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return []sunshine.PendingPairing{pendingFor("pairing-b", clientUniqueIDB)}, nil
	}}
	submitter := newTestSubmitter(fake, 50*time.Millisecond)
	recordBaseline(submitter, fake, testSessionID)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, uniquePIN, "Control Mac", clientUniqueIDA)

	require.ErrorIs(t, err, ErrPairingTimeout)
	assert.Empty(t, fake.getSubmitted())
	assert.Greater(t, fake.getListCallCount(), 1)
}

func TestSubmitPairingPinRetriesAfterCancelWithoutTakingOtherClientRequest(t *testing.T) {
	queue := &pendingQueue{}
	queue.set(pendingFor("pairing-b", clientUniqueIDB))
	fake := &fakeSunshine{listFunc: queue.list, submitFunc: queue.remove}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, "session-first")
	ctx, cancel := context.WithCancel(context.Background())
	resultCh := make(chan error, 1)

	go func() {
		resultCh <- submitter.SubmitPairingPin(ctx, "session-first", "1111", "Control Mac", clientUniqueIDA)
	}()
	require.Eventually(t, func() bool {
		return fake.getListCallCount() > 2
	}, testWait, time.Millisecond)
	cancel()
	require.ErrorIs(t, <-resultCh, context.Canceled)
	assert.Empty(t, fake.getSubmitted())

	// 重试申请新会话时 B 的请求已在基线里，A 的新请求随后出现。
	recordBaseline(submitter, fake, "session-retry", "pairing-b")
	queue.set(pendingFor("pairing-b", clientUniqueIDB), pendingFor("pairing-a", clientUniqueIDA))

	err := submitter.SubmitPairingPin(context.Background(), "session-retry", "2222", "Control Mac", clientUniqueIDA)

	require.NoError(t, err)
	assert.Equal(t, []sunshine.SubmitPinRequest{{PairingID: "pairing-a", PIN: "2222", Name: "Control Mac"}}, fake.getSubmitted())
}

func TestSubmitPairingPinFallsBackWhenSunshineHasNoUniqueID(t *testing.T) {
	logs := captureLogs(t)
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("pairing-1", "pairing-2"), nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, uniquePIN, "Control Mac", clientUniqueIDA)

	require.NoError(t, err)
	assert.Equal(t, "pairing-2", fake.getSubmitted()[0].PairingID)
	assert.Contains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "Sunshine 待配对请求没有 unique_id")
	assert.NotContains(t, logs.String(), uniquePIN)
}

func TestSubmitPairingPinFallsBackWhenClientUniqueIDMissing(t *testing.T) {
	logs := captureLogs(t)
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return []sunshine.PendingPairing{pendingFor("pairing-a", clientUniqueIDA), pendingFor("pairing-b", clientUniqueIDB)}, nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, uniquePIN, "Control Mac", "")

	require.NoError(t, err)
	assert.Equal(t, "pairing-b", fake.getSubmitted()[0].PairingID)
	assert.Contains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "控制端没有提供 Moonlight uniqueid")
	assert.NotContains(t, logs.String(), uniquePIN)
}

func TestSubmitPairingPinLogsCandidateSummaryWithoutPin(t *testing.T) {
	logs := captureLogs(t)
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return []sunshine.PendingPairing{pendingFor("pairing-b", clientUniqueIDB), pendingFor("pairing-a", clientUniqueIDA)}, nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	recordBaseline(submitter, fake, testSessionID)

	err := submitter.SubmitPairingPin(context.Background(), testSessionID, uniquePIN, "Control Mac", clientUniqueIDA)

	require.NoError(t, err)
	output := logs.String()
	assert.Contains(t, output, "pairing-b/"+clientUniqueIDB+"/100.64.0.9")
	assert.Contains(t, output, "pairing-a/"+clientUniqueIDA+"/100.64.0.9")
	assert.Contains(t, output, "selected_pairing_id=pairing-a")
	assert.Contains(t, output, "rule=unique_id")
	assert.Contains(t, output, "client_unique_id="+clientUniqueIDA)
	assert.NotContains(t, output, uniquePIN)
}
