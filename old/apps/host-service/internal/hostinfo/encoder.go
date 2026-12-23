// 采集 Sunshine 编码能力：解析 serverinfo 的格式位掩码并读取能力文件，降级时给出保守结果
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package hostinfo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/CharlesHYF/desk-link/packages/core/sunshine"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
)

// 能力文件缺失时按 4K 60 fps 兜底。
const (
	fallbackLimitWidth  = 3840
	fallbackLimitHeight = 2160
	fallbackLimitFPS    = 60
)

// serverInfoTimeout 是单次读取 Sunshine serverinfo 的超时。
const serverInfoTimeout = 2 * time.Second

// EncoderSource 提供 Sunshine 的编码格式与分辨率帧率上限。
type EncoderSource interface {
	// QueryCodecModes 返回 Sunshine 支持的视频格式，serverinfo 不可达时返回错误。
	QueryCodecModes(ctx context.Context) ([]sunshine.CodecMode, error)
	// QueryEncodeLimits 返回各分辨率的最高帧率，能力文件不可用时返回 sunshine.ErrCapabilityUnavailable。
	QueryEncodeLimits(ctx context.Context) ([]sunshine.EncodeLimit, error)
}

// ServerInfoReader 读取 Sunshine serverinfo，由 sunshine.Client 实现。
type ServerInfoReader interface {
	GetServerInfo(ctx context.Context) (sunshine.ServerInfo, error)
}

// SunshineEncoderSource 经 Sunshine /serverinfo 与能力文件读取编码能力。
type SunshineEncoderSource struct {
	getReader      func() (ServerInfoReader, error)
	capabilityPath string
}

var _ EncoderSource = (*SunshineEncoderSource)(nil)

// NewSunshineEncoderSource 创建默认编码能力来源，getReader 在 Sunshine 未运行时返回错误。
func NewSunshineEncoderSource(getReader func() (ServerInfoReader, error), capabilityPath string) *SunshineEncoderSource {
	return &SunshineEncoderSource{
		getReader:      getReader,
		capabilityPath: capabilityPath,
	}
}

// QueryCodecModes 读取 serverinfo 并解析 ServerCodecModeSupport。
func (source *SunshineEncoderSource) QueryCodecModes(ctx context.Context) ([]sunshine.CodecMode, error) {
	reader, err := source.getReader()

	if err != nil {
		return nil, fmt.Errorf("获取 Sunshine 客户端失败: %w", err)
	}

	requestCtx, cancel := context.WithTimeout(ctx, serverInfoTimeout)
	defer cancel()

	info, err := reader.GetServerInfo(requestCtx)

	if err != nil {
		return nil, fmt.Errorf("读取 serverinfo 失败: %w", err)
	}

	return sunshine.ParseCodecModeSupport(info.ServerCodecModeSupport), nil
}

// QueryEncodeLimits 读取能力文件。
func (source *SunshineEncoderSource) QueryEncodeLimits(_ context.Context) ([]sunshine.EncodeLimit, error) {
	if source.capabilityPath == "" {
		return nil, fmt.Errorf("没有配置能力文件路径: %w", sunshine.ErrCapabilityUnavailable)
	}

	return sunshine.ReadEncoderLimits(source.capabilityPath)
}

// refreshEncoder 读取编码能力，serverinfo 不可达时仅 H.264，能力文件不可用时 4K 60 fps，结果变化才通知。
func (provider *Provider) refreshEncoder(ctx context.Context) {
	if provider.encoderSource == nil {
		return
	}

	queryCtx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	modes, modesErr := provider.encoderSource.QueryCodecModes(queryCtx)
	limits, limitsErr := provider.encoderSource.QueryEncodeLimits(queryCtx)

	if ctx.Err() != nil {
		return
	}

	if limitsErr != nil {
		limits = nil
	}

	if modesErr != nil {
		modes = nil
	}

	encoder := buildEncoder(modes, limits)

	provider.mu.Lock()
	isChanged := !proto.Equal(provider.encoder, encoder)
	provider.encoder = encoder
	provider.isEncoderDegraded = modesErr != nil
	provider.mu.Unlock()

	if isChanged {
		provider.logEncoderChange(modesErr, limitsErr)
		provider.NotifyChanged()
	}
}

