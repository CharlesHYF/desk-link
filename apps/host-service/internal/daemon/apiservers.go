// 启动 tailnet 接口与本地接口两个 ConnectRPC 服务
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package daemon

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/localservice"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
	"github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1/desklinkv1connect"
)

// ServiceNode 是提供 ConnectRPC 接口所需的完整节点能力，由 tailnet.Node 实现。
type ServiceNode interface {
	TailnetNode
	localservice.NodeController
	remoteapi.AccountVerifier
	Listen(network string, address string) (net.Listener, error)
}

// startAPIServers 启动两个接口服务，返回停止并等待它们退出的函数，ctx 取消时服务也会停止。
// 节点没有实现 ServiceNode 或对应地址为空时跳过该服务。
func startAPIServers(parentCtx context.Context, logger *slog.Logger, node TailnetNode, options Options) (func(), error) {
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

	var waitGroup sync.WaitGroup

	if options.RemoteAPIAddress != "" {
		if err := startRemoteAPI(ctx, logger, &waitGroup, serviceNode, provider, sessions, options.RemoteAPIAddress); err != nil {
			cancel()
			waitGroup.Wait()

			return nil, err
		}
	}

	if options.LocalAPIDiscoveryPath != "" {
		if err := startLocalAPI(ctx, logger, &waitGroup, serviceNode, provider, sessions, options.LocalAPIDiscoveryPath, options.LocalAPIAccess); err != nil {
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

// startRemoteAPI 在 tailnet 地址上启动对其他设备开放的接口。
func startRemoteAPI(ctx context.Context, logger *slog.Logger, waitGroup *sync.WaitGroup, node ServiceNode, provider *hostinfo.Provider, sessions *session.Manager, address string) error {
	handler, err := remoteapi.NewHandler(remoteapi.Dependencies{
		Verifier: node,
		Sessions: sessions,
		HostInfo: provider,
		Settings: provider,
		Logger:   logger,
	})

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

// startLocalAPI 在本机回环地址上启动界面使用的接口，并写入发现文件，退出时删除发现文件。
func startLocalAPI(ctx context.Context, logger *slog.Logger, waitGroup *sync.WaitGroup, node ServiceNode, provider *hostinfo.Provider, sessions *session.Manager, discoveryPath string, access localapi.DiscoveryAccess) error {
	token, err := localapi.GenerateToken()

	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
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

	discovery := localapi.Discovery{
		Address: listener.Addr().String(),
		Token:   token,
	}

	if err := localapi.WriteDiscoveryWithAccess(discoveryPath, discovery, access); err != nil {
		_ = listener.Close()

		return err
	}

	logger.Info("本地接口已开始监听", "address", discovery.Address)
	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()
		defer removeDiscovery(logger, discoveryPath)

		if err := remoteapi.Serve(ctx, listener, localapi.NewGuard(token, mux)); err != nil {
			logger.Error("本地接口异常退出", "error", err)
		}
	}()

	return nil
}

// removeDiscovery 删除发现文件，失败时只记录日志。
func removeDiscovery(logger *slog.Logger, path string) {
	if err := localapi.RemoveDiscovery(path); err != nil {
		logger.Warn("删除本地接口发现文件失败", "error", err)
	}
}
