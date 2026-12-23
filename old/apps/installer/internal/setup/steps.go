// 安装流程的十个步骤实现与步骤间共享的安装状态
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package setup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/progress"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// 安装目录与数据目录的文件系统参数。
const (
	backupDirSuffix                 = ".backup"
	installDirMode      os.FileMode = 0o755
	installFileMode     os.FileMode = 0o644
	installExecutable   os.FileMode = 0o755
	shortcutDescription             = "DeskLink 远程桌面"
	uninstallArgument               = "--uninstall"
)

// InstallMarkerDTO 是写入 desklink-install.json 的安装记录。
type InstallMarkerDTO struct {
	ProductVersion string   `json:"productVersion"`
	InstalledAt    string   `json:"installedAt"`
	Files          []string `json:"files"`
}

// serviceChange 记录 register-services 对一个服务做的改动，供回滚使用。
type serviceChange struct {
	name         string
	isCreated    bool
	previousSpec winsys.ServiceSpec
}

// installation 保存一次安装的输入、已写入的对象与回滚所需的原状态。
type installation struct {
	options Options
	deps    Dependencies
	report  progress.Reporter
	logger  *slog.Logger
	layout  layout.Layout

	existing     Existing
	isUpgrade    bool
	currentIndex int

	requiredInstallBytes int64

	backupDir           string
	isBackupMade        bool
	isInstallDirCreated bool
	writtenFiles        []string

	servicesToRestart         []string
	serviceChanges            []serviceChange
	attemptedStarts           []string
	hasAddedRuntimeActivation bool

	isDataDirCreated   bool
	createdDataSubdirs []string

	addedRuleNames []string

	previousEntry    winsys.UninstallEntry
	hasPreviousEntry bool
	isEntryWritten   bool

	createdShortcutPaths   []string
	hasRemovedDesktopLink  bool
	removedDesktopShortcut winsys.Shortcut
}

// buildSteps 按安装顺序返回全部步骤，覆盖安装才执行停止服务与结束进程。
func (run *installation) buildSteps() []installStep {
	return []installStep{
		{id: progress.StepCheckSpace, isApplicable: true, run: run.checkSpace},
		{id: progress.StepStopServices, isApplicable: run.isUpgrade, run: run.stopServices, undo: run.undoStopServices},
		{id: progress.StepStopProcesses, isApplicable: run.isUpgrade, run: run.stopProcesses},
		{id: progress.StepCopyFiles, isApplicable: true, run: run.copyFiles, undo: run.undoCopyFiles},
		{id: progress.StepCreateDataDir, isApplicable: true, run: run.createDataDir, undo: run.undoCreateDataDir},
		{id: progress.StepRegisterServices, isApplicable: true, run: run.registerServices, undo: run.undoRegisterServices},
		{id: progress.StepAddFirewallRules, isApplicable: true, run: run.addFirewallRules, undo: run.undoAddFirewallRules},
		{id: progress.StepWriteUninstallEntry, isApplicable: true, run: run.writeUninstallEntry, undo: run.undoWriteUninstallEntry},
		{id: progress.StepCreateShortcuts, isApplicable: true, run: run.createShortcuts, undo: run.undoCreateShortcuts},
		{id: progress.StepStartServices, isApplicable: true, run: run.startServices, undo: run.undoStartServices},
	}
}

// emit 上报一次进度事件。
func (run *installation) emit(stepID string, state progress.StepState, percent int, message string) {
	run.report(progress.Progress{
		StepID:  stepID,
		Title:   progress.TitleOf(stepID),
		State:   state,
		Percent: percent,
		Message: message,
	})
}

// checkSpace 校验安装目录所在磁盘的可用空间不少于组件包、uninstall.exe 大小之和加余量。
func (run *installation) checkSpace(_ context.Context) error {
	requiredBytes, err := RequiredInstallBytes(run.options.Payload, run.options.SelfExePath)
	if err != nil {
		return fmt.Errorf("计算安装所需磁盘空间失败: %w", err)
	}

	run.requiredInstallBytes = requiredBytes
	neededBytes := uint64(requiredBytes + diskMarginBytes)

	freeBytes, err := run.deps.Info.FreeBytes(run.layout.InstallDir())
	if err != nil {
		return fmt.Errorf("查询磁盘可用空间失败: %w", err)
	}

	if freeBytes < neededBytes {
		return fmt.Errorf("%w: 需要 %d 字节(%d MiB)，可用 %d 字节(%d MiB)",
			ErrDiskInsufficient, neededBytes, int64(neededBytes)/bytesPerMegabyte, freeBytes, int64(freeBytes)/bytesPerMegabyte)
	}

	return nil
}

