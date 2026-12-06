// 在 HKLM 的 64 位视图读写"应用和功能"卸载项注册表
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package winsys

import (
	"errors"
	"fmt"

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
