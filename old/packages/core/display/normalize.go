// 归一化显示器列表并比较两次查询结果是否相同
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

import (
	"math"
	"sort"
)

// defaultRefreshHz 是系统未给出刷新率时按 60 Hz 处理的取值。
const defaultRefreshHz = 60

// Normalize 返回归一化后的显示器副本，不修改入参。
// 模式降序去重、刷新率取整，缺失的原生模式取像素最大的模式，同 ID 的镜像显示器只保留第一条。
func Normalize(raw []Display) []Display {
	normalized := make([]Display, 0, len(raw))
	seenIDs := make(map[string]bool, len(raw))

	for _, rawDisplay := range raw {
		if seenIDs[rawDisplay.ID] {
			continue
		}

		seenIDs[rawDisplay.ID] = true
		normalized = append(normalized, normalizeDisplay(rawDisplay))
	}

	return normalized
}

// Equal 按顺序逐字段比较两个显示器列表，供调用方轮询判断变化。
func Equal(left []Display, right []Display) bool {
	if len(left) != len(right) {
		return false
	}

	for index := range left {
		if !equalDisplay(left[index], right[index]) {
			return false
		}
	}

	return true
}

// roundRefreshHz 把浮点刷新率四舍五入为整数，0 或负数按 60 处理。
func roundRefreshHz(refreshHz float64) uint32 {
	rounded := math.Round(refreshHz)
	if rounded < 1 {
		return defaultRefreshHz
	}

	return uint32(rounded)
}

// normalizeDisplay 归一化单块显示器的模式、原生模式与最高刷新率。
func normalizeDisplay(rawDisplay Display) Display {
	display := rawDisplay
	display.Modes = normalizeModes(rawDisplay.Modes)

	if rawDisplay.NativeMode.Width > 0 && rawDisplay.NativeMode.Height > 0 {
		display.NativeMode = normalizeMode(rawDisplay.NativeMode)
	} else {
		display.NativeMode = pickLargestMode(display.Modes)
	}

	display.MaxRefreshHz = pickMaxRefreshHz(display.NativeMode, display.Modes)

	return display
}

// normalizeMode 把刷新率为 0 的模式改为 60 Hz。
func normalizeMode(mode Mode) Mode {
	if mode.RefreshHz == 0 {
		mode.RefreshHz = defaultRefreshHz
	}

	return mode
}

// normalizeModes 过滤无效尺寸、补全刷新率、去重并按宽高刷新率降序排列。
func normalizeModes(rawModes []Mode) []Mode {
	modes := make([]Mode, 0, len(rawModes))
	seenModes := make(map[Mode]bool, len(rawModes))

	for _, rawMode := range rawModes {
		if rawMode.Width == 0 || rawMode.Height == 0 {
			continue
		}

		mode := normalizeMode(rawMode)
		if seenModes[mode] {
			continue
		}

		seenModes[mode] = true
		modes = append(modes, mode)
	}

	sort.Slice(modes, func(left int, right int) bool {
		if modes[left].Width != modes[right].Width {
			return modes[left].Width > modes[right].Width
		}

		if modes[left].Height != modes[right].Height {
			return modes[left].Height > modes[right].Height
		}

		return modes[left].RefreshHz > modes[right].RefreshHz
	})

	return modes
}

// pickLargestMode 取像素数最大的模式，像素数相同时取刷新率更高者，没有模式时返回零值。
func pickLargestMode(modes []Mode) Mode {
	var largest Mode

	for _, mode := range modes {
		largestPixels := uint64(largest.Width) * uint64(largest.Height)
		modePixels := uint64(mode.Width) * uint64(mode.Height)

		if modePixels > largestPixels || (modePixels == largestPixels && mode.RefreshHz > largest.RefreshHz) {
			largest = mode
		}
	}

	return largest
}

// pickMaxRefreshHz 取与原生分辨率相同的模式中的最高刷新率，原生模式自身也参与比较。
func pickMaxRefreshHz(nativeMode Mode, modes []Mode) uint32 {
	if nativeMode.Width == 0 || nativeMode.Height == 0 {
		return 0
	}

	maxRefreshHz := nativeMode.RefreshHz

	for _, mode := range modes {
		if mode.Width != nativeMode.Width || mode.Height != nativeMode.Height {
			continue
		}

		if mode.RefreshHz > maxRefreshHz {
			maxRefreshHz = mode.RefreshHz
		}
	}

	return maxRefreshHz
}

// equalDisplay 比较两块显示器的全部字段，Modes 按顺序逐项比较。
func equalDisplay(left Display, right Display) bool {
	if left.ID != right.ID || left.DeviceID != right.DeviceID || left.Name != right.Name || left.IsPrimary != right.IsPrimary {
		return false
	}

	if left.NativeMode != right.NativeMode || left.MaxRefreshHz != right.MaxRefreshHz {
		return false
	}

	if left.IsHDREnabled != right.IsHDREnabled || left.IsHDRSupported != right.IsHDRSupported {
		return false
	}

	if len(left.Modes) != len(right.Modes) {
		return false
	}

	for index := range left.Modes {
		if left.Modes[index] != right.Modes[index] {
			return false
		}
	}

	return true
}
