// 原生后台激活连接及平台服务状态契约
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package localapi

import "context"

// RuntimeActivation 等待已建立的本地激活连接，不读取命令。
type RuntimeActivation interface {
	Wait(context.Context) error
	Close() error
}

// RuntimeServiceStatus 是操作系统可核验的服务注册与进程状态。
type RuntimeServiceStatus struct {
	IsInstalled bool
	IsRunning   bool
	ProcessID   int64
}
