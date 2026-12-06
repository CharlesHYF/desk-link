// 通过 IShellLinkW 与 IPersistFile 创建和删除 .lnk 快捷方式
// 创建日期：2026-12-04
// 修改日期：2026-12-06

package winsys

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

const (
	// shortcutDirPermission 是创建快捷方式父目录时的权限位。
	shortcutDirPermission = 0o755
	// comInprocServerContext 是 CLSCTX_INPROC_SERVER，要求在当前进程内创建 COM 对象。
	comInprocServerContext = 0x1
	// comAccessDeniedResult 是 E_ACCESSDENIED 的 HRESULT。
	comAccessDeniedResult = 0x80070005
	// comVtableCapacity 是 vtable 视图的槽位数，大于 IShellLinkW 的 21 个方法。
	comVtableCapacity = 32
	// persistFileSaveRemember 是 IPersistFile.Save 的 fRemember 参数，TRUE 表示保存后以该路径为当前文件。
	persistFileSaveRemember = 1
)

const (
	// comMethodQueryInterface 是 IUnknown::QueryInterface 在 vtable 中的下标。
	comMethodQueryInterface = 0
	// comMethodRelease 是 IUnknown::Release 在 vtable 中的下标。
	comMethodRelease = 2
	// shellLinkMethodSetDescription 是 IShellLinkW::SetDescription 在 vtable 中的下标。
	shellLinkMethodSetDescription = 7
	// shellLinkMethodSetWorkingDirectory 是 IShellLinkW::SetWorkingDirectory 在 vtable 中的下标。
	shellLinkMethodSetWorkingDirectory = 9
	// shellLinkMethodSetArguments 是 IShellLinkW::SetArguments 在 vtable 中的下标。
	shellLinkMethodSetArguments = 11
	// shellLinkMethodSetIconLocation 是 IShellLinkW::SetIconLocation 在 vtable 中的下标。
	shellLinkMethodSetIconLocation = 17
	// shellLinkMethodSetPath 是 IShellLinkW::SetPath 在 vtable 中的下标。
	shellLinkMethodSetPath = 20
	// persistFileMethodSave 是 IPersistFile::Save 在 vtable 中的下标。
	persistFileMethodSave = 6
)

var (
	// clsidShellLink 是 ShellLink 组件的 CLSID。
	clsidShellLink = windows.GUID{Data1: 0x00021401, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	// iidShellLinkW 是 IShellLinkW 接口的 IID。
	iidShellLinkW = windows.GUID{Data1: 0x000214F9, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	// iidPersistFile 是 IPersistFile 接口的 IID。
	iidPersistFile = windows.GUID{Data1: 0x0000010B, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}

	// procCoCreateInstance 是 ole32 的 CoCreateInstance 入口。
	procCoCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
)

// comObject 是 COM 接口指针的内存布局，首个字段指向 vtable。
type comObject struct {
	vtable *[comVtableCapacity]uintptr
}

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
		link, err := createShellLink()
		if err != nil {
			return err
		}
		defer releaseComObject(link)

		if err := applyShortcutFields(link, shortcut); err != nil {
			return err
		}

		persist, err := queryPersistFile(link)
		if err != nil {
			return err
		}
		defer releaseComObject(persist)

		if err := callTextMethod(persist, persistFileMethodSave, shortcut.Path, persistFileSaveRemember); err != nil {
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

// applyShortcutFields 把快捷方式的非空字段写入 IShellLinkW 对象。
func applyShortcutFields(link *comObject, shortcut Shortcut) error {
	textFields := []struct {
		name   string
		method int
		value  string
	}{
		{"TargetPath", shellLinkMethodSetPath, shortcut.TargetPath},
		{"Arguments", shellLinkMethodSetArguments, shortcut.Arguments},
		{"WorkingDirectory", shellLinkMethodSetWorkingDirectory, shortcut.WorkingDir},
		{"Description", shellLinkMethodSetDescription, shortcut.Description},
	}

	for _, field := range textFields {
		if field.value == "" {
			continue
		}

		if err := callTextMethod(link, field.method, field.value, 0); err != nil {
			return fmt.Errorf("设置快捷方式属性 %s 失败: %w", field.name, err)
		}
	}

	if shortcut.IconPath == "" {
		return nil
	}

	iconPath, iconIndex := parseIconLocation(shortcut.IconPath)

	if err := callTextMethod(link, shellLinkMethodSetIconLocation, iconPath, iconIndex); err != nil {
		return fmt.Errorf("设置快捷方式属性 IconLocation 失败: %w", err)
	}

	return nil
}

// parseIconLocation 把 "路径,索引" 形式的图标位置拆为路径与图标索引，无有效索引时索引为 0。
func parseIconLocation(iconLocation string) (string, int) {
	commaIndex := strings.LastIndex(iconLocation, ",")
	if commaIndex < 0 {
		return iconLocation, 0
	}

	iconIndex, err := strconv.Atoi(strings.TrimSpace(iconLocation[commaIndex+1:]))
	if err != nil {
		return iconLocation, 0
	}

	return iconLocation[:commaIndex], iconIndex
}

// createShellLink 在当前进程内创建 ShellLink 组件并返回 IShellLinkW 接口。
func createShellLink() (*comObject, error) {
	var link *comObject

	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)),
		0,
		comInprocServerContext,
		uintptr(unsafe.Pointer(&iidShellLinkW)),
		uintptr(unsafe.Pointer(&link)),
	)

	if err := checkHResult(hr); err != nil {
		return nil, fmt.Errorf("创建 ShellLink 对象失败: %w", err)
	}

	return link, nil
}

