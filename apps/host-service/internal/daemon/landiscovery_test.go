// 会话结束刷新临时验证码与局域网设备 ID 发现应答条件的测试
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package daemon

import (
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connectcode"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/records"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

func TestSessionEndRefreshesCodeButReplaceDoesNot(t *testing.T) {
	codes, err := connectcode.NewManager(connectcode.Options{})
	require.NoError(t, err)
	store, err := records.New(records.Options{})
	require.NoError(t, err)
	stream := newHostStream(slog.New(slog.DiscardHandler), nil, Options{})
	sessions := session.NewManager()
	sessions.SetEndHandler(buildSessionEndHandler(slog.New(slog.DiscardHandler), store, stream, codes))
	sessions.SetReplaceHandler(buildSessionReplaceHandler(store, stream))

	codeBefore := codes.GetInfo().TemporaryCode
	opened, err := sessions.Open("client-1", "helper-pc", "192.168.1.8")
	require.NoError(t, err)
	assert.Equal(t, codeBefore, codes.GetInfo().TemporaryCode, "连接成功不刷新验证码")

	_, err = sessions.Open("client-1", "helper-pc", "192.168.1.8")
	require.NoError(t, err)
	assert.Equal(t, codeBefore, codes.GetInfo().TemporaryCode, "同一设备重连替换旧会话不刷新")

	active, isActive := sessions.GetActive()
	require.True(t, isActive)
	assert.NotEqual(t, opened.ID, active.ID)

	require.NoError(t, sessions.EndWithReason(active.ID, session.EndReasonControllerEnded))
	assert.NotEqual(t, codeBefore, codes.GetInfo().TemporaryCode, "会话结束后刷新验证码")
}

func TestLANDiscoveryAnswersOnlyWhenLANConnectIsAvailable(t *testing.T) {
	codes, err := connectcode.NewManager(connectcode.Options{})
	require.NoError(t, err)

	node := &fakeServiceNode{fakeTailnetNode: newFakeTailnetNode()}
	stream := newHostStream(slog.New(slog.DiscardHandler), node, Options{IsLANForwardingEnabled: true})
	stream.BindLANConnect(codes)
	source := &lanDiscoverySource{codes: codes, stream: stream}

	assert.Equal(t, codes.GetDeviceCode(), source.GetDeviceCode())

	node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateNeedsLogin})
	state, isAnswered := source.GetAnswerState(context.Background())
	assert.True(t, isAnswered, "未登录时应答")
	assert.True(t, state.IsRemoteControlAllowed)
	assert.False(t, state.IsReachable, "没有局域网接口时标明不可连接")

	node.setStatus(tailnet.NodeStatus{State: tailnet.LoginStateRunning})
	_, isAnswered = source.GetAnswerState(context.Background())
	assert.True(t, isAnswered, "已登录且允许局域网连接时应答")

	require.NoError(t, codes.SetLANConnectAllowed(false))
	_, isAnswered = source.GetAnswerState(context.Background())
	assert.False(t, isAnswered, "已登录且关闭局域网连接时不应答")
}
