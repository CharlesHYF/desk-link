// 通过 WhoIs 核验连接来源是否与本机登录同一个 Tailscale 账号
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"context"
	"errors"
	"fmt"
)

// ErrNotLoggedIn 表示本机尚未登录 Tailscale，无法判断来源身份。
var ErrNotLoggedIn = errors.New("本机尚未登录 Tailscale")

// ErrNotSameAccount 表示连接来源与本机不属于同一个 Tailscale 账号。
var ErrNotSameAccount = errors.New("连接来源不是同一 Tailscale 账号")

// PeerIdentity 是 WhoIs 查到的对端身份。
type PeerIdentity struct {
	UserID      int64
	LoginName   string
	DisplayName string
	NodeName    string
}

// VerifySameAccount 核验 remoteAddr 对应的节点是否属于本机登录的账号，任何无法确认的情况都按不通过处理。
// remoteAddr 形如 100.64.0.2:51820，来自被控端接受的连接。
func (node *Node) VerifySameAccount(ctx context.Context, remoteAddr string) (PeerIdentity, error) {
	if err := node.validateStarted(); err != nil {
		return PeerIdentity{}, err
	}

	status, err := node.backend.GetStatus(ctx, false)

	if err != nil {
		return PeerIdentity{}, fmt.Errorf("读取本机状态失败: %w", err)
	}

	if status.Self == nil || status.Self.UserID == 0 {
		return PeerIdentity{}, ErrNotLoggedIn
	}

	if status.Self.Tags != nil && status.Self.Tags.Len() > 0 {
		return PeerIdentity{}, fmt.Errorf("本机是带标签的设备: %w", ErrNotSameAccount)
	}

	response, err := node.backend.WhoIs(ctx, remoteAddr)

	if err != nil {
		return PeerIdentity{}, fmt.Errorf("查询来源身份失败 %s: %w", remoteAddr, err)
	}

	if response == nil || response.Node == nil || response.UserProfile == nil {
		return PeerIdentity{}, fmt.Errorf("来源身份信息不完整: %w", ErrNotSameAccount)
	}

	if response.Node.IsTagged() {
		return PeerIdentity{}, fmt.Errorf("来源是带标签的设备: %w", ErrNotSameAccount)
	}

	if response.Node.Sharer != 0 && response.Node.Sharer != response.Node.User {
		return PeerIdentity{}, fmt.Errorf("来源是他人共享的设备: %w", ErrNotSameAccount)
	}

	if response.Node.User != status.Self.UserID {
		return PeerIdentity{}, fmt.Errorf("来源用户与本机用户不同: %w", ErrNotSameAccount)
	}

	return PeerIdentity{
		UserID:      int64(response.Node.User),
		LoginName:   response.UserProfile.LoginName,
		DisplayName: response.UserProfile.DisplayName,
		NodeName:    response.Node.ComputedName,
	}, nil
}
