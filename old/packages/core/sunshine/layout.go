// 校验 Sunshine 独立配置目录并给出各状态文件的绝对路径
// 创建日期：2026-12-04
// 修改日期：2026-12-09

package sunshine

import (
	"fmt"
	"path/filepath"
	"strings"
)

// instanceDirPrefix 是配置目录路径中必须出现的目录名前缀，保证不会落到用户自己的 Sunshine 目录。
const instanceDirPrefix = "desklink"

// Layout 是 DeskLink 自有 Sunshine 实例的配置目录布局。
type Layout struct {
	configDir string
	// configFile 非空时覆盖默认的 sunshine.conf 位置，其余状态文件仍在 configDir。
	configFile string
	runtimeDir string
}

func (layout Layout) withUserRuntime() Layout {
	layout.runtimeDir = filepath.Join(layout.configDir, "runtime")

	return layout
}

func (layout Layout) getRuntimeDir() string {
	if layout.runtimeDir == "" {
		return layout.configDir
	}

	return layout.runtimeDir
}

// NewLayout 校验配置目录：必须是绝对路径、不含 ..，且路径中至少有一级目录名以 DeskLink 开头。
func NewLayout(configDir string) (Layout, error) {
	if configDir == "" {
		return Layout{}, fmt.Errorf("配置目录为空: %w", ErrConfigDirInvalid)
	}

	if !filepath.IsAbs(configDir) {
		return Layout{}, fmt.Errorf("配置目录不是绝对路径 %q: %w", configDir, ErrConfigDirInvalid)
	}

	if hasParentSegment(configDir) {
		return Layout{}, fmt.Errorf("配置目录含 .. %q: %w", configDir, ErrConfigDirInvalid)
	}

	cleaned := filepath.Clean(configDir)

	if !hasInstanceSegment(cleaned) {
		return Layout{}, fmt.Errorf("配置目录不在 DeskLink 目录下 %q: %w", configDir, ErrConfigDirInvalid)
	}

	return Layout{configDir: cleaned}, nil
}

// WithConfigFile 返回 sunshine.conf 改放到指定路径的布局，其余文件仍在配置目录。
// 路径必须是绝对路径、不含 .. 且路径中有以 DeskLink 开头的目录名，否则返回 ErrConfigDirInvalid。
func (layout Layout) WithConfigFile(configFile string) (Layout, error) {
	if configFile == "" {
		return Layout{}, fmt.Errorf("配置文件路径为空: %w", ErrConfigDirInvalid)
	}

	if !filepath.IsAbs(configFile) {
		return Layout{}, fmt.Errorf("配置文件路径不是绝对路径 %q: %w", configFile, ErrConfigDirInvalid)
	}

	if hasParentSegment(configFile) {
		return Layout{}, fmt.Errorf("配置文件路径含 .. %q: %w", configFile, ErrConfigDirInvalid)
	}

	cleaned := filepath.Clean(configFile)

	if !hasInstanceSegment(cleaned) {
		return Layout{}, fmt.Errorf("配置文件路径不在 DeskLink 目录下 %q: %w", configFile, ErrConfigDirInvalid)
	}

	layout.configFile = cleaned

	return layout, nil
}

// hasParentSegment 判断路径是否含 .. 段，清理前检查以免被 Clean 吞掉。
func hasParentSegment(path string) bool {
	normalized := strings.ReplaceAll(path, "\\", "/")

	for _, segment := range strings.Split(normalized, "/") {
		if segment == ".." {
			return true
		}
	}

	return false
}

// hasInstanceSegment 判断路径中是否有目录名以 DeskLink 开头。
func hasInstanceSegment(path string) bool {
	normalized := strings.ReplaceAll(path, "\\", "/")

	for _, segment := range strings.Split(normalized, "/") {
		if strings.HasPrefix(strings.ToLower(segment), instanceDirPrefix) {
			return true
		}
	}

	return false
}

// ConfigDir 返回配置目录。
func (layout Layout) ConfigDir() string {
	return layout.configDir
}

// ConfigFile 返回启动 Sunshine 时传入的配置文件路径，设置过覆盖路径时返回覆盖值。
func (layout Layout) ConfigFile() string {
	if layout.configFile != "" {
		return layout.configFile
	}

	return filepath.Join(layout.configDir, "sunshine.conf")
}

// StateFile 返回 Sunshine 的状态与凭据文件路径。
func (layout Layout) StateFile() string {
	return filepath.Join(layout.getRuntimeDir(), "sunshine_state.json")
}

// AppsFile 返回 Sunshine 应用列表文件路径。
func (layout Layout) AppsFile() string {
	return filepath.Join(layout.getRuntimeDir(), "apps.json")
}

// KeyFile 返回独立证书的私钥文件路径。
func (layout Layout) KeyFile() string {
	return filepath.Join(layout.configDir, "credentials", "cakey.pem")
}

// CertFile 返回独立证书文件路径。
func (layout Layout) CertFile() string {
	return filepath.Join(layout.configDir, "credentials", "cacert.pem")
}

// LogFile 返回 Sunshine 日志文件路径。
func (layout Layout) LogFile() string {
	return filepath.Join(layout.getRuntimeDir(), "sunshine.log")
}

// InstanceFile 返回 DeskLink 保存 API 凭据与上次基准端口的文件路径。
func (layout Layout) InstanceFile() string {
	return filepath.Join(layout.configDir, "desklink-instance.json")
}

// HomeDir 返回子进程重定向使用的 HOME 与 XDG 目录。
func (layout Layout) HomeDir() string {
	return filepath.Join(layout.getRuntimeDir(), "home")
}
