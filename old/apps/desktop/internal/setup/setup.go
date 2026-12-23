// macOS 部署与权限服务的 Wails 绑定请求响应类型及状态常量
// 创建日期：2026-12-04
// 修改日期：2026-12-09

// Package setup 为桌面应用提供 macOS 后台服务部署、系统权限检测与更新后重新授权判定。
package setup

import "errors"

const (
	// DeployStateNotDeployed 表示后台服务尚未部署。
	DeployStateNotDeployed = "not-deployed"

	// DeployStateOutdated 表示后台服务版本与应用不一致。
	DeployStateOutdated = "outdated"

	// DeployStateStopped 表示后台服务已部署但没有运行。
	DeployStateStopped = "stopped"

	// DeployStateReady 表示后台服务版本一致且正在运行。
	DeployStateReady = "ready"

	// DeployStateUnsupported 表示当前系统不是 macOS，不需要部署。
	DeployStateUnsupported = "unsupported"

	// DeployStateBundleNotInstalled 表示应用还在磁盘映像或随机化路径中，不能部署。
	DeployStateBundleNotInstalled = "bundle-not-installed"
)

const (
	// PermissionGranted 表示权限已授予。
	PermissionGranted = "granted"

	// PermissionMissing 表示权限未授予。
	PermissionMissing = "missing"

	// PermissionNotRequired 表示当前系统不需要该权限。
	PermissionNotRequired   = "not-required"
	PermissionUnknown       = "unknown"
	PermissionNotDetermined = "not-determined"
)

const (
	// PermissionKindScreenRecording 表示屏幕录制权限页。
	PermissionKindScreenRecording = "screen-recording"

	// PermissionKindInput 表示 Sunshine 键鼠事件投递权限。
	PermissionKindInput = "input"
)

// SettingsEntryName 是系统设置权限列表中需要用户勾选的条目名称。
const SettingsEntryName = "Sunshine"

var (
	// ErrDeployCanceled 表示用户取消了管理员授权。
	ErrDeployCanceled = errors.New("已取消管理员授权")

	// ErrDeployInProgress 表示上一次部署还没有结束。
	ErrDeployInProgress = errors.New("部署正在进行")

	// ErrBundleNotFound 表示当前进程不在 .app 应用包内运行。
	ErrBundleNotFound = errors.New("当前不是从应用包运行")

	// ErrPermissionKindInvalid 表示权限类型不是约定的取值。
	ErrPermissionKindInvalid = errors.New("权限类型无效")

	// ErrPermissionSettingsUnsupported 表示当前系统没有可打开的权限设置页。
	ErrPermissionSettingsUnsupported = errors.New("当前系统没有权限设置页")
)

// DeployStatusResponse 是部署状态查询与部署操作的返回。
type DeployStatusResponse struct {
	State           string `json:"state"`
	AppVersion      string `json:"appVersion"`
	ServiceVersion  string `json:"serviceVersion"`
	IsServiceLoaded bool   `json:"isServiceLoaded"`
	Message         string `json:"message"`
}

// RuntimeRecoveryResponse 提供最近一次明确打开的失败提示。
type RuntimeRecoveryResponse struct {
	Message string `json:"message"`
}

// PermissionStatusResponse 是权限检测的返回。
type PermissionStatusResponse struct {
	ScreenRecording   PermissionItemResponse `json:"screenRecording"`
	Input             PermissionItemResponse `json:"input"`
	CheckStatus       string                 `json:"checkStatus"`
	IsHostReady       bool                   `json:"isHostReady"`
	IsRestartRequired bool                   `json:"isRestartRequired"`
	IsReauthRequired  bool                   `json:"isReauthRequired"`
}

type PermissionItemResponse struct {
	Status            string `json:"status"`
	IsRequired        bool   `json:"isRequired"`
	IsVerifiable      bool   `json:"isVerifiable"`
	IsRequestable     bool   `json:"isRequestable"`
	SettingsEntryName string `json:"settingsEntryName"`
}

// OpenPermissionSettingsRequest 是打开系统设置权限页的请求。
type OpenPermissionSettingsRequest struct {
	Kind string `json:"kind"`
}

type UpdatePermissionCheckRequest struct {
	Action string `json:"action"`
}
