// 被控端串流：启动本机 Sunshine、转发 tailnet 标准端口、提交配对 PIN 并在会话结束时关闭串流
// 创建日期：2026-12-05
// 修改日期：2026-12-07

package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/pairing"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	"github.com/CharlesHYF/desk-link/apps/host-service/internal/session"
	"github.com/CharlesHYF/desk-link/packages/core/ports"
	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	"github.com/CharlesHYF/desk-link/packages/core/tailnet"
)

// sunshineStopTimeout 是退出时等待 Sunshine 停止的上限。
const sunshineStopTimeout = 15 * time.Second

// closeStreamTimeout 是会话结束时请求 Sunshine 关闭串流的超时。
const closeStreamTimeout = 5 * time.Second

// errSunshineNotRunning 表示本机 Sunshine 没有创建或没有启动成功。
var errSunshineNotRunning = errors.New("本机没有运行 Sunshine")

// SunshineAPI 是被控端用到的 Sunshine 接口，由 sunshine.Client 实现。
type SunshineAPI interface {
	pairing.SunshineClient
	CloseApp(ctx context.Context) error
}

// SunshineInstance 是被控端管理的 Sunshine 实例，由 sunshine.Manager 经 newManagerInstance 适配，测试用替身替换。
type SunshineInstance interface {
	Start(ctx context.Context) (ports.PortSet, error)
	Stop(ctx context.Context) error
	NewClient() (SunshineAPI, error)
	GetCertFile() string
}

// managerInstance 把 sunshine.Manager 适配为 SunshineInstance。
type managerInstance struct {
	manager *sunshine.Manager
}

// newManagerInstance 按选项创建真实的 Sunshine 实例。
func newManagerInstance(options sunshine.Options) (SunshineInstance, error) {
	manager, err := sunshine.NewManager(options)

	if err != nil {
		return nil, err
	}

	return &managerInstance{manager: manager}, nil
}

func (instance *managerInstance) Start(ctx context.Context) (ports.PortSet, error) {
	return instance.manager.Start(ctx)
}

func (instance *managerInstance) Stop(ctx context.Context) error {
	return instance.manager.Stop(ctx)
}

func (instance *managerInstance) NewClient() (SunshineAPI, error) {
	client, err := instance.manager.NewClient()

	if err != nil {
		return nil, err
	}

	return client, nil
}

func (instance *managerInstance) GetCertFile() string {
	return instance.manager.Layout().CertFile()
}

// hostStream 管理被控端串流的全部资源，没有配置 Sunshine 二进制时所有方法都不做任何事。
type hostStream struct {
	logger  *slog.Logger
	node    ServiceNode
	options Options

	mutex      sync.Mutex
	instance   SunshineInstance
	actualSet  ports.PortSet
	isRunning  bool
	forwarding io.Closer
	lanForward io.Closer
}

var _ remoteapi.CertificateSource = (*hostStream)(nil)

// newHostStream 创建被控端串流，节点不是 ServiceNode 时无法转发，只记录告警。
func newHostStream(logger *slog.Logger, node TailnetNode, options Options) *hostStream {
	stream := &hostStream{
		logger:  logger,
		options: options,
	}

	serviceNode, isServiceNode := node.(ServiceNode)

	if isServiceNode {
		stream.node = serviceNode
	} else if stream.isEnabled() {
		logger.Warn("tailnet 节点不支持端口转发，被控端串流不可用")
	}

	return stream
}

// isEnabled 返回是否配置了 Sunshine 二进制。
func (stream *hostStream) isEnabled() bool {
	return stream.options.SunshineBinaryPath != ""
}

// buildPairingSubmitter 创建配对提交器，没有配置 Sunshine 时返回 nil，使 SubmitPairingPin 保持未实现。
func (stream *hostStream) buildPairingSubmitter() remoteapi.PairingSubmitter {
	if !stream.isEnabled() {
		return nil
	}

	return pairing.NewSubmitter(func() (pairing.SunshineClient, error) {
		return stream.newSunshineClient()
	}, pairing.Options{})
}

