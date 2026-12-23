// 验证临时 Sunshine 检查与实际采集代次的被控条件
// 创建日期：2026-12-09
// 修改日期：2026-12-10

package daemon

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

type permissionCaptureFixture struct {
	isConsoleAvailable bool
	process            macdeploy.ProcessIdentity
}

func (capture *permissionCaptureFixture) CheckConsole(context.Context) error {
	if !capture.isConsoleAvailable {
		return macdeploy.ErrNoConsoleUser
	}

	return nil
}

func (capture *permissionCaptureFixture) GetActiveProcess(ctx context.Context) (macdeploy.ProcessIdentity, error) {
	return capture.process, capture.CheckConsole(ctx)
}

func (capture *permissionCaptureFixture) Start(context.Context) error {
	return nil
}

func (capture *permissionCaptureFixture) Stop(context.Context) error {
	return nil
}

type permissionRemoteSwitch struct {
	isAllowed       bool
	disableRevision uint64
}

func (settings *permissionRemoteSwitch) GetRemoteControlState() (bool, uint64) {
	return settings.isAllowed, settings.disableRevision
}

func (*permissionRemoteSwitch) WatchChanges(context.Context) <-chan struct{} {
	return nil
}

type permissionAPI struct {
	fakeSunshineAPI
	permissions    sunshine.PermissionsResponse
	permissionsErr error
	requested      []sunshine.PermissionID
}

func (client *permissionAPI) GetPermissions(context.Context) (sunshine.PermissionsResponse, error) {
	return client.permissions, client.permissionsErr
}

func (client *permissionAPI) RequestPermission(_ context.Context, id sunshine.PermissionID) error {
	client.requested = append(client.requested, id)

	return nil
}

type permissionInstance struct {
	capture   *permissionCaptureFixture
	client    *permissionAPI
	starts    int
	stops     int
	stopError error
}

func (instance *permissionInstance) Start(context.Context) (ports.PortSet, error) {
	instance.starts++
	instance.capture.process = macdeploy.ProcessIdentity{
		PID:        601 + instance.starts,
		StartedSec: uint64(instance.starts),
	}

	return ports.DerivePortSet(ports.StandardBase)
}

func (instance *permissionInstance) Stop(context.Context) error {
	instance.stops++

	return instance.stopError
}

func (instance *permissionInstance) NewClient() (SunshineAPI, error) {
	return instance.client, nil
}

func (instance *permissionInstance) GetCertFile() string {
	return ""
}

func newPermissionStreamFixture(t *testing.T) (*hostStream, *permissionInstance, *permissionRemoteSwitch) {
	t.Helper()

	capture := &permissionCaptureFixture{isConsoleAvailable: true}
	instance := &permissionInstance{
		capture: capture,
		client: &permissionAPI{
			permissions: sunshine.PermissionsResponse{
				ScreenRecording: &sunshine.PermissionResponse{
					Status:        sunshine.PermissionDenied,
					IsRequired:    true,
					IsVerifiable:  true,
					IsRequestable: true,
				},
				Input: &sunshine.PermissionResponse{
					Status:        sunshine.PermissionDenied,
					IsRequired:    false,
					IsVerifiable:  true,
					IsRequestable: true,
				},
			},
		},
	}
	settings := &permissionRemoteSwitch{}
	stream := newHostStream(slog.New(slog.DiscardHandler), nil, Options{
		SunshineBinaryPath:     "/installed/Sunshine",
		SunshineCapture:        capture,
		SunshineServiceControl: capture,
		NewSunshine: func(sunshine.Options) (SunshineInstance, error) {
			return instance, nil
		},
	})
	stream.BindRemoteControl(settings)
	stream.Start(context.Background())
	t.Cleanup(func() {
		_ = stream.Stop()
	})

	return stream, instance, settings
}

