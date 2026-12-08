// 在 macOS 上通过 VideoToolbox 查询 H.264、HEVC、AV1 硬件解码支持
// 创建日期：2026-12-07
// 修改日期：2026-12-07

//go:build darwin

package capability

// #cgo LDFLAGS: -framework VideoToolbox -framework CoreMedia
// #include <VideoToolbox/VideoToolbox.h>
// #include <CoreMedia/CoreMedia.h>
import "C"

import (
	"context"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
)

// 编码类型的 FourCC 值，AV1 使用字面值以兼容较旧的 SDK 头文件。
const (
	codecTypeH264 = 0x61766331
	codecTypeHEVC = 0x68766331
	codecTypeAV1  = 0x61763031
)

// queryHardwareDecoders 调用 VTIsHardwareDecodeSupported 逐个检查，都不支持时只认 H.264 软解。
func queryHardwareDecoders(_ context.Context) ([]quality.Codec, error) {
	decoders := []quality.Codec{}

	if isDecodeSupported(codecTypeH264) {
		decoders = append(decoders, quality.CodecH264)
	}

	if isDecodeSupported(codecTypeHEVC) {
		decoders = append(decoders, quality.CodecHEVC)
	}

	if isDecodeSupported(codecTypeAV1) {
		decoders = append(decoders, quality.CodecAV1)
	}

	if len(decoders) == 0 {
		return []quality.Codec{quality.CodecH264}, nil
	}

	return decoders, nil
}

// isDecodeSupported 判断指定 FourCC 的编码是否有硬件解码器。
func isDecodeSupported(codecType uint32) bool {
	return C.VTIsHardwareDecodeSupported(C.CMVideoCodecType(codecType)) != 0
}
