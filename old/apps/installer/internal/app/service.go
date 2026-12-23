// 安装器与卸载器的 Wails 服务，向前端提供安装信息、目录校验、安装与卸载动作
// 创建日期：2026-12-04
// 修改日期：2026-12-07

// Package app 实现安装器窗口调用的后端服务与自提权、临时副本卸载的辅助函数。
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/payload"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/progress"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/setup"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/teardown"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// 用户可见的失败原因与默认值。
const (
	// ReasonUnsupportedPlatform 是非 Windows 平台上安装与卸载失败事件的原因。
	ReasonUnsupportedPlatform = "仅支持 Windows"
	// ProductLicenseComponent 是 GetLicenseText 用来取产品 GPL-3.0 全文的组件 ID。
	ProductLicenseComponent = "product"

	reasonDirMismatch     = "已安装在其他位置，覆盖安装必须使用原安装目录"
	reasonDirNotEmpty     = "所选目录已存在且不为空，请选择空目录或不存在的目录；若是上次卸载的残留，请重启电脑或手动删除后重试"
	reasonNoExisting      = "静默更新只支持覆盖安装，没有找到已安装的 DeskLink"
	reasonInstallPrefix   = "安装失败："
	reasonUninstallPrefix = "卸载失败："
	reasonPanicSuffix     = "过程中出现意外错误，请查看诊断日志"
	// installMarginBytes 与安装引擎检查磁盘空间时在组件包与 uninstall.exe 大小之外多留的余量一致。
	installMarginBytes uint64 = 64 << 20
	// defaultShutdownTimeout 是应用退出时等待安装或卸载结束(含回滚)的默认上限。
	defaultShutdownTimeout = 2 * time.Minute
)

var (
	// ErrBusy 表示已有安装或卸载正在执行。
	ErrBusy = errors.New("已有安装或卸载正在执行")
	// ErrShuttingDown 表示应用正在退出，不再接受新的安装或卸载。
	ErrShuttingDown = errors.New("应用正在退出")
	// ErrPayloadUnavailable 表示安装器没有可用的离线组件包。
	ErrPayloadUnavailable = errors.New("没有可用的离线组件包")
	// ErrSystemUnavailable 表示当前平台没有 Windows 系统操作实现。
	ErrSystemUnavailable = errors.New(ReasonUnsupportedPlatform)
)

// Payload 是服务使用的离线组件包能力，在安装引擎需要的接口之上增加组件清单与许可文本。
type Payload interface {
	setup.Payload
	Components() []payload.Component
	LicenseText(componentID string) (string, error)
	ProductLicenseText() (string, error)
}

// Emitter 向前端推送事件，由 Wails 的事件管理器实现。
type Emitter interface {
	Emit(name string, data ...any) bool
}

// Options 是创建服务时注入的依赖，System 为空时用 SystemError 说明原因。
type Options struct {
	System        winsys.System
	SystemError   error
	Payload       Payload
	PayloadError  error
	SessionProbe  teardown.SessionProbe
	Emitter       Emitter
	ChooseDir     func() (string, error)
	LaunchProcess func(exePath string, args []string) error
	QuitApp       func()
	SelfExePath   string
	LogPath       string
	Logger        *slog.Logger
	// ShutdownTimeout 是退出时等待任务结束的上限，为 0 时取 defaultShutdownTimeout。
	ShutdownTimeout time.Duration
}

// BundlePayload 把 *payload.Bundle 适配为服务使用的 Payload。
type BundlePayload struct {
	*setup.BundlePayload
	bundle *payload.Bundle
}

// NewBundlePayload 创建组件包适配器。
func NewBundlePayload(bundle *payload.Bundle) *BundlePayload {
	return &BundlePayload{BundlePayload: setup.NewBundlePayload(bundle), bundle: bundle}
}

// Components 返回清单里的组件列表。
func (adapter *BundlePayload) Components() []payload.Component {
	return adapter.bundle.Manifest().Components
}

