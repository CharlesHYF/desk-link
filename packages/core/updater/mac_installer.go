// macOS 更新安装：挂载 DMG，管理员授权后替换应用包并重新打开
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	// macBundleName 是 DMG 内与已安装位置的应用包名称。
	macBundleName = "DeskLink.app"

	// osascriptCancelCode 是 osascript 在用户取消授权时输出的错误码。
	osascriptCancelCode = "-128"

	// relaunchDelaySeconds 是重新打开应用前的等待秒数，等当前进程退出。
	relaunchDelaySeconds = 1

	// MaintenanceRelaunchArgument 让更新后自动打开桌面时保留后台运行意图。
	MaintenanceRelaunchArgument = "--maintenance-relaunch"
)

var (
	// ErrBundleNotInstalled 表示当前应用包不在"应用程序"等已安装位置，不能替换。
	ErrBundleNotInstalled = errors.New("请先把 DeskLink 拖进'应用程序'再更新")

	// ErrInstallCanceled 表示用户取消了管理员授权，更新没有安装。
	ErrInstallCanceled = errors.New("已取消管理员授权，更新未安装")
)

// MacInstaller 替换 BundlePath 处的应用包，HelperPath 是已部署的 desk-link 服务程序。
// Relaunch 为空时使用 StartDetachedRelaunch。
type MacInstaller struct {
	Runner     CommandRunner
	BundlePath string
	HelperPath string
	MountRoot  string
	Relaunch   func(bundlePath string) error
}

// Install 挂载 DMG、替换应用包、卸载 DMG，成功后启动延迟重开。
func (installer *MacInstaller) Install(ctx context.Context, packagePath string, _ Release) error {
	if err := checkBundleInstalled(installer.BundlePath); err != nil {
		return err
	}

	mountDir, err := os.MkdirTemp(installer.MountRoot, "desklink-update-mount-")
	if err != nil {
		return fmt.Errorf("创建挂载目录失败: %w", err)
	}
	defer func() { _ = os.Remove(mountDir) }()

	if _, err := installer.Runner.Run(ctx, "hdiutil", "attach", "-nobrowse", "-readonly", "-mountpoint", mountDir, packagePath); err != nil {
		return fmt.Errorf("挂载更新磁盘映像失败: %w", err)
	}
	defer installer.detach(mountDir)

	sourceBundle := filepath.Join(mountDir, macBundleName)
	if _, err := os.Stat(sourceBundle); err != nil {
		return fmt.Errorf("更新磁盘映像中没有 %s: %w", macBundleName, err)
	}

	script := buildReplaceScript(installer.HelperPath, installer.BundlePath, sourceBundle)

	if output, err := installer.Runner.Run(ctx, "osascript", "-e", script); err != nil {
		if strings.Contains(err.Error(), osascriptCancelCode) || strings.Contains(string(output), osascriptCancelCode) {
			return ErrInstallCanceled
		}

		return fmt.Errorf("管理员授权替换应用失败: %w", err)
	}

	relaunch := installer.Relaunch
	if relaunch == nil {
		relaunch = StartDetachedRelaunch
	}

	if err := relaunch(installer.BundlePath); err != nil {
		return fmt.Errorf("应用已替换，重新打开失败，请手动打开 DeskLink: %w", err)
	}

	return nil
}

// detach 卸载 DMG，失败时强制卸载一次，两次都失败只留下挂载点不影响更新结果。
func (installer *MacInstaller) detach(mountDir string) {
	if _, err := installer.Runner.Run(context.Background(), "hdiutil", "detach", mountDir); err != nil {
		_, _ = installer.Runner.Run(context.Background(), "hdiutil", "detach", "-force", mountDir)
	}
}

// checkBundleInstalled 拒绝磁盘映像与随机化路径中的应用包。
func checkBundleInstalled(bundlePath string) error {
	if bundlePath == "" || strings.HasPrefix(bundlePath, "/Volumes/") || strings.Contains(bundlePath, "/AppTranslocation/") {
		return ErrBundleNotInstalled
	}

	return nil
}

// buildReplaceScript 组装以管理员权限替换应用包的 AppleScript，暂停与恢复监视包住整个替换过程。
func buildReplaceScript(helperPath string, bundlePath string, sourceBundle string) string {
	lines := []string{
		"set -e",
		"HELPER=" + quoteShell(helperPath),
		"BUNDLE=" + quoteShell(bundlePath),
		"SOURCE=" + quoteShell(sourceBundle),
		`STAGING="$BUNDLE.update-new"`,
		`BACKUP="$BUNDLE.update-old"`,
		`"$HELPER" pause-watch`,
		`trap '"$HELPER" resume-watch || true' EXIT`,
		`rm -rf "$STAGING" "$BACKUP"`,
		`OWNER=$(stat -f '%u:%g' "$BUNDLE")`,
		`ditto "$SOURCE" "$STAGING"`,
		`chown -R "$OWNER" "$STAGING"`,
		`mv "$BUNDLE" "$BACKUP"`,
		`if ! mv "$STAGING" "$BUNDLE"; then`,
		`  mv "$BACKUP" "$BUNDLE"`,
		`  exit 1`,
		`fi`,
		`rm -rf "$BACKUP"`,
	}

	return `do shell script "` + escapeAppleScriptString(strings.Join(lines, "\n")) + `" with administrator privileges`
}

// quoteShell 用单引号包住文本，内部的单引号转义，使路径中的空格与特殊字符不被 shell 解释。
func quoteShell(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// escapeAppleScriptString 按 AppleScript 字符串规则转义反斜杠、双引号与控制字符。
func escapeAppleScriptString(value string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		"\n", `\n`,
		"\r", `\r`,
		"\t", `\t`,
	)

	return replacer.Replace(value)
}

// StartDetachedRelaunch 启动一个不等待的 shell，延迟一秒后用 open -n 打开应用包。
func StartDetachedRelaunch(bundlePath string) error {
	command := createDetachedRelaunchCommand(bundlePath)
	if err := command.Start(); err != nil {
		return fmt.Errorf("启动重新打开命令失败: %w", err)
	}

	return command.Process.Release()
}

func createDetachedRelaunchCommand(bundlePath string) *exec.Cmd {
	script := fmt.Sprintf(`sleep %d; open -n "$1" --args "$2"`, relaunchDelaySeconds)

	return exec.Command("/bin/sh", "-c", script, "sh", bundlePath, MaintenanceRelaunchArgument)
}
