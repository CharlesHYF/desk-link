//go:build !windows

// 校验应用包删除判定状态机的状态转移与输出动作
// 创建日期：2026-12-05
// 修改日期：2026-12-07

package appwatch

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// newWaitingJudge 创建并推进到 waiting 状态的状态机。
func newWaitingJudge(t *testing.T) *Judge {
	t.Helper()

	judge := NewJudge()
	actions := judge.Handle(Event{Kind: EventAppMissing})
	assert.Equal(t, []Action{{Kind: ActionStartWait}}, actions)
	assert.Equal(t, StateWaiting, judge.State())

	return judge
}

func TestJudgeInitialStateIsWatching(t *testing.T) {
	judge := NewJudge()

	assert.Equal(t, StateWatching, judge.State())
}

func TestJudgeWatchingIgnoresPresentAndStaleEvents(t *testing.T) {
	judge := NewJudge()

	assert.Empty(t, judge.Handle(Event{Kind: EventAppPresent}))
	assert.Empty(t, judge.Handle(Event{Kind: EventPauseOff}))
	assert.Empty(t, judge.Handle(Event{Kind: EventWaitExpired}))
	assert.Equal(t, StateWatching, judge.State())
}

func TestJudgeMissingStartsWaitOnce(t *testing.T) {
	judge := newWaitingJudge(t)

	assert.Empty(t, judge.Handle(Event{Kind: EventAppMissing}))
	assert.Equal(t, StateWaiting, judge.State())
}

func TestJudgePutBackWithinWaitCancelsWaitWithoutDelete(t *testing.T) {
	judge := newWaitingJudge(t)

	actions := judge.Handle(Event{Kind: EventAppPresent})

	assert.Equal(t, []Action{{Kind: ActionCancelWait}}, actions)
	assert.Equal(t, StateWatching, judge.State())
}

func TestJudgeWaitExpiredWithCopyRewatchesFirstSortedCopy(t *testing.T) {
	judge := newWaitingJudge(t)
	copies := []string{"/Users/b/Applications/DeskLink.app", "/Applications/DeskLink.app", "/Users/a/Applications/DeskLink.app"}

	actions := judge.Handle(Event{Kind: EventWaitExpired, Copies: copies})

	assert.Equal(t, []Action{{Kind: ActionRewatch, NewPath: "/Applications/DeskLink.app"}}, actions)
	assert.Equal(t, StateWatching, judge.State())
	assert.Equal(t, "/Users/b/Applications/DeskLink.app", copies[0], "不得修改传入的副本列表顺序")
}

func TestJudgeWaitExpiredWithoutCopyConfirmsDelete(t *testing.T) {
	judge := newWaitingJudge(t)

	actions := judge.Handle(Event{Kind: EventWaitExpired, Copies: nil})

	assert.Equal(t, []Action{{Kind: ActionConfirmDelete}}, actions)
}

func TestJudgePauseOnWhileWaitingCancelsWait(t *testing.T) {
	judge := newWaitingJudge(t)

	actions := judge.Handle(Event{Kind: EventPauseOn})

	assert.Equal(t, []Action{{Kind: ActionCancelWait}}, actions)
	assert.Equal(t, StatePaused, judge.State())
}

func TestJudgePauseOnWhileWatchingEntersPausedWithoutAction(t *testing.T) {
	judge := NewJudge()

	assert.Empty(t, judge.Handle(Event{Kind: EventPauseOn}))
	assert.Equal(t, StatePaused, judge.State())
}

func TestJudgePausedIgnoresAppEventsAndExpiry(t *testing.T) {
	judge := NewJudge()
	judge.Handle(Event{Kind: EventPauseOn})

	assert.Empty(t, judge.Handle(Event{Kind: EventAppMissing}))
	assert.Empty(t, judge.Handle(Event{Kind: EventAppPresent}))
	assert.Empty(t, judge.Handle(Event{Kind: EventWaitExpired}))
	assert.Empty(t, judge.Handle(Event{Kind: EventPauseOn}))
	assert.Equal(t, StatePaused, judge.State())
}

func TestJudgePauseOffRequestsImmediateRecheck(t *testing.T) {
	judge := NewJudge()
	judge.Handle(Event{Kind: EventPauseOn})

	actions := judge.Handle(Event{Kind: EventPauseOff})

	assert.Equal(t, []Action{{Kind: ActionRecheck}}, actions)
	assert.Equal(t, StateWatching, judge.State())
}

func TestJudgeMissingAfterPauseOffStartsFreshWait(t *testing.T) {
	judge := newWaitingJudge(t)
	judge.Handle(Event{Kind: EventPauseOn})
	judge.Handle(Event{Kind: EventPauseOff})

	actions := judge.Handle(Event{Kind: EventAppMissing})

	assert.Equal(t, []Action{{Kind: ActionStartWait}}, actions)
	assert.Equal(t, StateWaiting, judge.State())
}

func TestJudgeStaleWaitExpiredAfterPutBackIsIgnored(t *testing.T) {
	judge := newWaitingJudge(t)
	judge.Handle(Event{Kind: EventAppPresent})

	assert.Empty(t, judge.Handle(Event{Kind: EventWaitExpired}))
	assert.Equal(t, StateWatching, judge.State())
}
