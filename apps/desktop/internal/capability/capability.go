// 查询控制端主屏显示能力与硬件解码能力
// 创建日期：2026-12-07
// 修改日期：2026-12-07

// Package capability 读取本机主屏与硬件解码支持情况，供画质计算使用。
package capability

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
	"github.com/CharlesHYF/desk-link/packages/core/display"
)

// ErrNoDisplay 表示本机没有活动显示器。
var ErrNoDisplay = errors.New("本机没有可用的显示器")

// ListDisplaysFunc 查询本机活动显示器，主屏排第一。
type ListDisplaysFunc func(ctx context.Context) ([]display.Display, error)

// QueryDecodersFunc 查询本机支持硬件解码的编码格式。
type QueryDecodersFunc func(ctx context.Context) ([]quality.Codec, error)

// Dependencies 是能力查询的外部依赖，字段为空时使用真实实现。
type Dependencies struct {
	ListDisplays  ListDisplaysFunc
	QueryDecoders QueryDecodersFunc
	Logger        *slog.Logger
}

// GetControllerCapability 用真实显示器与解码器查询读取控制端能力。
func GetControllerCapability(ctx context.Context) (quality.ControllerCapability, error) {
	return GetControllerCapabilityWith(ctx, Dependencies{})
}

// GetControllerCapabilityWith 读取控制端能力，显示查询失败返回错误，解码查询失败时只认 H.264 并记录日志。
// Moonlight 窗口默认出现在主屏，所以显示能力取主屏。
func GetControllerCapabilityWith(ctx context.Context, dependencies Dependencies) (quality.ControllerCapability, error) {
	listDisplays := dependencies.ListDisplays

	if listDisplays == nil {
		listDisplays = display.List
	}

	queryDecoders := dependencies.QueryDecoders

	if queryDecoders == nil {
		queryDecoders = queryHardwareDecoders
	}

	logger := dependencies.Logger

	if logger == nil {
		logger = slog.Default()
	}

	displays, err := listDisplays(ctx)

	if err != nil {
		return quality.ControllerCapability{}, fmt.Errorf("查询本机显示器失败: %w", err)
	}

	primary, isFound := findPrimary(displays)

	if !isFound {
		return quality.ControllerCapability{}, ErrNoDisplay
	}

	decoders, err := queryDecoders(ctx)

	if err != nil {
		logger.Warn("查询硬件解码能力失败，按仅 H.264 处理", "error", err)

		decoders = []quality.Codec{quality.CodecH264}
	}

	return quality.ControllerCapability{
		Width:          primary.NativeMode.Width,
		Height:         primary.NativeMode.Height,
		RefreshHz:      primary.MaxRefreshHz,
		IsHDRSupported: primary.IsHDRSupported,
		DecoderCodecs:  decoders,
	}, nil
}

// findPrimary 返回主屏，没有标记主屏时取第一块。
func findPrimary(displays []display.Display) (display.Display, bool) {
	if len(displays) == 0 {
		return display.Display{}, false
	}

	for _, candidate := range displays {
		if candidate.IsPrimary {
			return candidate, true
		}
	}

	return displays[0], true
}
