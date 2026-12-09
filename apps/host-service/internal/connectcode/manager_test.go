// 连接码管理器的临时码、固定密码、锁定与本机确认测试
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package connectcode

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

const (
	methodCode     = desklinkv1.AuthMethod_AUTH_METHOD_TEMPORARY_CODE
	methodPassword = desklinkv1.AuthMethod_AUTH_METHOD_FIXED_PASSWORD
	sourceAddress  = "192.168.1.20:50000"
	validPassword  = "Passw0rdLong"
)

// fakeClock 是可手动推进的时钟。
type fakeClock struct {
	mu      sync.Mutex
	current time.Time
}

func (clock *fakeClock) Now() time.Time {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	return clock.current
}

func (clock *fakeClock) Advance(duration time.Duration) {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	clock.current = clock.current.Add(duration)
}

func newTestManager(t *testing.T, options Options) (*Manager, *fakeClock) {
	t.Helper()

	clock := &fakeClock{current: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}
	options.Now = clock.Now

	manager, err := NewManager(options)
	require.NoError(t, err)

	return manager, clock
}

// respondWhenPending 轮询等待确认请求出现后按 isAllowed 响应。
func respondWhenPending(t *testing.T, manager *Manager, isAllowed bool) <-chan ConfirmEvent {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	events := manager.WatchRequests(ctx)

	go func() {
		for event := range events {
			if event.IsResolved {
				continue
			}

			_ = manager.RespondRequest(event.RequestID, isAllowed)

			return
		}
	}()

	return events
}

func TestTemporaryCodeIsSixDigitsAndRefreshes(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	pattern := regexp.MustCompile(`^\d{6}$`)

	first := manager.GetInfo().TemporaryCode
	assert.Regexp(t, pattern, first)

	refreshed := false

	for attempt := 0; attempt < 5; attempt++ {
		code, err := manager.RefreshCode()
		require.NoError(t, err)
		assert.Regexp(t, pattern, code)
		assert.Equal(t, code, manager.GetInfo().TemporaryCode)

		if code != first {
			refreshed = true
		}
	}

	assert.True(t, refreshed)
}

func TestTemporaryCodeRefreshesOnlyAfterConnectionCompletes(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))
	code := manager.GetInfo().TemporaryCode

	require.NoError(t, manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil))
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)

	require.NoError(t, manager.CompleteConnection(methodPassword))
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)

	require.NoError(t, manager.CompleteConnection(methodCode))
	assert.NotEqual(t, code, manager.GetInfo().TemporaryCode)
	assert.Regexp(t, `^\d{6}$`, manager.GetInfo().TemporaryCode)
}

func TestWrongCodeReportsRemainingAttemptsThenLocks(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))

	for remaining := 4; remaining >= 1; remaining-- {
		err := manager.VerifyCredential(context.Background(), methodCode, "bad", sourceAddress, nil)

		require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
		assert.Contains(t, err.Error(), "还可以再试")
		assert.Contains(t, err.Error(), string(rune('0'+remaining)))
	}

	err := manager.VerifyCredential(context.Background(), methodCode, "bad", sourceAddress, nil)

	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)
	assert.Equal(t, "尝试次数过多，请 5 分钟后再试", err.Error())

	correct := manager.GetInfo().TemporaryCode
	err = manager.VerifyCredential(context.Background(), methodCode, correct, sourceAddress, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)
}

func TestSourceLockExpiresAfterFiveMinutes(t *testing.T) {
	manager, clock := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))

	for attempt := 0; attempt < 5; attempt++ {
		_ = manager.VerifyCredential(context.Background(), methodCode, "bad", sourceAddress, nil)
	}

	clock.Advance(4*time.Minute + 30*time.Second)
	err := manager.VerifyCredential(context.Background(), methodCode, "bad", sourceAddress, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)
	assert.Equal(t, "尝试次数过多，请 1 分钟后再试", err.Error())

	clock.Advance(31 * time.Second)
	code := manager.GetInfo().TemporaryCode
	require.NoError(t, manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil))
}

