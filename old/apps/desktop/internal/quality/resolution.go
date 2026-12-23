// 计算分辨率与帧率候选及编码器限制
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package quality

import (
	"fmt"
	"slices"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// encodeLimit 是编码器在某个分辨率下的最高帧率。
type encodeLimit struct {
	resolution Resolution
	maxFPS     uint32
}

// encoderCapability 是被控端编码器能力，limits 按像素数升序。
type encoderCapability struct {
	limits        []encodeLimit
	maxResolution Resolution
	codecs        map[Codec]bool
	is10BitHDR    bool
}

// listCandidateHeights 返回分辨率候选的标准高度。
func listCandidateHeights() []uint32 {
	return []uint32{2160, 1440, 1080, 720}
}

// listFrameRateCandidates 返回帧率候选。
func listFrameRateCandidates() []uint32 {
	return []uint32{30, 60, 90, 120, 144}
}

// countPixels 计算分辨率的像素数。
func countPixels(resolution Resolution) uint64 {
	return uint64(resolution.Width) * uint64(resolution.Height)
}

// formatResolution 把分辨率写成 宽×高。
func formatResolution(resolution Resolution) string {
	return fmt.Sprintf("%d×%d", resolution.Width, resolution.Height)
}

// compareUint64 比较两个无符号整数，供排序使用。
func compareUint64(left uint64, right uint64) int {
	if left < right {
		return -1
	}

	if left > right {
		return 1
	}

	return 0
}

// buildEncoderCapability 解析编码器能力，limits 为空按 4K60，codecs 为空按仅 H.264 无 10 位。
func buildEncoderCapability(encoder *desklinkv1.Encoder) encoderCapability {
	result := encoderCapability{codecs: map[Codec]bool{}}

	for _, limit := range encoder.GetLimits() {
		result.limits = append(result.limits, encodeLimit{
			resolution: Resolution{Width: limit.GetWidth(), Height: limit.GetHeight()},
			maxFPS:     limit.GetMaxFps(),
		})
	}

	if len(result.limits) == 0 {
		result.limits = []encodeLimit{{
			resolution: Resolution{Width: fallbackEncodeWidth, Height: fallbackEncodeHeight},
			maxFPS:     fallbackEncodeFPS,
		}}
	}

	slices.SortStableFunc(result.limits, func(left encodeLimit, right encodeLimit) int {
		return compareUint64(countPixels(left.resolution), countPixels(right.resolution))
	})
	result.maxResolution = result.limits[len(result.limits)-1].resolution

	for _, support := range encoder.GetCodecs() {
		codec, isKnown := convertProtoCodec(support.GetCodec())

		if !isKnown {
			continue
		}

		result.codecs[codec] = true

		if support.GetSupports_10Bit() && (codec == CodecHEVC || codec == CodecAV1) {
			result.is10BitHDR = true
		}
	}

	if len(result.codecs) == 0 {
		result.codecs[CodecH264] = true
	}

	return result
}

// convertProtoCodec 把 proto 编码枚举转换为包内编码类型。
func convertProtoCodec(codec desklinkv1.VideoCodec) (Codec, bool) {
	switch codec {
	case desklinkv1.VideoCodec_VIDEO_CODEC_H264:
		return CodecH264, true
	case desklinkv1.VideoCodec_VIDEO_CODEC_HEVC:
		return CodecHEVC, true
	case desklinkv1.VideoCodec_VIDEO_CODEC_AV1:
		return CodecAV1, true
	default:
		return CodecAuto, false
	}
}

// getEncodeMaxFPS 获取编码器在指定分辨率下的最高帧率，超过全部限制时返回 0。
func getEncodeMaxFPS(encoder encoderCapability, resolution Resolution) uint32 {
	pixels := countPixels(resolution)

	for _, limit := range encoder.limits {
		if countPixels(limit.resolution) >= pixels {
			return limit.maxFPS
		}
	}

	return 0
}

// convertResolutionByHeight 按源宽高比换算指定高度的分辨率，宽度向下取偶数。
func convertResolutionByHeight(native Resolution, height uint32) Resolution {
	width := uint32(uint64(height) * uint64(native.Width) / uint64(native.Height))
	width -= width % 2

	return Resolution{Width: width, Height: height}
}

// buildResolutionChoices 生成按像素数降序的分辨率候选，超过编码器最高分辨率的置灰。
func buildResolutionChoices(capabilities capability) []Choice[Resolution] {
	native := capabilities.source.native
	candidates := []Resolution{native}

	for _, height := range listCandidateHeights() {
		if height >= native.Height {
			continue
		}

		candidates = append(candidates, convertResolutionByHeight(native, height))
	}

	slices.SortStableFunc(candidates, func(left Resolution, right Resolution) int {
		return compareUint64(countPixels(right), countPixels(left))
	})

	choices := []Choice[Resolution]{}

	for _, candidate := range candidates {
		if len(choices) > 0 && choices[len(choices)-1].Value == candidate {
			continue
		}

		choice := Choice[Resolution]{Value: candidate, Label: formatResolution(candidate)}

		if countPixels(candidate) > countPixels(capabilities.encoder.maxResolution) {
			choice.IsDisabled = true
			choice.Reason = "被控端编码器最高 " + formatResolution(capabilities.encoder.maxResolution)
		}

		choices = append(choices, choice)
	}

	return choices
}

// buildFrameRateChoices 针对指定分辨率生成帧率候选，30 fps 始终可选。
func buildFrameRateChoices(capabilities capability, resolution Resolution) []Choice[uint32] {
	encodeMaxFPS := getEncodeMaxFPS(capabilities.encoder, resolution)
	choices := []Choice[uint32]{}

	for _, rate := range listFrameRateCandidates() {
		choice := Choice[uint32]{Value: rate, Label: fmt.Sprintf("%d fps", rate)}

		if rate != minimumFPS {
			switch {
			case !capabilities.source.isVirtual && rate > capabilities.source.refreshHz:
				choice.IsDisabled = true
				choice.Reason = fmt.Sprintf("被控端显示器最高 %d Hz", capabilities.source.refreshHz)
			case rate > capabilities.controller.RefreshHz:
				choice.IsDisabled = true
				choice.Reason = fmt.Sprintf("本机显示器最高 %d Hz", capabilities.controller.RefreshHz)
			case rate > encodeMaxFPS:
				choice.IsDisabled = true
				choice.Reason = fmt.Sprintf("被控端编码器在 %s 下最高 %d fps", formatResolution(resolution), encodeMaxFPS)
			}
		}

		choices = append(choices, choice)
	}

	return choices
}

// getHighestFrameRate 获取指定分辨率下可选的最高帧率。
func getHighestFrameRate(capabilities capability, resolution Resolution) uint32 {
	highest := uint32(minimumFPS)

	for _, choice := range buildFrameRateChoices(capabilities, resolution) {
		if !choice.IsDisabled && choice.Value > highest {
			highest = choice.Value
		}
	}

	return highest
}

// listSelectableResolutions 返回可选分辨率，全部置灰时返回最低的一项。
func listSelectableResolutions(choices []Choice[Resolution]) []Resolution {
	selectable := []Resolution{}

	for _, choice := range choices {
		if !choice.IsDisabled {
			selectable = append(selectable, choice.Value)
		}
	}

	if len(selectable) == 0 {
		selectable = append(selectable, choices[len(choices)-1].Value)
	}

	return selectable
}
