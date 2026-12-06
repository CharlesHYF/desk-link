// 会话结束时流式调用被取消的单元测试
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

// openTokenWatchStream 以非同账号身份带令牌打开设备信息流，并读取首个快照。
func openTokenWatchStream(t *testing.T, env *testEnv, token string) *connect.ServerStreamForClient[desklinkv1.WatchHostInfoResponse] {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), streamWaitTimeout)
	t.Cleanup(cancel)

	stream, err := env.hostInfoClient().WatchHostInfo(ctx, withToken(&desklinkv1.WatchHostInfoRequest{}, token))
	require.NoError(t, err)
	require.True(t, stream.Receive())

	return stream
}

// requireStreamEndsUnauthenticated 断言流在等待时间内以 Unauthenticated 结束。
func requireStreamEndsUnauthenticated(t *testing.T, stream *connect.ServerStreamForClient[desklinkv1.WatchHostInfoResponse]) {
	t.Helper()

	for stream.Receive() {
	}

	requireCode(t, stream.Err(), connect.CodeUnauthenticated)
}

func TestWatchHostInfoEndsAfterEndSession(t *testing.T) {
	env := newTestEnv(t, false)
	sessionID, token := openSessionAsSameAccount(t, env)
	env.verifier.setSameAccount(false)
	stream := openTokenWatchStream(t, env, token)

	_, err := env.sessionClient().EndSession(context.Background(), withToken(&desklinkv1.EndSessionRequest{SessionId: sessionID}, token))
	require.NoError(t, err)

	requireStreamEndsUnauthenticated(t, stream)
}

func TestWatchHostInfoEndsAfterLocalEnd(t *testing.T) {
	env := newTestEnv(t, false)
	sessionID, token := openSessionAsSameAccount(t, env)
	env.verifier.setSameAccount(false)
	stream := openTokenWatchStream(t, env, token)

	require.NoError(t, env.sessions.End(sessionID))

	requireStreamEndsUnauthenticated(t, stream)
}

func TestWatchHostInfoEndsAfterLeaseExpires(t *testing.T) {
	env := newTestEnv(t, false)
	_, token := openSessionAsSameAccount(t, env)
	env.verifier.setSameAccount(false)
	stream := openTokenWatchStream(t, env, token)

	env.clock.Advance(31 * time.Second)

	requireStreamEndsUnauthenticated(t, stream)
}

func TestWatchHostInfoEndsAfterSameDeviceReplacesSession(t *testing.T) {
	env := newTestEnv(t, false)
	_, token := openSessionAsSameAccount(t, env)
	env.verifier.setSameAccount(false)
	stream := openTokenWatchStream(t, env, token)

	_, newToken := openSessionAsSameAccount(t, env)

	requireStreamEndsUnauthenticated(t, stream)
	assert.NotEqual(t, token, newToken)
}

func TestWatchHostInfoStaysOpenForSameAccountWithoutToken(t *testing.T) {
	env := newTestEnv(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), streamWaitTimeout)
	defer cancel()

	stream, err := env.hostInfoClient().WatchHostInfo(ctx, connect.NewRequest(&desklinkv1.WatchHostInfoRequest{}))
	require.NoError(t, err)
	require.True(t, stream.Receive())

	sessionID, token := env.openSession(t)
	_, err = env.sessionClient().EndSession(context.Background(), withToken(&desklinkv1.EndSessionRequest{SessionId: sessionID}, token))
	require.NoError(t, err)

	require.NoError(t, env.provider.SetRemoteControlAllowed(false))

	require.True(t, stream.Receive())
	assert.False(t, stream.Msg().GetHostInfo().GetIsRemoteControlAllowed())
}
