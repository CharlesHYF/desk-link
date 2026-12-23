// 计算默认码率并格式化码率文案
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package quality

import (
	"fmt"
	"math"
)

// resolutionFactor 是某个像素数对应的分辨率码率系数。
type resolutionFactor struct {
	pixels uint64
	factor float64
}

// listResolutionFactors 返回 moonlight-qt 的分辨率系数表，按像素数升序。
func listResolutionFactors() []resolutionFactor {
	return []resolutionFactor{
		{pixels: 640 * 360, factor: 1},
		{pixels: 854 * 480, factor: 2},
		{pixels: 1280 * 720, factor: 5},
		{pixels: 1920 * 1080, factor: 10},
		{pixels: 2560 * 1440, factor: 20},
		{pixels: 3840 * 2160, factor: 40},
	}
}

// SuggestBitrate 按 moonlight-qt 的默认公式计算推荐码率（Mbps），结果为 1 到 150 的整数。
func SuggestBitrate(resolution Resolution, fps uint32) float64 {
	bitrate := math.Round(getResolutionFactor(countPixels(resolution)) * getFrameRateFactor(fps))

	return math.Min(math.Max(bitrate, BitrateMinMbps), BitrateMaxMbps)
}

// getResolutionFactor 按像素数在系数表内线性插值，超出两端取端点。
func getResolutionFactor(pixels uint64) float64 {
	factors := listResolutionFactors()

	if pixels <= factors[0].pixels {
		return factors[0].factor
	}

	last := factors[len(factors)-1]

	if pixels >= last.pixels {
		return last.factor
	}

	for index := 1; index < len(factors); index++ {
		upper := factors[index]

		if pixels > upper.pixels {
			continue
		}

		lower := factors[index-1]
		progress := float64(pixels-lower.pixels) / float64(upper.pixels-lower.pixels)

		return lower.factor + (upper.factor-lower.factor)*progress
	}

	return last.factor
}

// getFrameRateFactor 获取帧率系数，超过 60 fps 后按平方根增长。
func getFrameRateFactor(fps uint32) float64 {
	if fps <= PresetMaxFPS {
		return float64(fps) / minimumFPS
	}

	return math.Sqrt(float64(fps)/PresetMaxFPS) * PresetMaxFPS / minimumFPS
}

// roundBitrateStep 把码率限制在 1 到 150 Mbps 并按 0.5 取整。
func roundBitrateStep(bitrate float64) float64 {
	limited := math.Min(math.Max(bitrate, BitrateMinMbps), BitrateMaxMbps)

	return math.Round(limited/BitrateStepMbps) * BitrateStepMbps
}

// formatBitrate 格式化码率，整数不带小数，非整数保留一位。
func formatBitrate(bitrate float64) string {
	if bitrate == math.Trunc(bitrate) {
		return fmt.Sprintf("%d Mbps", int64(bitrate))
	}

	return fmt.Sprintf("%.1f Mbps", bitrate)
}
