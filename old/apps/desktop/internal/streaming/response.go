// 定义画质服务的请求与响应结构并把计算结果转换为界面所需的 JSON 结构
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package streaming

import (
	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// virtualDisplayID 是防窥虚拟显示器在显示器列表中的编号。
const virtualDisplayID = "virtual-privacy"

// virtualDisplayName 是防窥虚拟显示器的显示名。
const virtualDisplayName = "虚拟显示器（防窥）"

// 被控端系统在响应中的取值。
const (
	hostOSWindows = "windows"
	hostOSMacOS   = "macos"
	hostOSUnknown = "unknown"
)

// QualityOptionsRequest 是读取画质可选项的入参。
type QualityOptionsRequest struct {
	DeviceID      string `json:"deviceId"`
	DisplayID     string `json:"displayId"`
	IsPrivacyMode bool   `json:"isPrivacyMode"`
}

// DeviceRequest 是只需要设备编号的入参。
type DeviceRequest struct {
	DeviceID string `json:"deviceId"`
}

// SaveQualitySelectionRequest 是保存画质选择的入参，preset 为 custom 时才使用宽高、帧率、码率、编码与 HDR。
type SaveQualitySelectionRequest struct {
	DeviceID      string  `json:"deviceId"`
	DisplayID     string  `json:"displayId"`
	IsPrivacyMode bool    `json:"isPrivacyMode"`
	Preset        string  `json:"preset"`
	Width         uint32  `json:"width"`
	Height        uint32  `json:"height"`
	FPS           uint32  `json:"fps"`
	BitrateMbps   float64 `json:"bitrateMbps"`
	Codec         string  `json:"codec"`
	IsHDR         bool    `json:"isHdr"`
}

// DefaultPresetRequest 是设置默认档位的入参。
type DefaultPresetRequest struct {
	Preset string `json:"preset"`
}

// SwitchDisplayRequest 是切换显示器的入参。
type SwitchDisplayRequest struct {
	DeviceID  string `json:"deviceId"`
	DisplayID string `json:"displayId"`
}

// DisplayResponse 是被控端的一块显示器。
type DisplayResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	IsPrimary    bool   `json:"isPrimary"`
	Width        uint32 `json:"width"`
	Height       uint32 `json:"height"`
	MaxRefreshHz uint32 `json:"maxRefreshHz"`
	IsHDREnabled bool   `json:"isHdrEnabled"`
}

// HostResponse 是被控端设备与显示器摘要。
type HostResponse struct {
	DeviceName      string            `json:"deviceName"`
	OS              string            `json:"os"`
	ActiveDisplayID string            `json:"activeDisplayId"`
	Displays        []DisplayResponse `json:"displays"`
}

// ControllerResponse 是控制端主屏与解码能力。
type ControllerResponse struct {
	Width          uint32   `json:"width"`
	Height         uint32   `json:"height"`
	RefreshHz      uint32   `json:"refreshHz"`
	IsHDRSupported bool     `json:"isHdrSupported"`
	DecoderCodecs  []string `json:"decoderCodecs"`
}

// ResolutionChoiceResponse 是一个分辨率可选项。
type ResolutionChoiceResponse struct {
	Width      uint32 `json:"width"`
	Height     uint32 `json:"height"`
	Label      string `json:"label"`
	IsDisabled bool   `json:"isDisabled"`
	Reason     string `json:"reason"`
}

// FrameRateChoiceResponse 是一个帧率可选项。
type FrameRateChoiceResponse struct {
	Value      uint32 `json:"value"`
	Label      string `json:"label"`
	IsDisabled bool   `json:"isDisabled"`
	Reason     string `json:"reason"`
}

// CodecChoiceResponse 是一个编码格式可选项。
type CodecChoiceResponse struct {
	Value      string `json:"value"`
	Label      string `json:"label"`
	IsDisabled bool   `json:"isDisabled"`
	Reason     string `json:"reason"`
}

// HDRChoiceResponse 是 HDR 开关的可用状态。
type HDRChoiceResponse struct {
	IsDisabled bool   `json:"isDisabled"`
	Reason     string `json:"reason"`
}