func TestTemporarySunshineCheckNeverOpensRemoteAdmission(t *testing.T) {
	stream, instance, settings := newPermissionStreamFixture(t)
	ctx := context.Background()

	require.Zero(t, instance.starts)
	assert.Equal(t, desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_IDLE, stream.GetSunshinePermissionStatus(ctx).GetCheckStatus())
	assert.False(t, stream.canAcceptSunshineSession(ctx))

	_, err := stream.UpdateSunshinePermissionCheck(ctx, desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_START)
	require.NoError(t, err)
	require.Equal(t, 1, instance.starts)
	assert.False(t, settings.isAllowed)
	assert.Nil(t, stream.forwarding)
	assert.Nil(t, stream.lanForward)
	assert.False(t, stream.canAcceptSunshineSession(ctx))

	require.Error(t, stream.RequestSunshinePermission(ctx, sunshine.PermissionInput))
	require.NoError(t, stream.RequestSunshinePermission(ctx, sunshine.PermissionScreenRecording))
	assert.Equal(t, []sunshine.PermissionID{sunshine.PermissionScreenRecording}, instance.client.requested)
	assert.Equal(t, string(sunshine.PermissionDenied), stream.GetSunshinePermissionStatus(ctx).GetScreenRecording().GetStatus())

	instance.client.permissions.ScreenRecording.Status = sunshine.PermissionGranted
	pending := stream.GetSunshinePermissionStatus(ctx)
	assert.True(t, pending.GetIsRestartRequired())
	assert.False(t, pending.GetIsHostReady())

	_, err = stream.UpdateSunshinePermissionCheck(ctx, desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_RESTART)
	require.NoError(t, err)
	require.Equal(t, 2, instance.starts)
	stream.permissionState.readyAfter = time.Now().Add(-time.Second)
	assert.True(t, stream.GetSunshinePermissionStatus(ctx).GetIsHostReady())
	assert.False(t, stream.canAcceptSunshineSession(ctx))

	settings.isAllowed = true
	stream.reconcileForwarding(ctx)
	assert.True(t, stream.canAcceptSunshineSession(ctx))

	instance.capture.isConsoleAvailable = false
	assert.False(t, stream.canAcceptSunshineSession(ctx))
	stream.reconcileForwarding(ctx)
	assert.Equal(t, 2, instance.stops)
}

func TestExpiredSunshineCheckStopsAndRetainsInstanceForRetryOnFailure(t *testing.T) {
	stream, instance, _ := newPermissionStreamFixture(t)
	ctx := context.Background()

	_, err := stream.UpdateSunshinePermissionCheck(ctx, desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_START)
	require.NoError(t, err)

	stream.permissionState.expiresAt = time.Now().Add(-time.Second)
	instance.stopError = errors.New("停止失败")
	stream.reconcileForwarding(ctx)
	require.Equal(t, instance, stream.instance)
	assert.False(t, stream.canAcceptSunshineSession(ctx))

	instance.stopError = nil
	stream.reconcileForwarding(ctx)

	assert.Nil(t, stream.instance)
	assert.Equal(t, 2, instance.stops)
	assert.Equal(t, desklinkv1.SunshinePermissionCheckStatus_SUNSHINE_PERMISSION_CHECK_STATUS_EXPIRED, stream.GetSunshinePermissionStatus(ctx).GetCheckStatus())
}

func TestStopSunshineHonorsCanceledBudgetWhileWaitingForReconciliation(t *testing.T) {
	stream, _, _ := newPermissionStreamFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	stream.reconcileMutex.Lock()
	err := stream.StopWithContext(ctx)
	stream.reconcileMutex.Unlock()

	require.ErrorIs(t, err, context.Canceled)
}

func TestSunshinePermissionCheckSurvivesUnrelatedHostInfoChange(t *testing.T) {
	stream, instance, settings := newPermissionStreamFixture(t)
	ctx := t.Context()

	_, err := stream.UpdateSunshinePermissionCheck(ctx, desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_START)
	require.NoError(t, err)
	deadline := stream.permissionState.expiresAt
	require.True(t, deadline.After(time.Now()))

	stream.HandleRemoteControlChanged(ctx)

	require.Equal(t, deadline, stream.permissionState.expiresAt)
	require.Zero(t, instance.stops)

	settings.isAllowed = true
	stream.HandleRemoteControlChanged(ctx)
	_, err = stream.UpdateSunshinePermissionCheck(ctx, desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_CANCEL)
	require.NoError(t, err)
	require.Zero(t, instance.stops)

	settings.isAllowed = false
	settings.disableRevision++
	stream.HandleRemoteControlChanged(ctx)
	require.Equal(t, 1, instance.stops)
}

func TestSunshinePromotionRevokesLeftoverTemporaryPairingsBeforeAdmission(t *testing.T) {
	stream, instance, settings := newPermissionStreamFixture(t)
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), RevocablePairingsFileName)
	stream.revocations = newRevocablePairingStore(newDiscardLogger(), path)
	require.NoError(t, stream.revocations.Add("uuid-ended-code-session"))
	instance.client.pairedClients = []sunshine.PairedClient{
		{
			Name: "Office Mac",
			UUID: "uuid-same-account",
		},

		{
			Name: "Office Mac",
			UUID: "uuid-ended-code-session",
		},
	}
	instance.client.permissions.ScreenRecording.Status = sunshine.PermissionGranted
	instance.client.setUnpairError(errors.New("取消配对失败"))

	_, err := stream.UpdateSunshinePermissionCheck(ctx, desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_START)
	require.NoError(t, err)
	stream.permissionState.readyAfter = time.Now().Add(-time.Second)
	assert.False(t, stream.canAcceptSunshineSession(ctx))
	assert.Equal(t, []string{"uuid-ended-code-session"}, readStoredRevocations(t, path))

	settings.isAllowed = true
	stream.HandleRemoteControlChanged(ctx)

	assert.False(t, stream.canAcceptSunshineSession(ctx))
	assert.Nil(t, stream.forwarding)
	assert.Nil(t, stream.lanForward)
	assert.Equal(t, []string{"uuid-ended-code-session"}, readStoredRevocations(t, path))

	instance.client.setUnpairError(nil)
	stream.HandleRemoteControlChanged(ctx)

	assert.True(t, stream.canAcceptSunshineSession(ctx))
	assert.Equal(t, []string{"uuid-ended-code-session"}, instance.client.getUnpairedUUIDs())
	assert.Empty(t, readStoredRevocations(t, path))
	assert.Equal(t, 1, instance.starts)
}