func TestLockIsPerSourceAndSuccessResetsCount(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))

	for attempt := 0; attempt < 4; attempt++ {
		_ = manager.VerifyCredential(context.Background(), methodCode, "bad", sourceAddress, nil)
	}

	code := manager.GetInfo().TemporaryCode
	require.NoError(t, manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil))

	err := manager.VerifyCredential(context.Background(), methodCode, "bad", sourceAddress, nil)
	assert.Contains(t, err.Error(), "还可以再试 4 次")

	for attempt := 0; attempt < 5; attempt++ {
		_ = manager.VerifyCredential(context.Background(), methodCode, "bad", sourceAddress, nil)
	}

	otherCode := manager.GetInfo().TemporaryCode
	require.NoError(t, manager.VerifyCredential(context.Background(), methodCode, otherCode, "192.168.1.99:1", nil))
}

func TestGlobalFailuresSuspendAndResume(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))
	codeBefore := manager.GetInfo().TemporaryCode
	hosts := []string{"10.0.0.1:1", "10.0.0.2:1", "10.0.0.3:1", "10.0.0.4:1", "10.0.0.5:1"}

	var lastErr error

	for _, host := range hosts {
		for attempt := 0; attempt < 4; attempt++ {
			lastErr = manager.VerifyCredential(context.Background(), methodCode, "bad", host, nil)
		}
	}

	require.ErrorIs(t, lastErr, remoteapi.ErrCredentialLocked)
	assert.True(t, manager.GetInfo().IsSuspended)
	assert.NotEqual(t, codeBefore, manager.GetInfo().TemporaryCode)

	err := manager.VerifyCredential(context.Background(), methodCode, manager.GetInfo().TemporaryCode, "10.0.0.9:1", nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)

	manager.Resume()
	assert.False(t, manager.GetInfo().IsSuspended)
	require.NoError(t, manager.VerifyCredential(context.Background(), methodCode, manager.GetInfo().TemporaryCode, "10.0.0.9:1", nil))
}

func TestGlobalFailuresOutsideWindowAreNotCounted(t *testing.T) {
	manager, clock := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))

	for round := 0; round < 3; round++ {
		for attempt := 0; attempt < 4; attempt++ {
			host := "10.1." + string(rune('0'+round)) + ".1:1"
			_ = manager.VerifyCredential(context.Background(), methodCode, "bad", host, nil)
		}

		clock.Advance(30 * time.Minute)
	}

	assert.False(t, manager.GetInfo().IsSuspended)
}

func TestFixedPasswordValidation(t *testing.T) {
	manager, _ := newTestManager(t, Options{})

	for _, invalid := range []string{"", "short1A", "onlyletters", "12345678", "a1" + string(make([]rune, 70))} {
		require.ErrorIs(t, manager.SetFixedPassword(invalid), ErrInvalidPassword, invalid)
	}

	assert.False(t, manager.GetInfo().HasFixedPassword)
	require.NoError(t, manager.SetFixedPassword(validPassword))
	assert.True(t, manager.GetInfo().HasFixedPassword)
}

func TestFixedPasswordConnectSkipsConfirmAndKeepsCode(t *testing.T) {
	manager, _ := newTestManager(t, Options{ConfirmTimeout: 50 * time.Millisecond})
	require.NoError(t, manager.SetFixedPassword(validPassword))
	code := manager.GetInfo().TemporaryCode

	require.NoError(t, manager.VerifyCredential(context.Background(), methodPassword, validPassword, sourceAddress, nil))
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)

	err := manager.VerifyCredential(context.Background(), methodPassword, "Wrong1234", sourceAddress, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
}

func TestFixedPasswordRejectedWhenNotSetOrCleared(t *testing.T) {
	manager, _ := newTestManager(t, Options{})

	err := manager.VerifyCredential(context.Background(), methodPassword, validPassword, sourceAddress, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)

	require.NoError(t, manager.SetFixedPassword(validPassword))
	require.NoError(t, manager.ClearFixedPassword())
	err = manager.VerifyCredential(context.Background(), methodPassword, validPassword, "10.2.2.2:1", nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
}

func TestUnknownMethodIsRejected(t *testing.T) {
	manager, _ := newTestManager(t, Options{})

	err := manager.VerifyCredential(context.Background(), desklinkv1.AuthMethod_AUTH_METHOD_SAME_ACCOUNT, "x", sourceAddress, nil)

	require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
}

func TestConfirmAllowedConnectsAndKeepsCodeUntilCompleted(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	code := manager.GetInfo().TemporaryCode
	respondWhenPending(t, manager, true)

	require.NoError(t, manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil))
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)
}

