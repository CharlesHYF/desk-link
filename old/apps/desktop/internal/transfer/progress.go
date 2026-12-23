// 按滑动窗口计算传输速度与剩余时间，并对进度回调做节流
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package transfer

import "time"

// SpeedWindow 是计算传输速度的滑动窗口长度。
const SpeedWindow = 3 * time.Second

// ProgressInterval 是同一个文件两次进度回调之间的最短间隔。
const ProgressInterval = 250 * time.Millisecond

// UnknownRemainingSeconds 表示速度为零无法估算剩余时间。
const UnknownRemainingSeconds = -1

// speedSample 是某一时刻本批已发送的累计字节数。
type speedSample struct {
	at        time.Time
	sentBytes int64
}

// SpeedMeter 按滑动窗口内的累计字节变化计算本批文件的传输速度。
type SpeedMeter struct {
	window  time.Duration
	samples []speedSample
}

// NewSpeedMeter 创建窗口长度为 window 的速度计算器。
func NewSpeedMeter(window time.Duration) *SpeedMeter {
	return &SpeedMeter{window: window}
}

// Record 记录 now 时刻本批累计已发送字节数，并丢弃窗口之外的旧样本。
func (meter *SpeedMeter) Record(now time.Time, sentBytes int64) {
	meter.samples = append(meter.samples, speedSample{at: now, sentBytes: sentBytes})
	meter.trim(now)
}

// GetBytesPerSecond 获取 now 时刻窗口内的平均速度，样本不足两个或时间没有推进时返回 0。
func (meter *SpeedMeter) GetBytesPerSecond(now time.Time) int64 {
	meter.trim(now)

	if len(meter.samples) < 2 {
		return 0
	}

	first := meter.samples[0]
	last := meter.samples[len(meter.samples)-1]
	elapsed := last.at.Sub(first.at)

	if elapsed <= 0 {
		return 0
	}

	return int64(float64(last.sentBytes-first.sentBytes) / elapsed.Seconds())
}

// trim 丢弃早于窗口起点的样本，但保留窗口内最早样本之前的一个样本以覆盖整个窗口。
func (meter *SpeedMeter) trim(now time.Time) {
	boundary := now.Add(-meter.window)
	keepFrom := 0

	for index, sample := range meter.samples {
		if sample.at.After(boundary) {
			break
		}

		keepFrom = index
	}

	meter.samples = meter.samples[keepFrom:]
}

// CalculateRemainingSeconds 计算剩余时间，速度为零时返回 UnknownRemainingSeconds，没有剩余字节时返回 0。
func CalculateRemainingSeconds(remainingBytes int64, bytesPerSecond int64) int64 {
	if remainingBytes <= 0 {
		return 0
	}

	if bytesPerSecond <= 0 {
		return UnknownRemainingSeconds
	}

	return (remainingBytes + bytesPerSecond - 1) / bytesPerSecond
}

// ProgressThrottle 对每个文件的进度回调节流，状态变化时放行。
type ProgressThrottle struct {
	interval time.Duration
	lastAt   map[string]time.Time
}

// NewProgressThrottle 创建同一个文件两次放行至少间隔 interval 的节流器。
func NewProgressThrottle(interval time.Duration) *ProgressThrottle {
	return &ProgressThrottle{interval: interval, lastAt: map[string]time.Time{}}
}

// ShouldEmit 判断是否放行 fileID 在 now 时刻的进度回调，放行时记录时间，isStatusChange 为 true 时一定放行。
func (throttle *ProgressThrottle) ShouldEmit(fileID string, now time.Time, isStatusChange bool) bool {
	last, isSeen := throttle.lastAt[fileID]

	if !isStatusChange && isSeen && now.Sub(last) < throttle.interval {
		return false
	}

	throttle.lastAt[fileID] = now

	return true
}
