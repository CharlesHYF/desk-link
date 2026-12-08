// 不支持剪贴板的系统上返回 ErrUnsupported 的占位入口
// 创建日期：2026-12-08
// 修改日期：2026-12-08

//go:build !darwin && !windows

package clipboard

// NewSystemAccess 在当前系统上始终返回 ErrUnsupported。
func NewSystemAccess() (Access, error) {
	return nil, ErrUnsupported
}
