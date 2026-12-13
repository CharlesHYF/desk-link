// 被控端防窥设置在会话开始、结束、Sunshine 启动与切换显示器重启时的调用与失败处理
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package daemon

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// fakePrivacySource 返回固定的防窥设置。
type fakePrivacySource struct {
	isEnabled bool
}

func (source *fakePrivacySource) IsPrivacyModeEnabled() bool {
	return source.isEnabled
}

func TestSunshineStartClearsLeftoverPrivacy(t *testing.T) {
	fixture := newStreamFixture(t)
	stop := fixture.runFixture(t)
	defer stop()

	calls, _ := fixture.instance.api.getPrivacyCalls()

	assert.Equal(t, []bool{false}, calls, "Sunshine 启动后先关闭会话防窥开关，清除异常退出前的残留")
}

func TestSessionWithPrivacyOffKeepsSunshinePrivacyOff(t *testing.T) {
	fixture := newStreamFixture(t)
	stop := fixture.runFixture(t)
	defer stop()

	fixture.openSession(t)

	calls, _ := fixture.instance.api.getPrivacyCalls()

	assert.Equal(t, []bool{false, false}, calls, "默认关闭时会话开始也按关闭设置")
}

func TestSessionWithPrivacyOnEnablesAndEndClearsBeforeClosingStream(t *testing.T) {
	fixture := newStreamFixture(t)
	stop := fixture.runFixture(t)
	defer stop()

	localClient := fixture.newLocalClient(t)
	_, err := localClient.SetPrivacyModeEnabled(context.Background(), connect.NewRequest(&desklinkv1.SetPrivacyModeEnabledRequest{IsEnabled: true}))
	require.NoError(t, err)

	status, err := localClient.GetLocalStatus(context.Background(), connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	require.NoError(t, err)
	assert.True(t, status.Msg.GetIsPrivacyModeEnabled())

	fixture.openSession(t)

	calls, _ := fixture.instance.api.getPrivacyCalls()
	require.Equal(t, []bool{false, true}, calls, "会话开始按设置开启防窥")

	_, err = localClient.EndActiveSession(context.Background(), connect.NewRequest(&desklinkv1.EndActiveSessionRequest{}))
	require.NoError(t, err)

	calls, closeCounts := fixture.instance.api.getPrivacyCalls()
	require.Equal(t, []bool{false, true, false}, calls, "会话结束关闭防窥")
	assert.Equal(t, 0, closeCounts[2], "先关闭防窥恢复物理屏，再关闭串流")
	assert.Equal(t, 1, fixture.instance.api.getCloseCount())
}

func TestExpiredSessionClearsPrivacy(t *testing.T) {
	fixture := newStreamFixture(t)
	logger := slog.New(slog.NewTextHandler(fixture.output, nil))
	stream := newHostStream(logger, fixture.node, fixture.options)
	stream.BindPrivacyMode(&fakePrivacySource{isEnabled: true})
	stream.Start(context.Background())

	stream.HandleSessionOpen(session.Session{ID: "lost-network"})
	stream.HandleSessionEnd(session.Session{ID: "lost-network"})

	calls, _ := fixture.instance.api.getPrivacyCalls()

	assert.Equal(t, []bool{false, true, false}, calls, "租约过期等异常结束同样经结束处理关闭防窥")
}

func TestPrivacyFailureDoesNotBlockSession(t *testing.T) {
	fixture := newStreamFixture(t)
	fixture.instance.api.privacyErr = errors.New("Sunshine 缺少防窥接口")
	stop := fixture.runFixture(t)
	defer stop()

	response := fixture.openSession(t)

	assert.NotEmpty(t, response.GetSessionId(), "防窥设置失败不影响建立会话")
	assert.Contains(t, fixture.output.String(), "设置 Sunshine 防窥开关失败")
}

func TestHandleSessionOpenWithoutRunningSunshineOnlyLogs(t *testing.T) {
	fixture := newStreamFixture(t)
	logger := slog.New(slog.NewTextHandler(fixture.output, nil))
	stream := newHostStream(logger, fixture.node, fixture.options)
	stream.BindPrivacyMode(&fakePrivacySource{isEnabled: true})

	stream.HandleSessionOpen(session.Session{ID: "before-start"})

	calls, _ := fixture.instance.api.getPrivacyCalls()
	assert.Empty(t, calls)
	assert.Contains(t, fixture.output.String(), "无法设置防窥")
}

func TestSwitchOutputRestoresPrivacyForActiveSession(t *testing.T) {
	fixture := newStreamFixture(t)
	controller, stream, _, _, _ := newSwitchingStream(t, fixture)
	sessions := session.NewManager()
	stream.BindSessions(sessions)
	stream.BindPrivacyMode(&fakePrivacySource{isEnabled: true})

	require.NoError(t, controller.SetOutputName(context.Background(), "2"))

	calls, _ := fixture.instance.api.getPrivacyCalls()
	require.Equal(t, []bool{false}, calls, "没有会话时切换显示器不设置防窥")

	_, err := sessions.Open("client-1", "Control Mac", "100.64.0.9")
	require.NoError(t, err)
	require.NoError(t, controller.SetOutputName(context.Background(), "1"))

	calls, _ = fixture.instance.api.getPrivacyCalls()
	assert.Equal(t, []bool{false, true}, calls, "会话中切换显示器重启 Sunshine 后恢复防窥")
}

func TestProviderSatisfiesPrivacyModeSource(t *testing.T) {
	var source PrivacyModeSource = hostinfo.NewProvider("work-mac")

	assert.False(t, source.IsPrivacyModeEnabled(), "防窥默认关闭")
}
