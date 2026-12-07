// 桌面界面与 DeskService 之间的返回结构、事件载荷与取值转换
// 创建日期：2026-12-06
// 修改日期：2026-12-07

package deskservice

import (
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/connector"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

const (
	// EventNodeState 推送节点状态变化。
	EventNodeState = "desk:node-state"
	// EventServiceStatus 推送后台服务可用性变化。
	EventServiceStatus = "desk:service-status"
	// EventConnectProgress 推送连接进度。
	EventConnectProgress = "desk:connect-progress"
	// EventConnectFinished 推送连接结束结果。
	EventConnectFinished = "desk:connect-finished"
	// EventSessionEnded 推送会话结束。
	EventSessionEnded = "desk:session-ended"
)

const (
	nodeStateStarting         = "starting"
	nodeStateNeedsLogin       = "needs-login"
	nodeStateNeedsMachineAuth = "needs-machine-auth"
	nodeStateRunning          = "running"
	nodeStateStopped          = "stopped"
	nodeStateUnknown          = "unknown"
)

const (
	linkKindDirect    = "direct"
	linkKindRelay     = "relay"
	linkKindPeerRelay = "peer-relay"
	linkKindOffline   = "offline"
	linkKindUnknown   = "unknown"
)

const (
	osMacOS   = "macos"
	osWindows = "windows"
	osUnknown = "unknown"
)

const (
	stageNetwork   = "network"
	stageIdentity  = "identity"
	stagePairing   = "pairing"
	stageStreaming = "streaming"
)

const (
	reasonPeerOffline           = "peer-offline"
	reasonRemoteControlDisabled = "remote-control-disabled"
	reasonAccountMismatch       = "account-mismatch"
	reasonPeerBusy              = "peer-busy"
	reasonPeerPermissionMissing = "peer-permission-missing"
	reasonPairingTimeout        = "pairing-timeout"
	reasonPairingFailed         = "pairing-failed"
	reasonMoonlightLaunchFailed = "moonlight-launch-failed"
	reasonCredentialRejected    = "credential-rejected"
	reasonCertificateUnverified = "certificate-unverified"
	reasonCancelled             = "cancelled"
	reasonUnknown               = "unknown"
)

// LocalStatusResponse 是本机节点状态、被控开关与当前会话摘要。
type LocalStatusResponse struct {
	State                  string   `json:"state"`
	AuthURL                string   `json:"authUrl"`
	Hostname               string   `json:"hostname"`
	DNSName                string   `json:"dnsName"`
	TailscaleIPs           []string `json:"tailscaleIps"`
	AccountLoginName       string   `json:"accountLoginName"`
	TailnetName            string   `json:"tailnetName"`
	DeviceID               string   `json:"deviceId"`
	OS                     string   `json:"os"`
	IsRemoteControlAllowed bool     `json:"isRemoteControlAllowed"`
	HasActiveSession       bool     `json:"hasActiveSession"`
	ActiveClientName       string   `json:"activeClientName"`
}

// PeerLinkResponse 是一台对端的链路类型与最近延迟。
type PeerLinkResponse struct {
	DeviceID   string `json:"deviceId"`
	Name       string `json:"name"`
	DNSName    string `json:"dnsName"`
	Kind       string `json:"kind"`
	RegionName string `json:"regionName"`
	LatencyMs  uint32 `json:"latencyMs"`
}

// NodeStateEvent 是 desk:node-state 事件载荷。
type NodeStateEvent struct {
	State           string `json:"state"`
	AuthURL         string `json:"authUrl"`
	IsLoginFinished bool   `json:"isLoginFinished"`
	ErrorMessage    string `json:"errorMessage"`
}

// ServiceStatusEvent 是 desk:service-status 事件载荷。
type ServiceStatusEvent struct {
	IsAvailable bool   `json:"isAvailable"`
	Message     string `json:"message"`
}

// ConnectProgressEvent 是 desk:connect-progress 事件载荷。
type ConnectProgressEvent struct {
	DeviceID string `json:"deviceId"`
	Stage    string `json:"stage"`
}

// ConnectFinishedEvent 是 desk:connect-finished 事件载荷。
type ConnectFinishedEvent struct {
	DeviceID   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
	IsSuccess  bool   `json:"isSuccess"`
	Stage      string `json:"stage"`
	Reason     string `json:"reason"`
	Message    string `json:"message"`
	// PeerCertificateFingerprint 仅在 Reason 为 certificate-unverified 时有值，是对端实际出示的证书指纹。
	PeerCertificateFingerprint string `json:"peerCertificateFingerprint"`
}

// SessionEndedEvent 是 desk:session-ended 事件载荷。
type SessionEndedEvent struct {
	DeviceID     string `json:"deviceId"`
	ErrorMessage string `json:"errorMessage"`
}

// convertNodeState 把接口的节点状态转换为界面取值。
func convertNodeState(state desklinkv1.NodeState) string {
	switch state {
	case desklinkv1.NodeState_NODE_STATE_STARTING:
		return nodeStateStarting
	case desklinkv1.NodeState_NODE_STATE_NEEDS_LOGIN:
		return nodeStateNeedsLogin
	case desklinkv1.NodeState_NODE_STATE_NEEDS_MACHINE_AUTH:
		return nodeStateNeedsMachineAuth
	case desklinkv1.NodeState_NODE_STATE_RUNNING:
		return nodeStateRunning
	case desklinkv1.NodeState_NODE_STATE_STOPPED:
		return nodeStateStopped
	default:
		return nodeStateUnknown
	}
}

// convertLinkKind 把接口的链路类型转换为界面取值。
func convertLinkKind(kind desklinkv1.LinkKind) string {
	switch kind {
	case desklinkv1.LinkKind_LINK_KIND_DIRECT:
		return linkKindDirect
	case desklinkv1.LinkKind_LINK_KIND_RELAY:
		return linkKindRelay
	case desklinkv1.LinkKind_LINK_KIND_PEER_RELAY:
		return linkKindPeerRelay
	case desklinkv1.LinkKind_LINK_KIND_OFFLINE:
		return linkKindOffline
	default:
		return linkKindUnknown
	}
}

// convertOS 把 runtime.GOOS 风格的系统名转换为界面取值。
func convertOS(goos string) string {
	switch goos {
	case "darwin":
		return osMacOS
	case "windows":
		return osWindows
	default:
		return osUnknown
	}
}

// convertStage 把连接步骤转换为界面取值。
func convertStage(stage connector.Stage) string {
	switch stage {
	case connector.StageCheckNetwork:
		return stageNetwork
	case connector.StageVerifyIdentity:
		return stageIdentity
	case connector.StagePairing:
		return stagePairing
	default:
		return stageStreaming
	}
}

// convertReason 把连接失败原因转换为界面取值。
func convertReason(reason connector.Reason) string {
	switch reason {
	case connector.ReasonPeerOffline:
		return reasonPeerOffline
	case connector.ReasonRemoteControlDisabled:
		return reasonRemoteControlDisabled
	case connector.ReasonAccountMismatch:
		return reasonAccountMismatch
	case connector.ReasonPeerBusy:
		return reasonPeerBusy
	case connector.ReasonPeerPermissionMissing:
		return reasonPeerPermissionMissing
	case connector.ReasonPairingTimeout:
		return reasonPairingTimeout
	case connector.ReasonPairingFailed:
		return reasonPairingFailed
	case connector.ReasonMoonlightLaunchFailed:
		return reasonMoonlightLaunchFailed
	case connector.ReasonCredentialRejected:
		return reasonCredentialRejected
	case connector.ReasonCertificateUnverified:
		return reasonCertificateUnverified
	default:
		return reasonUnknown
	}
}

// buildLocalStatusResponse 把 GetLocalStatus 的返回组装为界面结构，goos 决定 os 字段，tailscaleIps 无值时为空切片。
func buildLocalStatusResponse(message *desklinkv1.GetLocalStatusResponse, goos string) LocalStatusResponse {
	node := message.GetNode()
	addresses := append([]string{}, node.GetTailscaleIps()...)

	return LocalStatusResponse{
		State:                  convertNodeState(node.GetState()),
		AuthURL:                node.GetAuthUrl(),
		Hostname:               node.GetHostname(),
		DNSName:                node.GetDnsName(),
		TailscaleIPs:           addresses,
		AccountLoginName:       node.GetAccountLoginName(),
		TailnetName:            node.GetTailnetName(),
		DeviceID:               node.GetDeviceId(),
		OS:                     convertOS(goos),
		IsRemoteControlAllowed: message.GetIsRemoteControlAllowed(),
		HasActiveSession:       message.GetHasActiveSession(),
		ActiveClientName:       message.GetActiveClientName(),
	}
}

// buildPeerLinkResponses 把 ListPeerLinks 的返回组装为界面结构，无对端时返回空切片。
func buildPeerLinkResponses(message *desklinkv1.ListPeerLinksResponse) []PeerLinkResponse {
	links := []PeerLinkResponse{}

	for _, link := range message.GetPeerLinks() {
		links = append(links, PeerLinkResponse{
			DeviceID:   link.GetDeviceId(),
			Name:       link.GetName(),
			DNSName:    link.GetDnsName(),
			Kind:       convertLinkKind(link.GetKind()),
			RegionName: link.GetRegionName(),
			LatencyMs:  link.GetLatencyMs(),
		})
	}

	return links
}
