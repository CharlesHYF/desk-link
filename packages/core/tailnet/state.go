// 把 tsnet 的 ipn 状态与通知转换为 tailnet 包自己的状态事件
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"tailscale.com/ipn"
)

// parseBackendState 把 ipn.State 转换为 LoginState，未知取值返回 LoginStateUnknown。
func parseBackendState(state ipn.State) LoginState {
	switch state {
	case ipn.NeedsLogin:
		return LoginStateNeedsLogin
	case ipn.NeedsMachineAuth:
		return LoginStateNeedsMachineAuth
	case ipn.Starting, ipn.NoState:
		return LoginStateStarting
	case ipn.Running:
		return LoginStateRunning
	case ipn.Stopped:
		return LoginStateStopped
	default:
		return LoginStateUnknown
	}
}

// parseBackendStateText 把状态接口返回的 BackendState 文本转换为 LoginState。
func parseBackendStateText(text string) LoginState {
	switch text {
	case "NeedsLogin":
		return LoginStateNeedsLogin
	case "NeedsMachineAuth":
		return LoginStateNeedsMachineAuth
	case "NoState", "Starting":
		return LoginStateStarting
	case "Running":
		return LoginStateRunning
	case "Stopped":
		return LoginStateStopped
	default:
		return LoginStateUnknown
	}
}

// parseNotify 把 ipn.Notify 转换为 StateEvent，没有任何关心的字段时 hasContent 为 false。
func parseNotify(notify ipn.Notify) (event StateEvent, hasContent bool) {
	if notify.State != nil {
		event.State = parseBackendState(*notify.State)
		hasContent = true
	}

	if notify.BrowseToURL != nil && *notify.BrowseToURL != "" {
		event.AuthURL = *notify.BrowseToURL
		hasContent = true
	}

	if notify.LoginFinished != nil {
		event.IsLoginFinished = true
		hasContent = true
	}

	if notify.ErrMessage != nil && *notify.ErrMessage != "" {
		event.ErrMessage = *notify.ErrMessage
		hasContent = true
	}

	return event, hasContent
}
