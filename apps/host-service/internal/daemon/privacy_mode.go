// 按被控端防窥设置在会话开始、结束与 Sunshine 启动时设置 Sunshine 的会话防窥开关
// 创建日期：2026-12-12
// 修改日期：2026-12-12

package daemon

import (
	"context"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
)

// privacyModeTimeout 是单次设置 Sunshine 会话防窥开关的超时，会话建立时同步调用，不能拖慢申请会话太久。
const privacyModeTimeout = 3 * time.Second

// PrivacyModeSource 提供被控时本机屏幕是否显示遮罩的设置，由 hostinfo.Provider 实现。
type PrivacyModeSource interface {
	IsPrivacyModeEnabled() bool
}

// privacyModeSetter 是可以设置会话防窥开关的 Sunshine 客户端，由 sunshine.Client 实现。
type privacyModeSetter interface {
	SetPrivacyMode(ctx context.Context, isEnabled bool) error
}

// BindPrivacyMode 绑定防窥设置来源，未绑定时每次会话都按关闭处理。
func (stream *hostStream) BindPrivacyMode(source PrivacyModeSource) {
	stream.mutex.Lock()
	defer stream.mutex.Unlock()

	stream.privacyMode = source
}

// isPrivacyModeEnabled 读取当前防窥设置，未绑定来源时返回 false。
func (stream *hostStream) isPrivacyModeEnabled() bool {
	stream.mutex.Lock()
	source := stream.privacyMode
	stream.mutex.Unlock()

	return source != nil && source.IsPrivacyModeEnabled()
}

// HandleSessionOpen 在会话建立后、控制端启动串流前按当前设置设置 Sunshine 的会话防窥开关，失败只记录日志，串流不受影响。
func (stream *hostStream) HandleSessionOpen(openedSession session.Session) {
	client, err := stream.newSunshineClient()

	if err != nil {
		stream.logger.Warn("会话已建立但 Sunshine 不可用，无法设置防窥", "sessionID", openedSession.ID, "error", err)

		return
	}

	stream.setSunshinePrivacyMode(client, stream.isPrivacyModeEnabled(), openedSession.ID)
}

// restoreActiveSessionPrivacy 在切换显示器重启 Sunshine 后按设置恢复进行中会话的防窥开关，新进程启动时开关为关闭。
func (stream *hostStream) restoreActiveSessionPrivacy() {
	stream.mutex.Lock()
	sessions := stream.sessions
	stream.mutex.Unlock()

	if sessions == nil {
		return
	}

	activeSession, hasActive := sessions.GetActive()

	if !hasActive {
		return
	}

	stream.HandleSessionOpen(activeSession)
}

// clearSessionPrivacy 在会话结束时关闭 Sunshine 的会话防窥开关，Sunshine 随即移除遮罩，物理屏立即恢复。
func (stream *hostStream) clearSessionPrivacy(client SunshineAPI, endedSession session.Session) {
	stream.setSunshinePrivacyMode(client, false, endedSession.ID)
}

// resetSunshinePrivacy 在 Sunshine 启动后关闭会话防窥开关，清除服务异常退出前残留的开关状态。
func (stream *hostStream) resetSunshinePrivacy(instance SunshineInstance) {
	client, err := instance.NewClient()

	if err != nil {
		stream.logger.Warn("Sunshine 已启动但无法创建客户端，跳过重置防窥", "error", err)

		return
	}

	stream.setSunshinePrivacyMode(client, false, "")
}

// setSunshinePrivacyMode 设置 Sunshine 的会话防窥开关，客户端不支持或请求失败时只记录日志。
func (stream *hostStream) setSunshinePrivacyMode(client SunshineAPI, isEnabled bool, sessionID string) {
	setter, isSetter := client.(privacyModeSetter)

	if !isSetter {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), privacyModeTimeout)
	defer cancel()

	if err := setter.SetPrivacyMode(ctx, isEnabled); err != nil {
		stream.logger.Warn("设置 Sunshine 防窥开关失败，本次串流不显示遮罩", "sessionID", sessionID, "isEnabled", isEnabled, "error", err)

		return
	}

	stream.logger.Info("已设置 Sunshine 防窥开关", "sessionID", sessionID, "isEnabled", isEnabled)
}
