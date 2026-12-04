// 串行自动配对提交器的单元测试
// 创建日期：2026-12-05
// 修改日期：2026-12-05

package pairing

import (
	"context"
	"errors"
	"fmt"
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

// fakeSunshine 是可编排的假 Sunshine 客户端，记录调用与并发数。
type fakeSunshine struct {
	mu            sync.Mutex
	listCallCount int
	submitted     []sunshine.SubmitPinRequest
	activeCount   int
	maxActive     int
	listFunc      func(callIndex int) ([]sunshine.PendingPairing, error)
	submitFunc    func(ctx context.Context, request sunshine.SubmitPinRequest) error
}

func (fake *fakeSunshine) ListPendingPairings(ctx context.Context) ([]sunshine.PendingPairing, error) {
	fake.mu.Lock()
	fake.listCallCount++
	callIndex := fake.listCallCount
	fake.mu.Unlock()

	if fake.listFunc == nil {
		return nil, nil
	}

	return fake.listFunc(callIndex)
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

			err := submitter.SubmitPairingPin(context.Background(), testCase.pin, testCase.clientName)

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

	err := submitter.SubmitPairingPin(context.Background(), "1234", "Control Mac")

	require.ErrorIs(t, err, ErrSunshineUnavailable)
	assert.ErrorIs(t, err, sourceErr)

	// 失败后锁已释放，换成可用客户端后能继续配对。
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("p1"), nil
	}}
	submitter.source = func() (SunshineClient, error) {
		return fake, nil
	}
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), "1234", "Control Mac"))
}

func TestSubmitPairingPinReturnsUnavailableWhenSourceMissing(t *testing.T) {
	missing := NewSubmitter(nil, Options{})
	require.ErrorIs(t, missing.SubmitPairingPin(context.Background(), "1234", "Control Mac"), ErrSunshineUnavailable)

	nilClient := NewSubmitter(func() (SunshineClient, error) {
		return nil, nil
	}, Options{})
	require.ErrorIs(t, nilClient.SubmitPairingPin(context.Background(), "1234", "Control Mac"), ErrSunshineUnavailable)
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

	err := submitter.SubmitPairingPin(context.Background(), "4321", "  Control Mac  ")

	require.NoError(t, err)
	assert.Equal(t, appearOnCall, fake.getListCallCount())
	assert.Equal(t, []sunshine.SubmitPinRequest{{PairingID: "pairing-1", PIN: "4321", Name: "Control Mac"}}, fake.getSubmitted())
}

func TestSubmitPairingPinSkipsSubmittedPairingIDs(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("pairing-1"), nil
	}}
	submitter := newTestSubmitter(fake, testWait)
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), "1111", "Control Mac"))

	// 第二次列表里仍有被放弃的 pairing-1，只有 pairing-2 出现后才提交。
	fake.mu.Lock()
	fake.listCallCount = 0
	fake.listFunc = func(callIndex int) ([]sunshine.PendingPairing, error) {
		if callIndex < 3 {
			return pendingOf("pairing-1"), nil
		}

		return pendingOf("pairing-1", "pairing-2"), nil
	}
	fake.mu.Unlock()

	require.NoError(t, submitter.SubmitPairingPin(context.Background(), "2222", "Control Mac"))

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

	require.NoError(t, submitter.SubmitPairingPin(context.Background(), "1234", "Control Mac"))

	submitted := fake.getSubmitted()
	require.Len(t, submitted, 1)
	assert.Equal(t, "latest", submitted[0].PairingID)
}

func TestSubmitPairingPinIgnoresEmptyPairingID(t *testing.T) {
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("pairing-1", ""), nil
	}}
	submitter := newTestSubmitter(fake, testWait)

	require.NoError(t, submitter.SubmitPairingPin(context.Background(), "1234", "Control Mac"))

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

	require.NoError(t, submitter.SubmitPairingPin(context.Background(), "1234", "Control Mac"))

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

	err := submitter.SubmitPairingPin(context.Background(), "1234", "Control Mac")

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
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), "1234", "Control Mac"))
	assert.Equal(t, "pairing-2", fake.getSubmitted()[1].PairingID)
}

func TestSubmitPairingPinTimesOutWhenNoPairingAppears(t *testing.T) {
	listErr := errors.New("连接被拒绝")
	fake := &fakeSunshine{listFunc: func(int) ([]sunshine.PendingPairing, error) {
		return nil, listErr
	}}
	submitter := newTestSubmitter(fake, 50*time.Millisecond)

	err := submitter.SubmitPairingPin(context.Background(), "1234", "Control Mac")

	require.ErrorIs(t, err, ErrPairingTimeout)
	assert.ErrorIs(t, err, listErr)
	assert.Empty(t, fake.getSubmitted())

	// 超时后锁已释放，下一次配对不会被卡住。
	fake.mu.Lock()
	fake.listFunc = func(int) ([]sunshine.PendingPairing, error) {
		return pendingOf("pairing-1"), nil
	}
	fake.mu.Unlock()
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), "1234", "Control Mac"))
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

	err := submitter.SubmitPairingPin(context.Background(), "1234", "Control Mac")

	require.ErrorIs(t, err, ErrPairingTimeout)
}

func TestSubmitPairingPinReturnsCancelWhenCallerCancelsWhilePolling(t *testing.T) {
	fake := &fakeSunshine{}
	submitter := newTestSubmitter(fake, testWait)
	ctx, cancel := context.WithCancel(context.Background())
	resultCh := make(chan error, 1)

	go func() {
		resultCh <- submitter.SubmitPairingPin(ctx, "1234", "Control Mac")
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

	go func() {
		firstResultCh <- submitter.SubmitPairingPin(context.Background(), "1111", "Mac A")
	}()
	<-firstEntered

	go func() {
		secondResultCh <- submitter.SubmitPairingPin(context.Background(), "2222", "Mac B")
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

	go func() {
		firstResultCh <- submitter.SubmitPairingPin(context.Background(), "1111", "Mac A")
	}()
	<-firstEntered

	queuedCtx, cancelQueued := context.WithCancel(context.Background())
	queuedResultCh := make(chan error, 1)
	go func() {
		queuedResultCh <- submitter.SubmitPairingPin(queuedCtx, "2222", "Mac B")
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
	require.NoError(t, submitter.SubmitPairingPin(context.Background(), "3333", "Mac C"))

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

	err := submitter.SubmitPairingPin(ctx, "1234", "Control Mac")

	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, fake.getListCallCount())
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
