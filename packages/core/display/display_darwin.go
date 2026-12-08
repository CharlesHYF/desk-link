// 在 macOS 上通过 CoreGraphics 与 AppKit 查询活动显示器
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

// #cgo LDFLAGS: -framework CoreGraphics -framework AppKit -framework Foundation
// #include <stdlib.h>
// char *DeskLinkQueryDisplays(int *errorCode);
import "C"

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unsafe"
)

// 查询结果文本里每行的字段数，D 行 6 列，M 行 5 列。
const (
	displayLineFieldCount = 6
	modeLineFieldCount    = 5
)

// queryDisplays 调用 Objective-C 查询函数并解析返回文本。
func queryDisplays(_ context.Context) ([]Display, error) {
	var errorCode C.int

	output := C.DeskLinkQueryDisplays(&errorCode)
	if output == nil {
		return nil, fmt.Errorf("%w: CGGetActiveDisplayList 返回错误码 %d", ErrQueryFailed, int(errorCode))
	}
	defer C.free(unsafe.Pointer(output))

	return parseDisplayText(C.GoString(output))
}

// parseDisplayText 解析 Objective-C 返回的按行文本，D 行开始一块显示器，M 行追加模式。
func parseDisplayText(text string) ([]Display, error) {
	displays := make([]Display, 0)

	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}

		fields := strings.Split(line, "\t")

		switch fields[0] {
		case "D":
			display, err := parseDisplayLine(fields)
			if err != nil {
				return nil, err
			}

			displays = append(displays, display)
		case "M":
			if len(displays) == 0 {
				return nil, fmt.Errorf("%w: 模式行出现在显示器行之前: %q", ErrQueryFailed, line)
			}

			if err := appendModeLine(&displays[len(displays)-1], fields); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%w: 无法识别的行: %q", ErrQueryFailed, line)
		}
	}

	return displays, nil
}

// parseDisplayLine 解析显示器行，字段依次为 D、ID、是否主屏、HDR 开启、HDR 支持、名称。
func parseDisplayLine(fields []string) (Display, error) {
	if len(fields) != displayLineFieldCount {
		return Display{}, fmt.Errorf("%w: 显示器行字段数为 %d", ErrQueryFailed, len(fields))
	}

	return Display{
		ID:             fields[1],
		Name:           fields[5],
		IsPrimary:      fields[2] == "1",
		IsHDREnabled:   fields[3] == "1",
		IsHDRSupported: fields[4] == "1",
	}, nil
}

// appendModeLine 解析模式行并追加到显示器，原生标记的模式同时记为原生模式。
func appendModeLine(display *Display, fields []string) error {
	if len(fields) != modeLineFieldCount {
		return fmt.Errorf("%w: 模式行字段数为 %d", ErrQueryFailed, len(fields))
	}

	width, widthErr := strconv.ParseUint(fields[1], 10, 32)
	height, heightErr := strconv.ParseUint(fields[2], 10, 32)
	refreshHz, refreshErr := strconv.ParseFloat(fields[3], 64)
	if widthErr != nil || heightErr != nil || refreshErr != nil {
		return fmt.Errorf("%w: 模式行数值无效: %v", ErrQueryFailed, fields)
	}

	mode := Mode{
		Width:     uint32(width),
		Height:    uint32(height),
		RefreshHz: roundRefreshHz(refreshHz),
	}
	display.Modes = append(display.Modes, mode)

	if fields[4] == "1" && isLargerMode(mode, display.NativeMode) {
		display.NativeMode = mode
	}

	return nil
}

// isLargerMode 判断候选模式的像素数是否大于当前模式，相同时刷新率更高者更大。
func isLargerMode(candidate Mode, current Mode) bool {
	candidatePixels := uint64(candidate.Width) * uint64(candidate.Height)
	currentPixels := uint64(current.Width) * uint64(current.Height)

	if candidatePixels != currentPixels {
		return candidatePixels > currentPixels
	}

	return candidate.RefreshHz > current.RefreshHz
}
