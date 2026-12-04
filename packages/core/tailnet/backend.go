// 隔离 tsnet 真实网络的后端接口与状态事件类型
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"context"
	"net/netip"

	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/ipn/ipnstate"
)

// LoginState 是 tailnet 节点的登录与运行状态。
type LoginState string

// 节点状态取值，由 ipn.State 转换而来。
const (
	LoginStateUnknown          LoginState = ""
	LoginStateStarting         LoginState = "starting"
	LoginStateNeedsLogin       LoginState = "needs-login"
	LoginStateNeedsMachineAuth LoginState = "needs-machine-auth"
	LoginStateRunning          LoginState = "running"
	LoginStateStopped          LoginState = "stopped"
)

// StateEvent 是后端推送的一次状态变化，字段为空表示本次事件没有携带该项。
type StateEvent struct {
	State           LoginState
	AuthURL         string
	IsLoginFinished bool
	ErrMessage      string
}

// EventStream 是后端状态事件的读取端。
type EventStream interface {
	// Next 阻塞到下一次事件，流结束或出错时返回错误。
	Next() (StateEvent, error)
	Close() error
}

// Backend 隔离 tsnet 与 LocalAPI，单元测试用假实现替换。
type Backend interface {
	// Start 启动节点，返回后节点可能仍处于未登录状态。
	Start(ctx context.Context) error
	Close() error
	// GetStatus 读取节点状态，includePeers 为 false 时不返回对端列表。
	GetStatus(ctx context.Context, includePeers bool) (*ipnstate.Status, error)
	WatchEvents(ctx context.Context) (EventStream, error)
	StartLogin(ctx context.Context) error
	Logout(ctx context.Context) error
	// WhoIs 按远端地址查询所属节点与用户，查不到时返回 ErrPeerNotFound。
	WhoIs(ctx context.Context, remoteAddr string) (*apitype.WhoIsResponse, error)
	// PingPeer 对对端做一次 tailnet 层 ping。
	PingPeer(ctx context.Context, address netip.Addr) (*ipnstate.PingResult, error)
}
