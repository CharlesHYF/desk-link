// 验证编码格式与 HDR 置灰、自定义降级与 Moonlight 参数生成
// 创建日期：2026-12-07
// 修改日期：2026-12-10

package quality

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

func TestCodecDisabledReasons(t *testing.T) {
	encoder := &desklinkv1.Encoder{Codecs: []*desklinkv1.CodecSupport{
		{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_H264},
		{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_HEVC},
	}}
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		encoder,
		buildTestDisplay("a", "主屏", true, 1920, 1080, 60, false),
	)
	controller := buildTestController(1920, 1080, 60, false)
	controller.DecoderCodecs = []Codec{CodecH264, CodecAV1}

	options, err := Compute(Input{Host: host, Controller: controller})
	require.NoError(t, err)
	require.Len(t, options.Codecs, 4)

	assert.Equal(t, Choice[Codec]{Value: CodecAuto, Label: "自动"}, options.Codecs[0])
	assert.False(t, options.Codecs[1].IsDisabled)
	assert.True(t, options.Codecs[2].IsDisabled)
	assert.Equal(t, "本机不支持 HEVC 硬件解码", options.Codecs[2].Reason)
	assert.True(t, options.Codecs[3].IsDisabled)
	assert.Equal(t, "被控端不支持 AV1 编码", options.Codecs[3].Reason)
}

func TestCodecHostReasonWinsOverControllerReason(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		&desklinkv1.Encoder{Codecs: []*desklinkv1.CodecSupport{{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_H264}}},
		buildTestDisplay("a", "主屏", true, 1920, 1080, 60, false),
	)

	options, err := Compute(Input{Host: host, Controller: ControllerCapability{RefreshHz: 60}})
	require.NoError(t, err)
	assert.False(t, options.Codecs[1].IsDisabled)
	assert.Equal(t, "被控端不支持 AV1 编码", options.Codecs[3].Reason)
}

func TestHDRChoiceReasons(t *testing.T) {
	encoderWithout10Bit := &desklinkv1.Encoder{Codecs: []*desklinkv1.CodecSupport{
		{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_H264},
		{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_HEVC},
	}}

	cases := []struct {
		name           string
		isHostHDR      bool
		encoder        *desklinkv1.Encoder
		isControllerOK bool
		isDisabled     bool
		reason         string
	}{
		{name: "显示器未开启 HDR", isHostHDR: false, encoder: buildTestEncoder(), isControllerOK: true, isDisabled: true, reason: "被控端显示器未开启 HDR"},
		{name: "编码器不支持 10 位", isHostHDR: true, encoder: encoderWithout10Bit, isControllerOK: true, isDisabled: true, reason: "被控端编码器不支持 10 位"},
		{name: "控制端不支持 HDR", isHostHDR: true, encoder: buildTestEncoder(), isControllerOK: false, isDisabled: true, reason: "本机显示器不支持 HDR"},
		{name: "三者都满足", isHostHDR: true, encoder: buildTestEncoder(), isControllerOK: true, isDisabled: false, reason: ""},
		{name: "原因按顺序取第一个", isHostHDR: false, encoder: encoderWithout10Bit, isControllerOK: false, isDisabled: true, reason: "被控端显示器未开启 HDR"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			host := buildTestHost(
				desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
				testCase.encoder,
				buildTestDisplay("a", "主屏", true, 1920, 1080, 60, testCase.isHostHDR),
			)

			options, err := Compute(Input{Host: host, Controller: buildTestController(1920, 1080, 60, testCase.isControllerOK)})
			require.NoError(t, err)
			assert.Equal(t, testCase.isDisabled, options.HDR.IsDisabled)
			assert.Equal(t, testCase.reason, options.HDR.Reason)
		})
	}
}

