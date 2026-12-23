// 计算编码格式与 HDR 可选项，校验并降级生效选择，生成 Moonlight 参数
// 创建日期：2026-12-07
// 修改日期：2026-12-10

package quality

import (
	"fmt"
	"math"
	"strconv"
)

// listCodecOptions 返回除自动外的编码格式。
func listCodecOptions() []Codec {
	return []Codec{CodecH264, CodecHEVC, CodecAV1}
}

// formatCodec 返回编码格式的展示名称。
func formatCodec(codec Codec) string {
	if codec == CodecAuto {
		return "自动"
	}

	return string(codec)
}

// isDecoderSupported 判断控制端是否支持解码，列表为空时只认 H.264。
func isDecoderSupported(controller ControllerCapability, codec Codec) bool {
	if len(controller.DecoderCodecs) == 0 {
		return codec == CodecH264
	}

	for _, supported := range controller.DecoderCodecs {
		if supported == codec {
			return true
		}
	}

	return false
}

// buildCodecChoices 生成编码格式候选，自动始终可选。
func buildCodecChoices(capabilities capability) []Choice[Codec] {
	choices := []Choice[Codec]{{Value: CodecAuto, Label: formatCodec(CodecAuto)}}

	for _, codec := range listCodecOptions() {
		choice := Choice[Codec]{Value: codec, Label: formatCodec(codec)}

		switch {
		case !capabilities.encoder.codecs[codec]:
			choice.IsDisabled = true
			choice.Reason = fmt.Sprintf("被控端不支持 %s 编码", codec)
		case !isDecoderSupported(capabilities.controller, codec):
			choice.IsDisabled = true
			choice.Reason = fmt.Sprintf("本机不支持 %s 硬件解码", codec)
		}

		choices = append(choices, choice)
	}

	return choices
}

// buildHDRChoice 生成 HDR 选项，需要显示器、编码器与控制端同时满足。
func buildHDRChoice(capabilities capability) Choice[bool] {
	choice := Choice[bool]{Value: true, Label: "HDR"}

	switch {
	case capabilities.source.isVirtual:
		choice.IsDisabled = true
		choice.Reason = "防窥虚拟显示器不支持 HDR"
	case !capabilities.source.isHDREnabled:
		choice.IsDisabled = true
		choice.Reason = "被控端显示器未开启 HDR"
	case !capabilities.encoder.is10BitHDR:
		choice.IsDisabled = true
		choice.Reason = "被控端编码器不支持 10 位"
	case !capabilities.controller.IsHDRSupported:
		choice.IsDisabled = true
		choice.Reason = "本机显示器不支持 HDR"
	}

	return choice
}

// findPreset 按档位名查找预设，找不到时返回均衡档。
func findPreset(presets []PresetChoice, preset Preset) PresetChoice {
	for _, candidate := range presets {
		if candidate.Value == preset {
			return candidate
		}
	}

	return findPreset(presets, PresetBalanced)
}

// buildPresetSelection 按预设档位生成生效选择，编码为自动、HDR 关。
func buildPresetSelection(preset PresetChoice) Selection {
	return Selection{
		Preset:      preset.Value,
		Resolution:  preset.Resolution,
		FPS:         preset.FPS,
		BitrateMbps: preset.BitrateMbps,
		Codec:       CodecAuto,
		IsHDR:       false,
	}
}

// buildRelaySelection 中继时强制使用流畅档，码率不超过 10 Mbps。
func buildRelaySelection(presets []PresetChoice) Selection {
	selection := buildPresetSelection(findPreset(presets, PresetSmooth))
	selection.BitrateMbps = math.Min(selection.BitrateMbps, RelayMaxBitrateMbps)

	return selection
}

// resolveSelection 校验请求的选择，档位名取预设数值，自定义时逐项降级并记录调整。
func resolveSelection(
	capabilities capability,
	requested Selection,
	resolutions []Choice[Resolution],
	presets []PresetChoice,
	codecs []Choice[Codec],
	hdr Choice[bool],
) (Selection, []string) {
	if requested.Preset != PresetCustom {
		return buildPresetSelection(findPreset(presets, requested.Preset)), []string{}
	}

	adjustments := []string{}
	base := findPreset(presets, PresetBalanced)
	selection := Selection{Preset: PresetCustom}

	requestedResolution := requested.Resolution

	if requestedResolution.Width == 0 || requestedResolution.Height == 0 {
		requestedResolution = base.Resolution
	}

	var note string

	selection.Resolution, note = degradeResolution(capabilities, requestedResolution, resolutions)
	adjustments = appendNote(adjustments, note)

	requestedFPS := requested.FPS

	if requestedFPS == 0 {
		requestedFPS = base.FPS
	}

	selection.FPS, note = degradeFrameRate(buildFrameRateChoices(capabilities, selection.Resolution), requestedFPS)
	adjustments = appendNote(adjustments, note)

	selection.Codec, note = degradeCodec(codecs, requested.Codec)
	adjustments = appendNote(adjustments, note)

	selection.IsHDR = requested.IsHDR

	if requested.IsHDR && hdr.IsDisabled {
		selection.IsHDR = false
		adjustments = append(adjustments, "HDR 已调整为 关："+hdr.Reason)
	}

	requestedBitrate := requested.BitrateMbps

	if requestedBitrate <= 0 || math.IsNaN(requestedBitrate) {
		requestedBitrate = SuggestBitrate(selection.Resolution, selection.FPS)
	}

	selection.BitrateMbps = roundBitrateStep(requestedBitrate)

	if requestedBitrate < BitrateMinMbps || requestedBitrate > BitrateMaxMbps {
		adjustments = append(adjustments, fmt.Sprintf(
			"码率 已调整为 %s：码率范围为 %d 到 %d Mbps",
			formatBitrate(selection.BitrateMbps),
			BitrateMinMbps,
			BitrateMaxMbps,
		))
	}

	return selection, adjustments
}

