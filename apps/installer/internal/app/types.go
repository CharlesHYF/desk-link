// 安装器 Wails 服务对前端暴露的请求、响应与事件载荷类型
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package app

// 前端订阅的事件名。
const (
	EventInstallProgress   = "installer:progress"
	EventInstallFinished   = "installer:finished"
	EventUninstallProgress = "uninstaller:progress"
	EventUninstallFinished = "uninstaller:finished"
)

// ComponentInfo 是安装包内一个组件的名称、版本与许可证名称。
type ComponentInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	License string `json:"license"`
}

// InstallInfoResponse 是向导欢迎页与安装位置页需要的安装信息。
type InstallInfoResponse struct {
	ProductVersion    string          `json:"productVersion"`
	DefaultInstallDir string          `json:"defaultInstallDir"`
	IsUpgrade         bool            `json:"isUpgrade"`
	PreviousVersion   string          `json:"previousVersion"`
	RequiredBytes     int64           `json:"requiredBytes"`
	Components        []ComponentInfo `json:"components"`
}

// ValidateInstallDirRequest 是校验安装目录的请求。
type ValidateInstallDirRequest struct {
	Path string `json:"path"`
}

// ValidateInstallDirResponse 是安装目录的校验结果，ErrorMessage 非空表示目录不可用。
type ValidateInstallDirResponse struct {
	NormalizedPath string `json:"normalizedPath"`
	FreeBytes      uint64 `json:"freeBytes"`
	IsEnough       bool   `json:"isEnough"`
	ErrorMessage   string `json:"errorMessage"`
}

// InstallRequest 是开始安装的请求。
type InstallRequest struct {
	InstallDir            string `json:"installDir"`
	CreateDesktopShortcut bool   `json:"createDesktopShortcut"`
}

// InstallFinishedResponse 是 installer:finished 事件的载荷。
type InstallFinishedResponse struct {
	IsSuccess    bool   `json:"isSuccess"`
	Reason       string `json:"reason"`
	FailedStepID string `json:"failedStepId"`
	LogPath      string `json:"logPath"`
}

// UninstallInfoResponse 是卸载确认页需要的信息。
type UninstallInfoResponse struct {
	HasActiveSession bool   `json:"hasActiveSession"`
	InstallDir       string `json:"installDir"`
}

// UninstallRequest 是开始卸载的请求。
type UninstallRequest struct {
	KeepData bool `json:"keepData"`
}

// LeftoverResponse 是卸载后没能清理干净的一个项目。
type LeftoverResponse struct {
	Item         string `json:"item"`
	Reason       string `json:"reason"`
	ManualAction string `json:"manualAction"`
}

// UninstallFinishedResponse 是 uninstaller:finished 事件的载荷，Reason 仅在前置校验失败时非空。
type UninstallFinishedResponse struct {
	IsSuccess      bool               `json:"isSuccess"`
	Reason         string             `json:"reason"`
	Leftovers      []LeftoverResponse `json:"leftovers"`
	KeptDataDirs   []string           `json:"keptDataDirs"`
	RebootRequired bool               `json:"rebootRequired"`
	LogPath        string             `json:"logPath"`
}
