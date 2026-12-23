// ipn 状态与通知转换的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"tailscale.com/ipn"
	"tailscale.com/types/empty"
)

func TestParseBackendState(t *testing.T) {
	cases := []struct {
		name  string
		state ipn.State
		want  LoginState
	}{
		{name: "NoState", state: ipn.NoState, want: LoginStateStarting},
		{name: "NeedsLogin", state: ipn.NeedsLogin, want: LoginStateNeedsLogin},
		{name: "NeedsMachineAuth", state: ipn.NeedsMachineAuth, want: LoginStateNeedsMachineAuth},
		{name: "Stopped", state: ipn.Stopped, want: LoginStateStopped},
		{name: "Starting", state: ipn.Starting, want: LoginStateStarting},
		{name: "Running", state: ipn.Running, want: LoginStateRunning},
		{name: "未知取值", state: ipn.State(99), want: LoginStateUnknown},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, parseBackendState(testCase.state))
		})
	}
}

func TestParseBackendStateText(t *testing.T) {
	cases := map[string]LoginState{
		"NoState":          LoginStateStarting,
		"NeedsLogin":       LoginStateNeedsLogin,
		"NeedsMachineAuth": LoginStateNeedsMachineAuth,
		"Stopped":          LoginStateStopped,
		"Starting":         LoginStateStarting,
		"Running":          LoginStateRunning,
		"":                 LoginStateUnknown,
		"Other":            LoginStateUnknown,
	}

	for text, want := range cases {
		assert.Equal(t, want, parseBackendStateText(text), text)
	}
}

func TestParseNotifyCarriesRelevantFields(t *testing.T) {
	state := ipn.NeedsLogin
	authURL := "https://login.tailscale.com/a/abc"
	errMessage := "控制服务器拒绝"

	event, hasContent := parseNotify(ipn.Notify{
		State:         &state,
		BrowseToURL:   &authURL,
		LoginFinished: &empty.Message{},
		ErrMessage:    &errMessage,
	})

	assert.True(t, hasContent)
	assert.Equal(t, StateEvent{
		State:           LoginStateNeedsLogin,
		AuthURL:         authURL,
		IsLoginFinished: true,
		ErrMessage:      errMessage,
	}, event)
}

func TestParseNotifySkipsIrrelevantNotify(t *testing.T) {
	version := "1.102.4"
	emptyURL := ""

	_, hasContent := parseNotify(ipn.Notify{Version: version, BrowseToURL: &emptyURL})

	assert.False(t, hasContent)
}
