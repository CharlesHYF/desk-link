// 读取 macOS 当前主控台登录用户
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

/*
#cgo LDFLAGS: -framework SystemConfiguration -framework CoreFoundation
#include "native_darwin.h"
*/
import "C"

// GetConsoleUser 查询当前主控台用户，系统登录窗口及系统账户按无会话处理。
func GetConsoleUser() (ConsoleUser, error) {
	var uid C.uid_t
	var gid C.gid_t

	if C.desklink_get_console_user(&uid, &gid) == 0 {
		return ConsoleUser{}, ErrNoConsoleUser
	}

	user := ConsoleUser{
		UID: uint32(uid),
		GID: uint32(gid),
	}

	if !user.IsValid() {
		return ConsoleUser{}, ErrNoConsoleUser
	}

	return user, nil
}