// BitrateResponse 是码率范围与推荐值。
type BitrateResponse struct {
	MinMbps         float64 `json:"minMbps"`
	MaxMbps         float64 `json:"maxMbps"`
	StepMbps        float64 `json:"stepMbps"`
	RecommendedMbps float64 `json:"recommendedMbps"`
	IsHigh          bool    `json:"isHigh"`
}

// PresetResponse 是一档预设及其具体数值。
type PresetResponse struct {
	Value       string  `json:"value"`
	Label       string  `json:"label"`
	Width       uint32  `json:"width"`
	Height      uint32  `json:"height"`
	FPS         uint32  `json:"fps"`
	BitrateMbps float64 `json:"bitrateMbps"`
}

// SelectionResponse 是生效的画质选择。
type SelectionResponse struct {
	Preset      string  `json:"preset"`
	Width       uint32  `json:"width"`
	Height      uint32  `json:"height"`
	FPS         uint32  `json:"fps"`
	BitrateMbps float64 `json:"bitrateMbps"`
	Codec       string  `json:"codec"`
	IsHDR       bool    `json:"isHdr"`
}

// QualityOptionsResponse 是画质可选项与生效选择，同时用作 quality:options 事件的 payload。
type QualityOptionsResponse struct {
	DeviceID          string                     `json:"deviceId"`
	Host              HostResponse               `json:"host"`
	Controller        ControllerResponse         `json:"controller"`
	SelectedDisplayID string                     `json:"selectedDisplayId"`
	IsVirtualDisplay  bool                       `json:"isVirtualDisplay"`
	IsRelay           bool                       `json:"isRelay"`
	Resolutions       []ResolutionChoiceResponse `json:"resolutions"`
	FrameRates        []FrameRateChoiceResponse  `json:"frameRates"`
	Codecs            []CodecChoiceResponse      `json:"codecs"`
	HDR               HDRChoiceResponse          `json:"hdr"`
	Bitrate           BitrateResponse            `json:"bitrate"`
	Presets           []PresetResponse           `json:"presets"`
	Selection         SelectionResponse          `json:"selection"`
	Adjustments       []string                   `json:"adjustments"`
}

// buildQualityOptionsResponse 把计算结果与被控端、控制端信息转换为响应，虚拟显示器时追加防窥显示器。
func buildQualityOptionsResponse(
	deviceID string,
	host *desklinkv1.HostInfo,
	controller quality.ControllerCapability,
	options quality.Options,
) QualityOptionsResponse {
	maxMbps := float64(quality.BitrateMaxMbps)

	if options.IsRelay {
		maxMbps = quality.RelayMaxBitrateMbps
	}

	selectedDisplayID := options.Display.GetId()

	if options.IsVirtualDisplay {
		selectedDisplayID = virtualDisplayID
	}

	return QualityOptionsResponse{
		DeviceID:          deviceID,
		Host:              buildHostResponse(host, options.IsVirtualDisplay),
		Controller:        buildControllerResponse(controller),
		SelectedDisplayID: selectedDisplayID,
		IsVirtualDisplay:  options.IsVirtualDisplay,
		IsRelay:           options.IsRelay,
		Resolutions:       buildResolutionResponses(options.Resolutions),
		FrameRates:        buildFrameRateResponses(options.FrameRates),
		Codecs:            buildCodecResponses(options.Codecs),
		HDR: HDRChoiceResponse{
			IsDisabled: options.HDR.IsDisabled,
			Reason:     options.HDR.Reason,
		},
		Bitrate: BitrateResponse{
			MinMbps:         quality.BitrateMinMbps,
			MaxMbps:         maxMbps,
			StepMbps:        quality.BitrateStepMbps,
			RecommendedMbps: options.RecommendedMbps,
			IsHigh:          options.IsBitrateHigh,
		},
		Presets:     buildPresetResponses(options.Presets),
		Selection:   buildSelectionResponse(options.Selection),
		Adjustments: buildAdjustmentResponses(options.Adjustments),
	}
}

