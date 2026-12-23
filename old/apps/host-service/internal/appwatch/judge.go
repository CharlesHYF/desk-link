// 应用包删除判定状态机，只做状态转移，不访问文件系统与时间源
// 创建日期：2026-12-04
// 修改日期：2026-12-05

package appwatch

import "sort"

// State 是判定状态机的状态。
type State int

const (
	// StateWatching 表示应用包在位，持续监视。
	StateWatching State = iota

	// StateWaiting 表示应用包已消失，正在等待期内。
	StateWaiting

	// StatePaused 表示应用更新期间暂停监视。
	StatePaused
)

// EventKind 是输入事件的类型。
type EventKind int

const (
	// EventAppPresent 表示检查到应用包在位。
	EventAppPresent EventKind = iota

	// EventAppMissing 表示检查到应用包不在位。
	EventAppMissing

	// EventPauseOn 表示出现有效的暂停标记。
	EventPauseOn

	// EventPauseOff 表示暂停标记已删除或过期。
	EventPauseOff

	// EventWaitExpired 表示等待期结束，Copies 为废纸篓以外找到的副本。
	EventWaitExpired
)

// Event 是状态机的输入事件。
type Event struct {
	Kind   EventKind
	Copies []string
}

// ActionKind 是输出动作的类型。
type ActionKind int

const (
	// ActionStartWait 要求启动等待期计时。
	ActionStartWait ActionKind = iota

	// ActionCancelWait 要求取消等待期计时。
	ActionCancelWait

	// ActionRewatch 要求改为监视 NewPath，并更新安装记录。
	ActionRewatch

	// ActionConfirmDelete 要求执行清理。
	ActionConfirmDelete

	// ActionRecheck 要求立即重新检查一次应用包。
	ActionRecheck
)

// Action 是状态机的输出动作。
type Action struct {
	Kind    ActionKind
	NewPath string
}

// Judge 是应用包删除判定状态机，非并发安全，由 Watcher 在单个循环内使用。
type Judge struct {
	state State
}

// NewJudge 创建初始状态为 watching 的状态机。
func NewJudge() *Judge {
	return &Judge{state: StateWatching}
}

// State 获取当前状态。
func (judge *Judge) State() State {
	return judge.state
}

// Handle 处理一个输入事件并返回需要执行的动作，不适用于当前状态的事件被忽略。
func (judge *Judge) Handle(event Event) []Action {
	if event.Kind == EventPauseOn {
		return judge.handlePauseOn()
	}

	switch judge.state {
	case StateWatching:
		return judge.handleWatching(event)
	case StateWaiting:
		return judge.handleWaiting(event)
	case StatePaused:
		return judge.handlePaused(event)
	}

	return nil
}

// handlePauseOn 在任意状态进入 paused，等待期内同时取消计时。
func (judge *Judge) handlePauseOn() []Action {
	previousState := judge.state
	judge.state = StatePaused

	if previousState == StateWaiting {
		return []Action{{Kind: ActionCancelWait}}
	}

	return nil
}

// handleWatching 处理 watching 状态下的事件。
func (judge *Judge) handleWatching(event Event) []Action {
	if event.Kind != EventAppMissing {
		return nil
	}

	judge.state = StateWaiting

	return []Action{{Kind: ActionStartWait}}
}

// handleWaiting 处理 waiting 状态下的事件。
func (judge *Judge) handleWaiting(event Event) []Action {
	switch event.Kind {
	case EventAppPresent:
		judge.state = StateWatching

		return []Action{{Kind: ActionCancelWait}}
	case EventWaitExpired:
		judge.state = StateWatching

		if len(event.Copies) == 0 {
			return []Action{{Kind: ActionConfirmDelete}}
		}

		return []Action{{Kind: ActionRewatch, NewPath: pickFirstCopy(event.Copies)}}
	}

	return nil
}

// handlePaused 处理 paused 状态下的事件，只有暂停解除会离开该状态。
func (judge *Judge) handlePaused(event Event) []Action {
	if event.Kind != EventPauseOff {
		return nil
	}

	judge.state = StateWatching

	return []Action{{Kind: ActionRecheck}}
}

// pickFirstCopy 按路径排序取首个副本，不修改传入的切片。
func pickFirstCopy(copies []string) string {
	sortedCopies := make([]string, len(copies))
	copy(sortedCopies, copies)
	sort.Strings(sortedCopies)

	return sortedCopies[0]
}
