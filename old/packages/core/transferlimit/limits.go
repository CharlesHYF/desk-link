// 剪贴板与文件传输的大小、数量与时间限额常量及剪贴板大小校验
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package transferlimit

import (
	"errors"
	"time"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

const (
	// MaxClipboardTextBytes 是剪贴板纯文本的大小上限。
	MaxClipboardTextBytes = 1 << 20
	// MaxClipboardPNGBytes 是剪贴板 PNG 图片的大小上限。
	MaxClipboardPNGBytes = 16 << 20
	// MaxFilesPerTransfer 是单次传输允许的文件数量上限。
	MaxFilesPerTransfer = 1000
	// FileChunkBytes 是文件上传与下载的分块大小。
	FileChunkBytes = 256 << 10
	// ClipboardDebounce 是剪贴板变化后等待内容稳定再发送的时间。
	ClipboardDebounce = 300 * time.Millisecond
	// ClipboardPollInterval 是轮询本机剪贴板变化的间隔。
	ClipboardPollInterval = 100 * time.Millisecond
	// ClipboardReadMaxBytes 是剪贴板接口单条消息的读取上限，PNG 上限加 64 KiB 的协议开销余量。
	ClipboardReadMaxBytes = MaxClipboardPNGBytes + 64<<10
	// FileReadMaxBytes 是文件接口单条消息的读取上限，大于一个分块与协议开销。
	FileReadMaxBytes = 1 << 20
)

// ErrClipboardTooLarge 表示剪贴板内容超过对应类型的大小上限。
var ErrClipboardTooLarge = errors.New("剪贴板内容超过大小上限")

// ErrClipboardTypeUnsupported 表示剪贴板内容类型未指定或不受支持。
var ErrClipboardTypeUnsupported = errors.New("不支持的剪贴板内容类型")

// ValidateClipboardSize 校验剪贴板内容大小，超限返回 ErrClipboardTooLarge，类型未指定返回 ErrClipboardTypeUnsupported。
func ValidateClipboardSize(contentType desklinkv1.ClipboardContentType, size int) error {
	switch contentType {
	case desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_TEXT:
		if size > MaxClipboardTextBytes {
			return ErrClipboardTooLarge
		}

		return nil
	case desklinkv1.ClipboardContentType_CLIPBOARD_CONTENT_TYPE_IMAGE_PNG:
		if size > MaxClipboardPNGBytes {
			return ErrClipboardTooLarge
		}

		return nil
	default:
		return ErrClipboardTypeUnsupported
	}
}
