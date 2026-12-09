// 安装失败后按已开始步骤逆序撤销本次写入的文件、服务、规则、卸载项与快捷方式
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package setup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/progress"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// rollback 按已开始步骤的逆序执行撤销，每个有撤销动作的步骤上报 rolled-back，返回全部撤销错误。
func (run *installation) rollback(ctx context.Context, started []installStep, total int) []error {
	rollbackErrors := []error{}

	for position := len(started) - 1; position >= 0; position-- {
		step := started[position]
		if step.undo == nil {
			continue
		}

		stepErrors := step.undo(ctx)
		message := "已撤销"

		if len(stepErrors) > 0 {
			message = fmt.Sprintf("撤销时出现 %d 个错误，详见诊断日志", len(stepErrors))
		}

		for _, stepErr := range stepErrors {
			run.logger.Error("回滚步骤出错", "step", step.id, "error", stepErr)
		}

		rollbackErrors = append(rollbackErrors, stepErrors...)
		run.emit(step.id, progress.StateRolledBack, percentBefore(indexOfStep(step.id), total), message)
	}

	return rollbackErrors
}

// indexOfStep 返回步骤在安装步骤顺序中的下标，未登记的步骤返回 0。
func indexOfStep(stepID string) int {
	for index, candidate := range progress.InstallSteps() {
		if candidate == stepID {
			return index
		}
	}

	return 0
}

// undoStopServices 重新启动覆盖安装前已存在的服务，启动顺序与安装时一致。
func (run *installation) undoStopServices(ctx context.Context) []error {
	errs := []error{}

	for _, name := range run.servicesToRestart {
		if !layout.IsOwnedServiceName(name) {
			continue
		}

		startCtx, cancel := context.WithTimeout(ctx, startServiceTimeout)
		err := run.deps.Services.Start(startCtx, name)

		cancel()

		if err != nil {
			errs = append(errs, fmt.Errorf("重新启动旧服务 %s 失败: %w", name, err))
		}
	}

	return errs
}

// undoCopyFiles 覆盖安装时恢复 .backup 目录，全新安装时删除本次写入的文件与创建的安装目录。
func (run *installation) undoCopyFiles(_ context.Context) []error {
	installDir := run.layout.InstallDir()

	if run.isBackupMade {
		return run.restoreBackup(installDir)
	}

	errs := run.removeWrittenFiles(installDir)

	if run.isInstallDirCreated {
		if err := removeOwnedTree(installDir); err != nil {
			errs = append(errs, err)
		}
	}

	return errs
}

// restoreBackup 删除新写入的安装目录并把 .backup 改名回安装目录，目录删除失败时保留备份并报告位置。
func (run *installation) restoreBackup(installDir string) []error {
	if err := removeOwnedTree(installDir); err != nil {
		return []error{fmt.Errorf("无法恢复旧版本，旧文件保留在 %s: %w", run.backupDir, err)}
	}

	if err := os.Rename(run.backupDir, installDir); err != nil {
		return []error{fmt.Errorf("把 %s 恢复为安装目录失败: %w", run.backupDir, err)}
	}

	return nil
}

// removeWrittenFiles 删除本次写入的文件，再删除变空的子目录，只处理位于安装目录之下的路径。
func (run *installation) removeWrittenFiles(installDir string) []error {
	errs := []error{}

	for position := len(run.writtenFiles) - 1; position >= 0; position-- {
		path := run.writtenFiles[position]
		if !winsys.IsPathUnderDir(path, installDir) {
			continue
		}

		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("删除文件 %s 失败: %w", path, err))

			continue
		}

		removeEmptyParents(path, installDir)
	}

	return errs
}

// removeEmptyParents 从文件所在目录向上删除空目录，遇到非空目录或安装目录自身时停止。
func removeEmptyParents(path string, stopDir string) {
	current := filepath.Dir(path)

	for winsys.IsPathUnderDir(current, stopDir) {
		if err := os.Remove(current); err != nil {
			return
		}

		current = filepath.Dir(current)
	}
}

// undoCreateDataDir 删除本次创建的数据目录，数据目录已存在时只删除本次创建且为空的子目录。
func (run *installation) undoCreateDataDir(_ context.Context) []error {
	if run.isDataDirCreated {
		if err := removeOwnedTree(run.layout.DataDir()); err != nil {
			return []error{err}
		}

		return nil
	}

	for position := len(run.createdDataSubdirs) - 1; position >= 0; position-- {
		_ = os.Remove(run.createdDataSubdirs[position])
	}

	return nil
}