// LicenseText 返回组件的许可文本。
func (adapter *BundlePayload) LicenseText(componentID string) (string, error) {
	return adapter.bundle.LicenseText(componentID)
}

// ProductLicenseText 返回产品 GPL-3.0 许可全文。
func (adapter *BundlePayload) ProductLicenseText() (string, error) {
	return adapter.bundle.ProductLicenseText()
}

// InstallerService 是绑定到安装器窗口的 Wails 服务，同一时刻只执行一个安装或卸载。
type InstallerService struct {
	options    Options
	logger     *slog.Logger
	baseCtx    context.Context
	cancelBase context.CancelFunc

	mutex         sync.Mutex
	isBusy        bool
	isClosing     bool
	installedPath string
	tasks         sync.WaitGroup
}

// NewInstallerService 创建服务，缺省的日志丢弃、事件与会话探测按空实现处理。
func NewInstallerService(options Options) *InstallerService {
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	if options.SessionProbe == nil {
		options.SessionProbe = teardown.NoSessionProbe{}
	}

	baseCtx, cancelBase := context.WithCancel(context.Background())

	if options.ShutdownTimeout <= 0 {
		options.ShutdownTimeout = defaultShutdownTimeout
	}

	return &InstallerService{options: options, logger: logger, baseCtx: baseCtx, cancelBase: cancelBase}
}

// ServiceShutdown 在应用退出时拒绝新任务、取消正在执行的安装或卸载，并等待其回滚或汇总残留结束。
// 等待超过 ShutdownTimeout 时记录日志后返回，避免窗口无法关闭。
func (service *InstallerService) ServiceShutdown() error {
	service.mutex.Lock()
	service.isClosing = true
	service.mutex.Unlock()

	service.cancelBase()

	done := make(chan struct{})

	go func() {
		service.tasks.Wait()
		close(done)
	}()

	timer := time.NewTimer(service.options.ShutdownTimeout)
	defer timer.Stop()

	select {
	case <-done:
	case <-timer.C:
		service.logger.Error("等待安装或卸载结束超时，强制退出", "timeout", service.options.ShutdownTimeout)
	}

	return nil
}

// GetInstallInfo 返回产品版本、默认安装目录、是否覆盖安装、所需空间与组件清单。
func (service *InstallerService) GetInstallInfo() (InstallInfoResponse, error) {
	bundle, err := service.getPayload()
	if err != nil {
		return InstallInfoResponse{}, err
	}

	installLayout, existing, isUpgrade, err := service.resolveLayout("")
	if err != nil {
		return InstallInfoResponse{}, err
	}

	requiredBytes, err := setup.RequiredInstallBytes(bundle, service.options.SelfExePath)
	if err != nil {
		return InstallInfoResponse{}, err
	}

	response := InstallInfoResponse{
		ProductVersion:    bundle.ProductVersion(),
		DefaultInstallDir: installLayout.InstallDir(),
		IsUpgrade:         isUpgrade,
		PreviousVersion:   existing.Version,
		RequiredBytes:     requiredBytes,
		Components:        []ComponentInfo{},
	}

	for _, component := range bundle.Components() {
		response.Components = append(response.Components, ComponentInfo{
			ID:      component.ID,
			Name:    component.Name,
			Version: component.Version,
			License: component.License,
		})
	}

	return response, nil
}

// GetLicenseText 返回组件许可文本，组件 ID 为 product 时返回产品 GPL-3.0 全文。
func (service *InstallerService) GetLicenseText(componentID string) (string, error) {
	bundle, err := service.getPayload()
	if err != nil {
		return "", err
	}

	if componentID == ProductLicenseComponent {
		return bundle.ProductLicenseText()
	}

	return bundle.LicenseText(componentID)
}

