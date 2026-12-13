// 桌面界面与 DeskService 之间的返回结构、事件载荷与取值转换
// 创建日期：2026-12-06
// 修改日期：2026-12-13

package deskservice

import (
	"sync"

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
	// EventActiveSession 推送本机被控会话的开始与结束。
	EventActiveSession = "desk:active-session"
	// EventClipboardState 推送剪贴板同步开关、会话与系统支持状态变化。
	EventClipboardState = "desk:clipboard-state"
	// EventClipboardSynced 推送一次剪贴板内容已同步。
	EventClipboardSynced = "desk:clipboard-synced"
	// EventClipboardSkipped 推送一次因超过大小上限而未同步的剪贴板内容。
	EventClipboardSkipped = "desk:clipboard-skipped"
	// EventTransferStarted 推送一批文件通过预检并开始传输。
	EventTransferStarted = "desk:transfer-started"
	// EventTransferProgress 推送单个文件的传输进度与状态。
	EventTransferProgress = "desk:transfer-progress"
	// EventTransferFinished 推送整批文件的传输结果。
	EventTransferFinished = "desk:transfer-finished"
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
	reasonStreamFailed          = "stream-failed"
	reasonDeviceNotFound        = "device-not-found"
	reasonIncompatibleVersion   = "incompatible-version"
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
	IsPrivacyModeEnabled   bool     `json:"isPrivacyModeEnabled"`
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

// ActiveSessionState 是本机被控会话状态，既是 desk:active-session 事件载荷，也是 Go 侧监听方收到的参数。
type ActiveSessionState struct {
	HasActiveSession bool   `json:"hasActiveSession"`
	ClientName       string `json:"clientName"`
	SessionID        string `json:"sessionId"`
}

// DiagnosticsExportResponse 是导出诊断包的结果，用户在保存对话框中取消时 IsCancelled 为 true 且 FilePath 为空。
type DiagnosticsExportResponse struct {
	FilePath    string `json:"filePath"`
	IsCancelled bool   `json:"isCancelled"`
}

// serviceExtension 保存 DeskService 的诊断包导出与被控会话订阅状态，按服务实例登记在 serviceExtensions 中。
type serviceExtension struct {
	mutex              sync.Mutex
	saveDialog         SaveFileDialog
	desktopLogDir      string
	moonlightLogDir    string
	sessionListeners   []func(ActiveSessionState)
	lastActiveSession  ActiveSessionState
	isSessionPublished bool
}

// serviceExtensions 按 DeskService 实例保存 serviceExtension，实例为单例，不做清理。
var serviceExtensions sync.Map

// getServiceExtension 获取服务实例对应的扩展状态，不存在时创建。
func getServiceExtension(service *DeskService) *serviceExtension {
	extension, _ := serviceExtensions.LoadOrStore(service, &serviceExtension{})

	return extension.(*serviceExtension)
}

// ClipboardStateResponse 是剪贴板同步的开关、会话与系统支持状态。
type ClipboardStateResponse struct {
	IsEnabled       bool `json:"isEnabled"`
	IsSessionActive bool `json:"isSessionActive"`
	IsSupported     bool `json:"isSupported"`
}

// ClipboardStateEvent 是 desk:clipboard-state 事件载荷。
type ClipboardStateEvent struct {
	IsEnabled       bool `json:"isEnabled"`
	IsSessionActive bool `json:"isSessionActive"`
	IsSupported     bool `json:"isSupported"`
}

// ClipboardSyncedEvent 是 desk:clipboard-synced 事件载荷，direction 为 incoming 或 outgoing，contentType 为 text 或 image。
type ClipboardSyncedEvent struct {
	Direction   string `json:"direction"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
}

// ClipboardSkippedEvent 是 desk:clipboard-skipped 事件载荷。
type ClipboardSkippedEvent struct {
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
	Message     string `json:"message"`
}

// TransferFileEvent 是批次中一个文件的描述。
type TransferFileEvent struct {
	FileID       string `json:"fileId"`
	Name         string `json:"name"`
	RelativePath string `json:"relativePath"`
	SizeBytes    int64  `json:"sizeBytes"`
}

// TransferStartedEvent 是 desk:transfer-started 事件载荷。
type TransferStartedEvent struct {
	TransferID string              `json:"transferId"`
	DeviceID   string              `json:"deviceId"`
	Files      []TransferFileEvent `json:"files"`
}

// TransferProgressEvent 是 desk:transfer-progress 事件载荷，remainingSeconds 为 -1 表示无法估算，status 为 running、done、failed 或 cancelled。
type TransferProgressEvent struct {
	TransferID       string `json:"transferId"`
	FileID           string `json:"fileId"`
	SentBytes        int64  `json:"sentBytes"`
	SizeBytes        int64  `json:"sizeBytes"`
	BytesPerSecond   int64  `json:"bytesPerSecond"`
	RemainingSeconds int64  `json:"remainingSeconds"`
	Status           string `json:"status"`
	Message          string `json:"message"`
}

// TransferFinishedEvent 是 desk:transfer-finished 事件载荷，status 为 done、cancelled、failed 或 rejected。
type TransferFinishedEvent struct {
	TransferID  string `json:"transferId"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	FileCount   int    `json:"fileCount"`
	FailedCount int    `json:"failedCount"`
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
	case connector.ReasonStreamFailed:
		return reasonStreamFailed
	case connector.ReasonDeviceNotFound:
		return reasonDeviceNotFound
	case connector.ReasonIncompatibleVersion:
		return reasonIncompatibleVersion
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
		IsPrivacyModeEnabled:   message.GetIsPrivacyModeEnabled(),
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
