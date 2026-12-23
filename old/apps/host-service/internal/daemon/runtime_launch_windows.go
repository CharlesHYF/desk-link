// 读取 Windows 服务实例使用的系统启动代次
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package daemon

import "github.com/CharlesHYF/desk-link/packages/core/localapi"

func runtimeBootSession() (string, error) {
	return localapi.ReadWindowsRuntimeBootSession()
}
