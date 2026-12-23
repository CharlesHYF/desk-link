// 读取 macOS 本次内核启动会话身份
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

import "golang.org/x/sys/unix"

// ReadRuntimeBootSession 读取当前内核公布的启动会话编号。
func ReadRuntimeBootSession() (string, error) {
	return unix.Sysctl("kern.bootsessionuuid")
}