func TestCheckConnectableRunsAfterMatchAndBeforeConfirm(t *testing.T) {
	manager, _ := newTestManager(t, Options{ConfirmTimeout: 50 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := manager.WatchRequests(ctx)
	code := manager.GetInfo().TemporaryCode
	checkCount := 0
	checkFailed := errors.New("对方没有开启允许被远程控制")

	err := manager.VerifyCredential(context.Background(), methodCode, "bad", sourceAddress, func() error {
		checkCount++

		return nil
	})
	require.ErrorIs(t, err, remoteapi.ErrCredentialRejected)
	assert.Equal(t, 0, checkCount)

	err = manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, func() error {
		checkCount++

		return checkFailed
	})

	require.ErrorIs(t, err, checkFailed)
	assert.Equal(t, 1, checkCount)
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)

	select {
	case event := <-events:
		t.Fatalf("预检失败后不应弹出本机确认: %+v", event)
	default:
	}
}

func TestConcurrentWrongAttemptsFromOneSourceAreCappedAtLimit(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	require.NoError(t, manager.SetFixedPassword(validPassword))

	const attemptCount = 15

	var waitGroup sync.WaitGroup
	var mu sync.Mutex
	rejectedCount := 0
	lockedCount := 0

	for attempt := 0; attempt < attemptCount; attempt++ {
		waitGroup.Add(1)

		go func() {
			defer waitGroup.Done()

			err := manager.VerifyCredential(context.Background(), methodPassword, "Wrong1234", sourceAddress, nil)

			mu.Lock()
			defer mu.Unlock()

			if errors.Is(err, remoteapi.ErrCredentialRejected) {
				rejectedCount++
			}

			if errors.Is(err, remoteapi.ErrCredentialLocked) {
				lockedCount++
			}
		}()
	}

	waitGroup.Wait()

	assert.LessOrEqual(t, rejectedCount, maxSourceFailures-1)
	assert.Equal(t, attemptCount, rejectedCount+lockedCount)
	assert.False(t, manager.GetInfo().IsSuspended)

	err := manager.VerifyCredential(context.Background(), methodPassword, validPassword, sourceAddress, nil)
	require.ErrorIs(t, err, remoteapi.ErrCredentialLocked)
}

func TestStateChangedEventsAnnounceCodeRefreshSuspendAndResume(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	require.NoError(t, manager.SetConfirmRequired(false))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := manager.WatchRequests(ctx)

	requireStateChanged := func(step string) {
		t.Helper()

		select {
		case event := <-events:
			assert.True(t, event.IsStateChanged, step)
			assert.False(t, event.IsResolved, step)
			assert.Empty(t, event.RequestID, step)
		case <-time.After(time.Second):
			t.Fatalf("%s: 界面订阅未收到状态变化事件", step)
		}
	}

	code := manager.GetInfo().TemporaryCode
	require.NoError(t, manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil))
	require.NoError(t, manager.CompleteConnection(methodCode))
	requireStateChanged("连接成功后更换临时码")

	codeBeforeSuspend := manager.GetInfo().TemporaryCode
	hosts := []string{"10.0.0.1:1", "10.0.0.2:1", "10.0.0.3:1", "10.0.0.4:1", "10.0.0.5:1"}

	for _, host := range hosts {
		for attempt := 0; attempt < 4; attempt++ {
			_ = manager.VerifyCredential(context.Background(), methodCode, "bad", host, nil)
		}
	}

	requireStateChanged("全局暂停")
	assert.True(t, manager.GetInfo().IsSuspended)
	assert.NotEqual(t, codeBeforeSuspend, manager.GetInfo().TemporaryCode)

	manager.Resume()
	requireStateChanged("恢复连接")
}

func TestConfirmDeniedKeepsCodeAndReportsDenied(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	code := manager.GetInfo().TemporaryCode
	respondWhenPending(t, manager, false)

	err := manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil)

	require.ErrorIs(t, err, remoteapi.ErrConnectDenied)
	assert.Equal(t, "对方拒绝了连接请求", err.Error())
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)
}

func TestConfirmTimeoutIsTreatedAsDenied(t *testing.T) {
	manager, _ := newTestManager(t, Options{ConfirmTimeout: 50 * time.Millisecond})
	code := manager.GetInfo().TemporaryCode

	err := manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil)

	require.ErrorIs(t, err, remoteapi.ErrConnectTimeout)
	assert.Contains(t, err.Error(), "点击'允许'")
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)
}

