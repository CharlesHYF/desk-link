// Windows 安装目录布局与 DeskLink 资源所有权判定
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package layout

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// 产品与资源命名常量，安装、卸载与其他模块共用。
const (
	ServiceCoreName       = "desk-link"
	ServiceSunshineName   = "desk-link-sunshine"
	FirewallRulePrefix    = "DeskLink"
	UninstallKeyName      = "DeskLink"
	ProductName           = "DeskLink"
	Publisher             = "DeskLink 项目"
	InstallMarkerFile     = "desklink-install.json"
	DefaultInstallDirName = "DeskLink"
)

// 安装目录内的文件与子目录名。
const (
	desktopExeName         = "desklink.exe"
	coreServiceExeName     = "desk-link.exe"
	sunshineDirName        = "sunshine"
	sunshineToolsDirName   = "tools"
	sunshineServiceExeName = "sunshinesvc.exe"
	sunshineExeName        = "sunshine.exe"
	moonlightDirName       = "moonlight"
	moonlightExeName       = "Moonlight.exe"
	iconFileName           = "desklink.ico"
	uninstallerExeName     = "uninstall.exe"
	sunshineConfigName     = "sunshine.conf"
	logsDirName            = "logs"
	startMenuShortcutName  = "DeskLink.lnk"
	uninstallShortcutName  = "卸载 DeskLink.lnk"
	desktopShortcutName    = "DeskLink.lnk"
	uninstallArgument      = "--uninstall"
)

// 防火墙规则名称与服务显示信息。
const (
	firewallServiceRuleName = "DeskLink Service"
	firewallDesktopRuleName = "DeskLink Desktop"
	sunshineDisplayName     = "DeskLink Sunshine"
	sunshineDescription     = "DeskLink 内置的 Sunshine 串流服务，只监听本机回环地址"
	coreDisplayName         = "DeskLink"
	coreDescription         = "DeskLink 后台服务，负责组网、配对与会话管理"
)

// ErrInstallDirInvalid 表示安装目录为空、不是绝对路径、含 .. 或是盘符根。
var ErrInstallDirInvalid = errors.New("安装目录无效")

// ErrRootsInvalid 表示系统目录根缺少必需的路径。
var ErrRootsInvalid = errors.New("系统目录根不完整")

// Roots 是安装器需要的系统目录，由调用方从 Windows 已知文件夹获取后注入。
type Roots struct {
	ProgramFiles   string
	ProgramData    string
	CommonPrograms string
	CommonDesktop  string
}

// ServiceStartType 是服务的启动类型，零值为自动启动。
type ServiceStartType int

// 服务启动类型取值，手动启动的服务由其他程序在配置就绪后启动。
const (
	ServiceStartAutomatic ServiceStartType = iota
	ServiceStartManual
)

// ServiceDefinition 描述一个要注册的 Windows 服务。
type ServiceDefinition struct {
	Name        string
	DisplayName string
	Description string
	BinaryPath  string
	Args        []string
	StartType   ServiceStartType
}

// FirewallRuleDefinition 描述一条放行 DeskLink 自己程序的防火墙规则。
type FirewallRuleDefinition struct {
	Name        string
	Description string
	ProgramPath string
}

// Layout 是一次安装的全部目标路径。
type Layout struct {
	roots      Roots
	installDir string
}

// NormalizeInstallDir 校验用户选择的安装目录，最后一级不以 DeskLink 开头时追加 DeskLink 子目录。
// 目录为空、不是绝对路径、含 .. 或是盘符根时返回 ErrInstallDirInvalid。
func NormalizeInstallDir(chosen string) (string, error) {
	trimmed := strings.TrimSpace(chosen)
	if trimmed == "" {
		return "", fmt.Errorf("%w: 目录为空", ErrInstallDirInvalid)
	}

	if strings.HasPrefix(trimmed, `\\`) {
		return "", fmt.Errorf("%w: 不支持网络路径 %s", ErrInstallDirInvalid, trimmed)
	}

	if !isAbsolutePath(trimmed) {
		return "", fmt.Errorf("%w: 必须是绝对路径 %s", ErrInstallDirInvalid, trimmed)
	}

	if hasParentSegment(trimmed) {
		return "", fmt.Errorf("%w: 不允许包含 .. %s", ErrInstallDirInvalid, trimmed)
	}

	cleaned := cleanPath(trimmed)
	if isRootPath(cleaned) {
		return "", fmt.Errorf("%w: 不能安装到盘符根目录 %s", ErrInstallDirInvalid, trimmed)
	}

	if hasOwnedName(lastSegment(cleaned)) {
		return cleaned, nil
	}

	return joinPath(cleaned, DefaultInstallDirName), nil
}

// New 根据系统目录根与用户选择的安装目录创建布局，安装目录为空时使用 ProgramFiles 下的 DeskLink。
func New(roots Roots, installDir string) (Layout, error) {
	missing := listMissingRoots(roots)
	if len(missing) > 0 {
		return Layout{}, fmt.Errorf("%w: 缺少 %s", ErrRootsInvalid, strings.Join(missing, "、"))
	}

	if strings.TrimSpace(installDir) == "" {
		return Layout{roots: roots, installDir: joinPath(roots.ProgramFiles, DefaultInstallDirName)}, nil
	}

	normalized, err := NormalizeInstallDir(installDir)
	if err != nil {
		return Layout{}, err
	}

	return Layout{roots: roots, installDir: normalized}, nil
}

