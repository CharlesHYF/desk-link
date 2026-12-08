// 通过 user32 与 kernel32 读写 Windows 剪贴板的 Unicode 文本与 PNG 图片
// 创建日期：2026-12-08
// 修改日期：2026-12-08

//go:build windows

package clipboard

import (
	"errors"
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 剪贴板格式编号与全局内存标志，取值来自 Windows SDK。
const (
	formatDIB         = 8
	formatUnicodeText = 13
	formatDIBV5       = 17
	memoryMoveable    = 0x0002
)

// 打开剪贴板被其他进程占用时的重试次数与间隔。
const (
	openRetryCount    = 10
	openRetryInterval = 10 * time.Millisecond
)

// pngFormatName 是浏览器与图像软件通用的 PNG 剪贴板注册格式名。
const pngFormatName = "PNG"

var (
	user32                         = windows.NewLazySystemDLL("user32.dll")
	kernel32                       = windows.NewLazySystemDLL("kernel32.dll")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	procRegisterClipboardFormat    = user32.NewProc("RegisterClipboardFormatW")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalSize                 = kernel32.NewProc("GlobalSize")
)

// errOpenClipboard 表示重试后仍无法打开剪贴板。
var errOpenClipboard = errors.New("打开剪贴板失败")

// win32Access 是基于 Win32 剪贴板接口的 Access 实现。
type win32Access struct {
	pngFormat uintptr
}

// NewSystemAccess 创建读写 Windows 剪贴板的 Access。
func NewSystemAccess() (Access, error) {
	name, err := windows.UTF16PtrFromString(pngFormatName)

	if err != nil {
		return nil, fmt.Errorf("转换格式名失败: %w", err)
	}

	format, _, callErr := procRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(name)))

	if format == 0 {
		return nil, fmt.Errorf("注册 PNG 剪贴板格式失败: %w", callErr)
	}

	return win32Access{pngFormat: format}, nil
}

// GetChangeCount 读取 GetClipboardSequenceNumber。
func (win32Access) GetChangeCount() int64 {
	sequence, _, _ := procGetClipboardSequenceNumber.Call()

	return int64(sequence)
}

// ReadText 读取 CF_UNICODETEXT 并转换为 UTF-8。
func (access win32Access) ReadText() (string, bool, error) {
	var text string
	var isFound bool

	err := withClipboard(func() error {
		available, _, _ := procIsClipboardFormatAvailable.Call(formatUnicodeText)

		if available == 0 {
			return nil
		}

		content, readErr := readFormat(formatUnicodeText)

		if readErr != nil {
			return readErr
		}

		units := make([]uint16, 0, len(content)/2)

		for index := 0; index+1 < len(content); index += 2 {
			unit := uint16(content[index]) | uint16(content[index+1])<<8

			if unit == 0 {
				break
			}

			units = append(units, unit)
		}

		text = windows.UTF16ToString(units)
		isFound = true

		return nil
	})

	return text, isFound, err
}

// ReadPNG 优先读取注册格式 PNG，只有 CF_DIBV5 或 CF_DIB 时转换为 PNG。
func (access win32Access) ReadPNG() ([]byte, bool, error) {
	var content []byte
	var isFound bool

	err := withClipboard(func() error {
		available, _, _ := procIsClipboardFormatAvailable.Call(access.pngFormat)

		if available != 0 {
			pngContent, readErr := readFormat(access.pngFormat)

			if readErr != nil {
				return readErr
			}

			content = pngContent
			isFound = true

			return nil
		}

		for _, format := range []uintptr{formatDIBV5, formatDIB} {
			isDIBAvailable, _, _ := procIsClipboardFormatAvailable.Call(format)

			if isDIBAvailable == 0 {
				continue
			}

			dib, readErr := readFormat(format)

			if readErr != nil {
				return readErr
			}

			converted, convertErr := ConvertDIBToPNG(dib)

			if convertErr != nil {
				continue
			}

			content = converted
			isFound = true

			return nil
		}

		return nil
	})

	return content, isFound, err
}

