// winsys 全部接口的内存实现，按调用顺序记录调用并支持预置状态与按方法注入错误
// 创建日期：2026-12-04
// 修改日期：2026-12-12

// Package winsysfake 供安装与卸载引擎的测试替换真实 Windows 系统操作。
package winsysfake

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// 方法名常量，作为 SetError 的 method 参数，也是 Calls 记录里每条调用的前缀。
const (
	MethodServiceQuery             = "service.query"
	MethodServiceCreate            = "service.create"
	MethodServiceUpdateConfig      = "service.update-config"
	MethodServiceEnableActivation  = "service.enable-activation"
	MethodServiceDisableActivation = "service.disable-activation"
	MethodServiceStart             = "service.start"
	MethodServiceStop              = "service.stop"
	MethodServiceDelete            = "service.delete"
	MethodFirewallAdd              = "firewall.add"
	MethodFirewallList             = "firewall.list"
	MethodFirewallDelete           = "firewall.delete"
	MethodRegistryWrite            = "registry.write"
	MethodRegistryRead             = "registry.read"
	MethodRegistryDelete           = "registry.delete"
	MethodRegistryDeleteRun        = "registry.delete-user-run"
	MethodShortcutCreate           = "shortcut.create"
	MethodShortcutDelete           = "shortcut.delete"
	MethodProcessTerminate         = "process.terminate"
	MethodInfoFolders              = "info.folders"
	MethodInfoFreeBytes            = "info.free-bytes"
	MethodInfoUserAppDataDirs      = "info.user-appdata-dirs"
	MethodInfoUserWebViewDataDirs  = "info.user-webview-data-dirs"
	MethodFileScheduleDelete       = "file.schedule-delete"
	MethodFileSecureDataDir        = "file.secure-data-dir"
)

// errorKey 是注入错误的查找键，name 为空表示匹配该方法的任意调用对象。
type errorKey struct {
	method string
	name   string
}

// Fake 是 winsys 各接口共用的内存状态，所有方法并发安全。
type Fake struct {
	mutex sync.Mutex

	calls             []string
	errors            map[errorKey]error
	services          map[string]serviceRecord
	firewallRules     map[string]winsys.FirewallRule
	uninstallEntries  map[string]winsys.UninstallEntry
	userRunValues     map[string]map[string]string
	shortcuts         map[string]winsys.Shortcut
	processes         []winsys.ProcessInfo
	folders           winsys.Folders
	freeBytes         uint64
	userAppDataDirs   []string
	webViewDataDirs   []string
	rebootDeletePaths []string
	securedDataDirs   []string
}

// serviceRecord 是假服务的状态与创建时的配置。
type serviceRecord struct {
	spec          winsys.ServiceSpec
	state         winsys.ServiceState
	hasActivation bool
}

// New 创建空的内存系统，默认可用磁盘空间为 1 TiB，系统目录取常见的 Windows 默认值。
func New() *Fake {
	return &Fake{
		errors:           map[errorKey]error{},
		services:         map[string]serviceRecord{},
		firewallRules:    map[string]winsys.FirewallRule{},
		uninstallEntries: map[string]winsys.UninstallEntry{},
		userRunValues:    map[string]map[string]string{},
		shortcuts:        map[string]winsys.Shortcut{},
		freeBytes:        1 << 40,
		folders: winsys.Folders{
			ProgramFiles:   `C:\Program Files`,
			ProgramData:    `C:\ProgramData`,
			CommonPrograms: `C:\ProgramData\Microsoft\Windows\Start Menu\Programs`,
			CommonDesktop:  `C:\Users\Public\Desktop`,
			Temp:           `C:\Windows\Temp`,
		},
	}
}

// System 返回各接口都指向本内存实现的 winsys.System。
func (fake *Fake) System() winsys.System {
	return winsys.System{
		Services:  serviceFake{fake},
		Firewall:  firewallFake{fake},
		Registry:  registryFake{fake},
		Shortcuts: shortcutFake{fake},
		Processes: processFake{fake},
		Info:      infoFake{fake},
		Files:     fileFake{fake},
	}
}

