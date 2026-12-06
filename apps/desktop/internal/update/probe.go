// 通过本机 desk-link 服务的本地接口判断被控端是否有会话
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package update

import (
	"context"
	"fmt"
	"time"

	"connectrpc.com/connect"

	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// probeTimeout 是单次查询本机会话状态的超时时间。
const probeTimeout = 5 * time.Second

// LocalSessionProbe 每次查询都重新读取发现文件，服务重启后令牌变化也能连上。
type LocalSessionProbe struct {
	DiscoveryPath string
}

// HasActiveSession 调用 GetLocalStatus，返回本机作为被控端是否有会话。
func (probe LocalSessionProbe) HasActiveSession(ctx context.Context) (bool, error) {
	discovery, err := localapi.ReadDiscovery(probe.DiscoveryPath)
	if err != nil {
		return false, fmt.Errorf("读取本地接口发现文件失败: %w", err)
	}

	queryCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	response, err := localapi.NewClient(nil, discovery).GetLocalStatus(queryCtx, connect.NewRequest(&desklinkv1.GetLocalStatusRequest{}))
	if err != nil {
		return false, fmt.Errorf("查询本机会话状态失败: %w", err)
	}

	return response.Msg.GetHasActiveSession(), nil
}
