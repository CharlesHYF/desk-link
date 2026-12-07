// 计算高清、均衡、流畅三档预设
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package quality

import "fmt"

const (
	balancedMinHeight = 1080
	smoothMaxHeight   = 1080
	smoothFallbackH   = 720
)

// buildPresets 按可选分辨率与帧率计算三档预设。
func buildPresets(capabilities capability, resolutions []Choice[Resolution]) []PresetChoice {
	selectable := listSelectableResolutions(resolutions)
	highResolution := selectable[0]
	balancedResolution := pickBalancedResolution(selectable, highResolution)
	smoothResolution := pickSmoothResolution(capabilities, selectable, balancedResolution)

	highFPS := getHighestFrameRate(capabilities, highResolution)
	balancedFPS := limitPresetFPS(getHighestFrameRate(capabilities, balancedResolution))
	smoothFPS := limitPresetFPS(getHighestFrameRate(capabilities, smoothResolution))

	balancedBitrate := SuggestBitrate(balancedResolution, balancedFPS)

	if balancedResolution == highResolution {
		balancedBitrate = roundBitrateStep(balancedBitrate * BalancedSameResolutionRatio)
	}

	return []PresetChoice{
		buildPresetChoice(PresetHD, "高清", highResolution, highFPS, SuggestBitrate(highResolution, highFPS)),
		buildPresetChoice(PresetBalanced, "均衡", balancedResolution, balancedFPS, balancedBitrate),
		buildPresetChoice(PresetSmooth, "流畅", smoothResolution, smoothFPS, SuggestBitrate(smoothResolution, smoothFPS)),
	}
}

// buildPresetChoice 组装一档预设并生成带具体数值的名称。
func buildPresetChoice(preset Preset, name string, resolution Resolution, fps uint32, bitrate float64) PresetChoice {
	return PresetChoice{
		Value:       preset,
		Label:       fmt.Sprintf("%s · %s · %d fps · %s", name, formatResolution(resolution), fps, formatBitrate(bitrate)),
		Resolution:  resolution,
		FPS:         fps,
		BitrateMbps: bitrate,
	}
}

// limitPresetFPS 把均衡档与流畅档的帧率限制在 60 fps 以内。
func limitPresetFPS(fps uint32) uint32 {
	if fps > PresetMaxFPS {
		return PresetMaxFPS
	}

	return fps
}

// pickBalancedResolution 取比高清低一级且高度不低于 1080 的候选，高清不高于 1080 时保持高清。
func pickBalancedResolution(selectable []Resolution, highResolution Resolution) Resolution {
	if highResolution.Height <= balancedMinHeight {
		return highResolution
	}

	for _, candidate := range selectable {
		if countPixels(candidate) < countPixels(highResolution) {
			if candidate.Height >= balancedMinHeight {
				return candidate
			}

			break
		}
	}

	return highResolution
}

// pickSmoothResolution 取比均衡低一级且高度不高于 1080 的候选，没有时取 720p。
func pickSmoothResolution(capabilities capability, selectable []Resolution, balancedResolution Resolution) Resolution {
	for _, candidate := range selectable {
		if countPixels(candidate) < countPixels(balancedResolution) && candidate.Height <= smoothMaxHeight {
			return candidate
		}
	}

	fallback := convertResolutionByHeight(capabilities.source.native, smoothFallbackH)

	if countPixels(fallback) > countPixels(capabilities.source.native) {
		return selectable[len(selectable)-1]
	}

	return fallback
}