func TestDefaultConfirmTimeoutIsThirtySeconds(t *testing.T) {
	manager, _ := newTestManager(t, Options{})

	assert.Equal(t, 30*time.Second, manager.confirmTimeout)
}

func TestConfirmCanBeDisabled(t *testing.T) {
	manager, _ := newTestManager(t, Options{ConfirmTimeout: 50 * time.Millisecond})
	require.NoError(t, manager.SetConfirmRequired(false))
	assert.False(t, manager.GetInfo().IsConfirmRequired)

	require.NoError(t, manager.VerifyCredential(context.Background(), methodCode, manager.GetInfo().TemporaryCode, sourceAddress, nil))
}

func TestConfirmContextCancelReturnsContextError(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := manager.VerifyCredential(ctx, methodCode, manager.GetInfo().TemporaryCode, sourceAddress, nil)

	require.ErrorIs(t, err, context.Canceled)
}

func TestConfirmEventsAnnounceRequestAndResolution(t *testing.T) {
	manager, clock := newTestManager(t, Options{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := manager.WatchRequests(ctx)
	code := manager.GetInfo().TemporaryCode
	result := make(chan error, 1)

	go func() {
		result <- manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil)
	}()

	requested := <-events
	assert.False(t, requested.IsResolved)
	assert.Equal(t, "192.168.1.20", requested.SourceHost)
	assert.True(t, requested.ExpiresAt.After(clock.Now()), "确认请求的截止时间应晚于测试时钟当前时间")

	lateEvents := manager.WatchRequests(ctx)
	assert.Equal(t, requested.RequestID, (<-lateEvents).RequestID)

	require.NoError(t, manager.RespondRequest(requested.RequestID, true))
	require.NoError(t, <-result)
	assert.True(t, (<-events).IsResolved)
}

func TestIsRequestPendingRejectsAcceptedAndExpiredRequests(t *testing.T) {
	manager, clock := newTestManager(t, Options{})
	request := &pendingConfirm{
		event: ConfirmEvent{
			RequestID: "awaiting-answer",
			ExpiresAt: clock.Now().Add(time.Second),
		},
		decision: make(chan bool, 1),
	}
	manager.pending = request

	require.False(t, manager.IsRequestPending("different-request"))
	require.True(t, manager.IsRequestPending(request.event.RequestID))
	require.NoError(t, manager.RespondRequest(request.event.RequestID, true))
	require.True(t, <-request.decision)
	require.False(t, manager.IsRequestPending(request.event.RequestID))
	require.ErrorIs(t, manager.RespondRequest(request.event.RequestID, false), ErrUnknownRequest)

	manager.pending = &pendingConfirm{
		event: ConfirmEvent{
			RequestID: "expiring-request",
			ExpiresAt: clock.Now().Add(time.Second),
		},
		decision: make(chan bool, 1),
	}
	require.True(t, manager.IsRequestPending("expiring-request"))
	clock.Advance(time.Second)
	require.False(t, manager.IsRequestPending("expiring-request"))
	require.ErrorIs(t, manager.RespondRequest("expiring-request", false), ErrUnknownRequest)
	require.Empty(t, manager.pending.decision)
}

func TestSecondConfirmWhilePendingIsDenied(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := manager.WatchRequests(ctx)
	code := manager.GetInfo().TemporaryCode
	first := make(chan error, 1)

	go func() {
		first <- manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil)
	}()

	requested := <-events
	err := manager.VerifyCredential(context.Background(), methodCode, code, "192.168.1.30:1", nil)
	require.ErrorIs(t, err, remoteapi.ErrConnectDenied)

	require.NoError(t, manager.RespondRequest(requested.RequestID, true))
	require.NoError(t, <-first)
}

func TestRepeatedRespondReturnsUnknownRequestWithoutDeadlock(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := manager.WatchRequests(ctx)
	code := manager.GetInfo().TemporaryCode
	result := make(chan error, 1)

	go func() {
		result <- manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil)
	}()

	requested := <-events
	require.NoError(t, manager.RespondRequest(requested.RequestID, true))

	done := make(chan struct{})

	go func() {
		defer close(done)

		for range 3 {
			assert.ErrorIs(t, manager.RespondRequest(requested.RequestID, false), ErrUnknownRequest)
		}

		manager.GetInfo()
	}()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("重复响应导致管理器死锁")
	}

	require.NoError(t, <-result)
}

