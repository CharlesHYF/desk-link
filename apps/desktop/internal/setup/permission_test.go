// 权限检测与打开系统设置的测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package setup

import (
	"context"
	"errors"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenPermissionSettingsRejectsInvalidKind(t *testing.T) {
	invalidKinds := []string{"", "camera", "Screen-Recording", "screen-recording "}

	for _, invalidKind := range invalidKinds {
		t.Run(invalidKind, func(t *testing.T) {
			service, runner, _ := newTestService(t)

			err := service.OpenPermissionSettings(context.Background(), OpenPermissionSettingsRequest{Kind: invalidKind})

			require.ErrorIs(t, err, ErrPermissionKindInvalid)
			assert.Empty(t, runner.calls)
		})
	}
}

func TestOpenPermissionSettingsOpensMatchingURL(t *testing.T) {
	testCases := []struct {
		kind        string
		expectedURL string
	}{
		{kind: "screen-recording", expectedURL: "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture"},
		{kind: "accessibility", expectedURL: "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.kind, func(t *testing.T) {
			service, runner, _ := newTestService(t)

			err := service.OpenPermissionSettings(context.Background(), OpenPermissionSettingsRequest{Kind: testCase.kind})

			require.NoError(t, err)
			require.Len(t, runner.calls, 1)
			assert.Equal(t, "open", runner.calls[0].Name)
			assert.Equal(t, []string{testCase.expectedURL}, runner.calls[0].Args)
		})
	}
}

func TestOpenPermissionSettingsWrapsRunnerFailure(t *testing.T) {
	service, runner, _ := newTestService(t)
	cause := errors.New("open 失败")
	runner.handler = func(string, []string) ([]byte, error) {
		return nil, cause
	}

	err := service.OpenPermissionSettings(context.Background(), OpenPermissionSettingsRequest{Kind: PermissionKindScreenRecording})

	require.ErrorIs(t, err, cause)
}

func TestOpenPermissionSettingsUnsupportedOnNonMacOS(t *testing.T) {
	service, runner, _ := newTestService(t)
	service.GOOS = "windows"

	err := service.OpenPermissionSettings(context.Background(), OpenPermissionSettingsRequest{Kind: PermissionKindAccessibility})

	require.ErrorIs(t, err, ErrPermissionSettingsUnsupported)
	assert.Empty(t, runner.calls)
}

func TestSystemPermissionProbeReturnsNotRequiredOnNonMacOS(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS 上由真实系统接口检测")
	}

	probe := newSystemPermissionProbe()

	assert.Equal(t, PermissionNotRequired, probe.CheckScreenRecording())
	assert.Equal(t, PermissionNotRequired, probe.CheckAccessibility())
}

func TestSystemPermissionProbeReturnsKnownStateOnMacOS(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("只在 macOS 上调用 CoreGraphics 与 ApplicationServices")
	}

	probe := newSystemPermissionProbe()

	assert.Contains(t, []string{PermissionGranted, PermissionMissing}, probe.CheckScreenRecording())
	assert.Contains(t, []string{PermissionGranted, PermissionMissing}, probe.CheckAccessibility())
}

func TestGetPermissionStatusNotRequiredSkipsStateFile(t *testing.T) {
	service, _, probe := newTestService(t)
	probe.screenRecording = PermissionNotRequired
	probe.accessibility = PermissionNotRequired
	service.ReauthStore = failingReauthStore{}

	response, err := service.GetPermissionStatus(context.Background())

	require.NoError(t, err)
	assert.Equal(t, PermissionNotRequired, response.ScreenRecording)
	assert.Equal(t, PermissionNotRequired, response.Accessibility)
	assert.False(t, response.IsReauthRequired)
}

func TestGetPermissionStatusReturnsStoreFailure(t *testing.T) {
	service, _, _ := newTestService(t)
	service.ReauthStore = failingReauthStore{}

	_, err := service.GetPermissionStatus(context.Background())

	require.ErrorIs(t, err, errStoreBroken)
}