func TestCustomSelectionKeepsValidValues(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 120)),
		buildTestDisplay("a", "主屏", true, 2560, 1440, 144, true),
	)
	requested := Selection{
		Preset:      PresetCustom,
		Resolution:  Resolution{Width: 1920, Height: 1080},
		FPS:         90,
		BitrateMbps: 30.2,
		Codec:       CodecHEVC,
		IsHDR:       true,
	}

	options, err := Compute(Input{Host: host, Controller: buildTestController(2560, 1440, 144, true), Selection: requested})
	require.NoError(t, err)
	assert.Empty(t, options.Adjustments)
	assert.Equal(t, Selection{
		Preset:      PresetCustom,
		Resolution:  Resolution{Width: 1920, Height: 1080},
		FPS:         90,
		BitrateMbps: 30,
		Codec:       CodecHEVC,
		IsHDR:       true,
	}, options.Selection)
}

func TestCustomSelectionDegradesUnsupportedValues(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		&desklinkv1.Encoder{
			Codecs: []*desklinkv1.CodecSupport{{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_H264}},
			Limits: []*desklinkv1.EncodeLimit{buildTestLimit(1920, 1080, 90)},
		},
		buildTestDisplay("a", "主屏", true, 2560, 1440, 144, false),
	)
	controller := buildTestController(2560, 1440, 120, false)
	requested := Selection{
		Preset:      PresetCustom,
		Resolution:  Resolution{Width: 2560, Height: 1440},
		FPS:         144,
		BitrateMbps: 200,
		Codec:       CodecAV1,
		IsHDR:       true,
	}

	options, err := Compute(Input{Host: host, Controller: controller, Selection: requested})
	require.NoError(t, err)
	assert.Equal(t, Resolution{Width: 1920, Height: 1080}, options.Selection.Resolution)
	assert.Equal(t, uint32(90), options.Selection.FPS)
	assert.Equal(t, CodecAuto, options.Selection.Codec)
	assert.False(t, options.Selection.IsHDR)
	assert.Equal(t, 150.0, options.Selection.BitrateMbps)
	assert.Equal(t, []string{
		"分辨率 已调整为 1920×1080：被控端编码器最高 1920×1080",
		"帧率 已调整为 90 fps：本机显示器最高 120 Hz",
		"编码格式 已调整为 自动：被控端不支持 AV1 编码",
		"HDR 已调整为 关：被控端显示器未开启 HDR",
		"码率 已调整为 150 Mbps：码率范围为 1 到 150 Mbps",
	}, options.Adjustments)
}

func TestCustomSelectionDegradesUnknownResolutionToHighestNotExceeding(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS,
		buildTestEncoder(buildTestLimit(3840, 2160, 60)),
		buildTestDisplay("a", "主屏", true, 2560, 1440, 60, false),
	)
	controller := buildTestController(1920, 1080, 60, false)

	options, err := Compute(Input{Host: host, Controller: controller, Selection: Selection{
		Preset:     PresetCustom,
		Resolution: Resolution{Width: 3840, Height: 2160},
		FPS:        60,
	}})
	require.NoError(t, err)
	assert.Equal(t, Resolution{Width: 2560, Height: 1440}, options.Selection.Resolution)
	assert.Equal(t, []string{"分辨率 已调整为 2560×1440：被控端显示器最高 2560×1440"}, options.Adjustments)

	options, err = Compute(Input{Host: host, Controller: controller, Selection: Selection{
		Preset:     PresetCustom,
		Resolution: Resolution{Width: 1600, Height: 900},
		FPS:        60,
	}})
	require.NoError(t, err)
	assert.Equal(t, Resolution{Width: 1280, Height: 720}, options.Selection.Resolution)
	assert.Equal(t, []string{"分辨率 已调整为 1280×720：不是可选分辨率"}, options.Adjustments)
}

func TestCustomSelectionPicksLowestWhenAllCandidatesExceed(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS,
		buildTestEncoder(buildTestLimit(3840, 2160, 60)),
		buildTestDisplay("a", "主屏", true, 1920, 1080, 60, false),
	)

	options, err := Compute(Input{Host: host, Controller: buildTestController(1920, 1080, 60, false), Selection: Selection{
		Preset:     PresetCustom,
		Resolution: Resolution{Width: 100, Height: 100},
		FPS:        20,
	}})
	require.NoError(t, err)
	assert.Equal(t, Resolution{Width: 1280, Height: 720}, options.Selection.Resolution)
	assert.Equal(t, uint32(30), options.Selection.FPS)
	assert.Len(t, options.Adjustments, 2)
	assert.Equal(t, "帧率 已调整为 30 fps：不是可选帧率", options.Adjustments[1])
}