// ValidateInstallDir 归一化安装目录并查询可用空间，目录不可用时在 ErrorMessage 说明原因。
func (service *InstallerService) ValidateInstallDir(request ValidateInstallDirRequest) (ValidateInstallDirResponse, error) {
	bundle, err := service.getPayload()
	if err != nil {
		return ValidateInstallDirResponse{}, err
	}

	system, err := service.getSystem()
	if err != nil {
		return ValidateInstallDirResponse{}, err
	}

	normalized, err := layout.NormalizeInstallDir(request.Path)
	if err != nil {
		return ValidateInstallDirResponse{ErrorMessage: err.Error()}, nil
	}

	response := ValidateInstallDirResponse{NormalizedPath: normalized}

	existing, isFound, err := setup.DetectExisting(system.Registry)
	if err != nil {
		return ValidateInstallDirResponse{}, fmt.Errorf("检测已有安装失败: %w", err)
	}

	if isFound && !isSameInstallDir(existing.InstallDir, normalized) {
		response.ErrorMessage = reasonDirMismatch

		return response, nil
	}

	if !isFound {
		freshErr := setup.ValidateFreshInstallDir(normalized)
		if errors.Is(freshErr, setup.ErrInstallDirNotEmpty) {
			response.ErrorMessage = reasonDirNotEmpty

			return response, nil
		}

		if freshErr != nil {
			response.ErrorMessage = freshErr.Error()

			return response, nil
		}
	}

	freeBytes, err := system.Info.FreeBytes(normalized)
	if err != nil {
		response.ErrorMessage = fmt.Sprintf("查询 %s 的可用空间失败: %s", normalized, err)

		return response, nil
	}

	requiredBytes, err := setup.RequiredInstallBytes(bundle, service.options.SelfExePath)
	if err != nil {
		response.ErrorMessage = fmt.Sprintf("计算安装所需磁盘空间失败: %s", err)

		return response, nil
	}

	response.FreeBytes = freeBytes
	response.IsEnough = freeBytes >= uint64(requiredBytes)+installMarginBytes

	return response, nil
}

// BrowseInstallDir 打开目录选择对话框并返回所选目录，用户取消时返回空字符串。
func (service *InstallerService) BrowseInstallDir() (string, error) {
	if service.options.ChooseDir == nil {
		return "", errors.New("当前环境没有目录选择对话框")
	}

	return service.options.ChooseDir()
}

// Install 在后台执行安装，进度经 installer:progress 推送，结束经 installer:finished 推送，已有任务执行中时返回 ErrBusy。
func (service *InstallerService) Install(request InstallRequest) error {
	if err := service.acquire(); err != nil {
		return err
	}

	go service.runInstall(request)

	return nil
}

// UpgradeSilently 同步执行覆盖安装：沿用已有安装目录与桌面快捷方式现状，不要求用户操作。
// 没有已有安装时返回失败结果，进度只写日志。
func (service *InstallerService) UpgradeSilently() InstallFinishedResponse {
	if err := service.acquire(); err != nil {
		return service.buildInstallFailure(err)
	}
	defer service.release()

	installLayout, _, isUpgrade, err := service.resolveLayout("")
	if err != nil {
		return service.buildInstallFailure(err)
	}

	if !isUpgrade {
		service.logger.Error("静默更新失败", "reason", reasonNoExisting)

		return InstallFinishedResponse{Reason: reasonNoExisting, LogPath: service.options.LogPath}
	}

	hasDesktopShortcut := false
	if _, statErr := os.Stat(installLayout.DesktopShortcut()); statErr == nil {
		hasDesktopShortcut = true
	}

	return service.executeInstall(InstallRequest{
		InstallDir:            installLayout.InstallDir(),
		CreateDesktopShortcut: hasDesktopShortcut,
	})
}

// LaunchDesktop 以普通权限启动已安装的 DeskLink 桌面应用，不使用管理员身份。
func (service *InstallerService) LaunchDesktop() error {
	if service.options.LaunchProcess == nil {
		return errors.New("当前环境不能启动桌面应用")
	}

	installDir := service.getInstalledPath()
	if installDir == "" {
		installLayout, _, _, err := service.resolveLayout("")
		if err != nil {
			return err
		}

		installDir = installLayout.InstallDir()
	}

	system, err := service.getSystem()
	if err != nil {
		return err
	}

	installLayout, err := newLayout(system, installDir)
	if err != nil {
		return fmt.Errorf("计算安装布局失败: %w", err)
	}

	return service.options.LaunchProcess(installLayout.DesktopExe(), nil)
}

