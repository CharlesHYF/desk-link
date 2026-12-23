// 控制台会话显示器查询的单元测试
// 创建日期：2026-12-11
// 修改日期：2026-12-11

package hostinfo

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/display"
)

// sampleDisplays 是控制台会话里查询到的一块主屏。
var sampleDisplays = []display.Display{
	{
		ID:         `\\.\DISPLAY1`,
		DeviceID:   "{adcff237-d8d0-5ea3-b099-8088c6b66298}",
		Name:       "显示器 1",
		IsPrimary:  true,
		NativeMode: display.Mode{Width: 2880, Height: 1800, RefreshHz: 120},
		Modes: []display.Mode{
			{Width: 2880, Height: 1800, RefreshHz: 120},
		},
		MaxRefreshHz: 120,
	},
}

func TestConsoleDisplayListerParsesHelperOutput(t *testing.T) {
	var output bytes.Buffer
	require.NoError(t, encodeDisplays(&output, sampleDisplays))

	lister := newConsoleDisplayLister(func(context.Context) ([]byte, error) {
		return output.Bytes(), nil
	}, time.Second, time.Now)

	displays, err := lister(context.Background())

	require.NoError(t, err)
	assert.Equal(t, sampleDisplays, displays)
}

func TestConsoleDisplayListerReusesResultWithinCacheDuration(t *testing.T) {
	var output bytes.Buffer
	require.NoError(t, encodeDisplays(&output, sampleDisplays))

	runCount := 0
	now := time.Unix(1_800_000_000, 0)
	lister := newConsoleDisplayLister(func(context.Context) ([]byte, error) {
		runCount++

		return output.Bytes(), nil
	}, 3*time.Second, func() time.Time {
		return now
	})

	_, err := lister(context.Background())
	require.NoError(t, err)

	now = now.Add(2 * time.Second)
	_, err = lister(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, runCount, "缓存时间内不重复启动查询进程")

	now = now.Add(2 * time.Second)
	_, err = lister(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 2, runCount, "超过缓存时间重新查询")
}

func TestConsoleDisplayListerReturnsErrorWhenHelperFails(t *testing.T) {
	lister := newConsoleDisplayLister(func(context.Context) ([]byte, error) {
		return nil, errors.New("没有活动的控制台会话")
	}, time.Second, time.Now)

	_, err := lister(context.Background())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "没有活动的控制台会话")
}

func TestConsoleDisplayListerRejectsInvalidOutput(t *testing.T) {
	lister := newConsoleDisplayLister(func(context.Context) ([]byte, error) {
		return []byte("not json"), nil
	}, time.Second, time.Now)

	_, err := lister(context.Background())

	require.Error(t, err)
}
