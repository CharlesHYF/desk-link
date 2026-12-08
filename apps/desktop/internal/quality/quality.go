// 按被控端与控制端能力计算画质可选项与生效选择
// 创建日期：2026-12-07
// 修改日期：2026-12-07

// Package quality 是画质可选项的唯一计算来源，纯计算，不做 IO，不保存状态。
package quality

import (
	"errors"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// Codec 是视频编码格式，传给 Moonlight 的 --video-codec。
type Codec string

const (
	CodecAuto Codec = "auto"
	CodecH264 Codec = "H.264"
	CodecHEVC Codec = "HEVC"
	CodecAV1  Codec = "AV1"
)

// Preset 是画质档位，custom 表示使用自定义参数。
type Preset string

const (
	PresetHD       Preset = "hd"
	PresetBalanced Preset = "balanced"
	PresetSmooth   Preset = "smooth"
	PresetCustom   Preset = "custom"
)

const (
	// BitrateMinMbps 是码率下限。
	BitrateMinMbps = 1

	// BitrateMaxMbps 是码率上限，超过它对远程桌面没有可感知收益。
	BitrateMaxMbps = 150

	// BitrateStepMbps 是码率调节步长。
	BitrateStepMbps = 0.5

	// RelayMaxBitrateMbps 是中继链路的码率上限。
	RelayMaxBitrateMbps = 10

	// BalancedSameResolutionRatio 是均衡档与高清档同分辨率时的码率比例。
	BalancedSameResolutionRatio = 0.6

	// PresetMaxFPS 是均衡档与流畅档的帧率上限。
	PresetMaxFPS = 60
)

// 保守降级值：缺少能力数据时按 60 Hz、4K60、仅 H.264 处理，不向调用方报错。
const (
	fallbackRefreshHz    = 60
	fallbackEncodeFPS    = 60
	fallbackEncodeWidth  = 3840
	fallbackEncodeHeight = 2160
	fallbackNativeWidth  = 1920
	fallbackNativeHeight = 1080
	minimumFPS           = 30
	bitrateHighRatio     = 2
)

// ErrNoDisplay 表示被控端信息为空或没有任何显示器。
var ErrNoDisplay = errors.New("被控端没有可用的显示器")

// Resolution 是一组宽高像素。
type Resolution struct {
	Width  uint32
	Height uint32
}

// ControllerCapability 是控制端显示与解码能力。
type ControllerCapability struct {
	Width          uint32
	Height         uint32
	RefreshHz      uint32
	IsHDRSupported bool
	DecoderCodecs  []Codec
}

// Selection 是一组画质参数。
type Selection struct {
	Preset      Preset
	Resolution  Resolution
	FPS         uint32
	BitrateMbps float64
	Codec       Codec
	IsHDR       bool
}

// Choice 是一个可选项，不可选时 IsDisabled 为 true 并给出原因。
type Choice[T any] struct {
	Value      T
	Label      string
	IsDisabled bool
	Reason     string
}

// PresetChoice 是一个预设档位及其具体数值。
type PresetChoice struct {
	Value       Preset
	Label       string
	Resolution  Resolution
	FPS         uint32
	BitrateMbps float64
}

// Input 是一次计算的全部输入。
type Input struct {
	Host          *desklinkv1.HostInfo
	DisplayID     string
	Controller    ControllerCapability
	IsPrivacyMode bool
	IsRelay       bool
	Selection     Selection
}

// Options 是计算结果，包含各项可选项与生效选择。
type Options struct {
	Display          *desklinkv1.Display
	IsVirtualDisplay bool
	Resolutions      []Choice[Resolution]
	FrameRates       []Choice[uint32]
	Codecs           []Choice[Codec]
	HDR              Choice[bool]
	Presets          []PresetChoice
	Selection        Selection
	RecommendedMbps  float64
	IsBitrateHigh    bool
	Adjustments      []string
	IsRelay          bool
}

// capability 汇总一次计算用到的串流源、编码器与控制端能力。
type capability struct {
	source     streamSource
	encoder    encoderCapability
	controller ControllerCapability
}

// streamSource 是被串流的显示器，虚拟显示器时分辨率与刷新率来自控制端。
type streamSource struct {
	display      *desklinkv1.Display
	native       Resolution
	refreshHz    uint32
	isVirtual    bool
	isHDREnabled bool
}

// Compute 按输入计算画质可选项与生效选择，没有显示器时返回 ErrNoDisplay。
func Compute(input Input) (Options, error) {
	if input.Host == nil || len(input.Host.GetDisplays()) == 0 {
		return Options{}, ErrNoDisplay
	}

	display, adjustments := findDisplay(input.Host, input.DisplayID)
	isVirtual := input.IsPrivacyMode && input.Host.GetOs() == desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS
	controller := input.Controller
	controller.RefreshHz = normalizeRefreshHz(controller.RefreshHz)

	capabilities := capability{
		source:     buildStreamSource(display, controller, isVirtual),
		encoder:    buildEncoderCapability(input.Host.GetEncoder()),
		controller: controller,
	}
	resolutions := buildResolutionChoices(capabilities)
	presets := buildPresets(capabilities, resolutions)
	codecs := buildCodecChoices(capabilities)
	hdr := buildHDRChoice(capabilities)

	var selection Selection

	if input.IsRelay {
		selection = buildRelaySelection(presets)
	} else {
		var notes []string
		selection, notes = resolveSelection(capabilities, input.Selection, resolutions, presets, codecs, hdr)
		adjustments = append(adjustments, notes...)
	}

	recommended := SuggestBitrate(selection.Resolution, selection.FPS)

	return Options{
		Display:          display,
		IsVirtualDisplay: isVirtual,
		Resolutions:      resolutions,
		FrameRates:       buildFrameRateChoices(capabilities, selection.Resolution),
		Codecs:           codecs,
		HDR:              hdr,
		Presets:          presets,
		Selection:        selection,
		RecommendedMbps:  recommended,
		IsBitrateHigh:    selection.BitrateMbps > recommended*bitrateHighRatio,
		Adjustments:      adjustments,
		IsRelay:          input.IsRelay,
	}, nil
}

// findDisplay 按编号查找显示器，找不到时依次取会话显示器、主屏、第一块并记录提示。
func findDisplay(host *desklinkv1.HostInfo, displayID string) (*desklinkv1.Display, []string) {
	adjustments := []string{}
	displays := host.GetDisplays()

	if displayID != "" {
		for _, display := range displays {
			if display.GetId() == displayID {
				return display, adjustments
			}
		}
	}

	fallback := displays[0]
	hasFallback := false

	for _, display := range displays {
		if host.GetActiveDisplayId() != "" && display.GetId() == host.GetActiveDisplayId() {
			fallback = display
			hasFallback = true

			break
		}
	}

	if !hasFallback {
		for _, display := range displays {
			if display.GetIsPrimary() {
				fallback = display

				break
			}
		}
	}

	if displayID != "" {
		name := fallback.GetName()

		if name == "" {
			name = fallback.GetId()
		}

		adjustments = append(adjustments, "所选显示器已断开，已切换到 "+name)
	}

	return fallback, adjustments
}

// normalizeRefreshHz 把缺失的刷新率降级为 60 Hz。
func normalizeRefreshHz(refreshHz uint32) uint32 {
	if refreshHz == 0 {
		return fallbackRefreshHz
	}

	return refreshHz
}

// buildStreamSource 确定源分辨率、刷新率与 HDR 状态，虚拟显示器取控制端的值。
func buildStreamSource(display *desklinkv1.Display, controller ControllerCapability, isVirtual bool) streamSource {
	native := getDisplayNative(display)
	refreshHz := normalizeRefreshHz(display.GetMaxRefreshHz())

	if isVirtual {
		if controller.Width > 0 && controller.Height > 0 {
			native = Resolution{Width: controller.Width, Height: controller.Height}
		}

		refreshHz = controller.RefreshHz
	}

	return streamSource{
		display:      display,
		native:       native,
		refreshHz:    refreshHz,
		isVirtual:    isVirtual,
		isHDREnabled: display.GetIsHdrEnabled() && !isVirtual,
	}
}

// getDisplayNative 读取显示器原生分辨率，缺失时取最大显示模式，再缺失取 1080p。
func getDisplayNative(display *desklinkv1.Display) Resolution {
	native := display.GetNativeMode()

	if native.GetWidth() > 0 && native.GetHeight() > 0 {
		return Resolution{Width: native.GetWidth(), Height: native.GetHeight()}
	}

	largest := Resolution{Width: fallbackNativeWidth, Height: fallbackNativeHeight}
	largestPixels := uint64(0)

	for _, mode := range display.GetModes() {
		pixels := uint64(mode.GetWidth()) * uint64(mode.GetHeight())

		if pixels > largestPixels {
			largestPixels = pixels
			largest = Resolution{Width: mode.GetWidth(), Height: mode.GetHeight()}
		}
	}

	return largest
}
