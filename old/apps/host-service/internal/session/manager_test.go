// 会话管理器的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package session

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenCreatesSessionWithUniqueToken(t *testing.T) {
	manager := NewManager()

	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	assert.NotEmpty(t, opened.ID)
	assert.Len(t, opened.Token, tokenByteLength*2)
	assert.Equal(t, "work-mac", opened.ClientName)

	require.NoError(t, manager.End(opened.ID))

	reopened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	assert.NotEqual(t, opened.Token, reopened.Token)
	assert.NotEqual(t, opened.ID, reopened.ID)
}

func TestOpenRejectsSecondSessionWhileActive(t *testing.T) {
	manager := NewManager()
	_, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	_, err = manager.Open("client-2", "home-pc", "100.64.0.1")

	assert.ErrorIs(t, err, ErrSessionActive)
}

func TestValidateTokenAcceptsOnlyCurrentToken(t *testing.T) {
	manager := NewManager()
	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	found, isValid := manager.ValidateToken(opened.Token)
	assert.True(t, isValid)
	assert.Equal(t, opened.ID, found.ID)

	_, isValid = manager.ValidateToken("wrong-token")
	assert.False(t, isValid)

	_, isValid = manager.ValidateToken("")
	assert.False(t, isValid)
}

func TestValidateTokenRejectsWithoutSession(t *testing.T) {
	manager := NewManager()

	_, isValid := manager.ValidateToken("any-token")

	assert.False(t, isValid)
}

func TestEndInvalidatesToken(t *testing.T) {
	manager := NewManager()
	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	require.NoError(t, manager.End(opened.ID))

	_, isValid := manager.ValidateToken(opened.Token)
	assert.False(t, isValid)

	_, hasActive := manager.GetActive()
	assert.False(t, hasActive)
}

func TestEndRejectsUnknownSession(t *testing.T) {
	manager := NewManager()
	_, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	assert.ErrorIs(t, manager.End("other-id"), ErrSessionNotFound)

	_, hasActive := manager.GetActive()
	assert.True(t, hasActive)
}

// fakeClock 是可手动推进的测试时钟。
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

// newClockedManager 创建租约 30 秒、使用测试时钟的管理器。
func newClockedManager() (*Manager, *fakeClock) {
	clock := &fakeClock{current: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}

	return NewManagerWithLease(30*time.Second, clock.Now), clock
}

func TestSessionExpiresAfterLeaseWithoutActivity(t *testing.T) {
	manager, clock := newClockedManager()
	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	clock.Advance(31 * time.Second)

	_, hasActive := manager.GetActive()
	assert.False(t, hasActive)

	_, isValid := manager.ValidateToken(opened.Token)
	assert.False(t, isValid)

	_, err = manager.Open("client-2", "home-pc", "100.64.0.2")
	assert.NoError(t, err)
}

func TestValidateTokenRenewsLease(t *testing.T) {
	manager, clock := newClockedManager()
	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	for round := 0; round < 4; round++ {
		clock.Advance(20 * time.Second)

		_, isValid := manager.ValidateToken(opened.Token)
		require.True(t, isValid, "第 %d 次续约后会话应仍然有效", round)
	}

	_, hasActive := manager.GetActive()
	assert.True(t, hasActive)
}

func TestGetActiveDoesNotRenewLease(t *testing.T) {
	manager, clock := newClockedManager()
	_, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	clock.Advance(20 * time.Second)
	_, hasActive := manager.GetActive()
	require.True(t, hasActive)

	clock.Advance(20 * time.Second)
	_, hasActive = manager.GetActive()
	assert.False(t, hasActive, "只读查询不能延长租约")
}

func TestSameDeviceReconnectReplacesSession(t *testing.T) {
	manager, _ := newClockedManager()
	first, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	second, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	assert.NotEqual(t, first.ID, second.ID)

	_, isValid := manager.ValidateToken(first.Token)
	assert.False(t, isValid, "旧令牌必须在重连后失效")

	_, isValid = manager.ValidateToken(second.Token)
	assert.True(t, isValid)
}

