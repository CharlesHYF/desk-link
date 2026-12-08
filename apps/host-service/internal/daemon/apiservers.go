// 启动 tailnet 接口与本地接口（含 LocalService、ConnectionService 与 LocalTransferService）两个 ConnectRPC 服务
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/clipboardsync"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connectcode"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/connection"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/filerecv"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/localservice"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/localtransfer"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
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
	sessions := session.NewManager()
	provider, switcher, err := newProvider(options, logger, stream, sessions)

	if err != nil {
		cancel()

		return nil, err
	}

	provider.Refresh(ctx)

	codes, err := connectcode.NewManager(connectcode.Options{SettingsPath: options.ConnectCodeSettingsPath})

	if err != nil {
		cancel()

		return nil, fmt.Errorf("创建连接码管理器失败: %w", err)
	}

	stream.BindSessions(sessions)

	if stream.isEnabled() {
		sessions.SetEndHandler(stream.HandleSessionEnd)
		sessions.SetReplaceHandler(stream.HandleSessionReplaced)
	}

	transfer := newTransferDependencies(logger, options)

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

		provider.Run(ctx)
	}()

	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()

		stream.WatchRemoteControl(ctx)
	}()

	if options.RemoteAPIAddress != "" {
		if err := startRemoteAPI(ctx, logger, &waitGroup, serviceNode, provider, switcher, sessions, stream, codes, transfer, options); err != nil {
			cancel()
			waitGroup.Wait()

			return nil, err
		}
	}

	if options.LocalAPIDiscoveryPath != "" {
		if err := startLocalAPI(ctx, logger, &waitGroup, serviceNode, provider, sessions, codes, stream, transfer, options); err != nil {
			cancel()
			waitGroup.Wait()

			return nil, err
		}
	}

	return func() {
		cancel()
		waitGroup.Wait()
		endActiveSession(sessions)
	}, nil
}

// transferDependencies 是剪贴板转发与文件接收的共享依赖，tailnet 接口与本地接口使用同一份。
type transferDependencies struct {
	hub       *clipboardsync.Hub
	directory *filerecv.DirectoryStore
	receiver  *filerecv.Receiver
}

// receiveDirectoryPolicyOverride 为 nil 时接收目录按进程身份取默认校验策略，测试赋值后改用指定策略。
var receiveDirectoryPolicyOverride *filerecv.DirectoryPolicy

// newTransferDependencies 创建剪贴板转发中枢，配置了控制端设备记录文件路径时同时创建目录存储与文件接收器。
func newTransferDependencies(logger *slog.Logger, options Options) *transferDependencies {
	dependencies := &transferDependencies{hub: clipboardsync.NewHub(logger)}

	receiveDirectoryPath := getReceiveDirectoryPath(options)

	if receiveDirectoryPath == "" {
		return dependencies
	}

	receiverOptions := filerecv.Options{Logger: logger, Policy: receiveDirectoryPolicyOverride}

	if receiveDirectoryPolicyOverride == nil {
		dependencies.directory = filerecv.NewDirectoryStore(receiveDirectoryPath)
	} else {
		dependencies.directory = filerecv.NewDirectoryStoreWithPolicy(receiveDirectoryPath, *receiveDirectoryPolicyOverride)
	}

	dependencies.receiver = filerecv.NewReceiver(dependencies.directory, receiverOptions)

	return dependencies
}

// endActiveSession 在服务退出时结束进行中的会话，触发结束处理函数关闭串流并取消连接码会话新增的配对。
func endActiveSession(sessions *session.Manager) {
	activeSession, hasActive := sessions.GetActive()

	if !hasActive {
		return
	}

	_ = sessions.End(activeSession.ID)
}