// buildCertificateSource 返回证书指纹来源，没有配置 Sunshine 时返回 nil。
func (stream *hostStream) buildCertificateSource() remoteapi.CertificateSource {
	if !stream.isEnabled() {
		return nil
	}

	return stream
}

// Start 启动 Sunshine 并等待健康检查通过，失败只记录错误日志，服务继续运行。
func (stream *hostStream) Start(ctx context.Context) {
	if !stream.isEnabled() {
		return
	}

	instance, err := stream.createInstance()

	if err != nil {
		stream.logger.Error("创建 Sunshine 实例失败，被控端串流不可用", "error", err)

		return
	}

	actualSet, err := instance.Start(ctx)

	if err != nil {
		stream.logger.Error("启动 Sunshine 失败，被控端串流不可用", "error", err)

		return
	}

	stream.mutex.Lock()
	stream.instance = instance
	stream.actualSet = actualSet
	stream.isRunning = true
	stream.mutex.Unlock()

	stream.logger.Info("Sunshine 已启动", "baseTCP", actualSet.TCP[0], "baseUDP", actualSet.UDP[0])
	stream.startLANForwarding(actualSet)
}

// startLANForwarding 在本机全部网卡上转发 Sunshine 标准端口，未登录 tailnet 的控制端凭连接码直连时使用，失败只记录告警。
func (stream *hostStream) startLANForwarding(actualSet ports.PortSet) {
	if !stream.options.IsLANForwardingEnabled {
		return
	}

	forwarding, err := stream.openLANForwarding(actualSet)

	if err != nil {
		stream.logger.Warn("启动被控端局域网端口转发失败，连接码直连不可用", "error", err)

		return
	}

	stream.mutex.Lock()
	stream.lanForward = forwarding
	stream.mutex.Unlock()

	stream.logger.Info("被控端局域网端口转发已启动")
}

// openLANForwarding 开始局域网转发，Options 提供了启动函数时用它。
func (stream *hostStream) openLANForwarding(actualSet ports.PortSet) (io.Closer, error) {
	if stream.options.StartLANForwarding != nil {
		return stream.options.StartLANForwarding(actualSet)
	}

	forwarder, err := ports.StartLANForwarding(actualSet, ports.ForwardOptions{})

	if err != nil {
		return nil, err
	}

	return forwarder, nil
}

// createInstance 按选项创建 Sunshine 实例，Options 提供了创建函数时用它。
func (stream *hostStream) createInstance() (SunshineInstance, error) {
	sunshineOptions := sunshine.Options{
		BinaryPath: stream.options.SunshineBinaryPath,
		ConfigDir:  stream.options.SunshineConfigDir,
	}

	if stream.options.NewSunshine != nil {
		return stream.options.NewSunshine(sunshineOptions)
	}

	return newManagerInstance(sunshineOptions)
}

// HandleTailnetEvent 在 Sunshine 已启动且尚未转发时检查 tailnet 状态，进入 Running 且有 IPv4 地址后开始转发。
func (stream *hostStream) HandleTailnetEvent(ctx context.Context) {
	stream.mutex.Lock()
	isReady := stream.isRunning && stream.forwarding == nil
	actualSet := stream.actualSet
	stream.mutex.Unlock()

	if !isReady || stream.node == nil {
		return
	}

	status, err := stream.node.GetStatus(ctx)

	if err != nil {
		stream.logger.Warn("读取 tailnet 状态失败，暂不开始端口转发", "error", err)

		return
	}

	address, hasAddress := findIPv4Address(status)

	if status.State != tailnet.LoginStateRunning || !hasAddress {
		return
	}

	forwarding, err := stream.startForwarding(ports.HostForwardConfig{
		Tailnet:        stream.node,
		TailnetAddress: address,
		ActualSet:      actualSet,
	})

	if err != nil {
		stream.logger.Error("启动被控端端口转发失败", "error", err)

		return
	}

	stream.mutex.Lock()
	stream.forwarding = forwarding
	stream.mutex.Unlock()

	stream.logger.Info("被控端端口转发已启动", "tailnetAddress", address.String())
}