func TestReconnectRequiresSameClientIDAndPeerHost(t *testing.T) {
	manager, _ := newClockedManager()
	_, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	_, err = manager.Open("client-1", "work-mac", "100.64.0.9")
	assert.ErrorIs(t, err, ErrSessionActive, "同 client_id 不同来源主机不能顶替")

	_, err = manager.Open("client-2", "work-mac", "100.64.0.1")
	assert.ErrorIs(t, err, ErrSessionActive, "同来源主机不同 client_id 不能顶替")

	_, err = manager.Open("", "work-mac", "100.64.0.1")
	assert.ErrorIs(t, err, ErrSessionActive, "空 client_id 不能顶替")
}

func TestCheckOpenableMatchesOpenWithoutCreatingSession(t *testing.T) {
	manager, clock := newClockedManager()
	require.NoError(t, manager.CheckOpenable("client-1", "100.64.0.1"))

	_, hasActive := manager.GetActive()
	assert.False(t, hasActive, "预检不能创建会话")

	_, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	require.NoError(t, manager.CheckOpenable("client-1", "100.64.0.1"), "同一设备重连可以通过")
	assert.ErrorIs(t, manager.CheckOpenable("client-2", "100.64.0.1"), ErrSessionActive)
	assert.ErrorIs(t, manager.CheckOpenable("client-1", "100.64.0.9"), ErrSessionActive)

	clock.Advance(31 * time.Second)
	require.NoError(t, manager.CheckOpenable("client-2", "100.64.0.2"), "过期会话不再占用")
}

func TestEndRejectsExpiredSession(t *testing.T) {
	manager, clock := newClockedManager()
	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	clock.Advance(31 * time.Second)

	assert.ErrorIs(t, manager.End(opened.ID), ErrSessionNotFound)
}

func TestGetLeaseDurationReturnsConfiguredValue(t *testing.T) {
	assert.Equal(t, DefaultLeaseDuration, NewManager().GetLeaseDuration())
}

func TestWatchEndClosesWhenSessionEnds(t *testing.T) {
	manager := NewManager()
	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	ended := manager.WatchEnd(opened.ID)

	select {
	case <-ended:
		t.Fatal("会话仍在进行，结束通道不应关闭")
	default:
	}

	require.NoError(t, manager.End(opened.ID))

	select {
	case <-ended:
	default:
		t.Fatal("会话结束后结束通道应已关闭")
	}
}

func TestWatchEndClosesWhenLeaseExpires(t *testing.T) {
	manager, clock := newClockedManager()
	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	ended := manager.WatchEnd(opened.ID)
	clock.Advance(31 * time.Second)
	_, _ = manager.GetActive()

	select {
	case <-ended:
	default:
		t.Fatal("租约到期回收后结束通道应已关闭")
	}
}

func TestWatchEndClosesWhenSameDeviceReplacesSession(t *testing.T) {
	manager := NewManager()
	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	ended := manager.WatchEnd(opened.ID)

	replaced, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	select {
	case <-ended:
	default:
		t.Fatal("同设备替换后旧会话的结束通道应已关闭")
	}

	select {
	case <-manager.WatchEnd(replaced.ID):
		t.Fatal("新会话的结束通道不应关闭")
	default:
	}
}

func TestWatchEndReturnsClosedForUnknownSession(t *testing.T) {
	manager := NewManager()

	select {
	case <-manager.WatchEnd("missing"):
	default:
		t.Fatal("不存在的会话应返回已关闭的通道")
	}
}

// endRecorder 记录结束处理函数收到的会话。
type endRecorder struct {
	mu       sync.Mutex
	sessions []Session
}

func (recorder *endRecorder) handle(ended Session) {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()

	recorder.sessions = append(recorder.sessions, ended)
}

func (recorder *endRecorder) getSessions() []Session {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()

	return append([]Session(nil), recorder.sessions...)
}

