// 在非 macOS 系统拒绝读取 macOS 启动会话身份
// 创建日期：2026-12-09
// 修改日期：2026-12-09

//go:build !darwin

package macdeploy

import "errors"

// ReadRuntimeBootSession 在非 macOS 系统返回不支持错误。
func ReadRuntimeBootSession() (string, error) {
	return "", errors.New("当前系统不支持核验 macOS 启动代次")
}