// SetError 为 method 与 name 的组合注入错误，name 为空时匹配该方法的所有调用，传入 nil 清除。
func (fake *Fake) SetError(method string, name string, err error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err == nil {
		delete(fake.errors, errorKey{method: method, name: name})

		return
	}

	fake.errors[errorKey{method: method, name: name}] = err
}

// Calls 返回按调用顺序记录的调用副本，格式为"方法名 对象"，例如"service.stop desk-link"。
func (fake *Fake) Calls() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]string{}, fake.calls...)
}

// ResetCalls 清空调用记录，保留已有状态与注入的错误。
func (fake *Fake) ResetCalls() {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.calls = nil
}

// SeedService 预置一个已存在的服务，例如用户自己的 SunshineService。
func (fake *Fake) SeedService(spec winsys.ServiceSpec, state winsys.ServiceState) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.services[spec.Name] = serviceRecord{spec: spec, state: state}
}

// SeedFirewallRule 预置一条已存在的防火墙规则，例如 Tailscale 的规则。
func (fake *Fake) SeedFirewallRule(rule winsys.FirewallRule) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.firewallRules[rule.Name] = rule
}

// SeedUninstallEntry 预置一个已存在的卸载项。
func (fake *Fake) SeedUninstallEntry(entry winsys.UninstallEntry) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.uninstallEntries[entry.KeyName] = entry
}

// SeedUserRunValue 预置某个用户配置单元（如当前用户或某个 SID）Run 键下的一个登录项值。
func (fake *Fake) SeedUserRunValue(hiveName string, valueName string, command string) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if fake.userRunValues[hiveName] == nil {
		fake.userRunValues[hiveName] = map[string]string{}
	}

	fake.userRunValues[hiveName][valueName] = command
}

// SeedShortcut 预置一个已存在的快捷方式。
func (fake *Fake) SeedShortcut(shortcut winsys.Shortcut) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.shortcuts[shortcut.Path] = shortcut
}

// SeedProcess 预置一个正在运行的进程，TerminateUnderDir 会按目录结束它。
func (fake *Fake) SeedProcess(process winsys.ProcessInfo) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.processes = append(fake.processes, process)
}

// SetFolders 设置 Info.Folders 的返回值。
func (fake *Fake) SetFolders(folders winsys.Folders) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.folders = folders
}

// SetFreeBytes 设置 Info.FreeBytes 对任意路径的返回值。
func (fake *Fake) SetFreeBytes(freeBytes uint64) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.freeBytes = freeBytes
}

// SetUserAppDataDirs 设置 Info.UserAppDataDirs 的返回值。
func (fake *Fake) SetUserAppDataDirs(dirs []string) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.userAppDataDirs = append([]string{}, dirs...)
}

// SetUserWebViewDataDirs 设置 Info.UserWebViewDataDirs 的返回值。
func (fake *Fake) SetUserWebViewDataDirs(dirs []string) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	fake.webViewDataDirs = append([]string{}, dirs...)
}

// HasService 判断服务是否存在。
func (fake *Fake) HasService(name string) bool {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	_, found := fake.services[name]

	return found
}

// ServiceState 返回服务状态，服务不存在时返回 ServiceStateNotFound。
func (fake *Fake) ServiceState(name string) winsys.ServiceState {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	record, found := fake.services[name]
	if !found {
		return winsys.ServiceStateNotFound
	}

	return record.state
}

// ServiceSpec 返回服务当前的配置，第二个返回值表示服务是否存在。
func (fake *Fake) ServiceSpec(name string) (winsys.ServiceSpec, bool) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	record, found := fake.services[name]

	return record.spec, found
}

