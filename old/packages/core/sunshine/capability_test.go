// 编码能力文件读取的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package sunshine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeCapabilityFile 在临时目录写入能力文件并返回路径。
func writeCapabilityFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "desklink-encoder-capabilities.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

func TestEncoderCapabilityFileUsesConfigDir(t *testing.T) {
	layout := newTestLayout(t)

	assert.Equal(t, filepath.Join(layout.ConfigDir(), "desklink-encoder-capabilities.json"), layout.EncoderCapabilityFile())
}

func TestReadEncoderLimitsReturnsLimits(t *testing.T) {
	path := writeCapabilityFile(t, `{"version":1,"probed_at":"2026-12-07T10:00:00Z","limits":[{"width":3840,"height":2160,"max_fps":120},{"width":1920,"height":1080,"max_fps":240}]}`)

	limits, err := ReadEncoderLimits(path)

	require.NoError(t, err)
	assert.Equal(t, []EncodeLimit{
		{Width: 3840, Height: 2160, MaxFPS: 120},
		{Width: 1920, Height: 1080, MaxFPS: 240},
	}, limits)
}

func TestReadEncoderLimitsReportsUnavailable(t *testing.T) {
	testCases := []struct {
		name    string
		content string
	}{
		{name: "JSON 损坏", content: `{"version":`},
		{name: "版本不符", content: `{"version":2,"limits":[{"width":1,"height":1,"max_fps":1}]}`},
		{name: "limits 为空", content: `{"version":1,"limits":[]}`},
		{name: "缺少 limits", content: `{"version":1}`},
		{name: "宽度为 0", content: `{"version":1,"limits":[{"width":0,"height":1,"max_fps":1}]}`},
		{name: "高度为 0", content: `{"version":1,"limits":[{"width":1,"height":0,"max_fps":1}]}`},
		{name: "帧率为 0", content: `{"version":1,"limits":[{"width":1,"height":1,"max_fps":0}]}`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := ReadEncoderLimits(writeCapabilityFile(t, testCase.content))

			require.ErrorIs(t, err, ErrCapabilityUnavailable)
		})
	}
}

func TestReadEncoderLimitsReportsUnavailableWhenFileMissing(t *testing.T) {
	_, err := ReadEncoderLimits(filepath.Join(t.TempDir(), "missing.json"))

	require.ErrorIs(t, err, ErrCapabilityUnavailable)
}
