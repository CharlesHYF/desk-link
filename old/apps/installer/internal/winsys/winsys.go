// Windows 系统操作接口、数据类型、错误与命令行及卸载项参数的组装函数
// 创建日期：2026-12-04
// 修改日期：2026-12-12

// Package winsys 为安装与卸载引擎提供可替换的 Windows 系统操作接口。
package winsys

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ServiceState 表示 Windows 服务在 SCM 中的状态。
type ServiceState string

const (
	// ServiceStateNotFound 表示服务不存在。
	ServiceStateNotFound ServiceState = "not-found"
	// ServiceStateStopped 表示服务已停止。
	ServiceStateStopped ServiceState = "stopped"
	// ServiceStateStartPending 表示服务正在启动。
	ServiceStateStartPending ServiceState = "start-pending"
	// ServiceStateRunning 表示服务正在运行。
	ServiceStateRunning ServiceState = "running"
	// ServiceStateStopPending 表示服务正在停止。
	ServiceStateStopPending ServiceState = "stop-pending"
)

// 卸载项注册表与参数键名。
const (
	// UninstallRegistryPath 是卸载项所在的注册表路径，位于 HKLM 的 64 位视图。
	UninstallRegistryPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

	// UserRunRegistryPath 是用户级登录项所在的注册表路径，位于 HKCU 或 HKEY_USERS\<SID> 之下。
	UserRunRegistryPath = `Software\Microsoft\Windows\CurrentVersion\Run`

	// loadedUserHiveClassesSuffix 是 HKEY_USERS 下用户类注册表的键名后缀，它不是用户配置单元。
	loadedUserHiveClassesSuffix = "_Classes"

	uninstallValueDisplayName     = "DisplayName"
	uninstallValueDisplayVersion  = "DisplayVersion"
	uninstallValueDisplayIcon     = "DisplayIcon"
	uninstallValuePublisher       = "Publisher"
	uninstallValueUninstallString = "UninstallString"
	uninstallValueInstallLocation = "InstallLocation"
	uninstallValueEstimatedSize   = "EstimatedSize"
	uninstallValueNoModify        = "NoModify"
	uninstallValueNoRepair        = "NoRepair"
)

// userProfileSIDPrefixes 是本地与域用户、微软账户用户的 SID 前缀，系统服务账户的 SID 不在其中。
var userProfileSIDPrefixes = []string{"S-1-5-21-", "S-1-12-1-"}

// userRoamingRelativeDir 是用户配置目录下 Roaming 目录的相对路径，Wails 默认把 WebView2 用户数据放在这里。
var userRoamingRelativeDir = []string{"AppData", "Roaming"}

// webViewDataDirNamePrefix 与 webViewDataDirNameSuffix 限定 WebView2 用户数据目录名，Wails 以 exe 文件名命名该目录。
const (
	webViewDataDirNamePrefix = "desklink"
	webViewDataDirNameSuffix = ".exe"
)

// userAppDataRelativeDirs 是用户配置目录下 DeskLink 目录的相对路径，Roaming 存界面设置，Local 存桌面端日志。
var userAppDataRelativeDirs = [][]string{
	{"AppData", "Roaming", "DeskLink"},
	{"AppData", "Local", "DeskLink"},
}

var (
	// ErrUnsupportedPlatform 表示当前平台不是 Windows，没有可用的系统操作实现。
	ErrUnsupportedPlatform = errors.New("当前平台不支持 Windows 系统操作")
	// ErrServiceExists 表示创建服务时同名服务已存在。
	ErrServiceExists = errors.New("服务已存在")
	// ErrFileInUse 表示文件正被其他进程占用。
	ErrFileInUse = errors.New("文件正在被占用")
	// ErrAccessDenied 表示权限不足，通常需要以管理员身份运行。
	ErrAccessDenied = errors.New("权限不足")
)

// ServiceStartType 是服务的启动类型，零值为自动启动。
type ServiceStartType int

// 服务启动类型取值。
const (
	ServiceStartAutomatic ServiceStartType = iota
	ServiceStartManual
)

