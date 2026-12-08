// 在 Windows 上通过 Media Foundation 枚举 H.264、HEVC、AV1 硬件解码器
// 创建日期：2026-12-07
// 修改日期：2026-12-07

//go:build windows

package capability

import (
	"context"
	"fmt"
	"syscall"
	"unsafe"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
)

// 调用 MFStartup 所需的 Media Foundation 版本号 MF_VERSION，以及 MFTEnumEx 的硬件枚举标志。
const (
	mediaFoundationVersion = 0x00020070
	enumFlagHardware       = 0x00000004
	releaseMethodIndex     = 2
)

// guid 是 Windows GUID 的内存布局。
type guid struct {
	data1 uint32
	data2 uint16
	data3 uint16
	data4 [8]byte
}

// registerTypeInfo 是 MFT_REGISTER_TYPE_INFO，由主类型与子类型组成。
type registerTypeInfo struct {
	majorType guid
	subtype   guid
}

var (
	mediaFoundationDLL = syscall.NewLazyDLL("mfplat.dll")
	ole32DLL           = syscall.NewLazyDLL("ole32.dll")
	startupProc        = mediaFoundationDLL.NewProc("MFStartup")
	shutdownProc       = mediaFoundationDLL.NewProc("MFShutdown")
	enumProc           = mediaFoundationDLL.NewProc("MFTEnumEx")
	freeMemoryProc     = ole32DLL.NewProc("CoTaskMemFree")
)

// 以下 GUID 取自 Media Foundation 的 mfapi.h 与 mftransform.h。
var (
	categoryVideoDecoder = guid{0xd6c02d4b, 0x6833, 0x45b4, [8]byte{0x97, 0x1a, 0x05, 0xa4, 0xb0, 0x4b, 0xab, 0x91}}
	mediaTypeVideo       = guid{0x73646976, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	formatH264           = guid{0x34363248, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	formatHEVC           = guid{0x43564548, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	formatAV1            = guid{0x31305641, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
)

// queryHardwareDecoders 对三种编码各调用一次 MFTEnumEx，枚举到硬件解码器即视为支持。
// 查询失败返回错误，由调用方降级；都不支持时只认 H.264 软解。
func queryHardwareDecoders(_ context.Context) ([]quality.Codec, error) {
	if result, _, _ := startupProc.Call(mediaFoundationVersion, 0); int32(result) < 0 {
		return nil, fmt.Errorf("初始化 Media Foundation 失败: HRESULT 0x%08x", uint32(result))
	}

	defer shutdownProc.Call()

	decoders := []quality.Codec{}
	candidates := []struct {
		codec  quality.Codec
		format guid
	}{
		{quality.CodecH264, formatH264},
		{quality.CodecHEVC, formatHEVC},
		{quality.CodecAV1, formatAV1},
	}

	for _, candidate := range candidates {
		count, err := countHardwareDecoders(candidate.format)

		if err != nil {
			return nil, fmt.Errorf("枚举 %s 硬件解码器失败: %w", candidate.codec, err)
		}

		if count > 0 {
			decoders = append(decoders, candidate.codec)
		}
	}

	if len(decoders) == 0 {
		return []quality.Codec{quality.CodecH264}, nil
	}

	return decoders, nil
}

// countHardwareDecoders 枚举输入为指定格式的硬件视频解码器，逐个 Release 后用 CoTaskMemFree 释放数组。
func countHardwareDecoders(format guid) (uint32, error) {
	inputType := registerTypeInfo{majorType: mediaTypeVideo, subtype: format}

	var activates unsafe.Pointer

	var count uint32

	result, _, _ := enumProc.Call(
		uintptr(unsafe.Pointer(&categoryVideoDecoder)),
		enumFlagHardware,
		uintptr(unsafe.Pointer(&inputType)),
		0,
		uintptr(unsafe.Pointer(&activates)),
		uintptr(unsafe.Pointer(&count)),
	)

	if int32(result) < 0 {
		return 0, fmt.Errorf("MFTEnumEx 返回 HRESULT 0x%08x", uint32(result))
	}

	if activates == nil {
		return count, nil
	}

	for _, activate := range unsafe.Slice((*unsafe.Pointer)(activates), count) {
		releaseActivate(activate)
	}

	_, _, _ = freeMemoryProc.Call(uintptr(activates))

	return count, nil
}

// releaseActivate 调用 IUnknown::Release，即虚表第 3 个方法。
func releaseActivate(activate unsafe.Pointer) {
	if activate == nil {
		return
	}

	vtable := *(*unsafe.Pointer)(activate)
	release := *(*uintptr)(unsafe.Add(vtable, releaseMethodIndex*unsafe.Sizeof(uintptr(0))))

	_, _, _ = syscall.SyscallN(release, uintptr(activate))
}
