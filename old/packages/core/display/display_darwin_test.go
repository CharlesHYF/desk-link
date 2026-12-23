// macOS 显示器查询的实机测试与文本解析测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package display

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListQueriesRealDisplaysOnDarwin(t *testing.T) {
	displays, err := List(context.Background())
	require.NoError(t, err)

	if len(displays) == 0 {
		t.Skip("当前环境没有活动显示器(例如无屏幕的 CI 机器)，跳过实机查询断言")
	}

	assert.True(t, displays[0].IsPrimary, "主屏必须排第一")

	for _, display := range displays {
		assert.NotEmpty(t, display.ID)
		assert.NotEmpty(t, display.Name)
		assert.NotEmpty(t, display.Modes)
		assert.NotZero(t, display.NativeMode.Width)
		assert.NotZero(t, display.MaxRefreshHz)
	}
}

func TestParseDisplayTextBuildsDisplays(t *testing.T) {
	text := "D\t1\t1\t1\t1\t内置显示器\n" +
		"M\t2880\t1864\t59.940\t1\n" +
		"M\t1920\t1200\t0.000\t0\n" +
		"D\t2\t0\t0\t0\t外接显示器\n" +
		"M\t3840\t2160\t60.000\t1\n"

	displays, err := parseDisplayText(text)
	require.NoError(t, err)
	require.Len(t, displays, 2)

	assert.Equal(t, "1", displays[0].ID)
	assert.Equal(t, "内置显示器", displays[0].Name)
	assert.True(t, displays[0].IsPrimary)
	assert.True(t, displays[0].IsHDRSupported)
	assert.Equal(t, Mode{Width: 2880, Height: 1864, RefreshHz: 60}, displays[0].NativeMode)
	assert.Len(t, displays[0].Modes, 2)
	assert.Equal(t, uint32(60), displays[0].Modes[1].RefreshHz)
	assert.False(t, displays[1].IsPrimary)
	assert.Equal(t, Mode{Width: 3840, Height: 2160, RefreshHz: 60}, displays[1].NativeMode)
}

func TestParseDisplayTextRejectsMalformedLines(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{name: "模式行在显示器行之前", text: "M\t1920\t1080\t60.0\t1\n"},
		{name: "显示器行字段不足", text: "D\t1\t1\n"},
		{name: "模式行数值无效", text: "D\t1\t1\t0\t0\t屏\nM\tabc\t1080\t60.0\t1\n"},
		{name: "未知行类型", text: "X\t1\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			displays, err := parseDisplayText(tc.text)

			assert.ErrorIs(t, err, ErrQueryFailed)
			assert.Nil(t, displays)
		})
	}
}

func TestParseDisplayTextReturnsEmptyForNoDisplays(t *testing.T) {
	displays, err := parseDisplayText("")

	require.NoError(t, err)
	assert.Empty(t, displays)
}
