// 非 macOS 平台的权限检测，两项权限都不需要
// 创建日期：2026-12-04
// 修改日期：2026-12-04

//go:build !darwin

package setup

// notRequiredPermissionProbe 对所有权限返回 not-required。
type notRequiredPermissionProbe struct{}

// newSystemPermissionProbe 创建非 macOS 平台的权限检测器。
func newSystemPermissionProbe() PermissionProbe {
	return notRequiredPermissionProbe{}
}

// CheckScreenRecording 返回 not-required。
func (notRequiredPermissionProbe) CheckScreenRecording() string {
	return PermissionNotRequired
}

// CheckAccessibility 返回 not-required。
func (notRequiredPermissionProbe) CheckAccessibility() string {
	return PermissionNotRequired
}