// ServiceSpec 描述要创建或更新的 Windows 服务，运行账户固定为 LocalSystem。
type ServiceSpec struct {
	Name        string
	DisplayName string
	Description string
	BinaryPath  string
	Args        []string
	StartType   ServiceStartType
}

// ServiceStatus 是服务的查询结果，BinaryPath 为可执行文件路径，不含引号与启动参数。
// StartType 只区分手动与自动，除手动以外的启动类型一律按自动返回。
type ServiceStatus struct {
	State      ServiceState
	BinaryPath string
	StartType  ServiceStartType
}

// ServiceController 管理 Windows 服务。
type ServiceController interface {
	// Query 查询服务状态，服务不存在时返回 ServiceStateNotFound 且无错误。
	Query(name string) (ServiceStatus, error)
	// Create 按 spec.StartType 创建 LocalSystem 服务，同名服务已存在时返回 ErrServiceExists。
	Create(spec ServiceSpec) error
	// UpdateConfig 更新已有服务的显示名、描述、启动命令行与启动类型。
	UpdateConfig(spec ServiceSpec) error
	// EnableRuntimeActivation 添加后台激活触发器，布尔值表示本次修改了配置。
	EnableRuntimeActivation(name string) (bool, error)
	// DisableRuntimeActivation 移除指定的后台激活触发器，保留其余触发器。
	DisableRuntimeActivation(name string) error
	// Start 启动服务并等待进入 running，ctx 超时返回错误。
	Start(ctx context.Context, name string) error
	// Stop 停止服务并等待进入 stopped，服务不存在或已停止时返回 nil。
	Stop(ctx context.Context, name string) error
	// Delete 删除服务并等待它从 SCM 消失，服务不存在时返回 nil。
	Delete(ctx context.Context, name string) error
}

// FirewallRule 描述一条入站、允许、全部配置文件、全部协议的按程序放行规则。
type FirewallRule struct {
	Name        string
	Description string
	ProgramPath string
}

// FirewallController 管理 Windows 防火墙规则。
type FirewallController interface {
	// Add 添加规则，同名规则先删除再添加。
	Add(rule FirewallRule) error
	// ListNames 列出名称以 prefix 开头的规则名，前缀比较不区分大小写。
	ListNames(prefix string) ([]string, error)
	// Delete 删除指定名称的规则，规则不存在时返回 nil。
	Delete(name string) error
}

// UninstallEntry 是"应用和功能"里的卸载项，EstimatedSizeKB 的单位为 KB。
type UninstallEntry struct {
	KeyName         string
	DisplayName     string
	DisplayVersion  string
	DisplayIcon     string
	Publisher       string
	UninstallString string
	InstallLocation string
	EstimatedSizeKB uint32
}

// RegistryController 管理卸载项注册表。
type RegistryController interface {
	// WriteUninstallEntry 写入卸载项，并附带 NoModify=1 与 NoRepair=1。
	WriteUninstallEntry(entry UninstallEntry) error
	// ReadUninstallEntry 读取卸载项，不存在时第二个返回值为 false。
	ReadUninstallEntry(keyName string) (UninstallEntry, bool, error)
	// DeleteUninstallEntry 删除卸载项，不存在时返回 nil。
	DeleteUninstallEntry(keyName string) error
	// DeleteUserRunValue 删除当前用户与 HKEY_USERS 下全部已加载用户配置单元的 Run 值 name，值或键不存在时返回 nil，不加载未登录用户的配置单元。
	DeleteUserRunValue(name string) error
}

// Shortcut 描述一个 .lnk 快捷方式。
type Shortcut struct {
	Path        string
	TargetPath  string
	Arguments   string
	WorkingDir  string
	IconPath    string
	Description string
}

// ShortcutController 管理快捷方式。
type ShortcutController interface {
	// Create 创建快捷方式，父目录不存在时先创建。
	Create(shortcut Shortcut) error
	// Delete 删除快捷方式文件，不存在时返回 nil。
	Delete(path string) error
}

// ProcessInfo 描述一个被结束的进程。
type ProcessInfo struct {
	PID       uint32
	ImagePath string
}

