// 验证三档预设的数值与名称，对应 PRD 3.6 示例表
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package quality

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// assertPreset 校验一档预设的分辨率、帧率与码率。
func assertPreset(t *testing.T, preset PresetChoice, width uint32, height uint32, fps uint32, bitrate float64) {
	t.Helper()

	assert.Equal(t, Resolution{Width: width, Height: height}, preset.Resolution)
	assert.Equal(t, fps, preset.FPS)
	assert.Equal(t, bitrate, preset.BitrateMbps)
}

func TestPresetsMatchPRDExampleTable(t *testing.T) {
	cases := []struct {
		name       string
		display    *desklinkv1.Display
		encoder    *desklinkv1.Encoder
		controller ControllerCapability
		expected   [3][4]float64
	}{
		{
			name:       "4K144 被控端与 1440p120 控制端",
			display:    buildTestDisplay("a", "主屏", true, 3840, 2160, 144, true),
			encoder:    buildTestEncoder(buildTestLimit(3840, 2160, 120)),
			controller: buildTestController(2560, 1440, 120, true),
			expected: [3][4]float64{
				{3840, 2160, 120, 113},
				{2560, 1440, 60, 40},
				{1920, 1080, 60, 20},
			},
		},
		{
			name:       "1440p60 被控端与 1080p60 控制端",
			display:    buildTestDisplay("a", "主屏", true, 2560, 1440, 60, false),
			encoder:    buildTestEncoder(buildTestLimit(3840, 2160, 120)),
			controller: buildTestController(1920, 1080, 60, false),
			expected: [3][4]float64{
				{2560, 1440, 60, 40},
				{1920, 1080, 60, 20},
				{1280, 720, 60, 10},
			},
		},
		{
			name:       "1080p60 被控端",
			display:    buildTestDisplay("a", "主屏", true, 1920, 1080, 60, false),
			encoder:    buildTestEncoder(buildTestLimit(3840, 2160, 120)),
			controller: buildTestController(3840, 2160, 144, true),
			expected: [3][4]float64{
				{1920, 1080, 60, 20},
				{1920, 1080, 60, 12},
				{1280, 720, 60, 10},
			},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			host := buildTestHost(desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS, testCase.encoder, testCase.display)

			options, err := Compute(Input{Host: host, Controller: testCase.controller})
			require.NoError(t, err)
			require.Len(t, options.Presets, 3)

			for index, preset := range options.Presets {
				expected := testCase.expected[index]
				assertPreset(t, preset, uint32(expected[0]), uint32(expected[1]), uint32(expected[2]), expected[3])
			}

			assert.Equal(t, []Preset{PresetHD, PresetBalanced, PresetSmooth}, []Preset{options.Presets[0].Value, options.Presets[1].Value, options.Presets[2].Value})
		})
	}
}

func TestPresetLabels(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 120)),
		buildTestDisplay("a", "主屏", true, 2560, 1440, 120, false),
	)

	options, err := Compute(Input{Host: host, Controller: buildTestController(2560, 1440, 120, false)})
	require.NoError(t, err)
	assert.Equal(t, "高清 · 2560×1440 · 120 fps · 57 Mbps", options.Presets[0].Label)
	assert.Equal(t, "均衡 · 1920×1080 · 60 fps · 20 Mbps", options.Presets[1].Label)
	assert.Equal(t, "流畅 · 1280×720 · 60 fps · 10 Mbps", options.Presets[2].Label)
}

func TestPresetBalancedSameResolutionRoundsToHalfStep(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 120)),
		buildTestDisplay("a", "主屏", true, 1920, 1080, 30, false),
	)

	options, err := Compute(Input{Host: host, Controller: buildTestController(1920, 1080, 60, false)})
	require.NoError(t, err)
	assertPreset(t, options.Presets[0], 1920, 1080, 30, 10)
	assertPreset(t, options.Presets[1], 1920, 1080, 30, 6)
	assert.Equal(t, "均衡 · 1920×1080 · 30 fps · 6 Mbps", options.Presets[1].Label)
}

func TestPresetSmoothFallsBackToLowestWhenNativeBelow720(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS,
		nil,
		buildTestDisplay("a", "主屏", true, 1024, 600, 60, false),
	)

	options, err := Compute(Input{Host: host, Controller: buildTestController(1920, 1080, 60, false)})
	require.NoError(t, err)

	for _, preset := range options.Presets {
		assert.Equal(t, Resolution{Width: 1024, Height: 600}, preset.Resolution)
	}
}

func TestPresetSelectionsUseAutoCodecAndNoHDR(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 120)),
		buildTestDisplay("a", "主屏", true, 3840, 2160, 144, true),
	)

	for _, preset := range []Preset{PresetHD, PresetBalanced, PresetSmooth} {
		options, err := Compute(Input{Host: host, Controller: buildTestController(3840, 2160, 144, true), Selection: Selection{Preset: preset, IsHDR: true, Codec: CodecAV1}})
		require.NoError(t, err)
		assert.Equal(t, preset, options.Selection.Preset)
		assert.Equal(t, CodecAuto, options.Selection.Codec)
		assert.False(t, options.Selection.IsHDR)
		assert.Empty(t, options.Adjustments)
	}

	options, err := Compute(Input{Host: host, Controller: buildTestController(3840, 2160, 144, true)})
	require.NoError(t, err)
	assert.Equal(t, PresetBalanced, options.Selection.Preset)
}
