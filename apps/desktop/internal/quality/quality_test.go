// 验证 Compute 的显示器选择、虚拟显示器、中继与错误处理
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package quality

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// buildTestDisplay 构造测试用显示器。
func buildTestDisplay(id string, name string, isPrimary bool, width uint32, height uint32, refreshHz uint32, isHDR bool) *desklinkv1.Display {
	return &desklinkv1.Display{
		Id:           id,
		Name:         name,
		IsPrimary:    isPrimary,
		NativeMode:   &desklinkv1.DisplayMode{Width: width, Height: height, RefreshHz: refreshHz},
		MaxRefreshHz: refreshHz,
		IsHdrEnabled: isHDR,
	}
}

// buildTestEncoder 构造测试用编码器，三种格式都支持且 HEVC 与 AV1 支持 10 位。
func buildTestEncoder(limits ...*desklinkv1.EncodeLimit) *desklinkv1.Encoder {
	return &desklinkv1.Encoder{
		Codecs: []*desklinkv1.CodecSupport{
			{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_H264},
			{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_HEVC, Supports_10Bit: true},
			{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_AV1, Supports_10Bit: true},
		},
		Limits: limits,
	}
}

// buildTestLimit 构造编码上限。
func buildTestLimit(width uint32, height uint32, maxFPS uint32) *desklinkv1.EncodeLimit {
	return &desklinkv1.EncodeLimit{Width: width, Height: height, MaxFps: maxFPS}
}

// buildTestHost 构造测试用被控端信息。
func buildTestHost(operatingSystem desklinkv1.OperatingSystem, encoder *desklinkv1.Encoder, displays ...*desklinkv1.Display) *desklinkv1.HostInfo {
	return &desklinkv1.HostInfo{Os: operatingSystem, Displays: displays, Encoder: encoder}
}

// buildTestController 构造支持三种解码的控制端能力。
func buildTestController(width uint32, height uint32, refreshHz uint32, isHDR bool) ControllerCapability {
	return ControllerCapability{
		Width:          width,
		Height:         height,
		RefreshHz:      refreshHz,
		IsHDRSupported: isHDR,
		DecoderCodecs:  []Codec{CodecH264, CodecHEVC, CodecAV1},
	}
}

// findResolutionChoice 在候选中按值查找。
func findResolutionChoice(t *testing.T, choices []Choice[Resolution], value Resolution) Choice[Resolution] {
	t.Helper()

	for _, choice := range choices {
		if choice.Value == value {
			return choice
		}
	}

	require.Failf(t, "未找到分辨率", "%v", value)

	return Choice[Resolution]{}
}

func TestComputeReturnsErrNoDisplay(t *testing.T) {
	_, err := Compute(Input{})
	assert.ErrorIs(t, err, ErrNoDisplay)

	_, err = Compute(Input{Host: &desklinkv1.HostInfo{}})
	assert.ErrorIs(t, err, ErrNoDisplay)
}

func TestComputeFallsBackWhenDisplayMissing(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS,
		nil,
		buildTestDisplay("a", "副屏", false, 1920, 1080, 60, false),
		buildTestDisplay("b", "主屏", true, 2560, 1440, 60, false),
	)

	options, err := Compute(Input{Host: host, DisplayID: "gone", Controller: buildTestController(1920, 1080, 60, false)})
	require.NoError(t, err)
	assert.Equal(t, "b", options.Display.GetId())
	assert.Equal(t, []string{"所选显示器已断开，已切换到 主屏"}, options.Adjustments)

	host.ActiveDisplayId = "a"
	options, err = Compute(Input{Host: host, DisplayID: "gone", Controller: buildTestController(1920, 1080, 60, false)})
	require.NoError(t, err)
	assert.Equal(t, "a", options.Display.GetId())
	assert.Equal(t, []string{"所选显示器已断开，已切换到 副屏"}, options.Adjustments)
}

func TestComputeUsesActiveDisplayWithoutNoticeWhenIDEmpty(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS,
		nil,
		buildTestDisplay("a", "副屏", false, 1920, 1080, 60, false),
		buildTestDisplay("b", "主屏", true, 2560, 1440, 60, false),
	)
	host.ActiveDisplayId = "a"

	options, err := Compute(Input{Host: host, Controller: buildTestController(1920, 1080, 60, false)})
	require.NoError(t, err)
	assert.Equal(t, "a", options.Display.GetId())
	assert.Empty(t, options.Adjustments)

	host.ActiveDisplayId = ""
	options, err = Compute(Input{Host: host})
	require.NoError(t, err)
	assert.Equal(t, "b", options.Display.GetId())
}

func TestComputeFallsBackToFirstDisplayWithoutPrimary(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS,
		nil,
		buildTestDisplay("a", "", false, 1920, 1080, 60, false),
	)

	options, err := Compute(Input{Host: host, DisplayID: "gone"})
	require.NoError(t, err)
	assert.Equal(t, []string{"所选显示器已断开，已切换到 a"}, options.Adjustments)
}

func TestComputeNeverExceedsNativeWithoutPrivacy(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 120)),
		buildTestDisplay("a", "主屏", true, 2560, 1440, 144, false),
	)

	options, err := Compute(Input{Host: host, DisplayID: "a", Controller: buildTestController(3840, 2160, 144, true)})
	require.NoError(t, err)
	assert.False(t, options.IsVirtualDisplay)

	for _, choice := range options.Resolutions {
		assert.LessOrEqual(t, countPixels(choice.Value), uint64(2560*1440), choice.Label)
	}

	assert.Equal(t, Resolution{Width: 2560, Height: 1440}, options.Resolutions[0].Value)
}