func TestCustomSelectionFillsUnsetFieldsWithoutAdjustments(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 120)),
		buildTestDisplay("a", "主屏", true, 2560, 1440, 60, false),
	)

	options, err := Compute(Input{Host: host, Controller: buildTestController(1920, 1080, 60, false), Selection: Selection{Preset: PresetCustom}})
	require.NoError(t, err)
	assert.Empty(t, options.Adjustments)
	assert.Equal(t, options.Presets[1].Resolution, options.Selection.Resolution)
	assert.Equal(t, options.Presets[1].FPS, options.Selection.FPS)
	assert.Equal(t, options.RecommendedMbps, options.Selection.BitrateMbps)
}

func TestCustomSelectionDegradesVirtualDisplayResolutionToControllerNative(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 120)),
		buildTestDisplay("a", "主屏", true, 1920, 1080, 60, false),
	)

	options, err := Compute(Input{
		Host:          host,
		Controller:    buildTestController(2560, 1440, 120, false),
		IsPrivacyMode: true,
		Selection:     Selection{Preset: PresetCustom, Resolution: Resolution{Width: 3840, Height: 2160}, FPS: 120},
	})
	require.NoError(t, err)
	assert.Equal(t, Resolution{Width: 2560, Height: 1440}, options.Selection.Resolution)
	assert.Equal(t, "分辨率 已调整为 2560×1440：本机显示器最高 2560×1440", options.Adjustments[0])
	assert.Equal(t, uint32(120), options.Selection.FPS)
}

func TestBuildMoonlightArgs(t *testing.T) {
	args := BuildMoonlightArgs(Selection{
		Resolution:  Resolution{Width: 2560, Height: 1440},
		FPS:         120,
		BitrateMbps: 57.5,
		Codec:       CodecHEVC,
		IsHDR:       true,
	})
	assert.Equal(t, []string{"--resolution", "2560x1440", "--fps", "120", "--bitrate", "57500", "--video-codec", "HEVC", "--hdr", "--packet-size", "1024"}, args)

	args = BuildMoonlightArgs(Selection{
		Resolution:  Resolution{Width: 1920, Height: 1080},
		FPS:         60,
		BitrateMbps: 20,
		Codec:       CodecAuto,
	})
	assert.Equal(t, []string{"--resolution", "1920x1080", "--fps", "60", "--bitrate", "20000", "--video-codec", "auto", "--no-hdr", "--packet-size", "1024"}, args)

	args = BuildMoonlightArgs(Selection{Resolution: Resolution{Width: 1280, Height: 720}, FPS: 30, BitrateMbps: 1})
	assert.Equal(t, []string{"--resolution", "1280x720", "--fps", "30", "--bitrate", "1000", "--video-codec", "auto", "--no-hdr", "--packet-size", "1024"}, args)
}

func TestBuildMoonlightArgsKeepsVideoPacketsWithinTailnetMTU(t *testing.T) {
	args := BuildMoonlightArgs(Selection{Resolution: Resolution{Width: 1920, Height: 1080}, FPS: 60, BitrateMbps: 20})

	packetSizeIndex := -1

	for index, arg := range args {
		if arg == "--packet-size" {
			packetSizeIndex = index
		}
	}

	require.GreaterOrEqual(t, packetSizeIndex, 0, "Moonlight 经 [::1] 连接时按本地默认 1392 字节分包，超过 tailnet MTU 1280 会被分片")
	require.Less(t, packetSizeIndex+1, len(args))
	assert.Equal(t, strconv.Itoa(VideoPacketSizeBytes), args[packetSizeIndex+1])
	assert.LessOrEqual(t, VideoPacketSizeBytes+videoPacketOverheadBytes, tailnetMTUBytes)
}