// ServiceNames 返回全部服务名，按字母序排列。
func (fake *Fake) ServiceNames() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	names := []string{}

	for name := range fake.services {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// FirewallNames 返回全部防火墙规则名，按字母序排列。
func (fake *Fake) FirewallNames() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	names := []string{}

	for name := range fake.firewallRules {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// FirewallRule 返回指定名称的防火墙规则，第二个返回值表示规则是否存在。
func (fake *Fake) FirewallRule(name string) (winsys.FirewallRule, bool) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	rule, found := fake.firewallRules[name]

	return rule, found
}

// UninstallEntry 返回指定键名的卸载项，第二个返回值表示卸载项是否存在。
func (fake *Fake) UninstallEntry(keyName string) (winsys.UninstallEntry, bool) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	entry, found := fake.uninstallEntries[keyName]

	return entry, found
}

// UserRunValue 返回某个用户配置单元 Run 键下的登录项值，第二个返回值表示该值是否存在。
func (fake *Fake) UserRunValue(hiveName string, valueName string) (string, bool) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	command, found := fake.userRunValues[hiveName][valueName]

	return command, found
}

// ShortcutPaths 返回全部快捷方式路径，按字母序排列。
func (fake *Fake) ShortcutPaths() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	paths := []string{}

	for path := range fake.shortcuts {
		paths = append(paths, path)
	}

	sort.Strings(paths)

	return paths
}

// Shortcut 返回指定路径的快捷方式，第二个返回值表示快捷方式是否存在。
func (fake *Fake) Shortcut(path string) (winsys.Shortcut, bool) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	shortcut, found := fake.shortcuts[path]

	return shortcut, found
}

// RunningProcesses 返回仍在运行的预置进程。
func (fake *Fake) RunningProcesses() []winsys.ProcessInfo {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]winsys.ProcessInfo{}, fake.processes...)
}

// RebootDeletePaths 返回按登记顺序记录的重启后删除路径。
func (fake *Fake) RebootDeletePaths() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]string{}, fake.rebootDeletePaths...)
}

// SecuredDataDirs 返回已调用 SecureDataDir 的目录。
func (fake *Fake) SecuredDataDirs() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	return append([]string{}, fake.securedDataDirs...)
}

// errServiceNotFound 构造服务不存在的错误。
func errServiceNotFound(name string) error {
	return fmt.Errorf("服务 %s 不存在", name)
}

// begin 记录一次调用并返回为其注入的错误，调用方需持有 mutex。
func (fake *Fake) begin(method string, name string) error {
	if name == "" {
		fake.calls = append(fake.calls, method)
	} else {
		fake.calls = append(fake.calls, method+" "+name)
	}

	if err, found := fake.errors[errorKey{method: method, name: name}]; found {
		return err
	}

	return fake.errors[errorKey{method: method}]
}

// serviceFake 实现 winsys.ServiceController。
type serviceFake struct {
	fake *Fake
}

// Query 返回服务状态，服务不存在时返回 ServiceStateNotFound 且无错误。
func (controller serviceFake) Query(name string) (winsys.ServiceStatus, error) {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodServiceQuery, name); err != nil {
		return winsys.ServiceStatus{}, err
	}

	record, found := fake.services[name]
	if !found {
		return winsys.ServiceStatus{State: winsys.ServiceStateNotFound}, nil
	}

	return winsys.ServiceStatus{State: record.state, BinaryPath: record.spec.BinaryPath, StartType: record.spec.StartType}, nil
}

// Create 创建已停止的服务并记录启动类型，同名服务已存在时返回 ErrServiceExists。
func (controller serviceFake) Create(spec winsys.ServiceSpec) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodServiceCreate, spec.Name); err != nil {
		return err
	}

	if _, found := fake.services[spec.Name]; found {
		return winsys.ErrServiceExists
	}

	fake.services[spec.Name] = serviceRecord{spec: spec, state: winsys.ServiceStateStopped}

	return nil
}

