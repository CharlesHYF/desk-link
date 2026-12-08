// 启动 tailnet 接口与本地接口（含 LocalService、ConnectionService 与 LocalTransferService）两个 ConnectRPC 服务
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package daemon

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/clipboardsync"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connection"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/filerecv"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/localservice"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/localtransfer"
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

	sessions := session.NewManager()

	if stream.isEnabled() {
		sessions.SetEndHandler(stream.HandleSessionEnd)
	}

	transfer := newTransferDependencies(logger, options)

	var waitGroup sync.WaitGroup

	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()

		sessions.RunExpiryCheck(ctx, expiryCheckInterval)
	}()

	if options.RemoteAPIAddress != "" {
		if err := startRemoteAPI(ctx, logger, &waitGroup, serviceNode, provider, sessions, stream, transfer, options.RemoteAPIAddress); err != nil {
			cancel()
			waitGroup.Wait()

			return nil, err
		}
	}

	if options.LocalAPIDiscoveryPath != "" {
		if err := startLocalAPI(ctx, logger, &waitGroup, serviceNode, provider, sessions, transfer, options); err != nil {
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

// transferDependencies 是剪贴板转发与文件接收的共享依赖，tailnet 接口与本地接口使用同一份。
type transferDependencies struct {
	hub       *clipboardsync.Hub
	directory *filerecv.DirectoryStore
	receiver  *filerecv.Receiver
}

// newTransferDependencies 创建剪贴板转发中枢，配置了控制端设备记录文件路径时同时创建目录存储与文件接收器。
func newTransferDependencies(logger *slog.Logger, options Options) *transferDependencies {
	dependencies := &transferDependencies{hub: clipboardsync.NewHub(logger)}

	receiveDirectoryPath := getReceiveDirectoryPath(options)

	if receiveDirectoryPath == "" {
		return dependencies
	}

	dependencies.directory = filerecv.NewDirectoryStore(receiveDirectoryPath)
	dependencies.receiver = filerecv.NewReceiver(dependencies.directory, filerecv.Options{Logger: logger})

	return dependencies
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

// startRemoteAPI 在 tailnet 地址上启动对其他设备开放的接口。
func startRemoteAPI(ctx context.Context, logger *slog.Logger, waitGroup *sync.WaitGroup, node ServiceNode, provider *hostinfo.Provider, sessions *session.Manager, stream *hostStream, transfer *transferDependencies, address string) error {
	dependencies := remoteapi.Dependencies{
		Verifier:    node,
		Sessions:    sessions,
		HostInfo:    provider,
		Settings:    provider,
		Pairing:     stream.buildPairingSubmitter(),
		Certificate: stream.buildCertificateSource(),
		Clipboard:   transfer.hub,
		Logger:      logger,
	}

	if transfer.receiver != nil {
		dependencies.Files = transfer.receiver
	}

	handler, err := remoteapi.NewHandler(dependencies)

	if err != nil {
		return fmt.Errorf("创建 tailnet 接口失败: %w", err)
	}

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

// startLocalAPI 在本机回环地址上启动界面使用的接口，并写入发现文件，退出时关闭连接服务并删除发现文件。
// LocalService、ConnectionService 与 LocalTransferService 共用同一个访问令牌，退出时先停止剪贴板控制器再关闭连接服务。
func startLocalAPI(ctx context.Context, logger *slog.Logger, waitGroup *sync.WaitGroup, node ServiceNode, provider *hostinfo.Provider, sessions *session.Manager, transfer *transferDependencies, options Options) error {
	discoveryPath := options.LocalAPIDiscoveryPath
	token, err := localapi.GenerateToken()

	if err != nil {
		return err
	}

	loopback, err := ports.NewLoopbackManager(ports.LoopbackConfig{Tailnet: node})

	if err != nil {
		return fmt.Errorf("创建回环转发管理器失败: %w", err)
	}

	connectionService, err := connection.NewService(connection.Options{
		Peers:     node,
		Loopback:  loopback,
		StatePath: options.ConnectionStatePath,
		Logger:    logger,
	})

	if err != nil {
		return fmt.Errorf("创建连接服务失败: %w", err)
	}

	transferPath, transferHandler, err := newTransferHandler(connectionService, transfer)

	if err != nil {
		closeConnectionService(connectionService, loopback)

		return err
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		closeConnectionService(connectionService, loopback)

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
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(localservice.New(node, provider, sessions, links)))
	mux.Handle(desklinkv1connect.NewConnectionServiceHandler(connectionService))
	mux.Handle(transferPath, transferHandler)

	clipboardController := clipboardsync.NewController(clipboardsync.ControllerOptions{
		Hub:      transfer.hub,
		Sessions: connectionService,
		Logger:   logger,
	})

	discovery := localapi.Discovery{
		Address: listener.Addr().String(),
		Token:   token,
	}

	if err := localapi.WriteDiscoveryWithAccess(discoveryPath, discovery, options.LocalAPIAccess); err != nil {
		_ = listener.Close()

		closeConnectionService(connectionService, loopback)

		return err
	}

	logger.Info("本地接口已开始监听", "address", discovery.Address)
	clipboardController.Start(ctx)
	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()
		defer removeDiscovery(logger, discoveryPath)
		defer closeConnectionService(connectionService, loopback)
		defer clipboardController.Stop()

		if err := remoteapi.Serve(ctx, listener, localapi.NewGuard(token, mux)); err != nil {
			logger.Error("本地接口异常退出", "error", err)
		}
	}()

	return nil
}

// newTransferHandler 创建 LocalTransferService 的路由，未配置接收目录存储时接收目录读写返回 FailedPrecondition。
func newTransferHandler(connectionService *connection.Service, transfer *transferDependencies) (string, http.Handler, error) {
	options := localtransfer.Options{
		Sessions:  connectionService,
		Clipboard: transfer.hub,
	}

	if transfer.directory != nil {
		options.Directory = transfer.directory
	}

	path, handler, err := localtransfer.NewHandler(options)

	if err != nil {
		return "", nil, fmt.Errorf("创建本地传输服务失败: %w", err)
	}

	return path, handler, nil
}

// closeConnectionService 通知被控端结束进行中的会话并关闭全部回环转发，ctx 已取消时也使用独立的超时。
func closeConnectionService(service *connection.Service, loopback *ports.LoopbackManager) {
	ctx, cancel := context.WithTimeout(context.Background(), connectionCloseTimeout)
	defer cancel()

	service.Close(ctx)
	loopback.CloseAll()
}

// removeDiscovery 删除发现文件，失败时只记录日志。
func removeDiscovery(logger *slog.Logger, path string) {
	if err := localapi.RemoveDiscovery(path); err != nil {
		logger.Warn("删除本地接口发现文件失败", "error", err)
	}
}