// GetUninstallInfo 返回安装目录与是否有正在进行的远程会话。
func (service *InstallerService) GetUninstallInfo() (UninstallInfoResponse, error) {
	installLayout, _, _, err := service.resolveLayout("")
	if err != nil {
		return UninstallInfoResponse{}, err
	}

	hasSession, err := teardown.CheckActiveSession(service.baseCtx, service.options.SessionProbe)
	if err != nil {
		return UninstallInfoResponse{}, fmt.Errorf("检查远程会话失败: %w", err)
	}

	return UninstallInfoResponse{HasActiveSession: hasSession, InstallDir: installLayout.InstallDir()}, nil
}

// Uninstall 在后台执行卸载，进度经 uninstaller:progress 推送，结束经 uninstaller:finished 推送，已有任务执行中时返回 ErrBusy。
func (service *InstallerService) Uninstall(request UninstallRequest) error {
	if err := service.acquire(); err != nil {
		return err
	}

	go service.runUninstall(request)

	return nil
}

// Quit 退出安装器。
func (service *InstallerService) Quit() {
	if service.options.QuitApp != nil {
		service.options.QuitApp()
	}
}

// runInstall 执行安装并推送结束事件，意外 panic 也按失败推送。
func (service *InstallerService) runInstall(request InstallRequest) {
	defer service.release()

	finished := service.executeInstall(request)
	service.emit(EventInstallFinished, finished)
}

// executeInstall 调用安装引擎并把结果转换为结束事件。
func (service *InstallerService) executeInstall(request InstallRequest) (finished InstallFinishedResponse) {
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}

		service.logger.Error("安装过程发生 panic", "panic", recovered)

		finished = InstallFinishedResponse{
			Reason:  reasonInstallPrefix + reasonPanicSuffix,
			LogPath: service.options.LogPath,
		}
	}()

	bundle, err := service.getPayload()
	if err != nil {
		return service.buildInstallFailure(err)
	}

	system, err := service.getSystem()
	if err != nil {
		return service.buildInstallFailure(err)
	}

	installLayout, err := newLayout(system, request.InstallDir)
	if err != nil {
		return service.buildInstallFailure(err)
	}

	result, err := setup.Run(service.baseCtx, setup.Options{
		Layout:                installLayout,
		Payload:               bundle,
		CreateDesktopShortcut: request.CreateDesktopShortcut,
		SelfExePath:           service.options.SelfExePath,
		Logger:                service.logger,
		LogPath:               service.options.LogPath,
	}, setup.Dependencies{
		Services:  system.Services,
		Firewall:  system.Firewall,
		Registry:  system.Registry,
		Shortcuts: system.Shortcuts,
		Processes: system.Processes,
		Info:      system.Info,
		Files:     system.Files,
	}, service.reportInstallProgress)
	if err != nil {
		return service.buildInstallFailure(err)
	}

	service.setInstalledPath(result.InstallDir)

	return InstallFinishedResponse{IsSuccess: true, LogPath: service.options.LogPath}
}

// buildInstallFailure 把安装错误转换为带原因、失败步骤与日志路径的结束事件。
func (service *InstallerService) buildInstallFailure(err error) InstallFinishedResponse {
	service.logger.Error("安装失败", "error", err)

	finished := InstallFinishedResponse{LogPath: service.options.LogPath}

	var installError *setup.InstallError
	if errors.As(err, &installError) {
		finished.Reason = installError.Reason
		finished.FailedStepID = installError.StepID

		if installError.LogPath != "" {
			finished.LogPath = installError.LogPath
		}

		return finished
	}

	switch {
	case errors.Is(err, winsys.ErrUnsupportedPlatform), errors.Is(err, ErrSystemUnavailable):
		finished.Reason = ReasonUnsupportedPlatform
	case errors.Is(err, setup.ErrInstallDirMismatch):
		finished.Reason = reasonDirMismatch
	case errors.Is(err, setup.ErrInstallDirNotEmpty):
		finished.Reason = reasonDirNotEmpty
	default:
		finished.Reason = reasonInstallPrefix + err.Error()
	}

	return finished
}