// UpdateConfig 替换已有服务的配置与启动类型，服务不存在时返回错误。
func (controller serviceFake) UpdateConfig(spec winsys.ServiceSpec) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodServiceUpdateConfig, spec.Name); err != nil {
		return err
	}

	record, found := fake.services[spec.Name]
	if !found {
		return errServiceNotFound(spec.Name)
	}

	record.spec = spec
	fake.services[spec.Name] = record

	return nil
}

// EnableRuntimeActivation 记录后台激活触发器，触发器已存在时返回 false。
func (controller serviceFake) EnableRuntimeActivation(name string) (bool, error) {
	return controller.setActivation(name, MethodServiceEnableActivation, true)
}

// DisableRuntimeActivation 移除已记录的后台激活触发器。
func (controller serviceFake) DisableRuntimeActivation(name string) error {
	_, err := controller.setActivation(name, MethodServiceDisableActivation, false)
	return err
}

func (controller serviceFake) setActivation(name string, method string, shouldEnable bool) (bool, error) {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(method, name); err != nil {
		return false, err
	}

	record, isFound := fake.services[name]
	if !isFound {
		return false, errServiceNotFound(name)
	}

	hasChanged := record.hasActivation != shouldEnable
	record.hasActivation = shouldEnable
	fake.services[name] = record

	return hasChanged, nil
}

// Start 把服务置为 running，服务不存在时返回错误。
func (controller serviceFake) Start(ctx context.Context, name string) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodServiceStart, name); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	record, found := fake.services[name]
	if !found {
		return errServiceNotFound(name)
	}

	record.state = winsys.ServiceStateRunning
	fake.services[name] = record

	return nil
}

// Stop 把服务置为 stopped，服务不存在时返回 nil。
func (controller serviceFake) Stop(ctx context.Context, name string) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodServiceStop, name); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	record, found := fake.services[name]
	if !found {
		return nil
	}

	record.state = winsys.ServiceStateStopped
	fake.services[name] = record

	return nil
}

// Delete 移除服务，服务不存在时返回 nil，不影响其他服务。
func (controller serviceFake) Delete(ctx context.Context, name string) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodServiceDelete, name); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	delete(fake.services, name)

	return nil
}

// firewallFake 实现 winsys.FirewallController。
type firewallFake struct {
	fake *Fake
}

// Add 添加规则，同名规则被覆盖。
func (controller firewallFake) Add(rule winsys.FirewallRule) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodFirewallAdd, rule.Name); err != nil {
		return err
	}

	fake.firewallRules[rule.Name] = rule

	return nil
}

// ListNames 返回名称以 prefix 开头的规则名，前缀比较不区分大小写，结果按字母序排列。
func (controller firewallFake) ListNames(prefix string) ([]string, error) {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodFirewallList, prefix); err != nil {
		return nil, err
	}

	lowerPrefix := strings.ToLower(prefix)
	names := []string{}

	for name := range fake.firewallRules {
		if strings.HasPrefix(strings.ToLower(name), lowerPrefix) {
			names = append(names, name)
		}
	}

	sort.Strings(names)

	return names, nil
}

// Delete 删除规则，规则不存在时返回 nil。
func (controller firewallFake) Delete(name string) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodFirewallDelete, name); err != nil {
		return err
	}

	delete(fake.firewallRules, name)

	return nil
}

// registryFake 实现 winsys.RegistryController。
type registryFake struct {
	fake *Fake
}

// WriteUninstallEntry 写入卸载项，同键名的卸载项被覆盖。
func (controller registryFake) WriteUninstallEntry(entry winsys.UninstallEntry) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodRegistryWrite, entry.KeyName); err != nil {
		return err
	}

	fake.uninstallEntries[entry.KeyName] = entry

	return nil
}

// ReadUninstallEntry 读取卸载项，不存在时第二个返回值为 false。
func (controller registryFake) ReadUninstallEntry(keyName string) (winsys.UninstallEntry, bool, error) {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodRegistryRead, keyName); err != nil {
		return winsys.UninstallEntry{}, false, err
	}

	entry, found := fake.uninstallEntries[keyName]

	return entry, found, nil
}

