// 检测屏幕录制与辅助功能权限，并打开系统设置对应权限页
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package setup

import (
	"context"
	"fmt"
)

// PermissionProbe 检测本应用的系统权限，返回 granted、missing 或 not-required。
type PermissionProbe interface {
	CheckScreenRecording() string
	CheckAccessibility() string
}

// permissionSettingsURLs 是各权限类型对应的系统设置深链。
var permissionSettingsURLs = map[string]string{
	PermissionKindScreenRecording: "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture",
	PermissionKindAccessibility:   "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility",
}

// queryPermissionStatus 检测两项权限并结合状态文件判定是否需要重新授权。
func (service *Service) queryPermissionStatus(_ context.Context) (PermissionStatusResponse, error) {
	screenRecording := service.PermissionProbe.CheckScreenRecording()
	accessibility := service.PermissionProbe.CheckAccessibility()

	isReauthRequired, err := service.judgeReauth(screenRecording, accessibility)
	if err != nil {
		return PermissionStatusResponse{}, err
	}

	return PermissionStatusResponse{
		ScreenRecording:   screenRecording,
		Accessibility:     accessibility,
		IsReauthRequired:  isReauthRequired,
		SettingsEntryName: SettingsEntryName,
	}, nil
}

// openSettings 用 open 命令打开权限页，权限类型无效时返回错误。
func (service *Service) openSettings(ctx context.Context, request OpenPermissionSettingsRequest) error {
	settingsURL, isValid := permissionSettingsURLs[request.Kind]
	if !isValid {
		return fmt.Errorf("权限类型 %q: %w", request.Kind, ErrPermissionKindInvalid)
	}

	if service.GOOS != "darwin" {
		return ErrPermissionSettingsUnsupported
	}

	_, err := service.Runner.Run(ctx, "open", settingsURL)
	if err != nil {
		return fmt.Errorf("打开系统设置 %s 失败: %w", request.Kind, err)
	}

	return nil
}

// checkAllPermissionsSatisfied 判断两项权限是否都已满足，不需要的权限视为满足。
func checkAllPermissionsSatisfied(screenRecording string, accessibility string) bool {
	return screenRecording != PermissionMissing && accessibility != PermissionMissing
}