// undoRegisterServices 逆序删除本次创建的服务，并把已有服务的启动路径恢复为原值。
func (run *installation) undoRegisterServices(ctx context.Context) []error {
	errs := []error{}

	if run.hasAddedRuntimeActivation {
		if err := run.deps.Services.DisableRuntimeActivation(layout.ServiceCoreName); err != nil {
			errs = append(errs, fmt.Errorf("撤销后台激活触发器失败: %w", err))
		}
	}

	for position := len(run.serviceChanges) - 1; position >= 0; position-- {
		change := run.serviceChanges[position]
		if !layout.IsOwnedServiceName(change.name) {
			continue
		}

		if change.isCreated {
			errs = append(errs, run.deleteCreatedService(ctx, change.name)...)

			continue
		}

		if err := run.deps.Services.UpdateConfig(change.previousSpec); err != nil {
			errs = append(errs, fmt.Errorf("恢复服务 %s 配置失败: %w", change.name, err))
		}
	}

	return errs
}

// deleteCreatedService 先停止再删除本次创建的服务。
func (run *installation) deleteCreatedService(ctx context.Context, name string) []error {
	errs := []error{}

	stopCtx, cancelStop := context.WithTimeout(ctx, stopServiceTimeout)
	if err := run.deps.Services.Stop(stopCtx, name); err != nil {
		errs = append(errs, fmt.Errorf("停止服务 %s 失败: %w", name, err))
	}

	cancelStop()

	deleteCtx, cancelDelete := context.WithTimeout(ctx, deleteServiceTimeout)
	if err := run.deps.Services.Delete(deleteCtx, name); err != nil {
		errs = append(errs, fmt.Errorf("删除服务 %s 失败: %w", name, err))
	}

	cancelDelete()

	return errs
}

// undoAddFirewallRules 删除本次新增的防火墙规则，添加前已存在的规则保持不动。
func (run *installation) undoAddFirewallRules(_ context.Context) []error {
	errs := []error{}

	for position := len(run.addedRuleNames) - 1; position >= 0; position-- {
		name := run.addedRuleNames[position]
		if !layout.IsOwnedFirewallRuleName(name) {
			continue
		}

		if err := run.deps.Firewall.Delete(name); err != nil {
			errs = append(errs, fmt.Errorf("删除防火墙规则 %s 失败: %w", name, err))
		}
	}

	return errs
}

// undoWriteUninstallEntry 恢复旧卸载项，没有旧卸载项时删除本次写入的卸载项。
func (run *installation) undoWriteUninstallEntry(_ context.Context) []error {
	if !run.isEntryWritten {
		return nil
	}

	if run.hasPreviousEntry {
		if err := run.deps.Registry.WriteUninstallEntry(run.previousEntry); err != nil {
			return []error{fmt.Errorf("恢复旧卸载项失败: %w", err)}
		}

		return nil
	}

	if err := run.deps.Registry.DeleteUninstallEntry(layout.UninstallKeyName); err != nil {
		return []error{fmt.Errorf("删除卸载项失败: %w", err)}
	}

	return nil
}

// undoCreateShortcuts 全新安装时删除本次创建的快捷方式，覆盖安装时保留它们并恢复被删除的桌面快捷方式。
func (run *installation) undoCreateShortcuts(_ context.Context) []error {
	errs := []error{}

	if run.hasRemovedDesktopLink {
		if err := run.deps.Shortcuts.Create(run.removedDesktopShortcut); err != nil {
			errs = append(errs, fmt.Errorf("恢复桌面快捷方式失败: %w", err))
		}
	}

	if run.isUpgrade {
		return errs
	}

	for position := len(run.createdShortcutPaths) - 1; position >= 0; position-- {
		path := run.createdShortcutPaths[position]

		if err := run.deps.Shortcuts.Delete(path); err != nil {
			errs = append(errs, fmt.Errorf("删除快捷方式 %s 失败: %w", path, err))
		}
	}

	return errs
}

// undoStartServices 逆序停止本次尝试启动的服务。
func (run *installation) undoStartServices(ctx context.Context) []error {
	errs := []error{}

	for position := len(run.attemptedStarts) - 1; position >= 0; position-- {
		name := run.attemptedStarts[position]
		if !layout.IsOwnedServiceName(name) {
			continue
		}

		stopCtx, cancel := context.WithTimeout(ctx, stopServiceTimeout)
		err := run.deps.Services.Stop(stopCtx, name)

		cancel()

		if err != nil {
			errs = append(errs, fmt.Errorf("停止服务 %s 失败: %w", name, err))
		}
	}

	return errs
}
