// 验证分辨率候选与帧率候选的置灰规则
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package quality

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

func TestResolutionCandidatesKeepAspectRatioWithEvenWidth(t *testing.T) {
	cases := []struct {
		name     string
		native   Resolution
		expected []Resolution
	}{
		{
			name:   "2880x1800",
			native: Resolution{Width: 2880, Height: 1800},
			expected: []Resolution{
				{Width: 2880, Height: 1800},
				{Width: 2304, Height: 1440},
				{Width: 1728, Height: 1080},
				{Width: 1152, Height: 720},
			},
		},
		{
			name:   "3440x1440",
			native: Resolution{Width: 3440, Height: 1440},
			expected: []Resolution{
				{Width: 3440, Height: 1440},
				{Width: 2580, Height: 1080},
				{Width: 1720, Height: 720},
			},
		},
		{
			name:   "3840x2160",
			native: Resolution{Width: 3840, Height: 2160},
			expected: []Resolution{
				{Width: 3840, Height: 2160},
				{Width: 2560, Height: 1440},
				{Width: 1920, Height: 1080},
				{Width: 1280, Height: 720},
			},
		},
		{
			name:     "1280x720",
			native:   Resolution{Width: 1280, Height: 720},
			expected: []Resolution{{Width: 1280, Height: 720}},
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			host := buildTestHost(
				desklinkv1.OperatingSystem_OPERATING_SYSTEM_MACOS,
				buildTestEncoder(buildTestLimit(7680, 4320, 60)),
				buildTestDisplay("a", "主屏", true, testCase.native.Width, testCase.native.Height, 60, false),
			)

			options, err := Compute(Input{Host: host, Controller: buildTestController(1920, 1080, 60, false)})
			require.NoError(t, err)

			values := []Resolution{}

			for _, choice := range options.Resolutions {
				values = append(values, choice.Value)
				assert.Equal(t, uint32(0), choice.Value.Width%2)
				assert.False(t, choice.IsDisabled)
			}

			assert.Equal(t, testCase.expected, values)
		})
	}
}

func TestResolutionDisabledByEncoderMaximum(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(2560, 1440, 60)),
		buildTestDisplay("a", "主屏", true, 3840, 2160, 60, false),
	)

	options, err := Compute(Input{Host: host, Controller: buildTestController(3840, 2160, 60, false)})
	require.NoError(t, err)

	top := findResolutionChoice(t, options.Resolutions, Resolution{Width: 3840, Height: 2160})
	assert.True(t, top.IsDisabled)
	assert.Equal(t, "被控端编码器最高 2560×1440", top.Reason)
	assert.Equal(t, "3840×2160", top.Label)
	assert.False(t, findResolutionChoice(t, options.Resolutions, Resolution{Width: 2560, Height: 1440}).IsDisabled)
	assert.Equal(t, Resolution{Width: 2560, Height: 1440}, options.Presets[0].Resolution)
}

func TestFrameRateDisabledByHostRefresh(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 144)),
		buildTestDisplay("a", "主屏", true, 1920, 1080, 60, false),
	)

	options, err := Compute(Input{Host: host, Controller: buildTestController(2560, 1440, 120, false)})
	require.NoError(t, err)

	for _, choice := range options.FrameRates {
		if choice.Value <= 60 {
			assert.False(t, choice.IsDisabled, choice.Label)

			continue
		}

		assert.True(t, choice.IsDisabled, choice.Label)
		assert.Equal(t, "被控端显示器最高 60 Hz", choice.Reason)
	}
}

func TestFrameRateReasonOrder(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(1920, 1080, 90), buildTestLimit(3840, 2160, 60)),
		buildTestDisplay("a", "主屏", true, 1920, 1080, 144, false),
	)

	options, err := Compute(Input{Host: host, Controller: buildTestController(1920, 1080, 120, false), Selection: Selection{Preset: PresetHD}})
	require.NoError(t, err)

	reasons := map[uint32]string{}

	for _, choice := range options.FrameRates {
		reasons[choice.Value] = choice.Reason
	}

	assert.Equal(t, "", reasons[90])
	assert.Equal(t, "被控端编码器在 1920×1080 下最高 90 fps", reasons[120])
	assert.Equal(t, "本机显示器最高 120 Hz", reasons[144])
	assert.Equal(t, "", reasons[30])
}

func TestFrameRateAlwaysAllowsThirty(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(3840, 2160, 0)),
		buildTestDisplay("a", "主屏", true, 1920, 1080, 0, false),
	)

	options, err := Compute(Input{Host: host})
	require.NoError(t, err)
	assert.False(t, options.FrameRates[0].IsDisabled)
	assert.Equal(t, uint32(30), options.FrameRates[0].Value)
}

func TestEncoderMaxFPSUsesSmallestCoveringLimit(t *testing.T) {
	encoder := buildEncoderCapability(buildTestEncoder(
		buildTestLimit(3840, 2160, 60),
		buildTestLimit(1920, 1080, 144),
		buildTestLimit(2560, 1440, 120),
	))

	assert.Equal(t, uint32(144), getEncodeMaxFPS(encoder, Resolution{Width: 1280, Height: 720}))
	assert.Equal(t, uint32(120), getEncodeMaxFPS(encoder, Resolution{Width: 2304, Height: 1440}))
	assert.Equal(t, uint32(60), getEncodeMaxFPS(encoder, Resolution{Width: 3840, Height: 2160}))
	assert.Equal(t, uint32(0), getEncodeMaxFPS(encoder, Resolution{Width: 5120, Height: 2880}))
	assert.Equal(t, Resolution{Width: 3840, Height: 2160}, encoder.maxResolution)
}
