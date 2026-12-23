// 在不支持硬件解码查询的系统上返回仅 H.264
// 创建日期：2026-12-07
// 修改日期：2026-12-07

//go:build !darwin && !windows

package capability

import (
	"context"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/quality"
)

// queryHardwareDecoders 其他系统没有查询实现，只认 H.264。
func queryHardwareDecoders(_ context.Context) ([]quality.Codec, error) {
	return []quality.Codec{quality.CodecH264}, nil
}
