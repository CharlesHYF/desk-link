// 在 HKLM 的 64 位视图读写"应用和功能"卸载项注册表，并删除用户级登录项的 Run 值
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package winsys

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// uninstallStringValueNames 是读取卸载项时需要还原的字符串值名。
var uninstallStringValueNames = []string{
	uninstallValueDisplayName,
	uninstallValueDisplayVersion,
	uninstallValueDisplayIcon,
	uninstallValuePublisher,
	uninstallValueUninstallString,
	uninstallValueInstallLocation,
}

// registryController 读写卸载项注册表。
type registryController struct{}

// newRegistryController 创建 Windows 注册表控制器。
func newRegistryController() *registryController {
	return &registryController{}
}

// WriteUninstallEntry 校验卸载项后创建注册表键并写入全部值。
func (registryController) WriteUninstallEntry(entry UninstallEntry) error {
	if err := validateUninstallEntry(entry); err != nil {
		return err
	}

	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, UninstallRegistryPath+`\`+entry.KeyName, registry.SET_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return fmt.Errorf("创建卸载项 %s 失败: %w", entry.KeyName, mapAccessDenied(err))
	}
	defer key.Close()

	values := buildUninstallValues(entry)

	for name, value := range values.Strings {
		if err := key.SetStringValue(name, value); err != nil {
			return fmt.Errorf("写入卸载项值 %s 失败: %w", name, mapAccessDenied(err))
		}
	}

	for name, value := range values.DWords {
		if err := key.SetDWordValue(name, value); err != nil {
			return fmt.Errorf("写入卸载项值 %s 失败: %w", name, mapAccessDenied(err))
		}
	}

	return nil
}

// ReadUninstallEntry 读取卸载项，键不存在时返回 false。
func (registryController) ReadUninstallEntry(keyName string) (UninstallEntry, bool, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, UninstallRegistryPath+`\`+keyName, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if errors.Is(err, registry.ErrNotExist) {
		return UninstallEntry{}, false, nil
	}

	if err != nil {
		return UninstallEntry{}, false, fmt.Errorf("打开卸载项 %s 失败: %w", keyName, mapAccessDenied(err))
	}
	defer key.Close()

	values := uninstallValues{
		Strings: map[string]string{},
		DWords:  map[string]uint32{},
	}

	for _, name := range uninstallStringValueNames {
		value, _, err := key.GetStringValue(name)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}

		if err != nil {
			return UninstallEntry{}, false, fmt.Errorf("读取卸载项值 %s 失败: %w", name, err)
		}

		values.Strings[name] = value
	}

	estimatedSize, _, err := key.GetIntegerValue(uninstallValueEstimatedSize)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return UninstallEntry{}, false, fmt.Errorf("读取卸载项值 %s 失败: %w", uninstallValueEstimatedSize, err)
	}

	values.DWords[uninstallValueEstimatedSize] = uint32(estimatedSize)

	return parseUninstallValues(keyName, values), true, nil
}

// DeleteUninstallEntry 打开 64 位视图的卸载父键后删除子键，键不存在时返回 nil。
func (registryController) DeleteUninstallEntry(keyName string) error {
	if err := validateUninstallEntry(UninstallEntry{KeyName: keyName, DisplayName: keyName}); err != nil {
		return err
	}

	parent, err := registry.OpenKey(registry.LOCAL_MACHINE, UninstallRegistryPath, registry.ALL_ACCESS|registry.WOW64_64KEY)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("打开卸载项父键失败: %w", mapAccessDenied(err))
	}
	defer parent.Close()

	err = registry.DeleteKey(parent, keyName)

	if err != nil && !errors.Is(err, registry.ErrNotExist) && !errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
		return fmt.Errorf("删除卸载项 %s 失败: %w", keyName, mapAccessDenied(err))
	}

	return nil
}

// DeleteUserRunValue 删除当前用户与 HKEY_USERS 下各已加载用户配置单元的 Run 值，单个配置单元失败时继续处理其余并汇总错误。
func (registryController) DeleteUserRunValue(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("登录项值名不能为空")
	}

	var failures []error

	err := deleteRunValueUnder(registry.CURRENT_USER, UserRunRegistryPath, name)
	if err != nil {
		failures = append(failures, fmt.Errorf("删除当前用户登录项 %s 失败: %w", name, err))
	}

	hiveNames, err := listLoadedUserHiveNames()
	if err != nil {
		failures = append(failures, err)
	}

	for _, hiveName := range hiveNames {
		err := deleteRunValueUnder(registry.USERS, hiveName+`\`+UserRunRegistryPath, name)
		if err != nil {
			failures = append(failures, fmt.Errorf("删除用户 %s 的登录项 %s 失败: %w", hiveName, name, err))
		}
	}

	return errors.Join(failures...)
}

// listLoadedUserHiveNames 列出 HKEY_USERS 下已加载的本地与域用户配置单元名。
func listLoadedUserHiveNames() ([]string, error) {
	usersKey, err := registry.OpenKey(registry.USERS, "", registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil, fmt.Errorf("打开 HKEY_USERS 失败: %w", mapAccessDenied(err))
	}
	defer usersKey.Close()

	subKeyNames, err := usersKey.ReadSubKeyNames(-1)
	if err != nil {
		return nil, fmt.Errorf("枚举 HKEY_USERS 失败: %w", err)
	}

	hiveNames := make([]string, 0, len(subKeyNames))

	for _, subKeyName := range subKeyNames {
		if !isLoadedUserHiveName(subKeyName) {
			continue
		}

		hiveNames = append(hiveNames, subKeyName)
	}

	return hiveNames, nil
}

// deleteRunValueUnder 删除 root 下 keyPath 键中的 name 值，键或值不存在时返回 nil。
func deleteRunValueUnder(root registry.Key, keyPath string, name string) error {
	key, err := registry.OpenKey(root, keyPath, registry.SET_VALUE)
	if isRegistryNotFound(err) {
		return nil
	}

	if err != nil {
		return mapAccessDenied(err)
	}
	defer key.Close()

	err = key.DeleteValue(name)
	if err != nil && !isRegistryNotFound(err) {
		return mapAccessDenied(err)
	}

	return nil
}

// isRegistryNotFound 判断错误是否表示注册表键或值不存在。
func isRegistryNotFound(err error) bool {
	return errors.Is(err, registry.ErrNotExist) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND)
}