// newReadyPermissionStream 创建已开启被控且权限齐全、已进入可被控状态的 macOS 被控端。
func newReadyPermissionStream(t *testing.T) (*hostStream, *permissionInstance) {
	t.Helper()

	stream, instance, settings := newPermissionStreamFixture(t)
	instance.client.permissions.ScreenRecording.Status = sunshine.PermissionGranted
	settings.isAllowed = true
	stream.HandleRemoteControlChanged(t.Context())
	stream.permissionState.readyAfter = time.Now().Add(-time.Second)
	stream.HandleRemoteControlChanged(t.Context())
	require.True(t, stream.permissionState.wasHostReady)

	return stream, instance
}

func TestMacHostKeepsAdmissionWhenPermissionQueryFailsBriefly(t *testing.T) {
	stream, instance := newReadyPermissionStream(t)
	instance.client.permissionsErr = context.DeadlineExceeded

	stream.HandleRemoteControlChanged(t.Context())
	stream.HandleRemoteControlChanged(t.Context())

	assert.True(t, stream.permissionState.wasHostReady, "Sunshine 权限查询短暂失败时不应关闭被控准入并结束会话")

	instance.client.permissionsErr = nil
	stream.HandleRemoteControlChanged(t.Context())

	assert.True(t, stream.permissionState.wasHostReady)
	assert.True(t, stream.permissionState.queryFailedSince.IsZero(), "查询恢复后清除失败起点")
}

func TestMacHostClosesAdmissionWhenPermissionQueryKeepsFailing(t *testing.T) {
	stream, instance := newReadyPermissionStream(t)
	instance.client.permissionsErr = context.DeadlineExceeded

	stream.HandleRemoteControlChanged(t.Context())
	stream.permissionState.queryFailedSince = time.Now().Add(-sunshinePermissionQueryFailureGrace - time.Second)
	stream.HandleRemoteControlChanged(t.Context())

	assert.False(t, stream.permissionState.wasHostReady)
}

func TestMacHostClosesAdmissionImmediatelyWhenScreenPermissionRevoked(t *testing.T) {
	stream, instance := newReadyPermissionStream(t)
	instance.client.permissions.ScreenRecording.Status = sunshine.PermissionDenied

	stream.HandleRemoteControlChanged(t.Context())

	assert.False(t, stream.permissionState.wasHostReady)
}

func TestRestartRechecksWhenRunningSunshineStillReportsDenied(t *testing.T) {
	stream, instance, _ := newPermissionStreamFixture(t)
	ctx := context.Background()

	_, err := stream.UpdateSunshinePermissionCheck(ctx, desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_START)
	require.NoError(t, err)
	require.Equal(t, 1, instance.starts)

	// 运行中的 Sunshine 在用户于系统设置授权后仍返回 denied，只有新进程才能读到授权结果
	status := stream.GetSunshinePermissionStatus(ctx)
	require.Equal(t, string(sunshine.PermissionDenied), status.GetScreenRecording().GetStatus())
	require.False(t, status.GetIsRestartRequired())

	_, err = stream.UpdateSunshinePermissionCheck(ctx, desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_RESTART)
	require.NoError(t, err, "必需权限未授权时允许重启 Sunshine 复查")
	assert.Equal(t, 2, instance.starts)
}

func TestRestartIsRejectedWhenHostIsReady(t *testing.T) {
	stream, instance, _ := newPermissionStreamFixture(t)
	ctx := context.Background()
	instance.client.permissions.ScreenRecording.Status = sunshine.PermissionGranted

	_, err := stream.UpdateSunshinePermissionCheck(ctx, desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_START)
	require.NoError(t, err)
	stream.permissionState.readyAfter = time.Now().Add(-time.Second)
	require.True(t, stream.GetSunshinePermissionStatus(ctx).GetIsHostReady())

	_, err = stream.UpdateSunshinePermissionCheck(ctx, desklinkv1.SunshinePermissionCheckAction_SUNSHINE_PERMISSION_CHECK_ACTION_RESTART)
	require.Error(t, err, "权限已就绪时不重启 Sunshine")
	assert.Equal(t, 1, instance.starts)
}