// runUninstall 执行卸载并推送结束事件，意外 panic 也按失败推送。
func (service *InstallerService) runUninstall(request UninstallRequest) {
	defer service.release()

	finished := service.executeUninstall(request)
	service.emit(EventUninstallFinished, finished)
}

// executeUninstall 调用卸载引擎并把残留报告转换为结束事件。
func (service *InstallerService) executeUninstall(request UninstallRequest) (finished UninstallFinishedResponse) {
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}

		service.logger.Error("卸载过程发生 panic", "panic", recovered)

		finished = newUninstallFailure(reasonUninstallPrefix+reasonPanicSuffix, service.options.LogPath)
	}()

	system, err := service.getSystem()
	if err != nil {
		return service.buildUninstallFailure(err)
	}

	installLayout, _, _, err := service.resolveLayout("")
	if err != nil {
		return service.buildUninstallFailure(err)
	}

	report, err := teardown.Run(service.baseCtx, teardown.Options{
		Layout:      installLayout,
		KeepData:    request.KeepData,
		SelfExePath: service.options.SelfExePath,
		Logger:      service.logger,
		LogPath:     service.options.LogPath,
	}, teardown.Dependencies{
		Services:  system.Services,
		Firewall:  system.Firewall,
		Registry:  system.Registry,
		Shortcuts: system.Shortcuts,
		Processes: system.Processes,
		Info:      system.Info,
		Files:     system.Files,
	}, service.reportUninstallProgress)
	if err != nil {
		return service.buildUninstallFailure(err)
	}

	finished = UninstallFinishedResponse{
		IsSuccess:      true,
		Leftovers:      []LeftoverResponse{},
		KeptDataDirs:   []string{},
		RebootRequired: report.RebootRequired,
		LogPath:        service.options.LogPath,
	}

	for _, leftover := range report.Leftovers {
		finished.Leftovers = append(finished.Leftovers, LeftoverResponse{
			Item:         leftover.Item,
			Reason:       leftover.Reason,
			ManualAction: leftover.ManualAction,
		})
	}

	finished.KeptDataDirs = append(finished.KeptDataDirs, report.KeptDataDirs...)

	return finished
}

// buildUninstallFailure 把卸载前置错误转换为失败的结束事件。
func (service *InstallerService) buildUninstallFailure(err error) UninstallFinishedResponse {
	service.logger.Error("卸载失败", "error", err)

	if errors.Is(err, winsys.ErrUnsupportedPlatform) || errors.Is(err, ErrSystemUnavailable) {
		return newUninstallFailure(ReasonUnsupportedPlatform, service.options.LogPath)
	}

	return newUninstallFailure(reasonUninstallPrefix+err.Error(), service.options.LogPath)
}

// newUninstallFailure 创建没有清理任何内容的失败结束事件。
func newUninstallFailure(reason string, logPath string) UninstallFinishedResponse {
	return UninstallFinishedResponse{
		Reason:       reason,
		Leftovers:    []LeftoverResponse{},
		KeptDataDirs: []string{},
		LogPath:      logPath,
	}
}

// reportInstallProgress 推送一条安装进度事件。
func (service *InstallerService) reportInstallProgress(event progress.Progress) {
	service.emit(EventInstallProgress, event)
}

// reportUninstallProgress 推送一条卸载进度事件。
func (service *InstallerService) reportUninstallProgress(event progress.Progress) {
	service.emit(EventUninstallProgress, event)
}

// emit 向前端推送事件，没有注入 Emitter 时只记录日志。
func (service *InstallerService) emit(name string, data any) {
	if service.options.Emitter == nil {
		service.logger.Warn("没有事件接收方，丢弃事件", "event", name)

		return
	}

	service.options.Emitter.Emit(name, data)
}