// stopServices 按 desk-link-sunshine、desk-link 的顺序停止已有服务，只记录原本在运行的服务供回滚重启。
func (run *installation) stopServices(ctx context.Context) error {
	for _, definition := range run.layout.Services() {
		if !layout.IsOwnedServiceName(definition.Name) {
			continue
		}

		status, err := run.deps.Services.Query(definition.Name)
		if err != nil {
			return fmt.Errorf("查询服务 %s 失败: %w", definition.Name, err)
		}

		if status.State == winsys.ServiceStateNotFound {
			continue
		}

		if status.State == winsys.ServiceStateRunning || status.State == winsys.ServiceStateStartPending {
			run.servicesToRestart = append(run.servicesToRestart, definition.Name)
		}

		stopCtx, cancel := context.WithTimeout(ctx, stopServiceTimeout)
		err = run.deps.Services.Stop(stopCtx, definition.Name)

		cancel()

		if err != nil {
			return fmt.Errorf("停止服务 %s 失败: %w", definition.Name, err)
		}
	}

	return nil
}

// stopProcesses 结束安装目录下的全部进程，包括桌面界面与 Moonlight。
func (run *installation) stopProcesses(ctx context.Context) error {
	terminateCtx, cancel := context.WithTimeout(ctx, terminateProcessTimeout)
	defer cancel()

	terminated, err := run.deps.Processes.TerminateUnderDir(terminateCtx, run.layout.InstallDir())
	if err != nil {
		return fmt.Errorf("结束 %s 下的进程失败: %w", run.layout.InstallDir(), err)
	}

	for _, process := range terminated {
		run.logger.Info("已结束进程", "pid", process.PID, "image", process.ImagePath)
	}

	return nil
}

// copyFiles 备份旧安装目录，解压组件包，复制卸载程序并写入安装记录。
func (run *installation) copyFiles(ctx context.Context) error {
	installDir := run.layout.InstallDir()

	if err := run.prepareInstallDir(installDir); err != nil {
		return err
	}

	stepBase := percentBefore(run.currentIndex, len(progress.InstallSteps()))
	stepWidth := percentAfter(run.currentIndex, len(progress.InstallSteps())) - stepBase
	lastPercent := stepBase

	onProgress := func(written int64, total int64) {
		if total <= 0 {
			return
		}

		percent := stepBase + int(written*int64(stepWidth)/total)
		if percent == lastPercent {
			return
		}

		lastPercent = percent
		run.emit(progress.StepCopyFiles, progress.StateRunning, percent, fmt.Sprintf("已写入 %d / %d 字节", written, total))
	}

	extracted, err := run.options.Payload.Extract(ctx, installDir, onProgress)
	run.writtenFiles = append(run.writtenFiles, extracted...)

	if err != nil {
		return fmt.Errorf("解压组件包到 %s 失败: %w", installDir, err)
	}

	if err = run.copyUninstaller(); err != nil {
		return err
	}

	return run.writeMarker(extracted)
}

// prepareInstallDir 覆盖安装时把旧安装目录改名为 .backup，并记录安装目录是否由本次创建。
func (run *installation) prepareInstallDir(installDir string) error {
	isPresent, err := isPathPresent(installDir)
	if err != nil {
		return fmt.Errorf("检查安装目录 %s 失败: %w", installDir, err)
	}

	if !isPresent {
		run.isInstallDirCreated = true

		return nil
	}

	if !run.isUpgrade {
		return nil
	}

	if err = run.removeStaleBackup(); err != nil {
		return err
	}

	if err = os.Rename(installDir, run.backupDir); err != nil {
		return fmt.Errorf("把旧安装目录改名为 %s 失败: %w", run.backupDir, err)
	}

	run.isBackupMade = true

	return nil
}

// removeStaleBackup 删除上次失败遗留的 .backup 目录，只处理名称属于 DeskLink 的目录。
func (run *installation) removeStaleBackup() error {
	isPresent, err := isPathPresent(run.backupDir)
	if err != nil {
		return fmt.Errorf("检查备份目录 %s 失败: %w", run.backupDir, err)
	}

	if !isPresent {
		return nil
	}

	run.logger.Warn("删除上次遗留的备份目录", "backupDir", run.backupDir)

	return removeOwnedTree(run.backupDir)
}