func TestRespondUnknownRequestFails(t *testing.T) {
	manager, _ := newTestManager(t, Options{})

	require.ErrorIs(t, manager.RespondRequest("missing", true), ErrUnknownRequest)
}

func TestSettingsPersistAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", SettingsFileName)
	manager, _ := newTestManager(t, Options{SettingsPath: path})
	require.NoError(t, manager.SetFixedPassword(validPassword))
	require.NoError(t, manager.SetConfirmRequired(false))

	info, err := os.Stat(path)
	require.NoError(t, err)

	// Windows 不支持 POSIX 权限位，文件权限只在其他系统上校验
	if runtime.GOOS != "windows" {
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(content), validPassword)
	assert.Contains(t, string(content), "$argon2id$")

	restarted, _ := newTestManager(t, Options{SettingsPath: path})
	assert.True(t, restarted.GetInfo().HasFixedPassword)
	assert.False(t, restarted.GetInfo().IsConfirmRequired)
	require.NoError(t, restarted.VerifyCredential(context.Background(), methodPassword, validPassword, sourceAddress, nil))
}

func TestClearedPasswordStaysClearedAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFileName)
	manager, _ := newTestManager(t, Options{SettingsPath: path})
	require.NoError(t, manager.SetFixedPassword(validPassword))
	require.NoError(t, manager.ClearFixedPassword())

	restarted, _ := newTestManager(t, Options{SettingsPath: path})

	assert.False(t, restarted.GetInfo().HasFixedPassword)
	require.ErrorIs(t, restarted.VerifyCredential(context.Background(), methodPassword, validPassword, sourceAddress, nil), remoteapi.ErrCredentialRejected)
}

func TestClearPasswordSaveFailureKeepsPassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFileName)
	manager, _ := newTestManager(t, Options{SettingsPath: path})
	require.NoError(t, manager.SetFixedPassword(validPassword))
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.Mkdir(path, 0o700))

	require.Error(t, manager.ClearFixedPassword())
	assert.True(t, manager.GetInfo().HasFixedPassword)
}

func TestCorruptSettingsFileReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFileName)
	require.NoError(t, os.WriteFile(path, []byte("{broken"), 0o600))

	_, err := NewManager(Options{SettingsPath: path})

	require.Error(t, err)
}

func TestSaveFailureKeepsPreviousSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFileName)
	manager, _ := newTestManager(t, Options{SettingsPath: path})
	require.NoError(t, os.Mkdir(path, 0o700))

	require.Error(t, manager.SetFixedPassword(validPassword))
	assert.False(t, manager.GetInfo().HasFixedPassword)
	require.Error(t, manager.SetConfirmRequired(false))
	assert.True(t, manager.GetInfo().IsConfirmRequired)
}

func TestPasswordHashIsArgon2idAndSalted(t *testing.T) {
	first, err := hashPassword(validPassword)
	require.NoError(t, err)
	second, err := hashPassword(validPassword)
	require.NoError(t, err)

	assert.Contains(t, first, "$argon2id$v=19$")
	assert.NotEqual(t, first, second)
	assert.True(t, verifyPassword(validPassword, first))
	assert.False(t, verifyPassword("other", first))
	assert.False(t, verifyPassword(validPassword, "garbage"))
	assert.False(t, verifyPassword(validPassword, "$argon2i$v=19$m=1,t=1,p=1$AAAA$AAAA"))
}

// waitPending 轮询等待管理器出现等待中的确认请求。
func waitPending(t *testing.T, manager *Manager) {
	t.Helper()

	require.Eventually(t, func() bool {
		manager.mu.Lock()
		defer manager.mu.Unlock()

		return manager.pending != nil
	}, 2*time.Second, time.Millisecond)
}

func TestRequestArrivingWithoutSubscriberIsDeliveredToLaterSubscriber(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	code := manager.GetInfo().TemporaryCode
	result := make(chan error, 1)

	go func() {
		result <- manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil)
	}()

	waitPending(t, manager)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	events := manager.WatchRequests(ctx)
	requested := <-events

	assert.False(t, requested.IsResolved)
	assert.Equal(t, "192.168.1.20", requested.SourceHost)
	require.NoError(t, manager.RespondRequest(requested.RequestID, true))
	require.NoError(t, <-result)
}

