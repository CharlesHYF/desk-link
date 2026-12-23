// 传输速度窗口、剩余时间与进度回调节流的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package transfer

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestSpeedMeterUsesSlidingWindow(t *testing.T) {
	start := time.Unix(1000, 0)
	meter := NewSpeedMeter(SpeedWindow)

	assert.Equal(t, int64(0), meter.GetBytesPerSecond(start))

	meter.Record(start, 0)

	assert.Equal(t, int64(0), meter.GetBytesPerSecond(start), "只有一个样本时速度为 0")

	meter.Record(start.Add(time.Second), 1000)

	assert.Equal(t, int64(1000), meter.GetBytesPerSecond(start.Add(time.Second)))

	meter.Record(start.Add(2*time.Second), 3000)
	meter.Record(start.Add(4*time.Second), 7000)

	assert.Equal(t, int64(2000), meter.GetBytesPerSecond(start.Add(4*time.Second)), "窗口为最近 3 秒：(7000-1000)/3")
}

func TestSpeedMeterDropsStaleSamplesWhenIdle(t *testing.T) {
	start := time.Unix(1000, 0)
	meter := NewSpeedMeter(SpeedWindow)

	meter.Record(start, 0)
	meter.Record(start.Add(time.Second), 1000)

	assert.Equal(t, int64(0), meter.GetBytesPerSecond(start.Add(10*time.Second)), "停止发送超过窗口后速度归零")
}

func TestSpeedMeterIgnoresSameInstantSamples(t *testing.T) {
	start := time.Unix(1000, 0)
	meter := NewSpeedMeter(SpeedWindow)

	meter.Record(start, 0)
	meter.Record(start, 500)

	assert.Equal(t, int64(0), meter.GetBytesPerSecond(start))
}

func TestCalculateRemainingSeconds(t *testing.T) {
	testCases := []struct {
		name           string
		remainingBytes int64
		bytesPerSecond int64
		expected       int64
	}{
		{name: "整除", remainingBytes: 10000, bytesPerSecond: 2000, expected: 5},
		{name: "向上取整", remainingBytes: 1001, bytesPerSecond: 1000, expected: 2},
		{name: "速度为零无法估算", remainingBytes: 500, bytesPerSecond: 0, expected: UnknownRemainingSeconds},
		{name: "没有剩余字节", remainingBytes: 0, bytesPerSecond: 0, expected: 0},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, CalculateRemainingSeconds(testCase.remainingBytes, testCase.bytesPerSecond))
		})
	}
}

func TestProgressThrottleLimitsPerFile(t *testing.T) {
	start := time.Unix(1000, 0)
	throttle := NewProgressThrottle(ProgressInterval)

	assert.True(t, throttle.ShouldEmit("f1", start, false), "首次回调放行")
	assert.False(t, throttle.ShouldEmit("f1", start.Add(100*time.Millisecond), false))
	assert.False(t, throttle.ShouldEmit("f1", start.Add(249*time.Millisecond), false))
	assert.True(t, throttle.ShouldEmit("f1", start.Add(250*time.Millisecond), false))
	assert.False(t, throttle.ShouldEmit("f1", start.Add(300*time.Millisecond), false))
}

func TestProgressThrottleAllowsStatusChangeImmediately(t *testing.T) {
	start := time.Unix(1000, 0)
	throttle := NewProgressThrottle(ProgressInterval)

	assert.True(t, throttle.ShouldEmit("f1", start, false))
	assert.True(t, throttle.ShouldEmit("f1", start.Add(10*time.Millisecond), true))
	assert.False(t, throttle.ShouldEmit("f1", start.Add(20*time.Millisecond), false), "状态变化重新计时")
}

func TestProgressThrottleTracksFilesIndependently(t *testing.T) {
	start := time.Unix(1000, 0)
	throttle := NewProgressThrottle(ProgressInterval)

	assert.True(t, throttle.ShouldEmit("f1", start, false))
	assert.True(t, throttle.ShouldEmit("f2", start.Add(10*time.Millisecond), false))
	assert.False(t, throttle.ShouldEmit("f1", start.Add(20*time.Millisecond), false))
}
