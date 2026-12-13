// desk-link 后台服务的运行主流程
// 创建日期：2026-12-04
// 修改日期：2026-12-12

// Package daemon 负责 desk-link 后台服务的启动、运行与退出。
package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/hostinfo"
	"github.com/CharlesHYF/desk-link/packages/core/localapi"
	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

// TailnetNode 是服务依赖的 tailnet 节点能力，由 tailnet.Node 实现，测试用假实现替换。
type TailnetNode interface {
	Start(ctx context.Context) error
	Stop() error
	WatchState(ctx context.Context) (<-chan tailnet.StateEvent, error)
}

// AppWatcher 是应用包删除监视能力，由 appwatch.Watcher 实现，测试用假实现替换。
type AppWatcher interface {
	Run(ctx context.Context) error
}

// Options 是服务的运行配置。
type Options struct {
	// TailnetConfig 是内嵌 tsnet 节点的配置。
	TailnetConfig tailnet.Config
	// NewTailnetNode 创建 tailnet 节点，为 nil 时创建真实的 tsnet 节点。
	NewTailnetNode func(config tailnet.Config) (TailnetNode, error)
	// AppWatch 监视应用包是否被删除，为 nil 时不监视。
	AppWatch AppWatcher
	// RemoteAPIAddress 是 tailnet 接口的监听地址，为空时不启动该接口。
	RemoteAPIAddress string
	// LANRemoteAPIAddress 是局域网接口的监听地址，未登录 tailnet 的控制端用连接码直连时访问，为空时不启动该接口。
	LANRemoteAPIAddress string
	// LANCertificatePath 是局域网接口 TLS 证书与私钥文件的路径，为空时每次启动生成内存证书，控制端看到的证书指纹随之变化。
	LANCertificatePath string
	// IsLANForwardingEnabled 对应设置里的允许局域网连接码连接，已登录 tailnet 时为 true 才在本机全部网卡上转发 Sunshine 标准端口，未登录时不受它限制。
	IsLANForwardingEnabled bool
	// StartLANForwarding 开始局域网端口转发，为 nil 时使用 ports.StartLANForwarding，测试用它替换。
	StartLANForwarding func(actualSet ports.PortSet) (io.Closer, error)
	// LocalAPIDiscoveryPath 是本地接口发现文件的路径，为空时不启动本地接口。
	LocalAPIDiscoveryPath string
	// LocalAPIAccess 是发现文件的权限与属组，零值表示只有所有者可读。
	LocalAPIAccess localapi.DiscoveryAccess
	// RemoteSettingsPath 是被控开关文件的路径，为空时开关只保存在内存，重启后恢复为开启。
	RemoteSettingsPath string
	// SunshineBinaryPath 是 Sunshine 可执行文件的绝对路径，为空时不启动 Sunshine 与端口转发，自动配对保持未实现。
	SunshineBinaryPath string
	// SunshineServiceControl 是 Sunshine 系统服务的启停控制，为 nil 时以子进程启动 Sunshine。
	SunshineServiceControl sunshine.ServiceControl
	// SunshineConfigDir 是 Sunshine 的独立配置目录，路径中需要有以 DeskLink 开头的目录名。
	SunshineConfigDir string
	// SunshineConfigFile 非空时覆盖 sunshine.conf 的位置，Windows 服务模式指向 sunshine.exe 目录下的 config，为空时放在 SunshineConfigDir。
	SunshineConfigFile  string
	SunshineRuntimeUser *macdeploy.ConsoleUser
	SunshineSignature   string
	SunshineCapture     sunshineCaptureSession
	IsInstalledMacOS    bool
	// ConnectCodeSettingsPath 是固定密码哈希、验证方式与本机确认开关文件的路径，为空时只保存在内存。
	ConnectCodeSettingsPath string
	// DeviceCodePath 是设备 ID 文件的路径，为空时每次启动生成新的设备 ID，只用于测试。
	DeviceCodePath string
	// LANDiscoveryAddress 是局域网设备 ID 发现的 UDP 监听地址，为空时不应答发现请求。
	LANDiscoveryAddress string
	// ConnectionStatePath 是控制端设备记录文件的路径，为空时只保存在内存。
	ConnectionStatePath string
	// RevocablePairingsPath 是待取消配对记录文件的路径，为空时只保存在内存，服务异常退出后无法取消残留配对。
	RevocablePairingsPath string
	// DisplayLister 查询本机显示器，为 nil 时使用 display.List。
	DisplayLister hostinfo.DisplayLister
	// NewSunshine 创建 Sunshine 实例，为 nil 时创建真实的 Sunshine 子进程管理器，测试用它替换。
	NewSunshine func(options sunshine.Options) (SunshineInstance, error)
	// StartHostForwarding 开始被控端端口转发，为 nil 时使用 ports.StartHostForwarding，测试用它替换。
	StartHostForwarding   func(config ports.HostForwardConfig) (io.Closer, error)
	runtime               *runtimeController
	stopInstalledSunshine func(context.Context) error
	runtimeControl        *runtimeControlServer
}

