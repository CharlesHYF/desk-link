// 内嵌 tsnet 节点的生命周期、登录登出与状态读取
// 创建日期：2026-12-04
// 修改日期：2026-12-09

// Package tailnet 封装 DeskLink 内嵌的 tsnet 节点，提供登录、同账号核验与对端链路类型。
package tailnet

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
)

// stateEventBufferSize 是状态事件输出队列的容量，界面消费较慢时最多缓存这么多条。
const stateEventBufferSize = 16

// ErrInvalidConfig 表示节点配置缺少必填项。
var ErrInvalidConfig = errors.New("tailnet 配置无效")

// ErrAlreadyStarted 表示节点已经启动，不能重复启动。
var ErrAlreadyStarted = errors.New("tailnet 节点已启动")

// ErrNotStarted 表示节点尚未启动或已经停止。
var ErrNotStarted = errors.New("tailnet 节点未启动")

// ErrPeerNotFound 表示远端地址不属于当前 tailnet 中的任何节点。
var ErrPeerNotFound = errors.New("找不到对应的 tailnet 节点")

// Config 是内嵌节点的启动配置。
type Config struct {
	// Hostname 是本机在 tailnet 中的设备名，默认取电脑名。
	Hostname string
	// StateDir 是节点状态目录，保存登录凭据，必须使用 DeskLink 自己的目录。
	StateDir string
	// ControlURL 为空时使用 Tailscale 官方控制服务器。
	ControlURL string
	Logger     *slog.Logger
}

// NodeStatus 是节点当前状态的摘要。
type NodeStatus struct {
	State   LoginState
	AuthURL string
	// DeviceID 是本机的 Tailscale StableNodeID，未登录时为空。
	DeviceID         string
	Hostname         string
	DNSName          string
	TailscaleIPs     []netip.Addr
	AccountLoginName string
	TailnetName      string
}

// Node 是 DeskLink 的 tsnet 节点，所有真实网络操作经由 Backend 完成。
type Node struct {
	config  Config
	backend Backend
	logger  *slog.Logger

	mu        sync.Mutex
	isStarted bool
	stopErr   error
}

// NewNode 用给定后端创建节点，单元测试传入假后端。
func NewNode(config Config, backend Backend) (*Node, error) {
	config.Hostname = strings.TrimSpace(config.Hostname)

	if config.Hostname == "" {
		return nil, fmt.Errorf("设备名不能为空: %w", ErrInvalidConfig)
	}

	if strings.TrimSpace(config.StateDir) == "" {
		return nil, fmt.Errorf("状态目录不能为空: %w", ErrInvalidConfig)
	}

	if backend == nil {
		return nil, fmt.Errorf("后端不能为空: %w", ErrInvalidConfig)
	}

	logger := config.Logger

	if logger == nil {
		logger = slog.Default()
	}

	return &Node{
		config:  config,
		backend: backend,
		logger:  logger,
	}, nil
}

// Start 启动节点并立即返回，是否需要登录由状态事件通知。
func (node *Node) Start(ctx context.Context) error {
	node.mu.Lock()
	defer node.mu.Unlock()

	if node.isStarted {
		return ErrAlreadyStarted
	}

	if node.stopErr != nil {
		return node.stopErr
	}

	if err := node.backend.Start(ctx); err != nil {
		return fmt.Errorf("启动 tailnet 节点失败: %w", err)
	}

	node.isStarted = true
	node.logger.Info("tailnet 节点已启动", "hostname", node.config.Hostname)

	return nil
}

// Stop 关闭已启动的后端并保留实际关闭结果，重复操作读取同一结果。
func (node *Node) Stop() error {
	node.mu.Lock()
	defer node.mu.Unlock()

	if !node.isStarted {
		return node.stopErr
	}

	err := node.backend.Close()
	node.isStarted = false

	if err != nil {
		node.stopErr = fmt.Errorf("停止 tailnet 节点失败: %w", err)

		return node.stopErr
	}

	node.logger.Info("tailnet 节点已停止")

	return nil
}

// Login 发起 Tailscale 交互式登录，登录链接经 WatchState 的 AuthURL 推送。
func (node *Node) Login(ctx context.Context) error {
	if err := node.validateStarted(); err != nil {
		return err
	}

	if err := node.backend.StartLogin(ctx); err != nil {
		return fmt.Errorf("发起登录失败: %w", err)
	}

	return nil
}

// Logout 退出 Tailscale 账号并清除本机登录凭据。
func (node *Node) Logout(ctx context.Context) error {
	if err := node.validateStarted(); err != nil {
		return err
	}

	if err := node.backend.Logout(ctx); err != nil {
		return fmt.Errorf("退出登录失败: %w", err)
	}

	return nil
}

// WatchState 订阅状态事件，首个事件为当前状态，ctx 取消或后端流结束时关闭返回的 channel。
func (node *Node) WatchState(ctx context.Context) (<-chan StateEvent, error) {
	if err := node.validateStarted(); err != nil {
		return nil, err
	}

	stream, err := node.backend.WatchEvents(ctx)

	if err != nil {
		return nil, fmt.Errorf("订阅状态事件失败: %w", err)
	}

	events := make(chan StateEvent, stateEventBufferSize)

	go node.forwardEvents(ctx, stream, events)

	return events, nil
}

// GetStatus 读取节点状态摘要，未登录时只有 State 与 AuthURL 有值。
func (node *Node) GetStatus(ctx context.Context) (NodeStatus, error) {
	if err := node.validateStarted(); err != nil {
		return NodeStatus{}, err
	}

	status, err := node.backend.GetStatus(ctx, false)

	if err != nil {
		return NodeStatus{}, fmt.Errorf("读取节点状态失败: %w", err)
	}

	result := NodeStatus{
		State:        parseBackendStateText(status.BackendState),
		AuthURL:      status.AuthURL,
		TailscaleIPs: status.TailscaleIPs,
	}

	if status.CurrentTailnet != nil {
		result.TailnetName = status.CurrentTailnet.Name
	}

	if status.Self == nil {
		return result, nil
	}

	result.DeviceID = string(status.Self.ID)
	result.Hostname = status.Self.HostName
	result.DNSName = strings.TrimSuffix(status.Self.DNSName, ".")

	profile, isFound := status.User[status.Self.UserID]

	if isFound {
		result.AccountLoginName = profile.LoginName
	}

	return result, nil
}

// validateStarted 校验节点已启动。
func (node *Node) validateStarted() error {
	node.mu.Lock()
	defer node.mu.Unlock()

	if !node.isStarted {
		return ErrNotStarted
	}

	return nil
}

// forwardEvents 把后端事件流转发到输出 channel，结束时关闭两端。
func (node *Node) forwardEvents(ctx context.Context, stream EventStream, events chan<- StateEvent) {
	defer close(events)
	defer func() {
		if err := stream.Close(); err != nil {
			node.logger.Debug("关闭 tailnet 状态事件流失败", "error", err)
		}
	}()

	for {
		event, err := stream.Next()

		if err != nil {
			if ctx.Err() == nil {
				node.logger.Warn("tailnet 状态事件流已中断", "error", err)
			}

			return
		}

		select {
		case events <- event:
		case <-ctx.Done():
			return
		}
	}
}
