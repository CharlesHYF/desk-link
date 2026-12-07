// 启动 tailnet 接口与本地接口（含 LocalService 与 ConnectionService）两个 ConnectRPC 服务
// 创建日期：2026-12-04
// 修改日期：2026-12-07

package daemon

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connectcode"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connection"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/localservice"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// expiryCheckInterval 是定时回收过期会话的间隔。
const expiryCheckInterval = 5 * time.Second

// connectionCloseTimeout 是退出时通知被控端结束会话并关闭回环转发的上限。
const connectionCloseTimeout = 5 * time.Second

// ServiceNode 是提供 ConnectRPC 接口所需的完整节点能力，由 tailnet.Node 实现。
type ServiceNode interface {
	TailnetNode
	localservice.NodeController
	remoteapi.AccountVerifier
	connection.PeerDirectory
	ports.Transport
}

var _ ServiceNode = (*tailnet.Node)(nil)

// startAPIServers 启动两个接口服务，返回停止并等待它们退出的函数，ctx 取消时服务也会停止。
// 节点没有实现 ServiceNode 或对应地址为空时跳过该服务；stream 提供配对提交器、证书指纹与会话结束后的串流关闭。
func startAPIServers(parentCtx context.Context, logger *slog.Logger, node TailnetNode, options Options, stream *hostStream) (func(), error) {
	serviceNode, isServiceNode := node.(ServiceNode)

	if !isServiceNode {
		return func() {}, nil
	}

	ctx, cancel := context.WithCancel(parentCtx)
	provider, err := newProvider(options)

	if err != nil {
		cancel()

		return nil, err
	}

	codes, err := connectcode.NewManager(connectcode.Options{SettingsPath: options.ConnectCodeSettingsPath})

	if err != nil {
		cancel()

		return nil, fmt.Errorf("创建连接码管理器失败: %w", err)
	}

	sessions := session.NewManager()

	if stream.isEnabled() {
		sessions.SetEndHandler(stream.HandleSessionEnd)
	}

	var waitGroup sync.WaitGroup

	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()

		sessions.RunExpiryCheck(ctx, expiryCheckInterval)
	}()

	stream.BindRemoteControl(provider)
	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()

		stream.WatchRemoteControl(ctx)
	}()

	if options.RemoteAPIAddress != "" {
		if err := startRemoteAPI(ctx, logger, &waitGroup, serviceNode, provider, sessions, stream, codes, options); err != nil {
			cancel()
			waitGroup.Wait()

			return nil, err
		}
	}

	if options.LocalAPIDiscoveryPath != "" {
		if err := startLocalAPI(ctx, logger, &waitGroup, serviceNode, provider, sessions, codes, options); err != nil {
			cancel()
			waitGroup.Wait()

			return nil, err
		}
	}

	return func() {
		cancel()
		waitGroup.Wait()
	}, nil
}

// newProvider 创建设备信息提供者，配置了开关文件路径时读取并保存被控开关。
func newProvider(options Options) (*hostinfo.Provider, error) {
	if options.RemoteSettingsPath == "" {
		return hostinfo.NewProvider(options.TailnetConfig.Hostname), nil
	}

	provider, err := hostinfo.NewPersistentProvider(options.TailnetConfig.Hostname, options.RemoteSettingsPath)

	if err != nil {
		return nil, fmt.Errorf("加载被控开关失败: %w", err)
	}

	return provider, nil
}

// startRemoteAPI 在 tailnet 地址与局域网地址上启动对其他设备开放的接口，局域网接口只有临时连接码与固定密码能通过鉴权。
func startRemoteAPI(ctx context.Context, logger *slog.Logger, waitGroup *sync.WaitGroup, node ServiceNode, provider *hostinfo.Provider, sessions *session.Manager, stream *hostStream, codes *connectcode.Manager, options Options) error {
	address := options.RemoteAPIAddress
	dependencies := remoteapi.Dependencies{
		Verifier:    node,
		Sessions:    sessions,
		HostInfo:    provider,
		Settings:    provider,
		Credentials: codes,
		Pairing:     stream.buildPairingSubmitter(),
		Certificate: stream.buildCertificateSource(),
		Logger:      logger,
	}
	handler, err := remoteapi.NewHandler(dependencies)

	if err != nil {
		return fmt.Errorf("创建 tailnet 接口失败: %w", err)
	}

	startLANAPI(ctx, logger, waitGroup, dependencies, options.LANRemoteAPIAddress)

	listener, err := node.Listen("tcp", address)

	if err != nil {
		return fmt.Errorf("监听 tailnet 接口失败: %w", err)
	}

	logger.Info("tailnet 接口已开始监听", "address", address)
	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()

		if err := remoteapi.Serve(ctx, listener, handler); err != nil {
			logger.Error("tailnet 接口异常退出", "error", err)
		}
	}()

	return nil
}

// lanAccountVerifier 对局域网来源一律判定为非同账号，因为 WhoIs 只按来源 IP 查找，局域网上的来源 IP 可被伪造。
type lanAccountVerifier struct{}

