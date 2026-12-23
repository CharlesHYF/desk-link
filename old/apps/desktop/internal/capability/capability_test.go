// 控制端能力查询单元测试，使用假显示列表与假解码查询
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package capability

import (
	"context"
	"errors"
	"log/slog"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	"github.com/CharlesHYF/desk-link/packages/core/display"
)

// newTestDisplays 返回一块副屏与一块主屏，主屏故意排在第二位。
func newTestDisplays() []display.Display {
	return []display.Display{
		{
			ID:           "secondary",
			NativeMode:   display.Mode{Width: 1920, Height: 1080, RefreshHz: 60},
			MaxRefreshHz: 60,
		},
		{
			ID:             "primary",
			IsPrimary:      true,
			NativeMode:     display.Mode{Width: 3024, Height: 1964, RefreshHz: 120},
			MaxRefreshHz:   120,
			IsHDRSupported: true,
		},
	}
}

func TestGetControllerCapabilityConvertsPrimaryDisplay(t *testing.T) {
	dependencies := Dependencies{
		ListDisplays: func(ctx context.Context) ([]display.Display, error) {
			return newTestDisplays(), nil
		},
		QueryDecoders: func(ctx context.Context) ([]quality.Codec, error) {
			return []quality.Codec{quality.CodecH264, quality.CodecHEVC, quality.CodecAV1}, nil
		},
	}

	result, err := GetControllerCapabilityWith(context.Background(), dependencies)

	require.NoError(t, err)
	assert.Equal(t, quality.ControllerCapability{
		Width:          3024,
		Height:         1964,
		RefreshHz:      120,
		IsHDRSupported: true,
		DecoderCodecs:  []quality.Codec{quality.CodecH264, quality.CodecHEVC, quality.CodecAV1},
	}, result)
}

func TestGetControllerCapabilityFallsBackToFirstDisplayWithoutPrimaryFlag(t *testing.T) {
	dependencies := Dependencies{
		ListDisplays: func(ctx context.Context) ([]display.Display, error) {
			return []display.Display{{ID: "only", NativeMode: display.Mode{Width: 2560, Height: 1440}, MaxRefreshHz: 144}}, nil
		},
		QueryDecoders: func(ctx context.Context) ([]quality.Codec, error) {
			return []quality.Codec{quality.CodecH264}, nil
		},
	}

	result, err := GetControllerCapabilityWith(context.Background(), dependencies)

	require.NoError(t, err)
	assert.Equal(t, uint32(2560), result.Width)
	assert.Equal(t, uint32(144), result.RefreshHz)
}

func TestGetControllerCapabilityFallsBackToH264WhenDecoderQueryFails(t *testing.T) {
	dependencies := Dependencies{
		ListDisplays: func(ctx context.Context) ([]display.Display, error) {
			return newTestDisplays(), nil
		},
		QueryDecoders: func(ctx context.Context) ([]quality.Codec, error) {
			return nil, errors.New("解码查询失败")
		},
		Logger: slog.New(slog.DiscardHandler),
	}

	result, err := GetControllerCapabilityWith(context.Background(), dependencies)

	require.NoError(t, err)
	assert.Equal(t, []quality.Codec{quality.CodecH264}, result.DecoderCodecs)
	assert.Equal(t, uint32(3024), result.Width)
}

func TestGetControllerCapabilityReturnsErrorWhenDisplayQueryFails(t *testing.T) {
	queryError := errors.New("显示查询失败")
	dependencies := Dependencies{
		ListDisplays: func(ctx context.Context) ([]display.Display, error) {
			return nil, queryError
		},
		QueryDecoders: func(ctx context.Context) ([]quality.Codec, error) {
			return []quality.Codec{quality.CodecH264}, nil
		},
	}

	_, err := GetControllerCapabilityWith(context.Background(), dependencies)

	require.ErrorIs(t, err, queryError)
}

func TestGetControllerCapabilityReturnsErrorWhenNoDisplay(t *testing.T) {
	dependencies := Dependencies{
		ListDisplays: func(ctx context.Context) ([]display.Display, error) {
			return []display.Display{}, nil
		},
	}

	_, err := GetControllerCapabilityWith(context.Background(), dependencies)

	require.ErrorIs(t, err, ErrNoDisplay)
}

func TestGetControllerCapabilityOnRealMacOS(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("真实查询只在 macOS 上实跑")
	}

	if _, err := display.List(context.Background()); err != nil {
		t.Skipf("当前环境无法查询显示器: %v", err)
	}

	displays, _ := display.List(context.Background())

	if len(displays) == 0 {
		t.Skip("当前环境没有活动显示器")
	}

	result, err := GetControllerCapability(context.Background())

	require.NoError(t, err)
	assert.Greater(t, result.Width, uint32(0))
	assert.Greater(t, result.Height, uint32(0))
	assert.Contains(t, result.DecoderCodecs, quality.CodecH264)
	t.Logf("真实查询结果: %+v", result)
}