func TestRequestArrivingBetweenSubscriptionsIsResentAndTimesOutAsDenied(t *testing.T) {
	manager, _ := newTestManager(t, Options{ConfirmTimeout: 300 * time.Millisecond})
	firstContext, cancelFirst := context.WithCancel(context.Background())
	firstEvents := manager.WatchRequests(firstContext)

	cancelFirst()

	for range firstEvents {
	}

	code := manager.GetInfo().TemporaryCode
	result := make(chan error, 1)

	go func() {
		result <- manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil)
	}()

	waitPending(t, manager)

	secondContext, cancelSecond := context.WithCancel(context.Background())
	defer cancelSecond()

	secondEvents := manager.WatchRequests(secondContext)
	requested := <-secondEvents

	assert.False(t, requested.IsResolved)
	require.ErrorIs(t, <-result, remoteapi.ErrConnectTimeout)

	resolved := <-secondEvents

	assert.True(t, resolved.IsResolved)
	assert.Equal(t, requested.RequestID, resolved.RequestID)
	assert.Equal(t, code, manager.GetInfo().TemporaryCode)
}

func TestRepeatedResubscribeKeepsSinglePendingRequestAndRemovesSubscribers(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	code := manager.GetInfo().TemporaryCode
	result := make(chan error, 1)

	go func() {
		result <- manager.VerifyCredential(context.Background(), methodCode, code, sourceAddress, nil)
	}()

	waitPending(t, manager)

	var lastRequestID string

	for attempt := 0; attempt < 5; attempt++ {
		ctx, cancel := context.WithCancel(context.Background())
		events := manager.WatchRequests(ctx)
		requested := <-events

		if lastRequestID != "" {
			assert.Equal(t, lastRequestID, requested.RequestID, "每次重新订阅都收到同一个等待中的请求")
		}

		lastRequestID = requested.RequestID

		cancel()

		for range events {
		}
	}

	manager.mu.Lock()
	subscriberCount := len(manager.subscribers)
	manager.mu.Unlock()

	assert.Equal(t, 0, subscriberCount, "断开的订阅都已移除")
	require.NoError(t, manager.RespondRequest(lastRequestID, true))
	require.NoError(t, <-result)
}

func TestLANConnectIsAllowedByDefault(t *testing.T) {
	manager, _ := newTestManager(t, Options{})

	assert.True(t, manager.IsLANConnectAllowed())
	assert.True(t, manager.GetInfo().IsLANConnectAllowed)
}

func TestLANConnectSettingPersistsAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFileName)
	manager, _ := newTestManager(t, Options{SettingsPath: path})
	require.NoError(t, manager.SetFixedPassword(validPassword))
	require.NoError(t, manager.SetLANConnectAllowed(false))

	restarted, _ := newTestManager(t, Options{SettingsPath: path})

	assert.False(t, restarted.IsLANConnectAllowed())
	assert.False(t, restarted.GetInfo().IsLANConnectAllowed)
	assert.True(t, restarted.GetInfo().HasFixedPassword, "保存局域网开关不得丢失固定密码")

	require.NoError(t, restarted.SetLANConnectAllowed(true))

	reopened, _ := newTestManager(t, Options{SettingsPath: path})

	assert.True(t, reopened.IsLANConnectAllowed())
}

func TestLegacySettingsFileWithoutLANFieldAllowsLANConnect(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFileName)
	require.NoError(t, os.WriteFile(path, []byte(`{"password_hash":"","is_confirm_disabled":true}`), 0o600))

	manager, _ := newTestManager(t, Options{SettingsPath: path})

	assert.True(t, manager.IsLANConnectAllowed())
	assert.False(t, manager.GetInfo().IsConfirmRequired)
}

func TestLANConnectSaveFailureKeepsPreviousValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), SettingsFileName)
	manager, _ := newTestManager(t, Options{SettingsPath: path})
	require.NoError(t, os.Mkdir(path, 0o700))

	require.Error(t, manager.SetLANConnectAllowed(false))
	assert.True(t, manager.IsLANConnectAllowed())
}