// DeleteUninstallEntry 删除卸载项，不存在时返回 nil。
func (controller registryFake) DeleteUninstallEntry(keyName string) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodRegistryDelete, keyName); err != nil {
		return err
	}

	delete(fake.uninstallEntries, keyName)

	return nil
}

// DeleteUserRunValue 删除全部用户配置单元 Run 键下名为 name 的值，不存在时返回 nil。
func (controller registryFake) DeleteUserRunValue(name string) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodRegistryDeleteRun, name); err != nil {
		return err
	}

	for _, values := range fake.userRunValues {
		delete(values, name)
	}

	return nil
}

// shortcutFake 实现 winsys.ShortcutController。
type shortcutFake struct {
	fake *Fake
}

// Create 记录快捷方式，同路径的快捷方式被覆盖。
func (controller shortcutFake) Create(shortcut winsys.Shortcut) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodShortcutCreate, shortcut.Path); err != nil {
		return err
	}

	fake.shortcuts[shortcut.Path] = shortcut

	return nil
}

// Delete 删除快捷方式，不存在时返回 nil。
func (controller shortcutFake) Delete(path string) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodShortcutDelete, path); err != nil {
		return err
	}

	delete(fake.shortcuts, path)

	return nil
}

// processFake 实现 winsys.ProcessController。
type processFake struct {
	fake *Fake
}

// TerminateUnderDir 结束预置进程中映像位于 dir 下的进程并返回它们。
func (controller processFake) TerminateUnderDir(ctx context.Context, dir string) ([]winsys.ProcessInfo, error) {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodProcessTerminate, dir); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	terminated := []winsys.ProcessInfo{}
	remaining := []winsys.ProcessInfo{}

	for _, process := range fake.processes {
		if winsys.IsPathUnderDir(process.ImagePath, dir) {
			terminated = append(terminated, process)

			continue
		}

		remaining = append(remaining, process)
	}

	fake.processes = remaining

	return terminated, nil
}

// infoFake 实现 winsys.SystemInfo。
type infoFake struct {
	fake *Fake
}

// Folders 返回预置的系统目录。
func (controller infoFake) Folders() (winsys.Folders, error) {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodInfoFolders, ""); err != nil {
		return winsys.Folders{}, err
	}

	return fake.folders, nil
}

// FreeBytes 返回预置的可用字节数，与路径无关。
func (controller infoFake) FreeBytes(path string) (uint64, error) {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodInfoFreeBytes, path); err != nil {
		return 0, err
	}

	return fake.freeBytes, nil
}

// UserAppDataDirs 返回预置的用户配置目录。
func (controller infoFake) UserAppDataDirs() ([]string, error) {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodInfoUserAppDataDirs, ""); err != nil {
		return nil, err
	}

	return append([]string{}, fake.userAppDataDirs...), nil
}

// UserWebViewDataDirs 返回预置的 WebView2 用户数据目录。
func (controller infoFake) UserWebViewDataDirs() ([]string, error) {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodInfoUserWebViewDataDirs, ""); err != nil {
		return nil, err
	}

	return append([]string{}, fake.webViewDataDirs...), nil
}

// fileFake 实现 winsys.FileController。
type fileFake struct {
	fake *Fake
}

// ScheduleDeleteOnReboot 按登记顺序记录路径。
func (controller fileFake) ScheduleDeleteOnReboot(path string) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodFileScheduleDelete, path); err != nil {
		return err
	}

	fake.rebootDeletePaths = append(fake.rebootDeletePaths, path)

	return nil
}

// SecureDataDir 记录被保护的目录。
func (controller fileFake) SecureDataDir(path string) error {
	fake := controller.fake
	fake.mutex.Lock()
	defer fake.mutex.Unlock()

	if err := fake.begin(MethodFileSecureDataDir, path); err != nil {
		return err
	}

	fake.securedDataDirs = append(fake.securedDataDirs, path)

	return nil
}