// ProcessController 管理进程。
type ProcessController interface {
	// TerminateUnderDir 结束可执行文件位于 dir 下的进程并返回它们，排除调用方自身。
	TerminateUnderDir(ctx context.Context, dir string) ([]ProcessInfo, error)
}

// Folders 是系统已知目录。
type Folders struct {
	ProgramFiles   string
	ProgramData    string
	CommonPrograms string
	CommonDesktop  string
	Temp           string
}

// SystemInfo 查询系统目录与磁盘信息。
type SystemInfo interface {
	// Folders 返回系统已知目录。
	Folders() (Folders, error)
	// FreeBytes 返回 path 所在磁盘对当前用户的可用字节数，path 不存在时取最近的已存在上级目录。
	FreeBytes(path string) (uint64, error)
	// UserAppDataDirs 返回每个本地用户已存在的 AppData\Roaming\DeskLink 与 AppData\Local\DeskLink 目录。
	UserAppDataDirs() ([]string, error)
	// UserWebViewDataDirs 返回每个本地用户 AppData\Roaming 下 DeskLink 程序的 WebView2 用户数据目录。
	UserWebViewDataDirs() ([]string, error)
}

// FileController 处理需要系统权限的文件操作。
type FileController interface {
	// ScheduleDeleteOnReboot 登记路径在下次重启时删除，目录需在登记其中的文件之后再登记。
	ScheduleDeleteOnReboot(path string) error
	// SecureDataDir 创建目录，Users 只能读根目录下的文件，子目录仍只限 SYSTEM 与管理员。
	SecureDataDir(path string) error
}

// System 汇总安装与卸载引擎使用的全部系统操作接口。
type System struct {
	Services  ServiceController
	Firewall  FirewallController
	Registry  RegistryController
	Shortcuts ShortcutController
	Processes ProcessController
	Info      SystemInfo
	Files     FileController
}

// uninstallValues 是写入卸载项注册表的值，字符串值与 DWORD 值分开存放。
type uninstallValues struct {
	Strings map[string]string
	DWords  map[string]uint32
}

// IsFileInUse 判断错误是否表示文件被占用，Windows 上还识别共享冲突、锁冲突与删除被占用文件时的拒绝访问。
func IsFileInUse(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, ErrFileInUse) {
		return true
	}

	return isPlatformFileInUse(err)
}

