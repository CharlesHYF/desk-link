// ParseCodecModeSupport 位掩码解析的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package sunshine

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseCodecModeSupport(t *testing.T) {
	testCases := []struct {
		name     string
		mask     int
		expected []CodecMode
	}{
		{
			name:     "只有 H.264",
			mask:     0x1,
			expected: []CodecMode{{Codec: "H.264"}},
		},
		{
			name: "H.264 加 HEVC Main10",
			mask: 0x1 | 0x100 | 0x200,
			expected: []CodecMode{
				{Codec: "H.264"},
				{Codec: "HEVC", Supports10Bit: true},
			},
		},
		{
			name: "AV1 Main8",
			mask: 0x1 | 0x10000,
			expected: []CodecMode{
				{Codec: "H.264"},
				{Codec: "AV1"},
			},
		},
		{
			name: "AV1 Main10",
			mask: 0x1 | 0x10000 | 0x20000,
			expected: []CodecMode{
				{Codec: "H.264"},
				{Codec: "AV1", Supports10Bit: true},
			},
		},
		{
			name:     "只有 MAIN10 位也视为支持该格式",
			mask:     0x200 | 0x20000,
			expected: []CodecMode{{Codec: "HEVC", Supports10Bit: true}, {Codec: "AV1", Supports10Bit: true}},
		},
		{
			name:     "忽略 4:4:4 位",
			mask:     0x1 | 0x400 | 0x40000,
			expected: []CodecMode{{Codec: "H.264"}},
		},
		{
			name:     "mask 为 0 返回空",
			mask:     0,
			expected: []CodecMode{},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, ParseCodecModeSupport(testCase.mask))
		})
	}
}