func TestEndHandlerCalledOnceWhenSessionEnds(t *testing.T) {
	manager, _ := newClockedManager()
	recorder := &endRecorder{}
	manager.SetEndHandler(recorder.handle)

	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	require.NoError(t, manager.End(opened.ID))
	require.ErrorIs(t, manager.End(opened.ID), ErrSessionNotFound)

	assert.Equal(t, []Session{opened}, recorder.getSessions())
}

func TestEndHandlerCalledOnceWhenLeaseExpires(t *testing.T) {
	manager, clock := newClockedManager()
	recorder := &endRecorder{}
	manager.SetEndHandler(recorder.handle)

	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	clock.Advance(31 * time.Second)

	_, _ = manager.GetActive()
	_, _ = manager.ValidateToken(opened.Token)
	_, err = manager.Open("client-2", "home-pc", "100.64.0.2")
	require.NoError(t, err)

	sessions := recorder.getSessions()
	require.Len(t, sessions, 1)
	assert.Equal(t, opened.ID, sessions[0].ID)
}

func TestEndHandlerNotCalledWhenSameDeviceReplacesSession(t *testing.T) {
	manager, _ := newClockedManager()
	recorder := &endRecorder{}
	manager.SetEndHandler(recorder.handle)

	_, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	_, err = manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	assert.Empty(t, recorder.getSessions())
}

func TestReplaceHandlerReceivesReplacedAndOpenedSession(t *testing.T) {
	manager, _ := newClockedManager()
	replacedSessions := []Session{}
	openedSessions := []Session{}

	manager.SetReplaceHandler(func(replaced Session, opened Session) {
		replacedSessions = append(replacedSessions, replaced)
		openedSessions = append(openedSessions, opened)

		_, hasActive := manager.GetActive()
		assert.True(t, hasActive, "替换处理函数在锁外执行")
	})

	first, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	require.True(t, manager.MarkPairingRevocable(first.ID))

	assert.Empty(t, replacedSessions, "首次创建会话没有被替换的会话")

	second, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	require.Len(t, replacedSessions, 1)
	assert.Equal(t, first.ID, replacedSessions[0].ID)
	assert.True(t, replacedSessions[0].IsPairingRevocable)
	assert.Equal(t, second.ID, openedSessions[0].ID)
}

func TestReplaceHandlerNotCalledWhenOpenIsRejected(t *testing.T) {
	manager, _ := newClockedManager()
	callCount := 0

	manager.SetReplaceHandler(func(Session, Session) {
		callCount++
	})

	_, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	_, err = manager.Open("client-2", "other-mac", "100.64.0.2")

	require.ErrorIs(t, err, ErrSessionActive)
	assert.Zero(t, callCount)
}

func TestOpenHandlerRunsAfterEndHandlerForExpiredSession(t *testing.T) {
	manager, clock := newClockedManager()
	events := []string{}

	manager.SetEndHandler(func(endedSession Session) {
		events = append(events, "end:"+endedSession.ClientID)
	})
	manager.SetOpenHandler(func(openedSession Session) {
		events = append(events, "open:"+openedSession.ClientID)

		active, hasActive := manager.GetActive()
		assert.True(t, hasActive, "建立处理函数在锁外执行")
		assert.Equal(t, openedSession.ID, active.ID)
	})

	_, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	clock.Advance(time.Minute)
	_, err = manager.Open("client-2", "other-mac", "100.64.0.2")
	require.NoError(t, err)

	assert.Equal(t, []string{"open:client-1", "end:client-1", "open:client-2"}, events)
}

func TestOpenHandlerRunsForReplacementButNotForRejectedOpen(t *testing.T) {
	manager, _ := newClockedManager()
	openedIDs := []string{}

	manager.SetOpenHandler(func(openedSession Session) {
		openedIDs = append(openedIDs, openedSession.ID)
	})

	first, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	second, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	_, err = manager.Open("client-2", "other-mac", "100.64.0.2")
	require.ErrorIs(t, err, ErrSessionActive)

	assert.Equal(t, []string{first.ID, second.ID}, openedIDs)
}

