// 被控端应答局域网设备 ID 发现请求的启动与应答状态判定
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package daemon

import (
	"context"
	"log/slog"
	"sync"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/authproof"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connectcode"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/discovery"
)

// lanDiscoverySource 按凭据管理器与被控端串流状态生成发现应答。
type lanDiscoverySource struct {
	codes  *connectcode.Manager
	stream *hostStream
}

// GetDeviceCode 返回本机设备 ID。
func (source *lanDiscoverySource) GetDeviceCode() string {
	return source.codes.GetDeviceCode()
}

// GetAnswerState 按局域网接口的开启规则判定是否应答：已登录且关闭了局域网连接时不应答，被控开关关闭时仍应答并标明。
func (source *lanDiscoverySource) GetAnswerState(ctx context.Context) (discovery.AnswerState, bool) {
	status, hasStatus := source.stream.queryTailnetStatus(ctx)

	if !hasStatus || !shouldForwardOnLAN(status, source.stream.node != nil, source.stream.isLANForwardingEnabled()) {
		return discovery.AnswerState{}, false
	}

	source.stream.mutex.Lock()
	server := source.stream.lanAPI
	source.stream.mutex.Unlock()

	return discovery.AnswerState{
		IsRemoteControlAllowed: source.stream.isRemoteControlAllowed(),
		IsReachable:            server != nil && server.IsListening(),
	}, true
}

// startLANDiscovery 在 address 上应答发现请求，端口被占用时只记录告警，按设备 ID 连接本机只能经 tailnet 找到。
func startLANDiscovery(ctx context.Context, logger *slog.Logger, waitGroup *sync.WaitGroup, address string, source discovery.AnswerSource) {
	responder := discovery.NewResponder(logger, source, authproof.ProtocolVersion)
	conn, err := responder.Listen(address)

	if err != nil {
		logger.Warn("局域网设备 ID 发现不可用", "error", err)

		return
	}

	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()

		responder.Serve(ctx, conn)
	}()
}
