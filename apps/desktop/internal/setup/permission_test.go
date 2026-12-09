// 验证 Sunshine 权限展示、原生申请与不可用时的状态
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package setup

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

func TestGetPermissionStatusCannotUseDeskLinkAuthorizationWithoutSunshine(t *testing.T) {
	service, _, _ := newTestService(t)
	service.NewPermissionsClient = nil

	response, err := service.GetPermissionStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, PermissionUnknown, response.ScreenRecording.Status)
	assert.Equal(t, PermissionUnknown, response.Input.Status)
	assert.False(t, response.IsHostReady)
	assert.Equal(t, "unavailable", response.CheckStatus)
}

func TestGetPermissionStatusAllowsSunshineWithoutDeskLinkAuthorization(t *testing.T) {
	service, _, client := newTestService(t)
	client.input = PermissionGranted

	response, err := service.GetPermissionStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "Sunshine", response.Input.SettingsEntryName)
	assert.Equal(t, PermissionGranted, response.Input.Status)
	assert.True(t, response.IsHostReady)
}

func TestGetPermissionStatusOldAPIKeepsKnownBaseline(t *testing.T) {
	service, _, client := newTestService(t)
	client.queryErr = connect.NewError(connect.CodeUnimplemented, errors.New("没有接口"))
	previous := ReauthState{SignatureIdentity: "旧 Sunshine 身份", WasAllGranted: true}
	seedState(t, service, previous)

	response, err := service.GetPermissionStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "unsupported-api", response.CheckStatus)
	assert.False(t, response.IsHostReady)

	state, found := loadStoredState(t, service)
	require.True(t, found)
	assert.Equal(t, previous, state)
}

func TestOpenPermissionSettingsRejectsInvalidKind(t *testing.T) {
	for _, kind := range []string{"", "camera", "accessibility", "Screen-Recording", "screen-recording "} {
		t.Run(kind, func(t *testing.T) {
			service, runner, client := newTestService(t)

			err := service.OpenPermissionSettings(context.Background(), OpenPermissionSettingsRequest{Kind: kind})

			require.ErrorIs(t, err, ErrPermissionKindInvalid)
			assert.Empty(t, runner.calls)
			assert.Zero(t, client.requested)
		})
	}
}

func TestOpenPermissionSettingsUsesSunshineAndWrapsFailure(t *testing.T) {
	service, runner, client := newTestService(t)
	cause := errors.New("请求未发起")

	require.NoError(t, service.OpenPermissionSettings(context.Background(), OpenPermissionSettingsRequest{Kind: PermissionKindScreenRecording}))
	assert.Equal(t, desklinkv1.SunshinePermissionKind_SUNSHINE_PERMISSION_KIND_SCREEN_RECORDING, client.requested)
	assert.Empty(t, runner.calls)

	client.requestErr = cause
	require.ErrorIs(t, service.OpenPermissionSettings(context.Background(), OpenPermissionSettingsRequest{Kind: PermissionKindInput}), cause)
	assert.Equal(t, desklinkv1.SunshinePermissionKind_SUNSHINE_PERMISSION_KIND_INPUT, client.requested)

	client.requestErr = nil
	client.isRequested = false
	require.Error(t, service.OpenPermissionSettings(context.Background(), OpenPermissionSettingsRequest{Kind: PermissionKindInput}))
}

func TestGetPermissionStatusNotRequiredSkipsStateFile(t *testing.T) {
	service, runner, client := newTestService(t)
	service.GOOS = "windows"
	service.ReauthStore = failingReauthStore{}
	client.queryErr = errors.New("不应该查询")

	response, err := service.GetPermissionStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, PermissionNotRequired, response.ScreenRecording.Status)
	assert.Equal(t, PermissionNotRequired, response.Input.Status)
	assert.False(t, response.IsReauthRequired)
	require.ErrorIs(t, service.OpenPermissionSettings(context.Background(), OpenPermissionSettingsRequest{Kind: PermissionKindInput}), ErrPermissionSettingsUnsupported)
	assert.Empty(t, runner.calls)
}

func TestGetPermissionStatusReturnsStoreFailure(t *testing.T) {
	service, _, _ := newTestService(t)
	service.ReauthStore = failingReauthStore{}

	_, err := service.GetPermissionStatus(context.Background())

	require.ErrorIs(t, err, errStoreBroken)
}