// startForwarding 开始转发，Options 提供了启动函数时用它。
func (stream *hostStream) startForwarding(config ports.HostForwardConfig) (io.Closer, error) {
	if stream.options.StartHostForwarding != nil {
		return stream.options.StartHostForwarding(config)
	}

	forwarder, err := ports.StartHostForwarding(config)

	if err != nil {
		return nil, err
	}

	return forwarder, nil
}

// findIPv4Address 返回状态里的第一个 IPv4 地址。
func findIPv4Address(status tailnet.NodeStatus) (netip.Addr, bool) {
	for _, address := range status.TailscaleIPs {
		if address.Is4() {
			return address, true
		}
	}

	return netip.Addr{}, false
}

// HandleSessionEnd 在会话结束后请求 Sunshine 关闭串流，失败只记录日志。
func (stream *hostStream) HandleSessionEnd(endedSession session.Session) {
	client, err := stream.newSunshineClient()

	if err != nil {
		stream.logger.Warn("会话已结束但 Sunshine 不可用，无法关闭串流", "sessionID", endedSession.ID, "error", err)

		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), closeStreamTimeout)
	defer cancel()

	if err := client.CloseApp(ctx); err != nil {
		stream.logger.Warn("关闭 Sunshine 串流失败", "sessionID", endedSession.ID, "error", err)

		return
	}

	stream.logger.Info("会话已结束，已关闭 Sunshine 串流", "sessionID", endedSession.ID)
}

// newSunshineClient 获取访问当前 Sunshine 的客户端，Sunshine 没有运行时返回错误。
func (stream *hostStream) newSunshineClient() (SunshineAPI, error) {
	stream.mutex.Lock()
	instance := stream.instance
	stream.mutex.Unlock()

	if instance == nil {
		return nil, errSunshineNotRunning
	}

	return instance.NewClient()
}

// GetCertificateFingerprint 返回 Sunshine 证书 DER 的 SHA-256，小写十六进制且没有分隔符。
func (stream *hostStream) GetCertificateFingerprint() (string, error) {
	stream.mutex.Lock()
	instance := stream.instance
	stream.mutex.Unlock()

	if instance == nil {
		return "", errSunshineNotRunning
	}

	content, err := os.ReadFile(instance.GetCertFile())

	if err != nil {
		return "", fmt.Errorf("读取 Sunshine 证书失败: %w", err)
	}

	for {
		var block *pem.Block

		block, content = pem.Decode(content)

		if block == nil {
			return "", errors.New("证书文件没有 CERTIFICATE 块")
		}

		if block.Type == "CERTIFICATE" {
			digest := sha256.Sum256(block.Bytes)

			return hex.EncodeToString(digest[:]), nil
		}
	}
}

// Stop 先停止端口转发再停止 Sunshine，失败只记录日志。
func (stream *hostStream) Stop() {
	stream.mutex.Lock()
	forwarding := stream.forwarding
	lanForward := stream.lanForward
	instance := stream.instance
	isRunning := stream.isRunning
	stream.forwarding = nil
	stream.lanForward = nil
	stream.instance = nil
	stream.isRunning = false
	stream.mutex.Unlock()

	if forwarding != nil {
		if err := forwarding.Close(); err != nil {
			stream.logger.Error("停止被控端端口转发失败", "error", err)
		}
	}

	if lanForward != nil {
		if err := lanForward.Close(); err != nil {
			stream.logger.Error("停止被控端局域网端口转发失败", "error", err)
		}
	}

	if !isRunning || instance == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), sunshineStopTimeout)
	defer cancel()

	if err := instance.Stop(ctx); err != nil {
		stream.logger.Error("停止 Sunshine 失败", "error", err)
	}
}
