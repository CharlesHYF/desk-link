// 传递 Windows 服务管理器提供的可信启动原因
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package winservice

import "context"

// LaunchReason 是在 SCM 服务入口查询到的启动原因。
type LaunchReason int

const (
	LaunchUnknown LaunchReason = iota
	LaunchAuto
	LaunchDelayedAuto
	LaunchDemand
	LaunchRestartOnFailure
	LaunchTrigger
)

type launchReasonContextKey struct{}

// GetLaunchReason 读取当前进程的 SCM 启动原因，前台运行返回 false。
func GetLaunchReason(ctx context.Context) (LaunchReason, bool) {
	reason, isSCMLaunch := ctx.Value(launchReasonContextKey{}).(LaunchReason)

	return reason, isSCMLaunch
}