// copyUninstaller 把安装器自身复制为安装目录下的 uninstall.exe。
func (run *installation) copyUninstaller() error {
	sourcePath := run.options.SelfExePath
	if sourcePath == "" {
		return errors.New("未指定安装器自身路径，无法生成 uninstall.exe")
	}

	targetPath := run.layout.UninstallerExe()
	run.writtenFiles = append(run.writtenFiles, targetPath)

	source, err := os.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("读取安装器自身 %s 失败: %w", sourcePath, err)
	}
	defer func() { _ = source.Close() }()

	if err = os.MkdirAll(filepath.Dir(targetPath), installDirMode); err != nil {
		return fmt.Errorf("创建目录 %s 失败: %w", filepath.Dir(targetPath), err)
	}

	target, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, installExecutable)
	if err != nil {
		return fmt.Errorf("创建 %s 失败: %w", targetPath, err)
	}

	_, copyErr := io.Copy(target, source)
	closeErr := target.Close()

	if copyErr != nil {
		return fmt.Errorf("写入 %s 失败: %w", targetPath, copyErr)
	}

	if closeErr != nil {
		return fmt.Errorf("写入 %s 失败: %w", targetPath, closeErr)
	}

	return nil
}

// writeMarker 写入 desklink-install.json，文件列表为相对安装目录的路径并包含 uninstall.exe。
func (run *installation) writeMarker(extracted []string) error {
	installDir := run.layout.InstallDir()

	absoluteDir, err := filepath.Abs(installDir)
	if err != nil {
		return fmt.Errorf("解析安装目录 %s 失败: %w", installDir, err)
	}

	recordedPaths := make([]string, 0, len(extracted)+1)
	recordedPaths = append(recordedPaths, extracted...)
	recordedPaths = append(recordedPaths, run.layout.UninstallerExe())

	relativeFiles := make([]string, 0, len(recordedPaths))

	for _, path := range recordedPaths {
		absolutePath, absErr := filepath.Abs(path)
		if absErr != nil {
			return fmt.Errorf("解析文件路径 %s 失败: %w", path, absErr)
		}

		relativePath, relErr := filepath.Rel(absoluteDir, absolutePath)
		if relErr != nil {
			return fmt.Errorf("计算 %s 相对安装目录的路径失败: %w", path, relErr)
		}

		relativeFiles = append(relativeFiles, filepath.ToSlash(relativePath))
	}

	marker := InstallMarkerDTO{
		ProductVersion: run.options.Payload.ProductVersion(),
		InstalledAt:    time.Now().UTC().Format(time.RFC3339),
		Files:          relativeFiles,
	}

	content, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return fmt.Errorf("生成安装记录失败: %w", err)
	}

	markerPath := run.layout.MarkerFile()
	run.writtenFiles = append(run.writtenFiles, markerPath)

	if err = os.WriteFile(markerPath, content, installFileMode); err != nil {
		return fmt.Errorf("写入安装记录 %s 失败: %w", markerPath, err)
	}

	return nil
}

// createDataDir 创建并保护数据目录，再创建 sunshine 与 logs 子目录，已有数据不清空。
func (run *installation) createDataDir(_ context.Context) error {
	dataDir := run.layout.DataDir()

	isPresent, err := isPathPresent(dataDir)
	if err != nil {
		return fmt.Errorf("检查数据目录 %s 失败: %w", dataDir, err)
	}

	run.isDataDirCreated = !isPresent

	if err = run.deps.Files.SecureDataDir(dataDir); err != nil {
		return fmt.Errorf("保护数据目录 %s 失败: %w", dataDir, err)
	}

	for _, subdir := range []string{run.layout.SunshineConfigDir(), run.layout.LogsDir()} {
		isSubdirPresent, subdirErr := isPathPresent(subdir)
		if subdirErr != nil {
			return fmt.Errorf("检查目录 %s 失败: %w", subdir, subdirErr)
		}

		if err = os.MkdirAll(subdir, installDirMode); err != nil {
			return fmt.Errorf("创建目录 %s 失败: %w", subdir, err)
		}

		if !isSubdirPresent {
			run.createdDataSubdirs = append(run.createdDataSubdirs, subdir)
		}
	}

	return nil
}