// Run 启动 tailnet 节点、Sunshine 与 ConnectRPC 接口并阻塞到 ctx 取消。
// tailnet 进入 Running 后开始端口转发，退出时依次停止接口、端口转发、Sunshine 与节点。
func Run(ctx context.Context, logger *slog.Logger, options Options) (runErr error) {
	shutdown := runtimeBusinessShutdown{stopSunshine: options.stopInstalledSunshine}
	if options.runtime != nil {
		control := options.runtimeControl
		if control == nil {
			var err error
			control, err = startRuntimeControlServer(options.runtime)
			if err != nil {
				return err
			}
		}

		shutdown.stopControl = control.stop
		businessCtx, cancel := context.WithCancel(ctx)

		go func() {
			select {
			case <-options.runtime.stopRequested:
				cancel()
			case <-businessCtx.Done():
			}
		}()

		ctx = businessCtx
		defer func() {
			cancel()

			if options.runtime.finishRuntimeStop(logger, shutdown, runErr) {
				runErr = nil
				return
			}

			shutdown.stopExternally(logger)
			runErr = errors.Join(runErr, control.stop(context.Background()))
		}()

		if !options.runtime.allowsBusiness() {
			return nil
		}
	}

	standard, err := ports.DerivePortSet(ports.StandardBase)

	if err != nil {
		return fmt.Errorf("推导标准端口组失败: %w", err)
	}

	options.TailnetConfig.Logger = logger

	node, err := createTailnetNode(options)

	if err != nil {
		return fmt.Errorf("创建 tailnet 节点失败: %w", err)
	}

	if options.runtime == nil {
		if err := node.Start(ctx); err != nil {
			return fmt.Errorf("启动 tailnet 节点失败: %w", err)
		}

		defer stopTailnetNode(node, logger)
	} else {
		shutdown.nodeStartup = beginRuntimeNodeStart(ctx, node)
		startErr := shutdown.nodeStartup.wait(ctx)
		if ctx.Err() != nil || !options.runtime.allowsBusiness() {
			return nil
		}

		if startErr != nil {
			return fmt.Errorf("启动 tailnet 节点失败: %w", startErr)
		}
	}

	stream := newHostStream(logger, node, options)

	if options.runtime == nil {
		defer func() {
			if err := stream.Stop(); err != nil {
				logger.Error("停止 Sunshine 失败", "error", err)
			}
		}()
	} else {
		shutdown.stopSunshine = stream.StopWithContext
	}

	stopAPIServers, err := startAPIServers(ctx, logger, node, options, stream)

	if err != nil {
		return fmt.Errorf("启动接口服务失败: %w", err)
	}

	if options.runtime == nil {
		defer stopAPIServers()
	} else {
		shutdown.stopAPIServers = stopAPIServers
	}

	stream.Start(ctx)

	if stream.permissionState != nil {
		monitorCtx, cancelMonitor := context.WithCancel(ctx)
		monitorDone := make(chan struct{})
		go func() {
			defer close(monitorDone)

			stream.runSunshinePermissionMonitor(monitorCtx)
		}()

		defer cancelMonitor()
		if options.runtime == nil {
			defer func() {
				cancelMonitor()
				<-monitorDone
			}()
		} else {
			shutdown.monitorDone = monitorDone
		}
	}

	events, err := node.WatchState(ctx)

	if err != nil {
		return fmt.Errorf("订阅 tailnet 状态失败: %w", err)
	}

	appWatchDone := startAppWatch(ctx, logger, options.AppWatch)
	if options.runtime == nil {
		defer waitAppWatch(appWatchDone)
	} else {
		shutdown.appWatchDone = appWatchDone
		options.runtime.markRunning()
	}

	logger.Info("desk-link 服务已启动", "standardTCP", standard.TCP, "standardUDP", standard.UDP)
	logTailnetEvents(ctx, logger, events, stream)
	logger.Info("desk-link 服务已停止")

	return nil
}

// startAppWatch 在独立 goroutine 中运行应用包监视并返回结束信号通道，监视返回错误只记日志，不影响服务运行。
// 没有监视器时返回 nil。
func startAppWatch(ctx context.Context, logger *slog.Logger, appWatch AppWatcher) <-chan struct{} {
	if appWatch == nil {
		return nil
	}

	done := make(chan struct{})

	go func() {
		defer close(done)

		err := appWatch.Run(ctx)
		if err != nil {
			logger.Error("应用包监视异常退出，服务继续运行", "error", err)
		}
	}()

	return done
}

// waitAppWatch 等待应用包监视结束，没有监视器时立即返回。
func waitAppWatch(done <-chan struct{}) {
	if done == nil {
		return
	}

	<-done
}

// createTailnetNode 按配置创建 tailnet 节点。
func createTailnetNode(options Options) (TailnetNode, error) {
	if options.NewTailnetNode != nil {
		return options.NewTailnetNode(options.TailnetConfig)
	}

	return tailnet.NewTSNetNode(options.TailnetConfig)
}

// logTailnetEvents 记录 tailnet 状态变化并通知被控端串流，直到 ctx 取消或事件流结束，登录链接含一次性凭据，不写入日志。
func logTailnetEvents(ctx context.Context, logger *slog.Logger, events <-chan tailnet.StateEvent, stream *hostStream) {
	for {
		select {
		case event, isOpen := <-events:
			if !isOpen {
				<-ctx.Done()

				return
			}

			logTailnetEvent(logger, event)
			stream.HandleTailnetEvent(ctx)
		case <-ctx.Done():
			return
		}
	}
}

// logTailnetEvent 记录一条 tailnet 状态事件。
func logTailnetEvent(logger *slog.Logger, event tailnet.StateEvent) {
	if event.State != tailnet.LoginStateUnknown {
		logger.Info("tailnet 状态变化", "state", string(event.State))
	}

	if event.AuthURL != "" {
		logger.Info("tailnet 需要登录，已生成登录链接")
	}

	if event.IsLoginFinished {
		logger.Info("tailnet 登录完成")
	}

	if event.ErrMessage != "" {
		logger.Warn("tailnet 后端报告错误", "message", event.ErrMessage)
	}
}

// stopTailnetNode 停止 tailnet 节点，失败时只记录日志。
func stopTailnetNode(node TailnetNode, logger *slog.Logger) {
	if err := node.Stop(); err != nil {
		logger.Error("停止 tailnet 节点失败", "error", err)
	}
}