// newProvider 创建设备信息提供者与切换显示器的操作器，配置了开关文件路径时读取并保存被控开关。
// 没有配置 Sunshine 时不创建操作器，切换显示器保持未实现。
func newProvider(options Options, logger *slog.Logger, stream *hostStream, sessions *session.Manager) (*hostinfo.Provider, *hostinfo.Switcher, error) {
	providerOptions := []hostinfo.Option{
		hostinfo.WithLogger(logger),
		hostinfo.WithSessionChecker(func() bool {
			_, isActive := sessions.GetActive()

			return isActive
		}),
	}

	if stream.isEnabled() {
		providerOptions = append(providerOptions, hostinfo.WithEncoderSource(newEncoderSource(logger, stream, options)))
	}

	provider, err := buildProvider(options, providerOptions)

	if err != nil {
		return nil, nil, err
	}

	if !stream.isEnabled() {
		return provider, nil, nil
	}

	return provider, hostinfo.NewSwitcher(provider, &streamOutputController{stream: stream}), nil
}

// buildProvider 按是否配置开关文件路径创建内存或持久化的提供者。
func buildProvider(options Options, providerOptions []hostinfo.Option) (*hostinfo.Provider, error) {
	if options.RemoteSettingsPath == "" {
		return hostinfo.NewProvider(options.TailnetConfig.Hostname, providerOptions...), nil
	}

	provider, err := hostinfo.NewPersistentProvider(options.TailnetConfig.Hostname, options.RemoteSettingsPath, providerOptions...)

	if err != nil {
		return nil, fmt.Errorf("加载被控开关失败: %w", err)
	}

	return provider, nil
}

// newEncoderSource 创建读取本机 Sunshine serverinfo 与能力文件的编码能力来源。
func newEncoderSource(logger *slog.Logger, stream *hostStream, options Options) hostinfo.EncoderSource {
	capabilityPath := ""
	layout, err := sunshine.NewLayout(options.SunshineConfigDir)

	if err != nil {
		logger.Warn("Sunshine 配置目录无效，无法读取编码能力文件", "error", err)
	} else {
		capabilityPath = layout.EncoderCapabilityFile()
	}

	return hostinfo.NewSunshineEncoderSource(func() (hostinfo.ServerInfoReader, error) {
		client, err := stream.newSunshineClient()

		if err != nil {
			return nil, err
		}

		reader, isReader := client.(hostinfo.ServerInfoReader)

		if !isReader {
			return nil, errServerInfoUnsupported
		}

		return reader, nil
	}, capabilityPath)
}

// errServerInfoUnsupported 表示 Sunshine 客户端不能读取 serverinfo。
var errServerInfoUnsupported = errors.New("本机 Sunshine 客户端不支持读取 serverinfo")

// errOutputUnsupported 表示 Sunshine 实例不支持切换输出显示器。
var errOutputUnsupported = errors.New("本机 Sunshine 实例不支持切换输出显示器")

// outputNameSetter 是可以改写输出显示器的 Sunshine 实例。
type outputNameSetter interface {
	SetOutputName(ctx context.Context, displayID string) error
}

// portSetReporter 是可以报告当前实际端口组的 Sunshine 实例。
type portSetReporter interface {
	PortSet() (ports.PortSet, bool)
}

// PortSet 返回运行中 Sunshine 使用的端口组，没有运行时第二个返回值为 false。
func (instance *managerInstance) PortSet() (ports.PortSet, bool) {
	return instance.manager.PortSet()
}

// streamOutputController 把切换显示器请求交给当前运行的 Sunshine 实例，由 hostinfo.Switcher 调用。
type streamOutputController struct {
	stream *hostStream
}

var _ hostinfo.OutputController = (*streamOutputController)(nil)

// SetOutputName 改写 Sunshine 的输出显示器并在重启后同步端口组，实例未创建时返回 errSunshineNotRunning。
func (controller *streamOutputController) SetOutputName(ctx context.Context, displayID string) error {
	controller.stream.mutex.Lock()
	instance := controller.stream.instance
	controller.stream.mutex.Unlock()

	var setter outputNameSetter

	switch typed := instance.(type) {
	case nil:
		return errSunshineNotRunning
	case outputNameSetter:
		setter = typed
	case *managerInstance:
		setter = typed.manager
	default:
		return errOutputUnsupported
	}

	setErr := setter.SetOutputName(ctx, displayID)

	controller.stream.syncPortSet(context.WithoutCancel(ctx), instance)

	return setErr
}

