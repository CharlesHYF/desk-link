//go:build !darwin && !windows

// 其他系统没有登录项支持，注册器为空实现
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package presence

// NewLoginItemRegistrar 在其他系统返回 nil，RegisterLoginItem 会直接跳过。
func NewLoginItemRegistrar() (LoginItemRegistrar, error) {
	return nil, nil
}