// queryPersistFile 从 IShellLinkW 对象获取 IPersistFile 接口。
func queryPersistFile(link *comObject) (*comObject, error) {
	var persist *comObject

	hr := invokeComMethod(
		link,
		comMethodQueryInterface,
		uintptr(unsafe.Pointer(&iidPersistFile)),
		uintptr(unsafe.Pointer(&persist)),
	)

	if err := checkHResult(hr); err != nil {
		return nil, fmt.Errorf("获取 IPersistFile 接口失败: %w", err)
	}

	return persist, nil
}

// releaseComObject 释放 COM 接口引用。
func releaseComObject(object *comObject) {
	if object == nil {
		return
	}

	invokeComMethod(object, comMethodRelease)
}

// callTextMethod 调用以一个宽字符串和一个整数为参数的接口方法，并把失败的 HRESULT 转为错误。
func callTextMethod(object *comObject, method int, text string, number int) error {
	textPointer, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return fmt.Errorf("转换字符串 %q 失败: %w", text, err)
	}

	hr := invokeComMethod(object, method, uintptr(unsafe.Pointer(textPointer)), uintptr(number))
	runtime.KeepAlive(textPointer)

	return checkHResult(hr)
}

// invokeComMethod 按 vtable 下标调用接口方法，对象指针作为首个参数，返回 HRESULT。
// 由 uintptrescapes 保证调用处转为 uintptr 的出参变量分配在堆上，避免栈增长后指针失效。
//
//go:uintptrescapes
func invokeComMethod(object *comObject, method int, arguments ...uintptr) uintptr {
	callArguments := make([]uintptr, 0, len(arguments)+1)
	callArguments = append(callArguments, uintptr(unsafe.Pointer(object)))
	callArguments = append(callArguments, arguments...)

	hr, _, _ := syscall.SyscallN(object.vtable[method], callArguments...)
	runtime.KeepAlive(object)

	return hr
}

// checkHResult 检查 HRESULT，失败时返回 ole.OleError，E_ACCESSDENIED 额外携带 ERROR_ACCESS_DENIED 以便 mapAccessDenied 识别。
func checkHResult(hr uintptr) error {
	result := uint32(hr)
	if int32(result) >= 0 {
		return nil
	}

	oleError := ole.NewError(uintptr(result))
	if result == comAccessDeniedResult {
		return fmt.Errorf("%w: %w", windows.ERROR_ACCESS_DENIED, oleError)
	}

	return oleError
}
