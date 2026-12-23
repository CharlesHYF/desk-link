// 非安装态 Unix 平台不参与系统服务的启动代次核验
// 创建日期：2026-12-09
// 修改日期：2026-12-09

//go:build !darwin && !windows

package daemon

import "errors"

func runtimeBootSession() (string, error) {
	return "", errors.New("当前平台不支持安装态启动代次核验")
}