// logEncoderChange 记录编码能力变化及降级原因。
func (provider *Provider) logEncoderChange(modesErr error, limitsErr error) {
	if modesErr != nil {
		provider.logger.Warn("读取 Sunshine serverinfo 失败，编码格式仅上报 H.264", "error", modesErr)
	}

	if limitsErr != nil && !errors.Is(limitsErr, sunshine.ErrCapabilityUnavailable) {
		provider.logger.Warn("读取编码能力文件失败，按 4K 60 fps 兜底", "error", limitsErr)
	}

	if errors.Is(limitsErr, sunshine.ErrCapabilityUnavailable) {
		provider.logger.Info("编码能力文件不可用，按 4K 60 fps 兜底", "error", limitsErr)
	}
}

// getEncoderInterval 返回下一次编码能力刷新的等待时间，降级时缩短以尽快发现 Sunshine 启动。
func (provider *Provider) getEncoderInterval() time.Duration {
	provider.mu.Lock()
	defer provider.mu.Unlock()

	if provider.isEncoderDegraded && provider.encoderSource != nil {
		return provider.encoderRetryInterval
	}

	return provider.encoderRefreshInterval
}

// buildEncoder 组装接口编码器结构，格式为空时只保留 H.264。
func buildEncoder(modes []sunshine.CodecMode, limits []sunshine.EncodeLimit) *desklinkv1.Encoder {
	if len(modes) == 0 {
		return buildFallbackEncoder(limits)
	}

	codecs := make([]*desklinkv1.CodecSupport, 0, len(modes))

	for _, mode := range modes {
		codec := parseVideoCodec(mode.Codec)

		if codec == desklinkv1.VideoCodec_VIDEO_CODEC_UNSPECIFIED {
			continue
		}

		codecs = append(codecs, &desklinkv1.CodecSupport{
			Codec:          codec,
			Supports_10Bit: mode.Supports10Bit,
		})
	}

	return &desklinkv1.Encoder{
		Codecs: codecs,
		Limits: convertEncodeLimits(pickLimits(limits)),
	}
}

// buildFallbackEncoder 组装降级结果：仅 H.264 无 10 位，limits 为空时取 4K 60 fps。
func buildFallbackEncoder(limits []sunshine.EncodeLimit) *desklinkv1.Encoder {
	return &desklinkv1.Encoder{
		Codecs: []*desklinkv1.CodecSupport{{Codec: desklinkv1.VideoCodec_VIDEO_CODEC_H264}},
		Limits: convertEncodeLimits(pickLimits(limits)),
	}
}

// pickLimits 在上限为空时返回 4K 60 fps 兜底值。
func pickLimits(limits []sunshine.EncodeLimit) []sunshine.EncodeLimit {
	if len(limits) > 0 {
		return limits
	}

	return []sunshine.EncodeLimit{{
		Width:  fallbackLimitWidth,
		Height: fallbackLimitHeight,
		MaxFPS: fallbackLimitFPS,
	}}
}

// convertEncodeLimits 把能力文件的上限转换为接口结构。
func convertEncodeLimits(limits []sunshine.EncodeLimit) []*desklinkv1.EncodeLimit {
	converted := make([]*desklinkv1.EncodeLimit, 0, len(limits))

	for _, limit := range limits {
		converted = append(converted, &desklinkv1.EncodeLimit{
			Width:  limit.Width,
			Height: limit.Height,
			MaxFps: limit.MaxFPS,
		})
	}

	return converted
}

// parseVideoCodec 把格式名称转换为接口枚举，未知名称返回 UNSPECIFIED。
func parseVideoCodec(name string) desklinkv1.VideoCodec {
	switch name {
	case sunshine.CodecNameH264:
		return desklinkv1.VideoCodec_VIDEO_CODEC_H264
	case sunshine.CodecNameHEVC:
		return desklinkv1.VideoCodec_VIDEO_CODEC_HEVC
	case sunshine.CodecNameAV1:
		return desklinkv1.VideoCodec_VIDEO_CODEC_AV1
	default:
		return desklinkv1.VideoCodec_VIDEO_CODEC_UNSPECIFIED
	}
}
