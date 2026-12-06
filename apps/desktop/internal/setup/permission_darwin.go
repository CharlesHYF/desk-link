// 通过 CoreGraphics 与 ApplicationServices 检测 macOS 屏幕录制与辅助功能权限
// 创建日期：2026-12-04
// 修改日期：2026-12-04

//go:build darwin

package setup

// #cgo LDFLAGS: -framework CoreGraphics -framework ApplicationServices
// #include <CoreGraphics/CoreGraphics.h>
// #include <ApplicationServices/ApplicationServices.h>
import "C"

// systemPermissionProbe 调用系统接口检测权限，不会弹出系统授权框。
type systemPermissionProbe struct{}

// newSystemPermissionProbe 创建调用 macOS 系统接口的权限检测器。
func newSystemPermissionProbe() PermissionProbe {
	return systemPermissionProbe{}
}

// CheckScreenRecording 用 CGPreflightScreenCaptureAccess 检测屏幕录制权限。
func (systemPermissionProbe) CheckScreenRecording() string {
	if bool(C.CGPreflightScreenCaptureAccess()) {
		return PermissionGranted
	}

	return PermissionMissing
}

// CheckAccessibility 用 AXIsProcessTrusted 检测辅助功能权限。
func (systemPermissionProbe) CheckAccessibility() string {
	if C.AXIsProcessTrusted() != 0 {
		return PermissionGranted
	}

	return PermissionMissing
}
