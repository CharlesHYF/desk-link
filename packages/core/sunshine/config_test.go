// RenderConfigWithOutput 输出显示器配置的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package sunshine

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRenderConfigWithOutputWritesOutputName(t *testing.T) {
	layout := newTestLayout(t)

	content, err := layout.RenderConfigWithOutput(48989, `\\.\DISPLAY2`)

	require.NoError(t, err)
	assert.Contains(t, content, "output_name = \\\\.\\DISPLAY2\n")
}

func TestRenderConfigWithoutOutputOmitsOutputName(t *testing.T) {
	layout := newTestLayout(t)

	content, err := layout.RenderConfigWithOutput(48989, "")

	require.NoError(t, err)
	assert.NotContains(t, content, "output_name")
}

func TestRenderConfigWithOutputRejectsNewline(t *testing.T) {
	layout := newTestLayout(t)

	_, err := layout.RenderConfigWithOutput(48989, "1\nupnp = on")

	require.ErrorIs(t, err, ErrConfigDirInvalid)
}

func TestWriteConfigWithOutputPersistsOutputName(t *testing.T) {
	layout := newTestLayout(t)

	require.NoError(t, layout.WriteConfigWithOutput(48989, "69733250"))

	content, err := os.ReadFile(layout.ConfigFile())
	require.NoError(t, err)
	assert.Contains(t, string(content), "output_name = 69733250\n")
}
