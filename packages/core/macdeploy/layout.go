// macOS 部署目录布局与 DeskLink 自有路径校验
// 创建日期：2026-12-04
// 修改日期：2026-12-13

package macdeploy

import (
	"fmt"
	"path/filepath"
	"strings"
)

// ownedPathPrefixes 是自有路径中至少一段必须具备的名称前缀，全部小写。
var ownedPathPrefixes = []string{"desklink", "com.desklink"}

// Layout 是 macOS 部署文件的目录布局，root 为空表示系统根目录。
type Layout struct {
	root string
	// sunshineExecutable 为空时取 SunshineExecutableName。
	sunshineExecutable string
}

// NewLayout 创建部署布局，root 为空表示系统根目录，否则必须是绝对路径。
func NewLayout(root string) (Layout, error) {
	if root == "" {
		return Layout{root: "/"}, nil
	}

	if !filepath.IsAbs(root) {
		return Layout{}, fmt.Errorf("部署根目录不是绝对路径 %q: %w", root, ErrPathInvalid)
	}

	return Layout{root: filepath.Clean(root)}, nil
}

// Root 获取部署根目录。
func (layout Layout) Root() string {
	return layout.root
}

// SystemPath 把系统根下的绝对路径转换为 plist 内使用的路径，不带测试 root 前缀。
func (layout Layout) SystemPath(path string) string {
	if layout.root == "/" {
		return path
	}

	relative, err := filepath.Rel(layout.root, path)
	if err != nil {
		return path
	}

	return "/" + filepath.ToSlash(relative)
}

// HelperBinary 获取 desk-link 服务程序的安装路径。
func (layout Layout) HelperBinary() string {
	return layout.join("/Library/PrivilegedHelperTools/" + CoreLabel)
}

// CorePlist 获取 desk-link 服务的 LaunchDaemon plist 路径。
func (layout Layout) CorePlist() string {
	return layout.join("/Library/LaunchDaemons/" + CoreLabel + ".plist")
}

// SunshinePlist 获取 Sunshine 服务的 LaunchDaemon plist 路径。
func (layout Layout) SunshinePlist() string {
	return layout.join("/Library/LaunchDaemons/" + SunshineLabel + ".plist")
}

// SunshineAgentPlist 获取由 core 加载到已登录用户会话的 plist。
func (layout Layout) SunshineAgentPlist() string {
	return filepath.Join(layout.DataDir(), "launchd", SunshineLabel+".plist")
}

// DataDir 获取 DeskLink 系统级数据目录。
func (layout Layout) DataDir() string {
	return layout.join("/Library/Application Support/DeskLink")
}

// SunshineBinDir 获取 Sunshine 程序目录。
func (layout Layout) SunshineBinDir() string {
	return filepath.Join(layout.DataDir(), "bin")
}

// SunshineAppBundle 获取部署后的完整 Sunshine.app 路径。
func (layout Layout) SunshineAppBundle() string {
	return filepath.Join(layout.SunshineBinDir(), "Sunshine.app")
}

// SunshineBinary 获取 Sunshine.app 内可执行文件的路径。
func (layout Layout) SunshineBinary() string {
	executableName := layout.sunshineExecutable
	if executableName == "" {
		executableName = SunshineExecutableName
	}

	return filepath.Join(layout.SunshineAppBundle(), "Contents", "MacOS", executableName)
}

// WithSunshineExecutable 获取使用指定 Sunshine 可执行文件名的布局，名称由 Info.plist 的 CFBundleExecutable 解析得到。
func (layout Layout) WithSunshineExecutable(executableName string) Layout {
	layout.sunshineExecutable = executableName

	return layout
}

// SunshineConfigDir 获取 Sunshine 独立配置目录。
func (layout Layout) SunshineConfigDir() string {
	return filepath.Join(layout.DataDir(), "sunshine")
}

// SunshineConfigFile 获取 Sunshine 配置文件路径。
func (layout Layout) SunshineConfigFile() string {
	return filepath.Join(layout.SunshineConfigDir(), "sunshine.conf")
}

// SunshineRuntimeDir 获取仅允许运行用户写入的 Sunshine 数据目录。
func (layout Layout) SunshineRuntimeDir() string {
	return filepath.Join(layout.SunshineConfigDir(), "runtime")
}

// LogDir 获取 DeskLink 系统级日志目录。
func (layout Layout) LogDir() string {
	return layout.join("/Library/Logs/DeskLink")
}

// InstallRecordFile 获取安装记录文件路径。
func (layout Layout) InstallRecordFile() string {
	return filepath.Join(layout.DataDir(), "install.json")
}

// PauseMarkerFile 获取暂停监视标记文件路径。
func (layout Layout) PauseMarkerFile() string {
	return filepath.Join(layout.DataDir(), "watch-pause.json")
}

// UserDataPaths 获取指定用户主目录下属于 DeskLink 的数据路径，路径不加 root 前缀。
func (layout Layout) UserDataPaths(home string) []string {
	return []string{
		filepath.Join(home, "Library", "Application Support", "DeskLink"),
		filepath.Join(home, "Library", "Caches", AppBundleID),
		filepath.Join(home, "Library", "Logs", "DeskLink"),
		filepath.Join(home, "Library", "Preferences", AppBundleID+".plist"),
		filepath.Join(home, "Library", "WebKit", AppBundleID),
	}
}

// ValidateOwnedPath 校验路径是 DeskLink 自己的路径：必须绝对、不含 ..，且至少一段以 desklink 或 com.desklink 开头。
func ValidateOwnedPath(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("路径不是绝对路径 %q: %w", path, ErrPathInvalid)
	}

	segments := strings.Split(filepath.ToSlash(path), "/")
	for _, segment := range segments {
		if segment == ".." {
			return fmt.Errorf("路径含 .. %q: %w", path, ErrPathInvalid)
		}
	}

	for _, segment := range segments {
		lowerSegment := strings.ToLower(segment)
		for _, prefix := range ownedPathPrefixes {
			if strings.HasPrefix(lowerSegment, prefix) {
				return nil
			}
		}
	}

	return fmt.Errorf("路径中没有以 DeskLink 开头的目录 %q: %w", path, ErrPathInvalid)
}

// join 把系统根下的绝对路径拼到 root 之下。
func (layout Layout) join(systemPath string) string {
	return filepath.Join(layout.root, systemPath)
}
