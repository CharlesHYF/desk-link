// 验证默认码率公式与推荐值判定
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package quality

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

func TestSuggestBitrateAnchors(t *testing.T) {
	cases := []struct {
		name       string
		resolution Resolution
		fps        uint32
		expected   float64
	}{
		{name: "360p30", resolution: Resolution{Width: 640, Height: 360}, fps: 30, expected: 1},
		{name: "480p60", resolution: Resolution{Width: 854, Height: 480}, fps: 60, expected: 4},
		{name: "720p60", resolution: Resolution{Width: 1280, Height: 720}, fps: 60, expected: 10},
		{name: "1080p60", resolution: Resolution{Width: 1920, Height: 1080}, fps: 60, expected: 20},
		{name: "1440p60", resolution: Resolution{Width: 2560, Height: 1440}, fps: 60, expected: 40},
		{name: "4K60", resolution: Resolution{Width: 3840, Height: 2160}, fps: 60, expected: 80},
		{name: "4K120", resolution: Resolution{Width: 3840, Height: 2160}, fps: 120, expected: 113},
		{name: "4K144", resolution: Resolution{Width: 3840, Height: 2160}, fps: 144, expected: 124},
		{name: "1080p30", resolution: Resolution{Width: 1920, Height: 1080}, fps: 30, expected: 10},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, SuggestBitrate(testCase.resolution, testCase.fps))
		})
	}
}

func TestSuggestBitrateClampsEndpoints(t *testing.T) {
	assert.Equal(t, 1.0, SuggestBitrate(Resolution{Width: 320, Height: 180}, 30))
	assert.Equal(t, 1.0, SuggestBitrate(Resolution{Width: 1, Height: 1}, 0))
	assert.Equal(t, 40.0, getResolutionFactor(countPixels(Resolution{Width: 7680, Height: 4320})))
	assert.Equal(t, 150.0, SuggestBitrate(Resolution{Width: 7680, Height: 4320}, 240))
}

func TestSuggestBitrateInterpolatesBetweenAnchors(t *testing.T) {
	middle := (uint64(1920*1080) + uint64(2560*1440)) / 2

	assert.InDelta(t, 15.0, getResolutionFactor(middle), 0.001)
}

func TestFormatBitrate(t *testing.T) {
	assert.Equal(t, "57 Mbps", formatBitrate(57))
	assert.Equal(t, "7.5 Mbps", formatBitrate(7.5))
}

func TestBitrateHighJudgedAgainstDoubleRecommended(t *testing.T) {
	host := buildTestHost(
		desklinkv1.OperatingSystem_OPERATING_SYSTEM_WINDOWS,
		buildTestEncoder(buildTestLimit(1920, 1080, 60)),
		buildTestDisplay("a", "主屏", true, 1920, 1080, 60, false),
	)
	controller := buildTestController(1920, 1080, 60, false)

	cases := []struct {
		bitrate  float64
		expected bool
	}{
		{bitrate: 40, expected: false},
		{bitrate: 40.5, expected: true},
		{bitrate: 20, expected: false},
	}

	for _, testCase := range cases {
		options, err := Compute(Input{Host: host, Controller: controller, Selection: Selection{
			Preset:      PresetCustom,
			Resolution:  Resolution{Width: 1920, Height: 1080},
			FPS:         60,
			BitrateMbps: testCase.bitrate,
		}})
		require.NoError(t, err)
		assert.Equal(t, 20.0, options.RecommendedMbps)
		assert.Equal(t, testCase.expected, options.IsBitrateHigh, testCase.bitrate)
	}
}
