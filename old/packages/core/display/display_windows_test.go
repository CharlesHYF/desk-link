// Windows 显示器查询的实机测试与辅助函数测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListQueriesRealDisplaysOnWindows(t *testing.T) {
	displays, err := List(context.Background())
	require.NoError(t, err)

	if len(displays) == 0 {
		t.Skip("当前环境没有活动显示器(例如无桌面会话的 CI 机器)，跳过实机查询断言")
	}

	assert.True(t, displays[0].IsPrimary, "主屏必须排第一")

	for _, display := range displays {
		assert.NotEmpty(t, display.ID)
		assert.Regexp(t, `^\{[0-9a-f]{8}-[0-9a-f]{4}-5[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\}$`, display.DeviceID)
		assert.NotEmpty(t, display.Name)
		assert.NotZero(t, display.NativeMode.Width)
	}
}

func TestRationalToRefreshHz(t *testing.T) {
	assert.Equal(t, uint32(60), rationalToRefreshHz(59940, 1000))
	assert.Equal(t, uint32(144), rationalToRefreshHz(144000, 1000))
	assert.Equal(t, uint32(0), rationalToRefreshHz(60, 0))
}

func TestBuildDisplayName(t *testing.T) {
	assert.Equal(t, "DELL U2720Q", buildDisplayName("DELL U2720Q", `\\.\DISPLAY1`, 0))
	assert.Equal(t, "显示器 2", buildDisplayName("", `\\.\DISPLAY2`, 0))
	assert.Equal(t, "显示器 3", buildDisplayName("", `未知`, 2))
}

func TestResolveSourceModeIndex(t *testing.T) {
	plain := pathInfo{Source: pathSourceInfo{ModeInfoIdx: 3}}
	index, isValid := resolveSourceModeIndex(plain)
	assert.True(t, isValid)
	assert.Equal(t, uint32(3), index)

	_, isValid = resolveSourceModeIndex(pathInfo{Source: pathSourceInfo{ModeInfoIdx: invalidModeIndex}})
	assert.False(t, isValid)

	virtual := pathInfo{Flags: pathSupportVirtualMode, Source: pathSourceInfo{ModeInfoIdx: 5<<16 | 1}}
	index, isValid = resolveSourceModeIndex(virtual)
	assert.True(t, isValid)
	assert.Equal(t, uint32(5), index)

	invalidVirtual := pathInfo{Flags: pathSupportVirtualMode, Source: pathSourceInfo{ModeInfoIdx: 0xFFFF<<16 | 1}}
	_, isValid = resolveSourceModeIndex(invalidVirtual)
	assert.False(t, isValid)
}
