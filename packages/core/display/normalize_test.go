// 显示器列表归一化与比较的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeSortsAndDeduplicatesModes(t *testing.T) {
	raw := []Display{{
		ID: "1",
		Modes: []Mode{
			{Width: 1920, Height: 1080, RefreshHz: 60},
			{Width: 3840, Height: 2160, RefreshHz: 60},
			{Width: 1920, Height: 1080, RefreshHz: 144},
			{Width: 3840, Height: 2160, RefreshHz: 60},
			{Width: 1920, Height: 1200, RefreshHz: 60},
			{Width: 0, Height: 1080, RefreshHz: 60},
		},
	}}

	result := Normalize(raw)

	require.Len(t, result, 1)
	assert.Equal(t, []Mode{
		{Width: 3840, Height: 2160, RefreshHz: 60},
		{Width: 1920, Height: 1200, RefreshHz: 60},
		{Width: 1920, Height: 1080, RefreshHz: 144},
		{Width: 1920, Height: 1080, RefreshHz: 60},
	}, result[0].Modes)
}

func TestNormalizeTreatsZeroRefreshAsSixty(t *testing.T) {
	raw := []Display{{
		ID:         "1",
		NativeMode: Mode{Width: 2560, Height: 1440},
		Modes: []Mode{
			{Width: 2560, Height: 1440, RefreshHz: 0},
			{Width: 2560, Height: 1440, RefreshHz: 60},
		},
	}}

	result := Normalize(raw)

	assert.Equal(t, []Mode{{Width: 2560, Height: 1440, RefreshHz: 60}}, result[0].Modes)
	assert.Equal(t, Mode{Width: 2560, Height: 1440, RefreshHz: 60}, result[0].NativeMode)
	assert.Equal(t, uint32(60), result[0].MaxRefreshHz)
}

func TestRoundRefreshHz(t *testing.T) {
	cases := []struct {
		name      string
		refreshHz float64
		expected  uint32
	}{
		{name: "59.94 取整为 60", refreshHz: 59.94, expected: 60},
		{name: "119.88 取整为 120", refreshHz: 119.88, expected: 120},
		{name: "143.5 四舍五入为 144", refreshHz: 143.5, expected: 144},
		{name: "0 按 60 处理", refreshHz: 0, expected: 60},
		{name: "0.4 取整后为 0 按 60 处理", refreshHz: 0.4, expected: 60},
		{name: "负数按 60 处理", refreshHz: -1, expected: 60},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, roundRefreshHz(tc.refreshHz))
		})
	}
}

func TestNormalizePicksLargestModeWhenNativeMissing(t *testing.T) {
	raw := []Display{{
		ID: "1",
		Modes: []Mode{
			{Width: 1920, Height: 1080, RefreshHz: 144},
			{Width: 3840, Height: 2160, RefreshHz: 30},
			{Width: 3840, Height: 2160, RefreshHz: 60},
			{Width: 2560, Height: 1440, RefreshHz: 165},
		},
	}}

	result := Normalize(raw)

	assert.Equal(t, Mode{Width: 3840, Height: 2160, RefreshHz: 60}, result[0].NativeMode)
}

func TestNormalizeKeepsProvidedNativeMode(t *testing.T) {
	raw := []Display{{
		ID:         "1",
		NativeMode: Mode{Width: 2560, Height: 1440, RefreshHz: 144},
		Modes: []Mode{
			{Width: 3840, Height: 2160, RefreshHz: 60},
			{Width: 2560, Height: 1440, RefreshHz: 144},
		},
	}}

	result := Normalize(raw)

	assert.Equal(t, Mode{Width: 2560, Height: 1440, RefreshHz: 144}, result[0].NativeMode)
}

func TestNormalizeMaxRefreshHzOnlyConsidersNativeResolution(t *testing.T) {
	raw := []Display{{
		ID:         "1",
		NativeMode: Mode{Width: 3840, Height: 2160, RefreshHz: 60},
		Modes: []Mode{
			{Width: 3840, Height: 2160, RefreshHz: 60},
			{Width: 3840, Height: 2160, RefreshHz: 120},
			{Width: 1920, Height: 1080, RefreshHz: 240},
		},
	}}

	result := Normalize(raw)

	assert.Equal(t, uint32(120), result[0].MaxRefreshHz)
}

func TestNormalizeKeepsOnlyFirstDisplayForSameID(t *testing.T) {
	raw := []Display{
		{ID: "1", Name: "镜像主"},
		{ID: "1", Name: "镜像副"},
		{ID: "2", Name: "另一块"},
	}

	result := Normalize(raw)

	require.Len(t, result, 2)
	assert.Equal(t, "镜像主", result[0].Name)
	assert.Equal(t, "2", result[1].ID)
}

func TestNormalizeHandlesEmptyInput(t *testing.T) {
	assert.Equal(t, []Display{}, Normalize(nil))
	assert.Equal(t, uint32(0), Normalize([]Display{{ID: "1"}})[0].MaxRefreshHz)
}

func TestNormalizeDoesNotModifyInput(t *testing.T) {
	raw := []Display{{
		ID: "1",
		Modes: []Mode{
			{Width: 1280, Height: 720, RefreshHz: 0},
			{Width: 1920, Height: 1080, RefreshHz: 60},
		},
	}}

	Normalize(raw)

	assert.Equal(t, Mode{Width: 1280, Height: 720, RefreshHz: 0}, raw[0].Modes[0])
	assert.Equal(t, Mode{}, raw[0].NativeMode)
}

func TestEqual(t *testing.T) {
	base := []Display{{
		ID:         "1",
		Name:       "主屏",
		IsPrimary:  true,
		NativeMode: Mode{Width: 1920, Height: 1080, RefreshHz: 60},
		Modes:      []Mode{{Width: 1920, Height: 1080, RefreshHz: 60}},
	}}

	changedHDR := []Display{base[0]}
	changedHDR[0].IsHDREnabled = true

	changedDeviceID := []Display{base[0]}
	changedDeviceID[0].DeviceID = "{a1b2c3d4-0000-5abc-8def-0123456789ab}"

	changedMode := []Display{base[0]}
	changedMode[0].Modes = []Mode{{Width: 1920, Height: 1080, RefreshHz: 144}}

	cases := []struct {
		name     string
		right    []Display
		expected bool
	}{
		{name: "顺序与字段都相同", right: []Display{base[0]}, expected: true},
		{name: "字段全部重新构造后仍相同", right: []Display{{ID: "1", Name: "主屏", IsPrimary: true, NativeMode: base[0].NativeMode, Modes: []Mode{{Width: 1920, Height: 1080, RefreshHz: 60}}}}, expected: true},
		{name: "HDR 字段不同", right: changedHDR, expected: false},
		{name: "设备 ID 不同", right: changedDeviceID, expected: false},
		{name: "模式不同", right: changedMode, expected: false},
		{name: "数量不同", right: []Display{base[0], {ID: "2"}}, expected: false},
		{name: "一边为空", right: nil, expected: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, Equal(base, tc.right))
		})
	}

	assert.True(t, Equal(nil, []Display{}))
}

func TestEqualRespectsOrder(t *testing.T) {
	first := Display{ID: "1"}
	second := Display{ID: "2"}

	assert.False(t, Equal([]Display{first, second}, []Display{second, first}))
}
