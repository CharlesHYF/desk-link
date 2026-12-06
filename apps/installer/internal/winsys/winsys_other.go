//go:build !windows

// 非 Windows 平台的 winsys 占位实现，创建系统操作入口时统一返回不支持的平台错误
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package winsys

// NewSystem 在非 Windows 平台返回 ErrUnsupportedPlatform。
func NewSystem() (System, error) {
	return System{}, ErrUnsupportedPlatform
}

// IsElevated 在非 Windows 平台恒为 false。
func IsElevated() bool {
	return false
}

// RelaunchElevated 在非 Windows 平台返回 ErrUnsupportedPlatform。
func RelaunchElevated(exePath string, args []string) error {
	return ErrUnsupportedPlatform
}

// LaunchUnelevated 在非 Windows 平台返回 ErrUnsupportedPlatform。
func LaunchUnelevated(exePath string, args []string) error {
	return ErrUnsupportedPlatform
}

// isPlatformFileInUse 在非 Windows 平台没有平台专属的占用错误。
func isPlatformFileInUse(err error) bool {
	return false
}
