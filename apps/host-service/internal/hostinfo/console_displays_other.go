//go:build !windows

// 非 Windows 系统的服务进程能直接查询显示器，不需要控制台会话查询
// 创建日期：2026-12-11
// 修改日期：2026-12-11

package hostinfo

// SelectDisplayLister 在非 Windows 系统返回 nil，提供者使用默认的 display.List。
func SelectDisplayLister() DisplayLister {
	return nil
}