// IsPathUnderDir 判断 path 是否位于 dir 之下，按 Windows 规则不区分大小写并同时接受正反斜杠，dir 自身不算在内。
func IsPathUnderDir(path string, dir string) bool {
	normalizedPath := normalizeWindowsPath(path)
	normalizedDir := normalizeWindowsPath(dir)

	if normalizedPath == "" || normalizedDir == "" {
		return false
	}

	return strings.HasPrefix(normalizedPath, normalizedDir+`\`)
}

// isLoadedUserHiveName 判断 HKEY_USERS 下的子键名是否为本地或域用户的配置单元，排除系统账户与 _Classes 键。
func isLoadedUserHiveName(name string) bool {
	if strings.HasSuffix(name, loadedUserHiveClassesSuffix) {
		return false
	}

	return isUserProfileSID(name)
}

// normalizeWindowsPath 把路径转为小写反斜杠形式并去掉末尾分隔符。
func normalizeWindowsPath(path string) string {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(path), "/", `\`))

	return strings.TrimRight(normalized, `\`)
}

// isUserProfileSID 判断 ProfileList 里的 SID 是否属于本地或域用户。
func isUserProfileSID(sid string) bool {
	for _, prefix := range userProfileSIDPrefixes {
		if strings.HasPrefix(sid, prefix) {
			return true
		}
	}

	return false
}

// escapeCommandLineArg 按 CommandLineToArgvW 规则转义单个参数，含空格、制表符或引号时加引号。
func escapeCommandLineArg(arg string) string {
	if arg == "" {
		return `""`
	}

	if !strings.ContainsAny(arg, " \t\"") {
		return arg
	}

	var builder strings.Builder
	builder.WriteByte('"')

	pendingBackslashes := 0

	for _, char := range arg {
		switch char {
		case '\\':
			pendingBackslashes++
		case '"':
			builder.WriteString(strings.Repeat(`\`, pendingBackslashes*2+1))
			builder.WriteByte('"')

			pendingBackslashes = 0
		default:
			builder.WriteString(strings.Repeat(`\`, pendingBackslashes))
			builder.WriteRune(char)

			pendingBackslashes = 0
		}
	}

	builder.WriteString(strings.Repeat(`\`, pendingBackslashes*2))
	builder.WriteByte('"')

	return builder.String()
}

// buildCommandLineArgs 把参数列表拼成命令行字符串，参数之间用单个空格分隔。
func buildCommandLineArgs(args []string) string {
	escapedArgs := make([]string, 0, len(args))

	for _, arg := range args {
		escapedArgs = append(escapedArgs, escapeCommandLineArg(arg))
	}

	return strings.Join(escapedArgs, " ")
}

// buildServiceCommandLine 组装服务启动命令行，含空格的路径与参数加引号。
func buildServiceCommandLine(binaryPath string, args []string) string {
	commandLine := escapeCommandLineArg(binaryPath)

	if len(args) == 0 {
		return commandLine
	}

	return commandLine + " " + buildCommandLineArgs(args)
}

// parseServiceBinaryPath 从服务启动命令行解析出可执行文件路径，去掉引号与启动参数。
func parseServiceBinaryPath(commandLine string) string {
	trimmed := strings.TrimSpace(commandLine)

	if strings.HasPrefix(trimmed, `"`) {
		rest := trimmed[1:]
		closingIndex := strings.Index(rest, `"`)

		if closingIndex < 0 {
			return rest
		}

		return rest[:closingIndex]
	}

	spaceIndex := strings.IndexAny(trimmed, " \t")

	if spaceIndex < 0 {
		return trimmed
	}

	return trimmed[:spaceIndex]
}

// validateUninstallEntry 校验卸载项的注册表键名与显示名。
func validateUninstallEntry(entry UninstallEntry) error {
	if strings.TrimSpace(entry.KeyName) == "" {
		return errors.New("卸载项键名不能为空")
	}

	if strings.ContainsAny(entry.KeyName, `\/`) {
		return errors.New("卸载项键名不能包含路径分隔符")
	}

	if strings.TrimSpace(entry.DisplayName) == "" {
		return errors.New("卸载项显示名不能为空")
	}

	return nil
}

// buildUninstallValues 组装卸载项的注册表键值表，空字符串与 0 大小不写入，NoModify 与 NoRepair 固定为 1。
func buildUninstallValues(entry UninstallEntry) uninstallValues {
	values := uninstallValues{
		Strings: map[string]string{},
		DWords: map[string]uint32{
			uninstallValueNoModify: 1,
			uninstallValueNoRepair: 1,
		},
	}

	optionalStrings := []struct {
		name  string
		value string
	}{
		{uninstallValueDisplayName, entry.DisplayName},
		{uninstallValueDisplayVersion, entry.DisplayVersion},
		{uninstallValueDisplayIcon, entry.DisplayIcon},
		{uninstallValuePublisher, entry.Publisher},
		{uninstallValueUninstallString, entry.UninstallString},
		{uninstallValueInstallLocation, entry.InstallLocation},
	}

	for _, optionalString := range optionalStrings {
		if optionalString.value == "" {
			continue
		}

		values.Strings[optionalString.name] = optionalString.value
	}

	if entry.EstimatedSizeKB > 0 {
		values.DWords[uninstallValueEstimatedSize] = entry.EstimatedSizeKB
	}

	return values
}

// parseUninstallValues 把注册表键值表还原为卸载项，缺失的值保持零值。
func parseUninstallValues(keyName string, values uninstallValues) UninstallEntry {
	return UninstallEntry{
		KeyName:         keyName,
		DisplayName:     values.Strings[uninstallValueDisplayName],
		DisplayVersion:  values.Strings[uninstallValueDisplayVersion],
		DisplayIcon:     values.Strings[uninstallValueDisplayIcon],
		Publisher:       values.Strings[uninstallValuePublisher],
		UninstallString: values.Strings[uninstallValueUninstallString],
		InstallLocation: values.Strings[uninstallValueInstallLocation],
		EstimatedSizeKB: values.DWords[uninstallValueEstimatedSize],
	}
}

