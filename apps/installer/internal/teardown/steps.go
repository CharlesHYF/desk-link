// 卸载引擎的各个步骤实现与占用文件的重启删除处理
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package teardown

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/progress"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// 残留的手动处理方法与原因。
const (
	rebootDeleteAction   = "重启电脑后自动删除"
	selfRunningReason    = "卸载程序自身正在运行"
	virtualDisplayReason = "1.0 安装器不安装虚拟显示驱动，没有需要卸载的内容"
)

// 各用户 AppData 下 DeskLink 目录在残留与保留提示里的写法，Roaming 存界面设置，Local 存桌面端日志。
const (
	userAppDataDirsDisplay = `%APPDATA%\` + layout.DefaultInstallDirName + ` 与 %LOCALAPPDATA%\` + layout.DefaultInstallDirName
	userAppDataDirsItem    = "各用户的 " + userAppDataDirsDisplay
)

// 各用户 WebView2 用户数据目录在残留提示里的写法。
const (
	webViewCacheItem   = `各用户的界面缓存 %APPDATA%\desklink*.exe`
	webViewCacheAction = `手动删除每个用户 %APPDATA% 下以 DeskLink 开头、以 .exe 结尾的目录`
)

// desktopRunValueName 是桌面应用写入用户 Run 键的登录项值名，与 apps/desktop/internal/presence 的登录项保持一致。
const desktopRunValueName = "DeskLink"

// buildSteps 按 progress.UninstallSteps 的顺序组装步骤，每个步骤带取消时的残留说明。
func (runner *engine) buildSteps() []stepDefinition {
	installLayout := runner.options.Layout

	return []stepDefinition{
		{
			id:  progress.StepStopProcesses,
			run: runner.runStopProcesses,
			cancelled: func() *Leftover {
				return &Leftover{
					Item:         "DeskLink 与 Moonlight 进程",
					Reason:       cancelledReason,
					ManualAction: "在任务管理器中结束安装目录下的 DeskLink 与 Moonlight 进程",
				}
			},
		},
		{
			id: progress.StepRemoveServiceSunshine,
			run: func(ctx context.Context) stepOutcome {
				return runner.runRemoveService(ctx, layout.ServiceSunshineName)
			},
			cancelled: func() *Leftover {
				return buildCancelledServiceLeftover(layout.ServiceSunshineName)
			},
		},
		{
			id: progress.StepRemoveServiceCore,
			run: func(ctx context.Context) stepOutcome {
				return runner.runRemoveService(ctx, layout.ServiceCoreName)
			},
			cancelled: func() *Leftover {
				return buildCancelledServiceLeftover(layout.ServiceCoreName)
			},
		},
		{
			id:  progress.StepRemoveFirewallRules,
			run: runner.runRemoveFirewallRules,
			cancelled: func() *Leftover {
				return &Leftover{
					Item:         "防火墙规则 " + layout.FirewallRulePrefix + "*",
					Reason:       cancelledReason,
					ManualAction: "在 Windows 防火墙高级设置中删除名称以 DeskLink 开头的入站规则",
				}
			},
		},
		{
			id:  progress.StepRemoveVirtualDisplay,
			run: runner.runRemoveVirtualDisplay,
		},
		{
			id:  progress.StepRemoveProgramFiles,
			run: runner.runRemoveProgramFiles,
			cancelled: func() *Leftover {
				return &Leftover{
					Item:         "程序目录 " + installLayout.InstallDir(),
					Reason:       cancelledReason,
					ManualAction: "关闭 DeskLink 后手动删除目录 " + installLayout.InstallDir(),
				}
			},
		},
		{
			id:  progress.StepRemoveShortcuts,
			run: runner.runRemoveShortcuts,
			cancelled: func() *Leftover {
				return &Leftover{
					Item:         "快捷方式",
					Reason:       cancelledReason,
					ManualAction: "手动删除开始菜单目录 " + installLayout.StartMenuDir() + " 与桌面快捷方式 " + installLayout.DesktopShortcut(),
				}
			},
		},
		{
			id:  progress.StepRemoveUninstallEntry,
			run: runner.runRemoveUninstallEntry,
			cancelled: func() *Leftover {
				return &Leftover{
					Item:         "卸载项 " + layout.UninstallKeyName,
					Reason:       cancelledReason,
					ManualAction: buildUninstallEntryAction() + "；" + buildRunValueAction(),
				}
			},
		},
		{
			id:  progress.StepRemoveWebViewCache,
			run: runner.runRemoveWebViewCache,
			cancelled: func() *Leftover {
				return &Leftover{
					Item:         webViewCacheItem,
					Reason:       cancelledReason,
					ManualAction: webViewCacheAction,
				}
			},
		},
		{
			id:  progress.StepRemoveData,
			run: runner.runRemoveData,
			cancelled: func() *Leftover {
				if runner.options.KeepData {
					return nil
				}

				return &Leftover{
					Item:         "数据目录 " + installLayout.DataDir(),
					Reason:       cancelledReason,
					ManualAction: "手动删除目录 " + installLayout.DataDir() + " 与每个用户的 " + userAppDataDirsDisplay,
				}
			},
		},
	}
}

// buildCancelledServiceLeftover 组装取消时尚未删除的服务残留。
func buildCancelledServiceLeftover(serviceName string) *Leftover {
	return &Leftover{
		Item:         "服务 " + serviceName,
		Reason:       cancelledReason,
		ManualAction: "以管理员身份运行 sc delete " + serviceName,
	}
}

// buildUninstallEntryAction 返回手动删除卸载项的操作说明。
func buildUninstallEntryAction() string {
	return `在注册表编辑器中删除 HKEY_LOCAL_MACHINE\` + winsys.UninstallRegistryPath + `\` + layout.UninstallKeyName
}

// buildRunValueAction 返回手动删除桌面应用登录项的操作说明。
func buildRunValueAction() string {
	return `在注册表编辑器中删除每个用户 HKEY_CURRENT_USER\` + winsys.UserRunRegistryPath + `\` + desktopRunValueName + ` 值`
}

// buildOutcome 按残留数量得出步骤结果，没有残留为 done，有残留为 failed。
func buildOutcome(leftovers []Leftover) stepOutcome {
	if len(leftovers) == 0 {
		return stepOutcome{state: progress.StateDone}
	}

	return stepOutcome{
		state:     progress.StateFailed,
		message:   fmt.Sprintf("有 %d 项没有清理干净，详见残留报告", len(leftovers)),
		leftovers: leftovers,
	}
}

// runStopProcesses 结束安装目录下的 DeskLink 界面与 Moonlight 进程。
func (runner *engine) runStopProcesses(ctx context.Context) stepOutcome {
	installDir := runner.options.Layout.InstallDir()

	terminated, err := runner.deps.Processes.TerminateUnderDir(ctx, installDir)
	if err != nil {
		runner.logger.Error("结束进程失败", "dir", installDir, "error", err)

		return buildOutcome([]Leftover{{
			Item:         "安装目录下的进程",
			Reason:       err.Error(),
			ManualAction: "在任务管理器中结束安装目录下的 DeskLink 与 Moonlight 进程，然后重新卸载",
		}})
	}

	for _, process := range terminated {
		runner.logger.Info("已结束进程", "pid", process.PID, "image", process.ImagePath)
	}

	return stepOutcome{state: progress.StateDone, message: fmt.Sprintf("结束 %d 个进程", len(terminated))}
}

// runRemoveService 先停止再删除服务，服务名必须是 DeskLink 自己的服务。
func (runner *engine) runRemoveService(ctx context.Context, serviceName string) stepOutcome {
	item := "服务 " + serviceName

	if !layout.IsOwnedServiceName(serviceName) {
		runner.logger.Error("拒绝删除不属于 DeskLink 的服务", "service", serviceName)

		return buildOutcome([]Leftover{{
			Item:         item,
			Reason:       "服务名不属于 DeskLink，为安全起见没有删除",
			ManualAction: "确认服务名后以管理员身份运行 sc delete " + serviceName,
		}})
	}

	stopErr := runner.deps.Services.Stop(ctx, serviceName)
	if stopErr != nil {
		runner.logger.Warn("停止服务失败，继续尝试删除", "service", serviceName, "error", stopErr)
	}

	deleteErr := runner.deps.Services.Delete(ctx, serviceName)
	if deleteErr != nil {
		runner.logger.Error("删除服务失败", "service", serviceName, "error", deleteErr)

		reason := deleteErr.Error()
		if stopErr != nil {
			reason = fmt.Sprintf("停止失败: %s；删除失败: %s", stopErr, deleteErr)
		}

		return buildOutcome([]Leftover{{
			Item:         item,
			Reason:       reason,
			ManualAction: "以管理员身份运行 sc delete " + serviceName,
		}})
	}

	runner.logger.Info("已删除服务", "service", serviceName)

	return stepOutcome{state: progress.StateDone}
}

// runRemoveFirewallRules 删除名称以 DeskLink 开头的防火墙规则，删除前再核验规则名属于 DeskLink。
func (runner *engine) runRemoveFirewallRules(ctx context.Context) stepOutcome {
	names, err := runner.deps.Firewall.ListNames(layout.FirewallRulePrefix)
	if err != nil {
		runner.logger.Error("列出防火墙规则失败", "error", err)

		return buildOutcome([]Leftover{{
			Item:         "防火墙规则 " + layout.FirewallRulePrefix + "*",
			Reason:       err.Error(),
			ManualAction: "在 Windows 防火墙高级设置中删除名称以 DeskLink 开头的入站规则",
		}})
	}

	var leftovers []Leftover

	for _, name := range names {
		if ctx.Err() != nil {
			leftovers = append(leftovers, Leftover{
				Item:         "防火墙规则 " + name,
				Reason:       cancelledReason,
				ManualAction: "在 Windows 防火墙高级设置中删除规则 " + name,
			})

			continue
		}

		if !layout.IsOwnedFirewallRuleName(name) {
			runner.logger.Warn("跳过不属于 DeskLink 的防火墙规则", "rule", name)

			continue
		}

		deleteErr := runner.deps.Firewall.Delete(name)
		if deleteErr != nil {
			runner.logger.Error("删除防火墙规则失败", "rule", name, "error", deleteErr)

			leftovers = append(leftovers, Leftover{
				Item:         "防火墙规则 " + name,
				Reason:       deleteErr.Error(),
				ManualAction: "在 Windows 防火墙高级设置中删除规则 " + name,
			})

			continue
		}

		runner.logger.Info("已删除防火墙规则", "rule", name)
	}

	return buildOutcome(leftovers)
}

// runRemoveVirtualDisplay 保留虚拟显示驱动的步骤位置，1.0 没有安装驱动所以直接跳过。
func (runner *engine) runRemoveVirtualDisplay(context.Context) stepOutcome {
	return stepOutcome{state: progress.StateSkipped, message: virtualDisplayReason}
}

// runRemoveProgramFiles 删除安装目录，遇到占用时登记重启后删除。
func (runner *engine) runRemoveProgramFiles(ctx context.Context) stepOutcome {
	installDir := runner.options.Layout.InstallDir()

	if !layout.IsOwnedDir(installDir) {
		return buildOutcome([]Leftover{{
			Item:         "程序目录 " + installDir,
			Reason:       "目录名不属于 DeskLink，为安全起见没有删除",
			ManualAction: "确认目录内容后手动删除 " + installDir,
		}})
	}

	return buildOutcome(runner.removeTree(ctx, installDir))
}

// runRemoveShortcuts 删除开始菜单快捷方式与目录、公共桌面快捷方式。
func (runner *engine) runRemoveShortcuts(ctx context.Context) stepOutcome {
	installLayout := runner.options.Layout
	shortcutPaths := []string{
		installLayout.StartMenuShortcut(),
		installLayout.UninstallShortcut(),
		installLayout.DesktopShortcut(),
	}

	var leftovers []Leftover

	for _, shortcutPath := range shortcutPaths {
		deleteErr := runner.deps.Shortcuts.Delete(shortcutPath)
		if deleteErr != nil {
			runner.logger.Error("删除快捷方式失败", "path", shortcutPath, "error", deleteErr)

			leftovers = append(leftovers, Leftover{
				Item:         "快捷方式 " + shortcutPath,
				Reason:       deleteErr.Error(),
				ManualAction: "手动删除文件 " + shortcutPath,
			})
		}
	}

	startMenuDir := installLayout.StartMenuDir()
	if !layout.IsOwnedDir(startMenuDir) {
		leftovers = append(leftovers, Leftover{
			Item:         "开始菜单目录 " + startMenuDir,
			Reason:       "目录名不属于 DeskLink，为安全起见没有删除",
			ManualAction: "确认目录内容后手动删除 " + startMenuDir,
		})

		return buildOutcome(leftovers)
	}

	leftovers = append(leftovers, runner.removeTree(ctx, startMenuDir)...)

	return buildOutcome(leftovers)
}

// runRemoveUninstallEntry 删除"应用和功能"里的 DeskLink 卸载项与各用户的桌面应用登录项，两项互不影响，各自失败各记残留。
func (runner *engine) runRemoveUninstallEntry(context.Context) stepOutcome {
	var leftovers []Leftover

	err := runner.deps.Registry.DeleteUninstallEntry(layout.UninstallKeyName)
	if err != nil {
		runner.logger.Error("删除卸载项失败", "key", layout.UninstallKeyName, "error", err)

		leftovers = append(leftovers, Leftover{
			Item:         "卸载项 " + layout.UninstallKeyName,
			Reason:       err.Error(),
			ManualAction: buildUninstallEntryAction(),
		})
	}

	err = runner.deps.Registry.DeleteUserRunValue(desktopRunValueName)
	if err != nil {
		runner.logger.Error("删除桌面应用登录项失败", "value", desktopRunValueName, "error", err)

		leftovers = append(leftovers, Leftover{
			Item:         "登录项 " + desktopRunValueName,
			Reason:       err.Error(),
			ManualAction: buildRunValueAction(),
		})
	}

	return buildOutcome(leftovers)
}

// runRemoveWebViewCache 删除各用户的 WebView2 用户数据目录，它只存界面缓存，不受保留数据选项影响。
func (runner *engine) runRemoveWebViewCache(ctx context.Context) stepOutcome {
	webViewDirs, err := runner.deps.Info.UserWebViewDataDirs()
	if err != nil {
		runner.logger.Error("列出界面缓存目录失败", "error", err)

		return buildOutcome([]Leftover{{
			Item:         webViewCacheItem,
			Reason:       err.Error(),
			ManualAction: webViewCacheAction,
		}})
	}

	leftovers := []Leftover{}

	for _, webViewDir := range webViewDirs {
		if !layout.IsOwnedDir(webViewDir) {
			runner.logger.Warn("跳过不属于 DeskLink 的界面缓存目录", "dir", webViewDir)

			continue
		}

		leftovers = append(leftovers, runner.removeTree(ctx, webViewDir)...)
	}

	return buildOutcome(leftovers)
}

// runRemoveData 按用户选择删除或保留数据目录与各用户的 Roaming 和 Local 两个 DeskLink 目录。
func (runner *engine) runRemoveData(ctx context.Context) stepOutcome {
	dataDirs, listLeftovers := runner.listDataDirs()

	if runner.options.KeepData {
		runner.report.KeptDataDirs = append(runner.report.KeptDataDirs, dataDirs...)
		runner.logger.Info("按用户选择保留数据", "dirs", strings.Join(dataDirs, ";"))

		keepMessage := "已按选择保留数据"
		if len(listLeftovers) > 0 {
			keepMessage = "已按选择保留数据，无法列出" + userAppDataDirsItem + "，这些目录同样保留"
		}

		return stepOutcome{state: progress.StateSkipped, message: keepMessage}
	}

	leftovers := listLeftovers

	for _, dataDir := range dataDirs {
		if !layout.IsOwnedDir(dataDir) {
			runner.logger.Warn("跳过不属于 DeskLink 的数据目录", "dir", dataDir)

			leftovers = append(leftovers, Leftover{
				Item:         "数据目录 " + dataDir,
				Reason:       "目录名不属于 DeskLink，为安全起见没有删除",
				ManualAction: "确认目录内容后手动删除 " + dataDir,
			})

			continue
		}

		leftovers = append(leftovers, runner.removeTree(ctx, dataDir)...)
	}

	return buildOutcome(leftovers)
}

// listDataDirs 返回数据目录与各用户 AppData 下的 Roaming 和 Local 两个 DeskLink 目录，用户目录列出失败时返回残留。
func (runner *engine) listDataDirs() ([]string, []Leftover) {
	dataDirs := []string{runner.options.Layout.DataDir()}

	userDirs, err := runner.deps.Info.UserAppDataDirs()
	if err != nil {
		runner.logger.Error("列出用户 AppData 目录失败", "error", err)

		return dataDirs, []Leftover{{
			Item:         userAppDataDirsItem,
			Reason:       err.Error(),
			ManualAction: "手动删除每个用户的 " + userAppDataDirsDisplay + " 目录",
		}}
	}

	for _, userDir := range userDirs {
		if isSamePath(userDir, dataDirs[0]) {
			continue
		}

		dataDirs = append(dataDirs, userDir)
	}

	return dataDirs, nil
}

// removeTree 删除目录，整体删除失败时逐个文件删除，删不掉的登记重启后删除。
func (runner *engine) removeTree(ctx context.Context, root string) []Leftover {
	if !runner.isSelfExeUnder(root) {
		err := runner.options.RemoveAll(root)
		if err == nil {
			runner.logger.Info("已删除目录", "dir", root)

			return nil
		}

		runner.logger.Warn("整体删除目录失败，改为逐个文件删除", "dir", root, "error", err)
	}

	files, dirs := listTreeEntries(root)
	blockedDirs := map[string]bool{}

	var leftovers []Leftover

	for _, filePath := range files {
		if ctx.Err() != nil {
			runner.logger.Warn("卸载已取消，停止删除目录", "dir", root)

			return append(leftovers, Leftover{
				Item:         "目录 " + root,
				Reason:       cancelledReason,
				ManualAction: "手动删除目录 " + root,
			})
		}

		removeErr := runner.removeEntry(filePath)
		if removeErr == nil {
			continue
		}

		markAncestorsBlocked(blockedDirs, filePath, root)
		leftovers = append(leftovers, runner.scheduleReboot(filePath, removeErr))
	}

	for index := len(dirs) - 1; index >= 0; index-- {
		dirPath := dirs[index]

		if blockedDirs[dirPath] {
			leftovers = append(leftovers, runner.scheduleBlockedDir(dirPath)...)

			continue
		}

		removeErr := runner.options.RemoveAll(dirPath)
		if removeErr == nil {
			continue
		}

		markAncestorsBlocked(blockedDirs, dirPath, root)
		leftovers = append(leftovers, runner.scheduleReboot(dirPath, removeErr))
	}

	return leftovers
}

// removeEntry 删除单个文件，卸载程序自身不直接删除。
func (runner *engine) removeEntry(path string) error {
	if isSamePath(path, runner.options.SelfExePath) {
		return errors.New(selfRunningReason)
	}

	return runner.options.RemoveAll(path)
}

// scheduleReboot 登记路径在重启后删除，登记成功设置 RebootRequired，失败时说明需要手动删除。
func (runner *engine) scheduleReboot(path string, removeErr error) Leftover {
	item := "文件 " + path

	scheduleErr := runner.deps.Files.ScheduleDeleteOnReboot(path)
	if scheduleErr != nil {
		runner.logger.Error("登记重启后删除失败", "path", path, "error", scheduleErr)

		return Leftover{
			Item:         item,
			Reason:       fmt.Sprintf("删除失败: %s；登记重启后删除也失败: %s", removeErr, scheduleErr),
			ManualAction: "关闭占用它的程序后手动删除 " + path,
		}
	}

	runner.logger.Warn("文件被占用，已登记重启后删除", "path", path, "error", removeErr)
	runner.report.RebootRequired = true

	return Leftover{
		Item:         item,
		Reason:       removeErr.Error(),
		ManualAction: rebootDeleteAction,
	}
}

// scheduleBlockedDir 登记含有占用文件的目录在重启后删除，成功时不再单独列为残留。
func (runner *engine) scheduleBlockedDir(dirPath string) []Leftover {
	scheduleErr := runner.deps.Files.ScheduleDeleteOnReboot(dirPath)
	if scheduleErr != nil {
		runner.logger.Error("登记目录重启后删除失败", "dir", dirPath, "error", scheduleErr)

		return []Leftover{{
			Item:         "目录 " + dirPath,
			Reason:       fmt.Sprintf("目录内有被占用的文件，登记重启后删除失败: %s", scheduleErr),
			ManualAction: "重启电脑并删除目录内的残留文件后手动删除 " + dirPath,
		}}
	}

	runner.report.RebootRequired = true

	return nil
}

// isSelfExeUnder 判断卸载程序自身是否位于目录之内。
func (runner *engine) isSelfExeUnder(root string) bool {
	selfExePath := runner.options.SelfExePath
	if selfExePath == "" {
		return false
	}

	return winsys.IsPathUnderDir(selfExePath, root)
}

// listTreeEntries 返回目录树内的文件与目录，目录按先父后子排列，根路径无法读取时按文件处理。
func listTreeEntries(root string) ([]string, []string) {
	var files []string
	var dirs []string

	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if entry == nil {
				files = append(files, path)
			}

			return nil
		}

		if entry.IsDir() {
			dirs = append(dirs, path)

			return nil
		}

		files = append(files, path)

		return nil
	})

	return files, dirs
}

// markAncestorsBlocked 把路径到根目录之间的各级目录标记为含占用文件，不再直接删除。
func markAncestorsBlocked(blockedDirs map[string]bool, path string, root string) {
	current := filepath.Dir(path)

	for {
		blockedDirs[current] = true

		if isSamePath(current, root) {
			return
		}

		parent := filepath.Dir(current)
		if parent == current {
			return
		}

		current = parent
	}
}

// isSamePath 按 Windows 规则判断两个路径是否相同，不区分大小写并同时接受正反斜杠。
func isSamePath(left string, right string) bool {
	if left == "" || right == "" {
		return false
	}

	normalizedLeft := strings.TrimRight(strings.ReplaceAll(left, "/", `\`), `\`)
	normalizedRight := strings.TrimRight(strings.ReplaceAll(right, "/", `\`), `\`)

	return strings.EqualFold(normalizedLeft, normalizedRight)
}
