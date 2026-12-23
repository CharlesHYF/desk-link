// HostInfoService 服务端实现的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package remoteapi

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// streamWaitTimeout 是等待流消息的上限。
const streamWaitTimeout = 3 * time.Second

func TestWatchHostInfoSendsCurrentThenUpdates(t *testing.T) {
	env := newTestEnv(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), streamWaitTimeout)
	defer cancel()

	stream, err := env.hostInfoClient().WatchHostInfo(ctx, connect.NewRequest(&desklinkv1.WatchHostInfoRequest{}))
	require.NoError(t, err)

	require.True(t, stream.Receive())
	assert.True(t, stream.Msg().GetHostInfo().GetIsRemoteControlAllowed())

	require.NoError(t, env.provider.SetRemoteControlAllowed(false))

	require.True(t, stream.Receive())
	assert.False(t, stream.Msg().GetHostInfo().GetIsRemoteControlAllowed())
	assert.NoError(t, stream.Close())
}

func TestWatchHostInfoEndsWhenClientCancels(t *testing.T) {
	env := newTestEnv(t, false)
	ctx, cancel := context.WithCancel(context.Background())

	stream, err := env.hostInfoClient().WatchHostInfo(ctx, connect.NewRequest(&desklinkv1.WatchHostInfoRequest{}))
	require.NoError(t, err)
	require.True(t, stream.Receive())

	cancel()

	assert.False(t, stream.Receive())
}