// registerServices 按布局顺序创建服务，服务已存在时更新配置。
func (run *installation) registerServices(_ context.Context) error {
	for _, definition := range run.layout.Services() {
		spec := winsys.ServiceSpec{
			Name:        definition.Name,
			DisplayName: definition.DisplayName,
			Description: definition.Description,
			BinaryPath:  definition.BinaryPath,
			Args:        definition.Args,
			StartType:   convertStartType(definition.StartType),
		}

		status, err := run.deps.Services.Query(definition.Name)
		if err != nil {
			return fmt.Errorf("查询服务 %s 失败: %w", definition.Name, err)
		}

		if status.State == winsys.ServiceStateNotFound {
			if err = run.deps.Services.Create(spec); err != nil {
				return fmt.Errorf("创建服务 %s 失败: %w", definition.Name, err)
			}

			run.serviceChanges = append(run.serviceChanges, serviceChange{name: definition.Name, isCreated: true})

			continue
		}

		if err = run.deps.Services.UpdateConfig(spec); err != nil {
			return fmt.Errorf("更新服务 %s 配置失败: %w", definition.Name, err)
		}

		previousSpec := spec
		previousSpec.BinaryPath = status.BinaryPath
		previousSpec.StartType = status.StartType
		run.serviceChanges = append(run.serviceChanges, serviceChange{name: definition.Name, previousSpec: previousSpec})
	}

	hasAdded, err := run.deps.Services.EnableRuntimeActivation(layout.ServiceCoreName)
	run.hasAddedRuntimeActivation = hasAdded
	if err != nil {
		return fmt.Errorf("注册后台激活触发器失败: %w", err)
	}

	return nil
}

// convertStartType 把布局里的服务启动类型转换为 winsys 的启动类型。
func convertStartType(startType layout.ServiceStartType) winsys.ServiceStartType {
	if startType == layout.ServiceStartManual {
		return winsys.ServiceStartManual
	}

	return winsys.ServiceStartAutomatic
}

// addFirewallRules 逐条添加防火墙规则，并记录添加前不存在的规则供回滚删除。
func (run *installation) addFirewallRules(_ context.Context) error {
	existingNames, err := run.deps.Firewall.ListNames(layout.FirewallRulePrefix)
	if err != nil {
		return fmt.Errorf("列出已有防火墙规则失败: %w", err)
	}

	existingSet := map[string]bool{}

	for _, name := range existingNames {
		existingSet[name] = true
	}

	for _, definition := range run.layout.FirewallRules() {
		rule := winsys.FirewallRule{
			Name:        definition.Name,
			Description: definition.Description,
			ProgramPath: definition.ProgramPath,
		}

		if err = run.deps.Firewall.Add(rule); err != nil {
			return fmt.Errorf("添加防火墙规则 %s 失败: %w", definition.Name, err)
		}

		if !existingSet[definition.Name] {
			run.addedRuleNames = append(run.addedRuleNames, definition.Name)
		}
	}

	return nil
}

// writeUninstallEntry 读取旧卸载项后写入新的卸载项。
func (run *installation) writeUninstallEntry(_ context.Context) error {
	previous, isFound, err := run.deps.Registry.ReadUninstallEntry(layout.UninstallKeyName)
	if err != nil {
		return fmt.Errorf("读取旧卸载项失败: %w", err)
	}

	run.previousEntry = previous
	run.hasPreviousEntry = isFound

	entry := winsys.UninstallEntry{
		KeyName:         layout.UninstallKeyName,
		DisplayName:     layout.ProductName,
		DisplayVersion:  run.options.Payload.ProductVersion(),
		DisplayIcon:     run.layout.IconFile(),
		Publisher:       layout.Publisher,
		UninstallString: run.layout.UninstallString(),
		InstallLocation: run.layout.InstallDir(),
		EstimatedSizeKB: estimateSizeKB(run.requiredInstallBytes),
	}

	if err = run.deps.Registry.WriteUninstallEntry(entry); err != nil {
		return fmt.Errorf("写入卸载项失败: %w", err)
	}

	run.isEntryWritten = true

	return nil
}

