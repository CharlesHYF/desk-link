// 用户级登录项的写入、移除与后台启动参数解析，平台差异由 loginitem_*.go 提供
// 创建日期：2026-12-08
// 修改日期：2026-12-12

package presence

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// BackgroundArg 是登录项启动应用时附带的参数，表示只常驻托盘、不显示主窗口。
const BackgroundArg = "--background"

// LaunchAgentLabel 是 macOS 登录项的 Label 与 plist 文件名主体。
const LaunchAgentLabel = "com.desklink.desktop"

// RunValueName 是 Windows 登录项在 HKCU Run 键下的值名。
const RunValueName = "DeskLink"

// launchAgentsDir 是用户主目录下存放 LaunchAgent 的相对路径。
var launchAgentsDir = filepath.Join("Library", "LaunchAgents")

// devVersionSuffix 是开发构建版本号的后缀，开发构建不改动登录项。
const devVersionSuffix = "dev"

// launchAgentTemplate 是 LaunchAgent plist 内容，依次填入 Label、可执行文件路径与后台参数。
const launchAgentTemplate = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>%s</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`

// ErrExecutablePathEmpty 表示没有可注册的可执行文件路径。
var ErrExecutablePathEmpty = errors.New("可执行文件路径为空")

// LoginItemRegistrar 注册或移除当前应用的用户级登录项，重复调用结果不变。
type LoginItemRegistrar interface {
	Register(executablePath string) error
	// Unregister 移除登录项，登录项不存在时返回 nil。
	Unregister() error
}

// RunValueStore 读写 Windows HKCU Run 键下的值，测试用内存实现替换。
type RunValueStore interface {
	GetRunValue(name string) (string, bool, error)
	SetRunValue(name string, value string) error
	// DeleteRunValue 删除 Run 值，键或值不存在时返回 nil。
	DeleteRunValue(name string) error
}

// LaunchAgentRegistrar 在用户主目录的 Library/LaunchAgents 下写入登录项 plist。
type LaunchAgentRegistrar struct {
	HomeDir string
}

// RunKeyRegistrar 在 HKCU Run 键下写入登录项命令行。
type RunKeyRegistrar struct {
	Store RunValueStore
}

// ParseBackgroundArg 判断启动参数中是否带有后台启动参数，args 不含程序名。
func ParseBackgroundArg(args []string) bool {
	for _, arg := range args {
		if arg == BackgroundArg {
			return true
		}
	}

	return false
}

// IsDevVersion 判断版本号是否为开发构建，即 dev 或以 -dev 结尾。
func IsDevVersion(version string) bool {
	return version == devVersionSuffix || strings.HasSuffix(version, "-"+devVersionSuffix)
}

// SyncLoginItem 按开机自启开关注册或移除登录项，开发构建与没有注册器时跳过，失败只记录日志不影响启动。
func SyncLoginItem(registrar LoginItemRegistrar, isLaunchAtLogin bool, executablePath string, version string, logger *slog.Logger) {
	if registrar == nil {
		return
	}

	if IsDevVersion(version) {
		logger.Info("开发构建，跳过登录项同步", "version", version)

		return
	}

	if !isLaunchAtLogin {
		if err := registrar.Unregister(); err != nil {
			logger.Warn("移除登录项失败，不影响应用使用", "error", err)
		}

		return
	}

	if err := registrar.Register(executablePath); err != nil {
		logger.Warn("注册登录项失败，不影响应用使用", "error", err)
	}
}

// BuildLaunchAgentPlist 组装登录项 plist，路径中的 XML 特殊字符会被转义。
func BuildLaunchAgentPlist(executablePath string) []byte {
	return []byte(fmt.Sprintf(launchAgentTemplate, LaunchAgentLabel, escapeXMLText(executablePath), BackgroundArg))
}

// escapeXMLText 转义 XML 文本中的特殊字符。
func escapeXMLText(text string) string {
	var buffer bytes.Buffer

	// bytes.Buffer 写入不会失败，EscapeText 的错误只来自底层写入。
	_ = xml.EscapeText(&buffer, []byte(text))

	return buffer.String()
}

// GetLaunchAgentPath 返回用户主目录下登录项 plist 的完整路径。
func GetLaunchAgentPath(homeDir string) string {
	return filepath.Join(homeDir, launchAgentsDir, LaunchAgentLabel+".plist")
}

// Register 写入 plist，文件内容已经一致时不重复写入。
func (registrar LaunchAgentRegistrar) Register(executablePath string) error {
	if executablePath == "" {
		return ErrExecutablePathEmpty
	}

	plistPath := GetLaunchAgentPath(registrar.HomeDir)
	expected := BuildLaunchAgentPlist(executablePath)

	existing, err := os.ReadFile(plistPath)

	if err == nil && bytes.Equal(existing, expected) {
		return nil
	}

	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("读取登录项 %s 失败: %w", plistPath, err)
	}

	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return fmt.Errorf("创建登录项目录失败: %w", err)
	}

	if err := os.WriteFile(plistPath, expected, 0o644); err != nil {
		return fmt.Errorf("写入登录项 %s 失败: %w", plistPath, err)
	}

	return nil
}

// Unregister 删除 plist，文件不存在时视为已移除。
func (registrar LaunchAgentRegistrar) Unregister() error {
	plistPath := GetLaunchAgentPath(registrar.HomeDir)

	if err := os.Remove(plistPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("删除登录项 %s 失败: %w", plistPath, err)
	}

	return nil
}

// BuildRunCommand 组装 Run 键的命令行，可执行文件路径加引号并附后台参数。
func BuildRunCommand(executablePath string) string {
	return `"` + executablePath + `" ` + BackgroundArg
}

// Register 写入 Run 值，值已经一致时不重复写入。
func (registrar RunKeyRegistrar) Register(executablePath string) error {
	if executablePath == "" {
		return ErrExecutablePathEmpty
	}

	expected := BuildRunCommand(executablePath)

	existing, isFound, err := registrar.Store.GetRunValue(RunValueName)

	if err != nil {
		return fmt.Errorf("读取登录项失败: %w", err)
	}

	if isFound && existing == expected {
		return nil
	}

	if err := registrar.Store.SetRunValue(RunValueName, expected); err != nil {
		return fmt.Errorf("写入登录项失败: %w", err)
	}

	return nil
}

// Unregister 删除 Run 值，值不存在时视为已移除。
func (registrar RunKeyRegistrar) Unregister() error {
	if err := registrar.Store.DeleteRunValue(RunValueName); err != nil {
		return fmt.Errorf("删除登录项失败: %w", err)
	}

	return nil
}