// acquire 占用唯一的任务位，已被占用时返回 ErrBusy，应用退出中返回 ErrShuttingDown。
func (service *InstallerService) acquire() error {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	if service.isClosing {
		return ErrShuttingDown
	}

	if service.isBusy {
		return ErrBusy
	}

	service.isBusy = true
	service.tasks.Add(1)

	return nil
}

// release 释放任务位并通知退出流程该任务已结束。
func (service *InstallerService) release() {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	service.isBusy = false
	service.tasks.Done()
}

// getInstalledPath 返回本次运行中安装成功的目录。
func (service *InstallerService) getInstalledPath() string {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	return service.installedPath
}

// setInstalledPath 记录本次运行中安装成功的目录。
func (service *InstallerService) setInstalledPath(installDir string) {
	service.mutex.Lock()
	defer service.mutex.Unlock()

	service.installedPath = installDir
}

// getPayload 返回离线组件包，不可用时返回带原因的错误。
func (service *InstallerService) getPayload() (Payload, error) {
	if service.options.Payload == nil {
		if service.options.PayloadError != nil {
			return nil, fmt.Errorf("%w: %w", ErrPayloadUnavailable, service.options.PayloadError)
		}

		return nil, ErrPayloadUnavailable
	}

	return service.options.Payload, nil
}

// getSystem 返回 Windows 系统操作接口，当前平台不支持时返回错误。
func (service *InstallerService) getSystem() (winsys.System, error) {
	if service.options.SystemError != nil {
		return winsys.System{}, fmt.Errorf("%w: %w", ErrSystemUnavailable, service.options.SystemError)
	}

	if service.options.System.Info == nil || service.options.System.Registry == nil {
		return winsys.System{}, ErrSystemUnavailable
	}

	return service.options.System, nil
}

// newLayout 用系统已知目录与安装目录创建安装布局，安装目录为空时使用默认目录。
func newLayout(system winsys.System, installDir string) (layout.Layout, error) {
	folders, err := system.Info.Folders()
	if err != nil {
		return layout.Layout{}, fmt.Errorf("读取系统目录失败: %w", err)
	}

	return layout.New(layout.Roots{
		ProgramFiles:   folders.ProgramFiles,
		ProgramData:    folders.ProgramData,
		CommonPrograms: folders.CommonPrograms,
		CommonDesktop:  folders.CommonDesktop,
	}, installDir)
}

// isSameInstallDir 按 Windows 规则比较两个安装目录：不区分大小写，正反斜杠等价，忽略末尾分隔符。
func isSameInstallDir(first string, second string) bool {
	return normalizeDirKey(first) == normalizeDirKey(second)
}

// normalizeDirKey 把目录转为小写反斜杠形式并去掉末尾分隔符，仅用于比较。
func normalizeDirKey(path string) string {
	replaced := strings.ReplaceAll(strings.TrimSpace(path), "/", `\`)

	return strings.TrimRight(strings.ToLower(replaced), `\`)
}

// resolveLayout 按已有安装或默认目录创建安装布局，chosenDir 非空时按它创建。
func (service *InstallerService) resolveLayout(chosenDir string) (layout.Layout, setup.Existing, bool, error) {
	system, err := service.getSystem()
	if err != nil {
		return layout.Layout{}, setup.Existing{}, false, err
	}

	existing, isFound, err := setup.DetectExisting(system.Registry)
	if err != nil {
		return layout.Layout{}, setup.Existing{}, false, fmt.Errorf("检测已有安装失败: %w", err)
	}

	installDir := chosenDir
	if installDir == "" && isFound {
		installDir = existing.InstallDir
	}

	installLayout, err := newLayout(system, installDir)
	if err != nil {
		return layout.Layout{}, setup.Existing{}, false, fmt.Errorf("计算安装布局失败: %w", err)
	}

	return installLayout, existing, isFound, nil
}
