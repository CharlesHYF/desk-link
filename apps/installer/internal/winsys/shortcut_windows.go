// 通过 WScript.Shell COM 对象创建与删除 .lnk 快捷方式
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package winsys

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

const (
	// shellProgID 是 WScript.Shell COM 对象的 ProgID。
	shellProgID = "WScript.Shell"
	// shortcutDirPermission 是创建快捷方式父目录时的权限位。
	shortcutDirPermission = 0o755
)

// shortcutController 管理 .lnk 快捷方式。
type shortcutController struct{}

// newShortcutController 创建 Windows 快捷方式控制器。
func newShortcutController() *shortcutController {
	return &shortcutController{}
}

// Create 创建快捷方式，父目录不存在时先创建，同路径已有快捷方式时覆盖。
func (shortcutController) Create(shortcut Shortcut) error {
	if err := os.MkdirAll(filepath.Dir(shortcut.Path), shortcutDirPermission); err != nil {
		return fmt.Errorf("创建快捷方式目录失败: %w", err)
	}

	return withCOM(func() error {
		shellUnknown, err := oleutil.CreateObject(shellProgID)
		if err != nil {
			return fmt.Errorf("创建 WScript.Shell 对象失败: %w", err)
		}
		defer shellUnknown.Release()

		shell, err := shellUnknown.QueryInterface(ole.IID_IDispatch)
		if err != nil {
			return fmt.Errorf("获取 WScript.Shell 接口失败: %w", err)
		}
		defer shell.Release()

		linkVariant, err := oleutil.CallMethod(shell, "CreateShortcut", shortcut.Path)
		if err != nil {
			return fmt.Errorf("创建快捷方式对象 %s 失败: %w", shortcut.Path, err)
		}
		defer linkVariant.Clear()

		link := linkVariant.ToIDispatch()

		properties := []struct {
			name  string
			value string
		}{
			{"TargetPath", shortcut.TargetPath},
			{"Arguments", shortcut.Arguments},
			{"WorkingDirectory", shortcut.WorkingDir},
			{"IconLocation", shortcut.IconPath},
			{"Description", shortcut.Description},
		}

		for _, property := range properties {
			if property.value == "" {
				continue
			}

			if _, err := oleutil.PutProperty(link, property.name, property.value); err != nil {
				return fmt.Errorf("设置快捷方式属性 %s 失败: %w", property.name, err)
			}
		}

		if _, err := oleutil.CallMethod(link, "Save"); err != nil {
			return fmt.Errorf("保存快捷方式 %s 失败: %w", shortcut.Path, mapAccessDenied(err))
		}

		return nil
	})
}

// Delete 删除快捷方式文件，文件不存在时返回 nil。
func (shortcutController) Delete(path string) error {
	err := os.Remove(path)

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("删除快捷方式 %s 失败: %w", path, err)
	}

	return nil
}