// IsOwnedServiceName 判断服务名是否是 DeskLink 自己的两个服务之一，只做精确匹配。
func IsOwnedServiceName(name string) bool {
	return name == ServiceCoreName || name == ServiceSunshineName
}

// IsOwnedFirewallRuleName 判断防火墙规则名是否以 DeskLink 开头，区分大小写。
func IsOwnedFirewallRuleName(name string) bool {
	return strings.HasPrefix(name, FirewallRulePrefix)
}

// IsOwnedDir 判断目录最后一级的名称是否以 DeskLink 开头，不区分大小写。
func IsOwnedDir(path string) bool {
	cleaned := cleanPath(strings.TrimSpace(path))
	if cleaned == "" || isRootPath(cleaned) {
		return false
	}

	return hasOwnedName(lastSegment(cleaned))
}

// InstallDir 返回程序安装目录。
func (layout Layout) InstallDir() string {
	return layout.installDir
}

// DesktopExe 返回桌面应用程序路径。
func (layout Layout) DesktopExe() string {
	return joinPath(layout.installDir, desktopExeName)
}

// CoreServiceExe 返回 desk-link 后台服务程序路径。
func (layout Layout) CoreServiceExe() string {
	return joinPath(layout.installDir, coreServiceExeName)
}

// SunshineDir 返回 Sunshine 程序目录。
func (layout Layout) SunshineDir() string {
	return joinPath(layout.installDir, sunshineDirName)
}

// SunshineToolsDir 返回 sunshinesvc.exe 所在的 tools 目录。
func (layout Layout) SunshineToolsDir() string {
	return joinPath(layout.SunshineDir(), sunshineToolsDirName)
}

// SunshineServiceExe 返回 Sunshine 服务程序路径，在 tools 下才能让 sunshinesvc 以 sunshine 目录为工作目录。
func (layout Layout) SunshineServiceExe() string {
	return joinPath(layout.SunshineToolsDir(), sunshineServiceExeName)
}

// SunshineExe 返回 Sunshine 主程序路径。
func (layout Layout) SunshineExe() string {
	return joinPath(layout.SunshineDir(), sunshineExeName)
}

// MoonlightDir 返回 Moonlight 程序目录。
func (layout Layout) MoonlightDir() string {
	return joinPath(layout.installDir, moonlightDirName)
}

// MoonlightExe 返回 Moonlight 程序路径。
func (layout Layout) MoonlightExe() string {
	return joinPath(layout.MoonlightDir(), moonlightExeName)
}

// IconFile 返回卸载项与快捷方式使用的图标路径。
func (layout Layout) IconFile() string {
	return joinPath(layout.installDir, iconFileName)
}

// UninstallerExe 返回卸载程序路径。
func (layout Layout) UninstallerExe() string {
	return joinPath(layout.installDir, uninstallerExeName)
}

// IsUninstallerExe 判断程序文件名是否为安装目录内的卸载程序，Windows 文件名不区分大小写。
func IsUninstallerExe(exePath string) bool {
	return strings.EqualFold(filepath.Base(exePath), uninstallerExeName)
}

// MarkerFile 返回记录安装信息的标记文件路径。
func (layout Layout) MarkerFile() string {
	return joinPath(layout.installDir, InstallMarkerFile)
}

// DataDir 返回数据目录，固定在 ProgramData 下，不随安装目录变化。
func (layout Layout) DataDir() string {
	return joinPath(layout.roots.ProgramData, DefaultInstallDirName)
}

// SunshineConfigDir 返回 DeskLink 自己的 Sunshine 配置目录。
func (layout Layout) SunshineConfigDir() string {
	return joinPath(layout.DataDir(), sunshineDirName)
}

// SunshineConfigFile 返回数据目录下旧版使用的 Sunshine 配置文件路径，新版配置文件在 sunshine 目录的 config 下。
func (layout Layout) SunshineConfigFile() string {
	return joinPath(layout.SunshineConfigDir(), sunshineConfigName)
}

// LogsDir 返回日志目录。
func (layout Layout) LogsDir() string {
	return joinPath(layout.DataDir(), logsDirName)
}

// StartMenuDir 返回开始菜单里的 DeskLink 文件夹。
func (layout Layout) StartMenuDir() string {
	return joinPath(layout.roots.CommonPrograms, DefaultInstallDirName)
}

// StartMenuShortcut 返回开始菜单里的 DeskLink 快捷方式路径。
func (layout Layout) StartMenuShortcut() string {
	return joinPath(layout.StartMenuDir(), startMenuShortcutName)
}

// UninstallShortcut 返回开始菜单里的卸载快捷方式路径。
func (layout Layout) UninstallShortcut() string {
	return joinPath(layout.StartMenuDir(), uninstallShortcutName)
}

