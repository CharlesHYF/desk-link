// 卸载清理的各个步骤，每个步骤对应 PRD 3.1 macOS 卸载第 5 条的一环
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package cleanup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/CharlesHYF/desk-link/packages/core/macdeploy"
)

const (
	// appProcessPattern 只匹配 DeskLink.app 包内的进程，不影响用户自己的 Moonlight。
	appProcessPattern = `DeskLink\.app/Contents/`

	// pkillNoMatchExitCode 是 pkill 没有匹配进程时的退出码。
	pkillNoMatchExitCode = 1

	// packetFilterAnchor 是 DeskLink 的 pf anchor 名称。
	packetFilterAnchor = "com.desklink"

	// permissionServiceScreenCapture 是 tccutil 的屏幕录制服务名。
	permissionServiceScreenCapture = "ScreenCapture"

	// permissionServiceAccessibility 是 tccutil 的辅助功能服务名。
	permissionServiceAccessibility = "Accessibility"
)

// stopApps 结束 DeskLink.app 包内的界面与 Moonlight 进程，没有匹配进程视为成功。
func (current *cleaner) stopApps(ctx context.Context) {
	_, err := current.runner.Run(ctx, "pkill", "-f", appProcessPattern)
	if err == nil || isExitCode(err, pkillNoMatchExitCode) {
		return
	}

	current.recordFailure(ctx, stepStopApps, fmt.Errorf("结束进程失败: %w", err))
}

// removeSunshineService 核验两种部署方式的自有 Sunshine 均已退出后删除 plist。
func (current *cleaner) removeSunshineService(ctx context.Context) {
	layout := current.options.Layout
	if err := current.stopSunshineProcesses(ctx); err != nil {
		current.recordFailure(ctx, stepRemoveSunshine, err)

		return
	}

	current.removeOwnedPaths(ctx, stepRemoveSunshine, []string{layout.SunshinePlist(), layout.SunshineAgentPlist()})
}

func (current *cleaner) stopSunshineProcesses(ctx context.Context) error {
	layout := current.options.Layout
	record, err := macdeploy.ReadSunshineInstallRecord(layout)
	if err != nil {
		return err
	}

	layout, hasPrevious, err := macdeploy.ResolveSunshineStopLayout(ctx, current.runner, layout, record)
	if err != nil {
		return err
	}

	if err := macdeploy.StopLegacySunshineJob(ctx, current.runner); err != nil {
		return err
	}

	if !hasPrevious {
		return nil
	}

	if record.SunshineUser != nil {
		control := macdeploy.NewSunshineSessionControl(layout, *record.SunshineUser, current.runner)
		if err := control.Stop(ctx); err != nil {
			return err
		}
	}

	return current.options.stopLegacySunshineProcesses(ctx, layout)
}

// removeDataAndLogs 删除系统级数据目录与日志目录，日志目录删除后日志改写系统统一日志。
func (current *cleaner) removeDataAndLogs(ctx context.Context) {
	layout := current.options.Layout

	current.removeOwnedPaths(ctx, stepRemoveData, []string{layout.DataDir()})

	err := current.removeOwnedPath(layout.LogDir())
	if err != nil {
		current.recordFailure(ctx, stepRemoveData, err)

		return
	}

	current.isLogDirRemoved = true
}

// removePrivacyHelper 卸载防窥辅助程序的 LaunchDaemon 并删除其 plist 与程序，不存在视为成功。
func (current *cleaner) removePrivacyHelper(ctx context.Context) {
	root := current.options.Layout.Root()
	plistPath := filepath.Join(root, "Library", "LaunchDaemons", macdeploy.PrivacyLabel+".plist")
	binaryPath := filepath.Join(root, "Library", "PrivilegedHelperTools", macdeploy.PrivacyLabel)

	current.bootoutService(ctx, stepRemovePrivacy, macdeploy.PrivacyLabel)
	current.removeOwnedPaths(ctx, stepRemovePrivacy, []string{plistPath, binaryPath})
}

// removePacketFilterAnchor 在 anchor 文件存在时清空 pf 规则并删除文件，pfctl 失败仍删除文件。
func (current *cleaner) removePacketFilterAnchor(ctx context.Context) {
	anchorPath := filepath.Join(current.options.Layout.Root(), "etc", "pf.anchors", packetFilterAnchor)

	_, err := os.Stat(anchorPath)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}

	if err != nil {
		current.recordFailure(ctx, stepRemovePacketFilter, fmt.Errorf("检查 %s 失败: %w", anchorPath, err))

		return
	}

	_, err = current.runner.Run(ctx, "pfctl", "-a", packetFilterAnchor, "-F", "all")
	if err != nil {
		current.recordFailure(ctx, stepRemovePacketFilter, fmt.Errorf("清空 pf 规则失败: %w", err))
	}

	current.removeOwnedPaths(ctx, stepRemovePacketFilter, []string{anchorPath})
}

// resetPermissions 清除屏幕录制与辅助功能的授权记录，失败只记日志，不计入失败步骤。
func (current *cleaner) resetPermissions(ctx context.Context) {
	services := []string{permissionServiceScreenCapture, permissionServiceAccessibility}

	for _, service := range services {
		_, err := current.runner.Run(ctx, "tccutil", "reset", service, macdeploy.AppBundleID)
		if err != nil {
			current.logWarning(ctx, fmt.Sprintf("清除 %s 授权记录失败，不影响其余步骤: %s", service, err.Error()))
		}
	}
}

// removeSelf 删除自身的 plist 与程序，最后卸载自身服务；卸载会终止本进程，所以放在最后。
func (current *cleaner) removeSelf(ctx context.Context) {
	layout := current.options.Layout

	current.removeOwnedPaths(ctx, stepRemoveSelf, []string{layout.CorePlist(), layout.HelperBinary()})
	current.bootoutService(ctx, stepRemoveSelf, macdeploy.CoreLabel)
}

// bootoutService 卸载 system 域的 LaunchDaemon，服务未加载视为成功。
func (current *cleaner) bootoutService(ctx context.Context, step string, label string) {
	_, err := current.runner.Run(ctx, "launchctl", "bootout", "system/"+label)
	if err == nil || macdeploy.IsServiceNotLoaded(err) {
		return
	}

	current.recordFailure(ctx, step, fmt.Errorf("卸载服务 %s 失败: %w", label, err))
}

// removeOwnedPaths 逐个删除路径，失败的路径各记录一条失败并继续。
func (current *cleaner) removeOwnedPaths(ctx context.Context, step string, paths []string) {
	for _, path := range paths {
		err := current.removeOwnedPath(path)
		if err != nil {
			current.recordFailure(ctx, step, err)
		}
	}
}

// removeOwnedPath 校验路径属于 DeskLink 后删除，路径不存在视为成功，校验不通过则不删除。
func (current *cleaner) removeOwnedPath(path string) error {
	err := macdeploy.ValidateOwnedPath(path)
	if err != nil {
		return fmt.Errorf("跳过删除 %s: %w", path, err)
	}

	err = os.RemoveAll(path)
	if err != nil {
		return fmt.Errorf("删除 %s 失败: %w", path, err)
	}

	return nil
}

// isExitCode 判断错误是否为指定退出码的命令退出错误。
func isExitCode(err error, exitCode int) bool {
	var exitError *macdeploy.ExitError

	return errors.As(err, &exitError) && exitError.ExitCode == exitCode
}
