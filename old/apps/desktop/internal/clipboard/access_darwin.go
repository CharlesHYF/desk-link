// 通过 NSPasteboard 读写 macOS 剪贴板的纯文本与 PNG 图片
// 创建日期：2026-12-08
// 修改日期：2026-12-08

//go:build darwin

package clipboard

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
*/
/*
#include <stdlib.h>
#include <string.h>
static long desklinkChangeCount(void) { @autoreleasepool { return (long)[[NSPasteboard generalPasteboard] changeCount]; } }
*/
/*
static void *desklinkCopyBytes(NSData *content, int *length) { *length = (int)[content length]; void *buffer = malloc(*length > 0 ? *length : 1); memcpy(buffer, [content bytes], *length); return buffer; }
static void *desklinkReadText(int *length) { @autoreleasepool { NSString *text = [[NSPasteboard generalPasteboard] stringForType:NSPasteboardTypeString]; if (text == nil) { return NULL; } return desklinkCopyBytes([text dataUsingEncoding:NSUTF8StringEncoding], length); } }
static void *desklinkReadPNG(int *length) { @autoreleasepool { NSData *content = [[NSPasteboard generalPasteboard] dataForType:NSPasteboardTypePNG]; if (content == nil) { return NULL; } return desklinkCopyBytes(content, length); } }
*/
/*
static int desklinkWriteText(const char *bytes, int length) { @autoreleasepool { NSString *text = [[NSString alloc] initWithBytes:bytes length:length encoding:NSUTF8StringEncoding]; if (text == nil) { return 0; } NSPasteboard *board = [NSPasteboard generalPasteboard]; [board clearContents]; return [board setString:text forType:NSPasteboardTypeString] ? 1 : 0; } }
static int desklinkWritePNG(const void *bytes, int length) { @autoreleasepool { NSData *content = [NSData dataWithBytes:bytes length:length]; NSPasteboard *board = [NSPasteboard generalPasteboard]; [board clearContents]; return [board setData:content forType:NSPasteboardTypePNG] ? 1 : 0; } }
*/
import "C"

import (
	"errors"
	"unsafe"
)

// errWriteFailed 表示系统拒绝写入剪贴板。
var errWriteFailed = errors.New("写入剪贴板失败")

// pasteboardAccess 是基于 NSPasteboard 的 Access 实现。
type pasteboardAccess struct{}

// NewSystemAccess 创建读写 macOS 通用剪贴板的 Access。
func NewSystemAccess() (Access, error) {
	return pasteboardAccess{}, nil
}

// GetChangeCount 读取 NSPasteboard 的 changeCount。
func (pasteboardAccess) GetChangeCount() int64 {
	return int64(C.desklinkChangeCount())
}

// ReadText 读取 public.utf8-plain-text 内容。
func (pasteboardAccess) ReadText() (string, bool, error) {
	var length C.int
	buffer := C.desklinkReadText(&length)

	if buffer == nil {
		return "", false, nil
	}

	defer C.free(buffer)

	return C.GoStringN((*C.char)(buffer), length), true, nil
}

// ReadPNG 读取 public.png 内容。
func (pasteboardAccess) ReadPNG() ([]byte, bool, error) {
	var length C.int
	buffer := C.desklinkReadPNG(&length)

	if buffer == nil {
		return nil, false, nil
	}

	defer C.free(buffer)

	return C.GoBytes(buffer, length), true, nil
}

// WriteText 清空剪贴板后写入纯文本。
func (pasteboardAccess) WriteText(text string) error {
	content := []byte(text + "\x00")

	if C.desklinkWriteText((*C.char)(unsafe.Pointer(&content[0])), C.int(len(text))) == 0 {
		return errWriteFailed
	}

	return nil
}

// WritePNG 清空剪贴板后写入 PNG 图片。
func (pasteboardAccess) WritePNG(content []byte) error {
	if len(content) == 0 {
		return errWriteFailed
	}

	if C.desklinkWritePNG(unsafe.Pointer(&content[0]), C.int(len(content))) == 0 {
		return errWriteFailed
	}

	return nil
}
