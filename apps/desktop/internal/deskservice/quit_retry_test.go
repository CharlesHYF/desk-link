// 核验控制会话遇到临时错误后能否重新完成桌面退出
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package deskservice

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

func TestRetryDesktopAfterTransientSessionError(t *testing.T) {
	fix := newFixture(t)
	const sessionID = "current-session"
	fix.connection.connectFunc = func(context.Context) (*desklinkv1.ConnectDeviceResponse, error) {
		response := newConnectResponse(false)
		response.SessionId = sessionID
		response.CanEndBySessionId = true

		return response, nil
	}
	fix.connection.endError = connect.NewError(connect.CodeUnavailable, errors.New("隔离会话暂不可达"))
	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)
	handle := fix.waitForHandle(t, 0)
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()

	require.Error(t, PrepareQuit(ctx, fix.service, false))
	fix.connection.endError = nil
	require.NoError(t, PrepareQuit(ctx, fix.service, false))
	require.NoError(t, PrepareQuit(ctx, fix.service, false))
	require.Equal(t, []string{sessionID, sessionID}, fix.connection.getEndSessionIDs())
	require.Equal(t, 1, handle.getStopCalls())
}

func TestRetryDesktopWithOlderCoreRequiresVerifiedLocalStop(t *testing.T) {
	fix := newFixture(t)
	fix.connection.endError = connect.NewError(connect.CodeUnavailable, errors.New("本机会话暂不可达"))
	require.NoError(t, fix.service.ConnectDevice(testDeviceID, testDeviceName))
	fix.emitter.waitForCount(t, EventConnectFinished, 1)
	handle := fix.waitForHandle(t, 0)

	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()

	require.Error(t, PrepareQuit(ctx, fix.service, false))
	fix.connection.endError = nil
	require.Error(t, PrepareQuit(ctx, fix.service, false))
	require.Equal(t, []string{""}, fix.connection.getEndSessionIDs())

	require.NoError(t, PrepareQuit(ctx, fix.service, true))
	require.Equal(t, 1, fix.connection.getEndCalls())
	require.Equal(t, 1, handle.getStopCalls())
}