// appendNote 追加非空的调整说明。
func appendNote(adjustments []string, note string) []string {
	if note == "" {
		return adjustments
	}

	return append(adjustments, note)
}

// degradeResolution 把不可选分辨率降到不超过原值的最高可选项，没有时取最低可选项。
func degradeResolution(capabilities capability, requested Resolution, choices []Choice[Resolution]) (Resolution, string) {
	reason := ""
	isFound := false

	for _, choice := range choices {
		if choice.Value != requested {
			continue
		}

		isFound = true

		if !choice.IsDisabled {
			return requested, ""
		}

		reason = choice.Reason
	}

	if !isFound {
		reason = "不是可选分辨率"

		if countPixels(requested) > countPixels(capabilities.source.native) {
			owner := "被控端显示器"

			if capabilities.source.isVirtual {
				owner = "本机显示器"
			}

			reason = fmt.Sprintf("%s最高 %s", owner, formatResolution(capabilities.source.native))
		}
	}

	selectable := listSelectableResolutions(choices)
	target := selectable[len(selectable)-1]

	for _, candidate := range selectable {
		if countPixels(candidate) <= countPixels(requested) {
			target = candidate

			break
		}
	}

	return target, fmt.Sprintf("分辨率 已调整为 %s：%s", formatResolution(target), reason)
}

// degradeFrameRate 把不可选帧率降到不超过原值的最高可选项，没有时取 30 fps。
func degradeFrameRate(choices []Choice[uint32], requested uint32) (uint32, string) {
	reason := "不是可选帧率"

	for _, choice := range choices {
		if choice.Value != requested {
			continue
		}

		if !choice.IsDisabled {
			return requested, ""
		}

		reason = choice.Reason
	}

	target := uint32(minimumFPS)

	for _, choice := range choices {
		if !choice.IsDisabled && choice.Value <= requested && choice.Value > target {
			target = choice.Value
		}
	}

	return target, fmt.Sprintf("帧率 已调整为 %d fps：%s", target, reason)
}

// degradeCodec 把不可选编码格式改为自动。
func degradeCodec(choices []Choice[Codec], requested Codec) (Codec, string) {
	if requested == "" || requested == CodecAuto {
		return CodecAuto, ""
	}

	reason := "不是可选编码格式"

	for _, choice := range choices {
		if choice.Value != requested {
			continue
		}

		if !choice.IsDisabled {
			return requested, ""
		}

		reason = choice.Reason
	}

	return CodecAuto, "编码格式 已调整为 自动：" + reason
}

// VideoPacketSizeBytes 是 Moonlight 请求的视频分包大小，Moonlight 允许的最小值，保证视频包不超过 tailnet MTU。
const VideoPacketSizeBytes = 1024

// tailnetMTUBytes 是 tailscale 虚拟网卡的 MTU，超过它的 UDP 包会在 netstack 中分片。
const tailnetMTUBytes = 1280

// videoPacketOverheadBytes 是视频分包之外的最大开销：RTP 头 16、加密前缀 32、UDP 头 8、IPv6 头 40。
const videoPacketOverheadBytes = 96

// BuildMoonlightArgs 把生效选择转换为 Moonlight 串流命令行参数，码率换算为 Kbps。
func BuildMoonlightArgs(selection Selection) []string {
	hdrFlag := "--no-hdr"
	codec := selection.Codec

	if codec == "" {
		codec = CodecAuto
	}

	if selection.IsHDR {
		hdrFlag = "--hdr"
	}

	return []string{
		"--resolution", fmt.Sprintf("%dx%d", selection.Resolution.Width, selection.Resolution.Height),
		"--fps", strconv.FormatUint(uint64(selection.FPS), 10),
		"--bitrate", strconv.FormatInt(int64(math.Round(selection.BitrateMbps*1000)), 10),
		"--video-codec", string(codec),
		hdrFlag,
		"--packet-size", strconv.Itoa(VideoPacketSizeBytes),
	}
}
