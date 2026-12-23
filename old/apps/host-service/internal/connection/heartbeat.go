// 控制端对被控端会话的心跳续约与失败后的连接清理
// 创建日期：2026-12-05
// 修改日期：2026-12-08

package connection

import (
	"context"
	"time"

	"connectrpc.com/connect"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// defaultHeartbeatInterval 是首次心跳前租约时间未知时使用的间隔。
const defaultHeartbeatInterval = 10 * time.Second

// leaseDivisor 表示心跳间隔取租约时间的三分之一，与 SessionService 约定一致。
const leaseDivisor = 3

// maxHeartbeatFailures 是连续心跳失败多少次后判定会话已结束。
const maxHeartbeatFailures = 3

// getHeartbeatInterval 按远端返回的租约秒数计算心跳间隔，租约为 0 时沿用 fallback。
func getHeartbeatInterval(leaseSeconds uint32, fallback time.Duration) time.Duration {
	if leaseSeconds == 0 {
		return fallback
	}

	return time.Duration(leaseSeconds) * time.Second / leaseDivisor
}

// runHeartbeat 按间隔向被控端续约，会话已结束或连续失败时清理连接，连接取消时退出。
func (service *Service) runHeartbeat(conn *connection) {
	defer close(conn.heartbeatDone)

	defer func() {
		if recovered := recover(); recovered != nil {
			service.logger.Error("心跳协程异常退出", "device_id", conn.deviceID, "panic", recovered)
		}
	}()

	interval := service.heartbeatInterval
	failureCount := 0
	timer := time.NewTimer(interval)

	defer timer.Stop()

	for {
		select {
		case <-conn.context.Done():
			return
		case <-timer.C:
		}

		response, err := service.sendHeartbeat(conn)

		if conn.context.Err() != nil {
			return
		}

		if isSessionGoneError(err) {
			service.logger.Info("被控端已结束会话，清理连接", "device_id", conn.deviceID)
			service.releaseConnection(context.Background(), conn, releaseByHeartbeat)

			return
		}

		if err != nil {
			failureCount++
			service.logger.Warn("心跳失败", "device_id", conn.deviceID, "count", failureCount, "error", err)

			if failureCount >= maxHeartbeatFailures {
				service.releaseConnection(context.Background(), conn, releaseByHeartbeatFailure)

				return
			}
		} else {
			failureCount = 0
			interval = getHeartbeatInterval(response.GetLeaseSeconds(), interval)
		}

		timer.Reset(interval)
	}
}

// isSessionGoneError 判断心跳错误是否表示被控端已没有该会话：令牌失效返回 Unauthenticated，会话编号与令牌不匹配返回 PermissionDenied。
func isSessionGoneError(err error) bool {
	code := connect.CodeOf(err)

	return code == connect.CodeUnauthenticated || code == connect.CodePermissionDenied
}

// sendHeartbeat 向被控端发送一次心跳。
func (service *Service) sendHeartbeat(conn *connection) (*desklinkv1.HeartbeatResponse, error) {
	ctx, cancel := context.WithTimeout(conn.context, service.remoteTimeout)
	defer cancel()

	request := connect.NewRequest(&desklinkv1.HeartbeatRequest{SessionId: conn.sessionID})
	setSessionToken(request, conn.sessionToken)

	response, err := conn.client.Heartbeat(ctx, request)

	if err != nil {
		return nil, err
	}

	return response.Msg, nil
}