// buildHostResponse 转换被控端信息，虚拟显示器时在列表末尾追加防窥显示器。
func buildHostResponse(host *desklinkv1.HostInfo, isVirtualDisplay bool) HostResponse {
	displays := []DisplayResponse{}

	for _, display := range host.GetDisplays() {
		displays = append(displays, DisplayResponse{
			ID:           display.GetId(),
			Name:         display.GetName(),
			IsPrimary:    display.GetIsPrimary(),
			Width:        display.GetNativeMode().GetWidth(),
			Height:       display.GetNativeMode().GetHeight(),
			MaxRefreshHz: display.GetMaxRefreshHz(),
			IsHDREnabled: display.GetIsHdrEnabled(),
		})
	}

	if isVirtualDisplay {
		displays = append(displays, DisplayResponse{ID: virtualDisplayID, Name: virtualDisplayName})
	}

	return HostResponse{
		DeviceName:      host.GetDeviceName(),
		OS:              convertHostOS(host.GetOs()),
		ActiveDisplayID: host.GetActiveDisplayId(),
		Displays:        displays,
	}
}

// convertHostOS 把被控端系统转换为响应取值。
func convertHostOS(operatingSystem desklinkv1.OperatingSystem) string {
	switch operatingSystem {
	case desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS:
		return hostOSWindows
	case desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS:
		return hostOSMacOS
	default:
		return hostOSUnknown
	}
}

// buildControllerResponse 转换控制端能力。
func buildControllerResponse(controller quality.ControllerCapability) ControllerResponse {
	codecs := []string{}

	for _, codec := range controller.DecoderCodecs {
		codecs = append(codecs, string(codec))
	}

	return ControllerResponse{
		Width:          controller.Width,
		Height:         controller.Height,
		RefreshHz:      controller.RefreshHz,
		IsHDRSupported: controller.IsHDRSupported,
		DecoderCodecs:  codecs,
	}
}

// buildResolutionResponses 转换分辨率可选项。
func buildResolutionResponses(choices []quality.Choice[quality.Resolution]) []ResolutionChoiceResponse {
	responses := []ResolutionChoiceResponse{}

	for _, choice := range choices {
		responses = append(responses, ResolutionChoiceResponse{
			Width:      choice.Value.Width,
			Height:     choice.Value.Height,
			Label:      choice.Label,
			IsDisabled: choice.IsDisabled,
			Reason:     choice.Reason,
		})
	}

	return responses
}

// buildFrameRateResponses 转换帧率可选项。
func buildFrameRateResponses(choices []quality.Choice[uint32]) []FrameRateChoiceResponse {
	responses := []FrameRateChoiceResponse{}

	for _, choice := range choices {
		responses = append(responses, FrameRateChoiceResponse{
			Value:      choice.Value,
			Label:      choice.Label,
			IsDisabled: choice.IsDisabled,
			Reason:     choice.Reason,
		})
	}

	return responses
}

// buildCodecResponses 转换编码格式可选项。
func buildCodecResponses(choices []quality.Choice[quality.Codec]) []CodecChoiceResponse {
	responses := []CodecChoiceResponse{}

	for _, choice := range choices {
		responses = append(responses, CodecChoiceResponse{
			Value:      string(choice.Value),
			Label:      choice.Label,
			IsDisabled: choice.IsDisabled,
			Reason:     choice.Reason,
		})
	}

	return responses
}

// buildPresetResponses 转换三档预设。
func buildPresetResponses(presets []quality.PresetChoice) []PresetResponse {
	responses := []PresetResponse{}

	for _, preset := range presets {
		responses = append(responses, PresetResponse{
			Value:       string(preset.Value),
			Label:       preset.Label,
			Width:       preset.Resolution.Width,
			Height:      preset.Resolution.Height,
			FPS:         preset.FPS,
			BitrateMbps: preset.BitrateMbps,
		})
	}

	return responses
}

// buildSelectionResponse 转换生效选择。
func buildSelectionResponse(selection quality.Selection) SelectionResponse {
	return SelectionResponse{
		Preset:      string(selection.Preset),
		Width:       selection.Resolution.Width,
		Height:      selection.Resolution.Height,
		FPS:         selection.FPS,
		BitrateMbps: selection.BitrateMbps,
		Codec:       string(selection.Codec),
		IsHDR:       selection.IsHDR,
	}
}

// buildAdjustmentResponses 复制调整说明并保证 JSON 输出为数组而不是 null。
func buildAdjustmentResponses(adjustments []string) []string {
	responses := []string{}

	return append(responses, adjustments...)
}