func TestComputeWindowsPrivacyUsesVirtualDisplay(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 120)),
		buildTestDisplay("a", "主屏", true, 1920, 1080, 60, true),
	)
	controller := buildTestController(3840, 2160, 120, true)

	options, err := Compute(Input{Host: host, DisplayID: "a", Controller: controller, IsPrivacyMode: true})
	require.NoError(t, err)
	assert.True(t, options.IsVirtualDisplay)
	assert.Equal(t, Resolution{Width: 3840, Height: 2160}, options.Resolutions[0].Value)
	assert.False(t, options.Resolutions[0].IsDisabled)
	assert.True(t, options.HDR.IsDisabled)
	assert.Equal(t, Resolution{Width: 3840, Height: 2160}, options.Presets[0].Resolution)
	assert.Equal(t, uint32(120), options.Presets[0].FPS)

	controller = buildTestController(5120, 2880, 120, true)
	host.Encoder = buildTestEncoder(buildTestLimit(3840, 2160, 120))
	options, err = Compute(Input{Host: host, DisplayID: "a", Controller: controller, IsPrivacyMode: true})
	require.NoError(t, err)
	assert.Equal(t, Resolution{Width: 5120, Height: 2880}, options.Resolutions[0].Value)
	assert.True(t, options.Resolutions[0].IsDisabled)
	assert.Equal(t, "被控端编码器最高 3840×2160", options.Resolutions[0].Reason)
	assert.Equal(t, Resolution{Width: 3840, Height: 2160}, options.Presets[0].Resolution)
}

func TestComputeMacOSPrivacyDoesNotUseVirtualDisplay(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS,
		buildTestEncoder(buildTestLimit(3840, 2160, 120)),
		buildTestDisplay("a", "主屏", true, 1920, 1080, 60, false),
	)

	options, err := Compute(Input{Host: host, DisplayID: "a", Controller: buildTestController(3840, 2160, 120, false), IsPrivacyMode: true})
	require.NoError(t, err)
	assert.False(t, options.IsVirtualDisplay)
	assert.Equal(t, Resolution{Width: 1920, Height: 1080}, options.Resolutions[0].Value)
}

func TestComputeRelayForcesSmoothPreset(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 120)),
		buildTestDisplay("a", "主屏", true, 3840, 2160, 144, true),
	)
	controller := buildTestController(2560, 1440, 120, true)
	selections := []Selection{
		{Preset: PresetHD},
		{Preset: PresetBalanced},
		{Preset: PresetSmooth},
		{Preset: PresetCustom, Resolution: Resolution{Width: 3840, Height: 2160}, FPS: 120, BitrateMbps: 100, Codec: CodecAV1, IsHDR: true},
		{},
	}

	for _, selection := range selections {
		options, err := Compute(Input{Host: host, DisplayID: "a", Controller: controller, IsRelay: true, Selection: selection})
		require.NoError(t, err)
		assert.True(t, options.IsRelay)
		assert.Equal(t, PresetSmooth, options.Selection.Preset)
		assert.Equal(t, options.Presets[2].Resolution, options.Selection.Resolution)
		assert.Equal(t, options.Presets[2].FPS, options.Selection.FPS)
		assert.Equal(t, CodecAuto, options.Selection.Codec)
		assert.False(t, options.Selection.IsHDR)
		assert.LessOrEqual(t, options.Selection.BitrateMbps, float64(RelayMaxBitrateMbps))
	}
}

func TestComputeRelayCapsBitrateAtTen(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(1920, 1080, 60)),
		buildTestDisplay("a", "主屏", true, 1920, 1080, 60, false),
	)

	options, err := Compute(Input{Host: host, Controller: buildTestController(1920, 1080, 60, false), IsRelay: true})
	require.NoError(t, err)
	assert.Equal(t, 10.0, options.Selection.BitrateMbps)
	assert.Equal(t, 10.0, options.Presets[2].BitrateMbps)
}

func TestComputeFallsBackWhenCapabilityMissing(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		nil,
		&desklinkv1.Display{Id: "a", NativeMode: &desklinkv1.DisplayMode{Width: 3840, Height: 2160}},
	)

	options, err := Compute(Input{Host: host})
	require.NoError(t, err)

	for _, choice := range options.FrameRates {
		assert.Equal(t, choice.Value > 60, choice.IsDisabled, choice.Label)
	}

	assert.False(t, options.Codecs[1].IsDisabled)
	assert.True(t, options.Codecs[2].IsDisabled)
	assert.Equal(t, uint32(60), options.Presets[0].FPS)
}

func TestComputeFallsBackWhenNativeModeMissing(t *testing.T) {
	display := &desklinkv1.Display{
		Id:    "a",
		Modes: []*desklinkv1.DisplayMode{{Width: 1280, Height: 720}, {Width: 2560, Height: 1440}},
	}
	options, err := Compute(Input{Host: buildTestHost(desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS, nil, display)})
	require.NoError(t, err)
	assert.Equal(t, Resolution{Width: 2560, Height: 1440}, options.Resolutions[0].Value)

	options, err = Compute(Input{Host: buildTestHost(desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS, nil, &desklinkv1.Display{Id: "b"})})
	require.NoError(t, err)
	assert.Equal(t, Resolution{Width: 1920, Height: 1080}, options.Resolutions[0].Value)
}