// VerifySameAccount 对任何来源返回非同账号。
func (lanAccountVerifier) VerifySameAccount(_ context.Context, _ string) (tailnet.PeerIdentity, error) {
	return tailnet.PeerIdentity{}, tailnet.ErrNotSameAccount
}

// startLANAPI 在局域网地址上提供接口，来源一律按非同账号处理，只有连接码与固定密码或会话令牌能通过鉴权，监听失败只记录告警。
func startLANAPI(ctx context.Context, logger *slog.Logger, waitGroup *sync.WaitGroup, dependencies remoteapi.Dependencies, address string) {
	if address == "" {
		return
	}

	dependencies.Verifier = lanAccountVerifier{}
	handler, err := remoteapi.NewHandler(dependencies)

	if err != nil {
		logger.Warn("创建局域网接口失败，连接码直连不可用", "error", err)

		return
	}

	listener, err := net.Listen("tcp", address)

	if err != nil {
		logger.Warn("监听局域网接口失败，连接码直连不可用", "address", address, "error", err)

		return
	}

	logger.Info("局域网接口已开始监听", "address", listener.Addr().String())
	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()

		if err := remoteapi.Serve(ctx, listener, handler); err != nil {
			logger.Error("局域网接口异常退出", "error", err)
		}
	}()
}

// startLocalAPI 在本机回环地址上启动界面使用的接口，并写入发现文件，退出时关闭连接服务并删除发现文件。
// LocalService 与 ConnectionService 共用同一个访问令牌。
func startLocalAPI(ctx context.Context, logger *slog.Logger, waitGroup *sync.WaitGroup, node ServiceNode, provider *hostinfo.Provider, sessions *session.Manager, codes *connectcode.Manager, options Options) error {
	discoveryPath := options.LocalAPIDiscoveryPath
	token, err := localapi.GenerateToken()

	if err != nil {
		return err
	}

	loopback, err := ports.NewLoopbackManager(ports.LoopbackConfig{Tailnet: node})

	if err != nil {
		return fmt.Errorf("创建回环转发管理器失败: %w", err)
	}

	directLoopback, err := ports.NewLoopbackManager(ports.LoopbackConfig{Tailnet: ports.LocalTransport{}})

	if err != nil {
		return fmt.Errorf("创建直连回环转发管理器失败: %w", err)
	}

	connectionService, err := connection.NewService(connection.Options{
		Peers:          node,
		Loopback:       loopback,
		DirectLoopback: directLoopback,
		StatePath:      options.ConnectionStatePath,
		Logger:         logger,
	})

	if err != nil {
		return fmt.Errorf("创建连接服务失败: %w", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		closeConnectionService(connectionService, loopback, directLoopback)

		return fmt.Errorf("监听本地接口失败: %w", err)
	}

	var links localservice.PeerLinkSource

	if realNode, isRealNode := node.(*tailnet.Node); isRealNode {
		monitor := tailnet.NewLinkMonitor(realNode, tailnet.DefaultLinkInterval)
		links = monitor

		waitGroup.Add(1)

		go func() {
			defer waitGroup.Done()

			monitor.Run(ctx, func([]tailnet.PeerLink) {})
		}()
	}

	mux := http.NewServeMux()
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(localservice.New(node, provider, sessions, links).WithConnectCodes(codes)))
	mux.Handle(desklinkv1connect.NewConnectionServiceHandler(connectionService))

	discovery := localapi.Discovery{
		Address: listener.Addr().String(),
		Token:   token,
	}

	if err := localapi.WriteDiscoveryWithAccess(discoveryPath, discovery, options.LocalAPIAccess); err != nil {
		_ = listener.Close()

		closeConnectionService(connectionService, loopback, directLoopback)

		return err
	}

	logger.Info("本地接口已开始监听", "address", discovery.Address)
	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()
		defer removeDiscovery(logger, discoveryPath)
		defer closeConnectionService(connectionService, loopback, directLoopback)

		if err := remoteapi.Serve(ctx, listener, localapi.NewGuard(token, mux)); err != nil {
			logger.Error("本地接口异常退出", "error", err)
		}
	}()

	return nil
}

// closeConnectionService 通知被控端结束进行中的会话并关闭全部回环转发，ctx 已取消时也使用独立的超时。
func closeConnectionService(service *connection.Service, loopback *ports.LoopbackManager, directLoopback *ports.LoopbackManager) {
	ctx, cancel := context.WithTimeout(context.Background(), connectionCloseTimeout)
	defer cancel()

	service.Close(ctx)
	loopback.CloseAll()
	directLoopback.CloseAll()
}

// removeDiscovery 删除发现文件，失败时只记录日志。
func removeDiscovery(logger *slog.Logger, path string) {
	if err := localapi.RemoveDiscovery(path); err != nil {
		logger.Warn("删除本地接口发现文件失败", "error", err)
	}
}