// createShortcuts 创建开始菜单快捷方式，按选项创建或删除公共桌面快捷方式。
func (run *installation) createShortcuts(_ context.Context) error {
	installDir := run.layout.InstallDir()

	shortcuts := []winsys.Shortcut{
		{
			Path:        run.layout.StartMenuShortcut(),
			TargetPath:  run.layout.DesktopExe(),
			WorkingDir:  installDir,
			IconPath:    run.layout.IconFile(),
			Description: shortcutDescription,
		},
		{
			Path:        run.layout.UninstallShortcut(),
			TargetPath:  run.layout.UninstallerExe(),
			Arguments:   uninstallArgument,
			WorkingDir:  installDir,
			IconPath:    run.layout.IconFile(),
			Description: "卸载 DeskLink",
		},
	}

	desktopShortcut := winsys.Shortcut{
		Path:        run.layout.DesktopShortcut(),
		TargetPath:  run.layout.DesktopExe(),
		WorkingDir:  installDir,
		IconPath:    run.layout.IconFile(),
		Description: shortcutDescription,
	}

	if run.options.CreateDesktopShortcut {
		shortcuts = append(shortcuts, desktopShortcut)
	}

	for _, shortcut := range shortcuts {
		if err := run.deps.Shortcuts.Create(shortcut); err != nil {
			return fmt.Errorf("创建快捷方式 %s 失败: %w", shortcut.Path, err)
		}

		run.createdShortcutPaths = append(run.createdShortcutPaths, shortcut.Path)
	}

	if run.options.CreateDesktopShortcut || !run.isUpgrade {
		return nil
	}

	return run.removeDesktopShortcut(desktopShortcut)
}

// removeDesktopShortcut 覆盖安装且不再创建桌面快捷方式时删除已有的桌面快捷方式，并记录删除前是否存在。
func (run *installation) removeDesktopShortcut(desktopShortcut winsys.Shortcut) error {
	isPresent, err := isPathPresent(desktopShortcut.Path)
	if err != nil {
		return fmt.Errorf("检查桌面快捷方式 %s 失败: %w", desktopShortcut.Path, err)
	}

	if err = run.deps.Shortcuts.Delete(desktopShortcut.Path); err != nil {
		return fmt.Errorf("删除桌面快捷方式 %s 失败: %w", desktopShortcut.Path, err)
	}

	if isPresent {
		run.hasRemovedDesktopLink = true
		run.removedDesktopShortcut = desktopShortcut
	}

	return nil
}

// startServices 只启动自动启动的服务，手动启动的 desk-link-sunshine 由 desk-link 写好配置后启动。
func (run *installation) startServices(ctx context.Context) error {
	for _, definition := range run.layout.Services() {
		if definition.StartType != layout.ServiceStartAutomatic {
			continue
		}

		run.attemptedStarts = append(run.attemptedStarts, definition.Name)

		startCtx, cancel := context.WithTimeout(ctx, startServiceTimeout)
		err := run.deps.Services.Start(startCtx, definition.Name)

		cancel()

		if err != nil {
			return fmt.Errorf("启动服务 %s 失败: %w", definition.Name, err)
		}
	}

	return nil
}

// removeBackup 安装全部成功后删除旧版本备份，删除失败只记录警告，不影响安装结果。
func (run *installation) removeBackup() {
	if !run.isBackupMade {
		return
	}

	if err := removeOwnedTree(run.backupDir); err != nil {
		run.logger.Warn("删除旧版本备份目录失败", "backupDir", run.backupDir, "error", err)
	}
}

// estimateSizeKB 把安装总字节数换算为卸载项的 KB 大小，超出 uint32 时取最大值。
func estimateSizeKB(requiredBytes int64) uint32 {
	if requiredBytes <= 0 {
		return 0
	}

	sizeKB := requiredBytes / bytesPerKilobyte
	if sizeKB > math.MaxUint32 {
		return math.MaxUint32
	}

	return uint32(sizeKB)
}

// isPathPresent 判断路径是否存在，只有"不存在"以外的错误才返回 error。
func isPathPresent(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	return false, err
}

// removeOwnedTree 删除目录树，名称不属于 DeskLink 的目录一律拒绝删除。
func removeOwnedTree(path string) error {
	if !layout.IsOwnedDir(path) {
		return fmt.Errorf("拒绝删除不属于 DeskLink 的目录 %s", path)
	}

	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("删除目录 %s 失败: %w", path, err)
	}

	return nil
}
