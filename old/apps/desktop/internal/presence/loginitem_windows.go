//go:build windows

// Windows 登录项注册器，读写当前用户 HKCU Run 键
// 创建日期：2026-12-08
// 修改日期：2026-12-12

package presence

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// runKeyPath 是当前用户的开机启动项注册表路径。
const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// registryRunStore 用 HKCU 注册表实现 RunValueStore。
type registryRunStore struct{}

// NewLoginItemRegistrar 创建写入 HKCU Run 键的注册器。
func NewLoginItemRegistrar() (LoginItemRegistrar, error) {
	return RunKeyRegistrar{Store: registryRunStore{}}, nil
}

// GetRunValue 读取 Run 键下的字符串值，键或值不存在时第二个返回值为 false。
func (registryRunStore) GetRunValue(name string) (string, bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)

	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}

	if err != nil {
		return "", false, fmt.Errorf("打开 Run 键失败: %w", err)
	}

	defer key.Close()

	value, _, err := key.GetStringValue(name)

	if errors.Is(err, registry.ErrNotExist) {
		return "", false, nil
	}

	if err != nil {
		return "", false, fmt.Errorf("读取 Run 值 %s 失败: %w", name, err)
	}

	return value, true, nil
}

// SetRunValue 写入 Run 键下的字符串值，键不存在时创建。
func (registryRunStore) SetRunValue(name string, value string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)

	if err != nil {
		return fmt.Errorf("创建 Run 键失败: %w", err)
	}

	defer key.Close()

	if err := key.SetStringValue(name, value); err != nil {
		return fmt.Errorf("写入 Run 值 %s 失败: %w", name, err)
	}

	return nil
}

// DeleteRunValue 删除 Run 键下的值，键或值不存在时返回 nil。
func (registryRunStore) DeleteRunValue(name string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)

	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("打开 Run 键失败: %w", err)
	}

	defer key.Close()

	if err := key.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("删除 Run 值 %s 失败: %w", name, err)
	}

	return nil
}
