// 基于 tsnet.Server 的真实后端，并在启动前关闭 Tailscale 日志上传
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package tailnet

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"

	"tailscale.com/client/local"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/envknob"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/logtail"
	"tailscale.com/tailcfg"
	"tailscale.com/tsnet"
)

// tsnetBackend 持有 tsnet 服务和它的 LocalAPI 客户端。
type tsnetBackend struct {
	server      *tsnet.Server
	localClient *local.Client
}

// tsnetEventStream 把 LocalAPI 的 IPN 总线监听器适配为 EventStream。
type tsnetEventStream struct {
	watcher *local.IPNBusWatcher
}

// NewTSNetNode 创建使用真实 tsnet 的节点，创建时不联网，Start 之后才会连接 Tailscale。
func NewTSNetNode(config Config) (*Node, error) {
	return NewNode(config, newTSNetBackend(config))
}

// DisableLogUpload 关闭 tsnet 的日志上传，必须在启动 tsnet 之前调用。
// 设置 TS_NO_LOGS_NO_SUPPORT 只覆盖 tailscaled 自身的开关，tsnet 的日志器要靠 logtail.Disable 停止上传。
func DisableLogUpload() {
	envknob.SetNoLogsNoSupport()
	logtail.Disable()
}

// newTSNetServer 按配置创建 tsnet 服务，不设置登录密钥，使用用户账号交互登录。
func newTSNetServer(config Config) *tsnet.Server {
	return &tsnet.Server{
		Dir:        config.StateDir,
		Hostname:   config.Hostname,
		ControlURL: config.ControlURL,
		UserLogf:   newUserLogf(config.Logger),
	}
}

// newUserLogf 创建 tsnet 用户日志函数，丢弃含链接的行，其余转为 slog 调试日志。
// tsnet 的 UserLogf 为 nil 时会把一次性登录链接每 5 秒写入标准日志，必须接管。
func newUserLogf(logger *slog.Logger) func(format string, args ...any) {
	if logger == nil {
		logger = slog.Default()
	}

	return func(format string, args ...any) {
		message := fmt.Sprintf(format, args...)

		if strings.Contains(message, "://") {
			return
		}

		logger.Debug("tsnet 用户日志", "message", message)
	}
}

// newTSNetBackend 创建尚未启动的真实后端。
func newTSNetBackend(config Config) *tsnetBackend {
	return &tsnetBackend{server: newTSNetServer(config)}
}

func (backend *tsnetBackend) Start(_ context.Context) error {
	DisableLogUpload()

	localClient, err := backend.server.LocalClient()

	if err != nil {
		return fmt.Errorf("启动 tsnet 失败: %w", err)
	}

	backend.localClient = localClient

	return nil
}

func (backend *tsnetBackend) Close() error {
	return backend.server.Close()
}

func (backend *tsnetBackend) GetStatus(ctx context.Context, includePeers bool) (*ipnstate.Status, error) {
	if includePeers {
		return backend.localClient.Status(ctx)
	}

	return backend.localClient.StatusWithoutPeers(ctx)
}

func (backend *tsnetBackend) WatchEvents(ctx context.Context) (EventStream, error) {
	watcher, err := backend.localClient.WatchIPNBus(ctx, ipn.NotifyInitialState)

	if err != nil {
		return nil, err
	}

	return &tsnetEventStream{watcher: watcher}, nil
}

// StartLogin 先确保节点处于运行意图，再申请交互式登录链接，退出登录后重新登录依赖这一步。
func (backend *tsnetBackend) StartLogin(ctx context.Context) error {
	_, err := backend.localClient.EditPrefs(ctx, &ipn.MaskedPrefs{
		Prefs:          ipn.Prefs{WantRunning: true},
		WantRunningSet: true,
	})

	if err != nil {
		return fmt.Errorf("恢复节点运行意图失败: %w", err)
	}

	return backend.localClient.StartLoginInteractive(ctx)
}

func (backend *tsnetBackend) Logout(ctx context.Context) error {
	return backend.localClient.Logout(ctx)
}

func (backend *tsnetBackend) WhoIs(ctx context.Context, remoteAddr string) (*apitype.WhoIsResponse, error) {
	response, err := backend.localClient.WhoIs(ctx, remoteAddr)

	if errors.Is(err, local.ErrPeerNotFound) {
		return nil, ErrPeerNotFound
	}

	return response, err
}

func (backend *tsnetBackend) PingPeer(ctx context.Context, address netip.Addr) (*ipnstate.PingResult, error) {
	return backend.localClient.Ping(ctx, address, tailcfg.PingDisco)
}

// Next 读取下一条 IPN 通知，没有关心字段的通知被跳过。
func (stream *tsnetEventStream) Next() (StateEvent, error) {
	for {
		notify, err := stream.watcher.Next()

		if err != nil {
			return StateEvent{}, err
		}

		event, hasContent := parseNotify(notify)

		if hasContent {
			return event, nil
		}
	}
}

func (stream *tsnetEventStream) Close() error {
	return stream.watcher.Close()
}