func TestEndHandlerRunsOutsideLock(t *testing.T) {
	manager, _ := newClockedManager()
	callCount := 0

	manager.SetEndHandler(func(Session) {
		callCount++

		_, hasActive := manager.GetActive()
		assert.False(t, hasActive)
	})

	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	require.NoError(t, manager.End(opened.ID))

	assert.Equal(t, 1, callCount)
}

func TestEndHandlerCanBeCleared(t *testing.T) {
	manager, _ := newClockedManager()
	recorder := &endRecorder{}
	manager.SetEndHandler(recorder.handle)
	manager.SetEndHandler(nil)

	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	require.NoError(t, manager.End(opened.ID))

	assert.Empty(t, recorder.getSessions())
}

func TestRunExpiryCheckReclaimsExpiredSession(t *testing.T) {
	manager, clock := newClockedManager()
	recorder := &endRecorder{}
	manager.SetEndHandler(recorder.handle)

	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	ended := manager.WatchEnd(opened.ID)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		manager.RunExpiryCheck(ctx, 5*time.Millisecond)
	}()

	clock.Advance(31 * time.Second)

	select {
	case <-ended:
	case <-time.After(2 * time.Second):
		t.Fatal("定时检查没有回收过期会话")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("取消 ctx 后 RunExpiryCheck 没有退出")
	}

	sessions := recorder.getSessions()
	require.Len(t, sessions, 1)
	assert.Equal(t, opened.ID, sessions[0].ID)
}

func TestRunExpiryCheckReturnsImmediatelyForNonPositiveInterval(t *testing.T) {
	manager, _ := newClockedManager()
	done := make(chan struct{})

	go func() {
		defer close(done)

		manager.RunExpiryCheck(context.Background(), 0)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("interval 为 0 时应立即返回")
	}
}

func TestMarkPairingRevocableIsPassedToEndHandler(t *testing.T) {
	manager, _ := newClockedManager()
	recorder := &endRecorder{}
	manager.SetEndHandler(recorder.handle)

	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	require.False(t, opened.IsPairingRevocable)
	require.True(t, manager.MarkPairingRevocable(opened.ID))
	require.NoError(t, manager.End(opened.ID))

	ended := recorder.getSessions()

	require.Len(t, ended, 1)
	assert.True(t, ended[0].IsPairingRevocable)
}

func TestMarkPairingRevocableRejectsUnknownSession(t *testing.T) {
	manager, _ := newClockedManager()

	assert.False(t, manager.MarkPairingRevocable("missing"))

	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	assert.False(t, manager.MarkPairingRevocable("other-id"))
	assert.False(t, opened.IsPairingRevocable)
}

func TestEndWithReasonPassesReasonToEndHandler(t *testing.T) {
	testCases := []struct {
		name   string
		reason EndReason
	}{
		{"控制端结束", EndReasonControllerEnded},
		{"本机断开", EndReasonHostLocalEnded},
		{"关闭被控", EndReasonRemoteControlDisabled},
		{"未指定", EndReasonUnspecified},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			manager, _ := newClockedManager()
			recorder := &endRecorder{}
			manager.SetEndHandler(recorder.handle)

			opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
			require.NoError(t, err)
			require.NoError(t, manager.EndWithReason(opened.ID, testCase.reason))

			ended := recorder.getSessions()

			require.Len(t, ended, 1)
			assert.Equal(t, testCase.reason, ended[0].EndReason)
		})
	}
}

func TestEndWithReasonRejectsUnknownSession(t *testing.T) {
	manager, _ := newClockedManager()

	assert.ErrorIs(t, manager.EndWithReason("missing", EndReasonHostLocalEnded), ErrSessionNotFound)
}