// BuildUserAppDataDirs 按用户配置目录列表依次拼接各相对路径，只返回 isDirectory 判定存在的目录，跳过空路径。
func BuildUserAppDataDirs(profilePaths []string, isDirectory func(path string) bool) []string {
	appDataDirs := []string{}

	for _, profilePath := range profilePaths {
		if profilePath == "" {
			continue
		}

		for _, relativeParts := range userAppDataRelativeDirs {
			appDataDir := filepath.Join(append([]string{profilePath}, relativeParts...)...)

			if !isDirectory(appDataDir) {
				continue
			}

			appDataDirs = append(appDataDirs, appDataDir)
		}
	}

	return appDataDirs
}

// IsWebViewDataDirName 判断目录名是否为 DeskLink 程序的 WebView2 用户数据目录名，即以 desklink 开头、以 .exe 结尾且不区分大小写。
func IsWebViewDataDirName(name string) bool {
	lowerName := strings.ToLower(name)

	return strings.HasPrefix(lowerName, webViewDataDirNamePrefix) && strings.HasSuffix(lowerName, webViewDataDirNameSuffix)
}

// BuildUserWebViewDataDirs 返回各用户 AppData\Roaming 下名称属于 DeskLink 程序的 WebView2 用户数据目录，跳过空路径。
func BuildUserWebViewDataDirs(profilePaths []string, listSubdirNames func(dir string) []string) []string {
	webViewDirs := []string{}

	for _, profilePath := range profilePaths {
		if profilePath == "" {
			continue
		}

		roamingDir := filepath.Join(append([]string{profilePath}, userRoamingRelativeDir...)...)

		for _, subdirName := range listSubdirNames(roamingDir) {
			if !IsWebViewDataDirName(subdirName) {
				continue
			}

			webViewDirs = append(webViewDirs, filepath.Join(roamingDir, subdirName))
		}
	}

	return webViewDirs
}

// ProcessEntry 是进程快照中的一项，CreatedAt 为进程创建时间，读取失败时为 0。
type ProcessEntry struct {
	PID       uint32
	ParentPID uint32
	CreatedAt int64
}

// CollectDescendantPIDs 返回 rootPIDs 在快照中的全部后代进程号，跳过 excludedPID 及其后代。
// 子进程创建时间早于父进程或任一方未知时不算后代，避免父进程号被复用后误伤无关进程。
func CollectDescendantPIDs(entries []ProcessEntry, rootPIDs []uint32, excludedPID uint32) []uint32 {
	createdAtByPID := map[uint32]int64{}

	for _, entry := range entries {
		createdAtByPID[entry.PID] = entry.CreatedAt
	}

	visitedPIDs := map[uint32]bool{}

	for _, rootPID := range rootPIDs {
		visitedPIDs[rootPID] = true
	}

	pendingPIDs := append([]uint32{}, rootPIDs...)
	descendantPIDs := []uint32{}

	for len(pendingPIDs) > 0 {
		parentPID := pendingPIDs[0]
		pendingPIDs = pendingPIDs[1:]
		parentCreatedAt := createdAtByPID[parentPID]

		for _, entry := range entries {
			if entry.ParentPID != parentPID || entry.PID == excludedPID || visitedPIDs[entry.PID] {
				continue
			}

			if parentCreatedAt == 0 || entry.CreatedAt == 0 || entry.CreatedAt < parentCreatedAt {
				continue
			}

			visitedPIDs[entry.PID] = true
			descendantPIDs = append(descendantPIDs, entry.PID)
			pendingPIDs = append(pendingPIDs, entry.PID)
		}
	}

	return descendantPIDs
}

// listSubdirNames 列出目录下的子目录名，目录不存在或不可读时返回空列表。
func listSubdirNames(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	subdirNames := []string{}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		subdirNames = append(subdirNames, entry.Name())
	}

	return subdirNames
}