// WriteText 清空剪贴板后写入 CF_UNICODETEXT。
func (win32Access) WriteText(text string) error {
	units, err := windows.UTF16FromString(text)

	if err != nil {
		return fmt.Errorf("转换文本失败: %w", err)
	}

	content := make([]byte, len(units)*2)

	for index, unit := range units {
		content[index*2] = byte(unit)
		content[index*2+1] = byte(unit >> 8)
	}

	return withClipboard(func() error {
		_, _, _ = procEmptyClipboard.Call()

		return writeFormat(formatUnicodeText, content)
	})
}

// WritePNG 清空剪贴板后同时写入 PNG 与 CF_DIB，便于不识别 PNG 的软件粘贴。
func (access win32Access) WritePNG(content []byte) error {
	dib, err := ConvertPNGToDIB(content)

	if err != nil {
		return err
	}

	return withClipboard(func() error {
		_, _, _ = procEmptyClipboard.Call()

		if writeErr := writeFormat(access.pngFormat, content); writeErr != nil {
			return writeErr
		}

		return writeFormat(formatDIB, dib)
	})
}

// withClipboard 在锁定系统线程的前提下打开剪贴板执行 action 后关闭。
func withClipboard(action func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	isOpened := false

	for attempt := 0; attempt < openRetryCount; attempt++ {
		opened, _, _ := procOpenClipboard.Call(0)

		if opened != 0 {
			isOpened = true

			break
		}

		time.Sleep(openRetryInterval)
	}

	if !isOpened {
		return errOpenClipboard
	}

	defer procCloseClipboard.Call()

	return action()
}

// readFormat 复制指定格式的剪贴板数据，调用方必须已打开剪贴板。
func readFormat(format uintptr) ([]byte, error) {
	handle, _, _ := procGetClipboardData.Call(format)

	if handle == 0 {
		return nil, errors.New("读取剪贴板数据失败")
	}

	size, _, _ := procGlobalSize.Call(handle)
	pointer, _, _ := procGlobalLock.Call(handle)

	if pointer == 0 {
		return nil, errors.New("锁定剪贴板内存失败")
	}

	defer procGlobalUnlock.Call(handle)

	content := make([]byte, size)
	copy(content, unsafe.Slice((*byte)(pointerFromAddress(pointer)), size))

	return content, nil
}

// writeFormat 分配全局内存并交给剪贴板，调用方必须已打开剪贴板。
func writeFormat(format uintptr, content []byte) error {
	handle, _, _ := procGlobalAlloc.Call(memoryMoveable, uintptr(len(content)))

	if handle == 0 {
		return errors.New("分配剪贴板内存失败")
	}

	pointer, _, _ := procGlobalLock.Call(handle)

	if pointer == 0 {
		return errors.New("锁定剪贴板内存失败")
	}

	copy(unsafe.Slice((*byte)(pointerFromAddress(pointer)), len(content)), content)
	_, _, _ = procGlobalUnlock.Call(handle)

	result, _, _ := procSetClipboardData.Call(format, handle)

	if result == 0 {
		return errors.New("写入剪贴板数据失败")
	}

	return nil
}

// pointerFromAddress 把 GlobalLock 返回的地址转换为指针。
func pointerFromAddress(address uintptr) unsafe.Pointer {
	// SAFETY: 地址来自 GlobalLock 锁定的系统全局内存，解锁前一直有效且不会被回收。
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

// init 注册 Windows 下载文件夹的获取方式。
func init() {
	getKnownDownloadsDir = queryKnownDownloadsDir
}

// queryKnownDownloadsDir 通过 SHGetKnownFolderPath 查询 Downloads 已知文件夹，跟随用户迁移后的位置。
func queryKnownDownloadsDir() (string, error) {
	downloads, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, windows.KF_FLAG_DEFAULT)

	if err != nil {
		return "", fmt.Errorf("查询下载文件夹失败: %w", err)
	}

	return downloads, nil
}
