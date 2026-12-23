//go:build !windows

// 非 Windows 系统上的 Windows 服务控制占位实现
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package sunshine

import "context"

// unsupportedServiceControl 的所有方法都返回 ErrServiceUnsupported。
type unsupportedServiceControl struct {
	name string
}

// NewWindowsServiceControl 在非 Windows 系统上返回不可用实现，调用时返回 ErrServiceUnsupported。
func NewWindowsServiceControl(name string, _ string) ServiceControl {
	return &unsupportedServiceControl{name: name}
}

// Name 返回服务名，用于错误信息。
func (control *unsupportedServiceControl) Name() string {
	return control.name
}

// Start 返回 ErrServiceUnsupported。
func (control *unsupportedServiceControl) Start(_ context.Context) error {
	return ErrServiceUnsupported
}

// Stop 返回 ErrServiceUnsupported。
func (control *unsupportedServiceControl) Stop(_ context.Context) error {
	return ErrServiceUnsupported
}