// syncPortSet 在 Sunshine 重启后换了端口组时更新实际端口组并按新端口重建 tailnet 与局域网转发，端口组不变或没有运行时不做任何事。
func (stream *hostStream) syncPortSet(ctx context.Context, instance SunshineInstance) {
	reporter, isReporter := instance.(portSetReporter)

	if !isReporter {
		return
	}

	currentSet, isRunning := reporter.PortSet()

	if !isRunning {
		stream.logger.Warn("切换显示器后 Sunshine 没有运行，无法同步端口组")

		return
	}

	stream.mutex.Lock()
	hasChanged := stream.actualSet != currentSet
	oldForwarding := stream.forwarding
	oldLANForward := stream.lanForward

	if hasChanged {
		stream.actualSet = currentSet
		stream.forwarding = nil
		stream.lanForward = nil
	}
	stream.mutex.Unlock()

	if !hasChanged {
		return
	}

	stream.logger.Info("切换显示器后 Sunshine 端口组已变化，重建端口转发", "baseTCP", currentSet.TCP[0], "baseUDP", currentSet.UDP[0])

	if oldForwarding != nil {
		if err := oldForwarding.Close(); err != nil {
			stream.logger.Error("关闭旧端口转发失败", "error", err)
		}
	}

	if oldLANForward != nil {
		if err := oldLANForward.Close(); err != nil {
			stream.logger.Error("关闭旧局域网端口转发失败", "error", err)
		}
	}

	stream.HandleTailnetEvent(ctx)
}

// startRemoteAPI 在 tailnet 地址上启动对其他设备开放的接口，并交给串流按被控开关与登录状态管理局域网接口，局域网接口只有临时连接码与固定密码能通过鉴权。
// switcher 非空时设置为会话操作器，transfer 提供剪贴板转发与文件接收，tailnet 接口与局域网接口共用同一份 dependencies。
func startRemoteAPI(ctx context.Context, logger *slog.Logger, waitGroup *sync.WaitGroup, node ServiceNode, provider *hostinfo.Provider, switcher *hostinfo.Switcher, sessions *session.Manager, stream *hostStream, codes *connectcode.Manager, transfer *transferDependencies, options Options) error {
	address := options.RemoteAPIAddress
	dependencies := remoteapi.Dependencies{
		Verifier:    node,
		Sessions:    sessions,
		HostInfo:    provider,
		Settings:    provider,
		Credentials: codes,
		Pairing:     stream.buildPairingSubmitter(),
		Certificate: stream.buildCertificateSource(),
		Clipboard:   transfer.hub,
		Logger:      logger,
	}

	if switcher != nil {
		dependencies.Operator = switcher
	}

	if transfer.receiver != nil {
		dependencies.Files = transfer.receiver
	}

	handler, err := remoteapi.NewHandler(dependencies)

	if err != nil {
		return fmt.Errorf("创建 tailnet 接口失败: %w", err)
	}

	stream.BindLANAPI(newLANAPIServer(logger, dependencies, options.LANRemoteAPIAddress, options.LANCertificatePath))
	stream.reconcileLANAPI(ctx)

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
func startLocalAPI(ctx context.Context, logger *slog.Logger, waitGroup *sync.WaitGroup, node ServiceNode, provider *hostinfo.Provider, sessions *session.Manager, codes *connectcode.Manager, stream *hostStream, transfer *transferDependencies, options Options) error {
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

	transferPath, transferHandler, err := newTransferHandler(connectionService, transfer)

	if err != nil {
		closeConnectionService(connectionService, loopback, directLoopback)

		return err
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
	mux.Handle(desklinkv1connect.NewLocalServiceHandler(localservice.New(node, provider, sessions, links).WithConnectCodes(codes).WithCertificateFingerprint(stream.GetLANCertificateFingerprint)))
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

		closeConnectionService(connectionService, loopback, directLoopback)

		return err
	}

	logger.Info("本地接口已开始监听", "address", discovery.Address)
	clipboardController.Start(ctx)
	waitGroup.Add(1)

	go func() {
		defer waitGroup.Done()
		defer removeDiscovery(logger, discoveryPath)
		defer closeConnectionService(connectionService, loopback, directLoopback)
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