func TestLeaseExpiryReportsNetworkLostReason(t *testing.T) {
	manager, clock := newClockedManager()
	recorder := &endRecorder{}
	manager.SetEndHandler(recorder.handle)

	_, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	clock.Advance(31 * time.Second)
	_, _ = manager.GetActive()

	ended := recorder.getSessions()

	require.Len(t, ended, 1)
	assert.Equal(t, EndReasonNetworkLost, ended[0].EndReason)
}

func TestMarkRecordIsPassedToEndHandler(t *testing.T) {
	manager, _ := newClockedManager()
	recorder := &endRecorder{}
	manager.SetEndHandler(recorder.handle)

	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	require.True(t, manager.MarkRecord(opened.ID, "record-1"))
	require.False(t, manager.MarkRecord("other-id", "record-2"))
	require.NoError(t, manager.End(opened.ID))

	ended := recorder.getSessions()

	require.Len(t, ended, 1)
	assert.Equal(t, "record-1", ended[0].RecordID)
}

func TestMarkRecordRejectsWhenNoSession(t *testing.T) {
	manager, _ := newClockedManager()

	assert.False(t, manager.MarkRecord("missing", "record-1"))
}

func receiveActiveState(t *testing.T, states <-chan ActiveState) ActiveState {
	t.Helper()

	select {
	case state, isOpen := <-states:
		require.True(t, isOpen)

		return state
	case <-time.After(time.Second):
		t.Fatal("没有收到会话状态")

		return ActiveState{}
	}
}

func TestWatchPushesCurrentStateThenStartAndEnd(t *testing.T) {
	manager, _ := newClockedManager()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	states := manager.Watch(ctx)

	assert.False(t, receiveActiveState(t, states).HasActive)

	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	started := receiveActiveState(t, states)

	assert.True(t, started.HasActive)
	assert.Equal(t, opened.ID, started.Session.ID)

	require.NoError(t, manager.End(opened.ID))
	assert.False(t, receiveActiveState(t, states).HasActive)
}

func TestWatchPushesCurrentSessionFirst(t *testing.T) {
	manager, _ := newClockedManager()
	opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	first := receiveActiveState(t, manager.Watch(ctx))

	assert.True(t, first.HasActive)
	assert.Equal(t, opened.ID, first.Session.ID)
}

func TestWatchPushesReplacementAndExpiry(t *testing.T) {
	manager, clock := newClockedManager()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	states := manager.Watch(ctx)
	receiveActiveState(t, states)

	first, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	assert.Equal(t, first.ID, receiveActiveState(t, states).Session.ID)

	second, err := manager.Open("client-1", "work-mac", "100.64.0.1")
	require.NoError(t, err)
	assert.Equal(t, second.ID, receiveActiveState(t, states).Session.ID, "同设备替换应推送新会话")

	clock.Advance(31 * time.Second)
	_, _ = manager.GetActive()

	assert.False(t, receiveActiveState(t, states).HasActive, "租约过期应推送无会话")
}

func TestWatchClosesChannelWhenContextIsCancelled(t *testing.T) {
	manager, _ := newClockedManager()
	ctx, cancel := context.WithCancel(context.Background())
	states := manager.Watch(ctx)
	receiveActiveState(t, states)

	cancel()

	select {
	case _, isOpen := <-states:
		assert.False(t, isOpen)
	case <-time.After(time.Second):
		t.Fatal("取消后通道应关闭")
	}
}

func TestWatchKeepsLatestStateWhenSubscriberIsSlow(t *testing.T) {
	manager, _ := newClockedManager()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	states := manager.Watch(ctx)

	var lastOpened Session

	for round := 0; round < activeSubscriberBuffer*3; round++ {
		opened, err := manager.Open("client-1", "work-mac", "100.64.0.1")
		require.NoError(t, err)

		lastOpened = opened
	}

	var lastReceived ActiveState

	for len(states) > 0 {
		lastReceived = <-states
	}

	assert.True(t, lastReceived.HasActive)
	assert.Equal(t, lastOpened.ID, lastReceived.Session.ID)
}