// DesktopShortcut 返回公共桌面上的 DeskLink 快捷方式路径。
func (layout Layout) DesktopShortcut() string {
	return joinPath(layout.roots.CommonDesktop, desktopShortcutName)
}

// UninstallString 返回写入卸载项的卸载命令，程序路径带双引号。
func (layout Layout) UninstallString() string {
	return `"` + layout.UninstallerExe() + `" ` + uninstallArgument
}

// Services 按创建顺序返回两个服务定义，desk-link-sunshine 手动启动在前，desk-link 自动启动在后。
func (layout Layout) Services() []ServiceDefinition {
	return []ServiceDefinition{
		{
			Name:        ServiceSunshineName,
			DisplayName: sunshineDisplayName,
			Description: sunshineDescription,
			BinaryPath:  layout.SunshineServiceExe(),
			StartType:   ServiceStartManual,
		},
		{
			Name:        ServiceCoreName,
			DisplayName: coreDisplayName,
			Description: coreDescription,
			BinaryPath:  layout.CoreServiceExe(),
			StartType:   ServiceStartAutomatic,
		},
	}
}

// FirewallRules 返回要创建的防火墙规则，只放行 DeskLink 自己的程序，不含 Sunshine。
func (layout Layout) FirewallRules() []FirewallRuleDefinition {
	return []FirewallRuleDefinition{
		{
			Name:        firewallServiceRuleName,
			Description: "允许 DeskLink 后台服务的网络通信",
			ProgramPath: layout.CoreServiceExe(),
		},
		{
			Name:        firewallDesktopRuleName,
			Description: "允许 DeskLink 桌面应用的网络通信",
			ProgramPath: layout.DesktopExe(),
		},
	}
}

// listMissingRoots 返回 roots 里为空的字段名。
func listMissingRoots(roots Roots) []string {
	var missing []string

	if strings.TrimSpace(roots.ProgramFiles) == "" {
		missing = append(missing, "ProgramFiles")
	}

	if strings.TrimSpace(roots.ProgramData) == "" {
		missing = append(missing, "ProgramData")
	}

	if strings.TrimSpace(roots.CommonPrograms) == "" {
		missing = append(missing, "CommonPrograms")
	}

	if strings.TrimSpace(roots.CommonDesktop) == "" {
		missing = append(missing, "CommonDesktop")
	}

	return missing
}

// hasOwnedName 判断目录名是否以 DeskLink 开头，不区分大小写。
func hasOwnedName(name string) bool {
	return strings.HasPrefix(strings.ToLower(name), strings.ToLower(DefaultInstallDirName))
}

// isWindowsStylePath 判断路径是否带盘符，这类路径在任何系统上都按反斜杠规则处理。
func isWindowsStylePath(path string) bool {
	if len(path) < 2 || path[1] != ':' {
		return false
	}

	letter := path[0]

	return (letter >= 'a' && letter <= 'z') || (letter >= 'A' && letter <= 'Z')
}

// isAbsolutePath 判断路径是否为绝对路径，盘符路径必须带分隔符。
func isAbsolutePath(path string) bool {
	if isWindowsStylePath(path) {
		return len(path) > 2 && (path[2] == '\\' || path[2] == '/')
	}

	return filepath.IsAbs(path)
}

// splitSegments 按两种分隔符拆分路径并丢弃空段。
func splitSegments(path string) []string {
	parts := strings.FieldsFunc(path, func(character rune) bool {
		return character == '\\' || character == '/'
	})

	return parts
}

// hasParentSegment 判断路径中是否有 .. 段。
func hasParentSegment(path string) bool {
	for _, segment := range splitSegments(path) {
		if segment == ".." {
			return true
		}
	}

	return false
}

// cleanPath 清理路径：盘符路径统一为反斜杠且去掉多余分隔符，其他路径用 filepath.Clean。
func cleanPath(path string) string {
	if path == "" {
		return ""
	}

	if !isWindowsStylePath(path) {
		return filepath.Clean(path)
	}

	drive := path[:2]
	var kept []string

	for _, segment := range splitSegments(path[2:]) {
		if segment == "." {
			continue
		}

		kept = append(kept, segment)
	}

	if len(kept) == 0 {
		return drive + `\`
	}

	return drive + `\` + strings.Join(kept, `\`)
}

// isRootPath 判断已清理的路径是否为盘符根或文件系统根。
func isRootPath(cleaned string) bool {
	if isWindowsStylePath(cleaned) {
		return len(splitSegments(cleaned[2:])) == 0
	}

	return filepath.Dir(cleaned) == cleaned
}

// lastSegment 返回路径最后一级名称。
func lastSegment(path string) string {
	segments := splitSegments(path)
	if len(segments) == 0 {
		return ""
	}

	return segments[len(segments)-1]
}

// joinPath 拼接路径：盘符路径用反斜杠，其他路径用 filepath.Join。
func joinPath(base string, name string) string {
	if isWindowsStylePath(base) {
		return strings.TrimRight(base, `\/`) + `\` + name
	}

	return filepath.Join(base, name)
}
