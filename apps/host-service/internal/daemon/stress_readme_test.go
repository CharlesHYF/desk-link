// 校验压测说明文档不含与对外接口压测相矛盾的过期不适用声明
// 创建日期：2026-12-05
// 修改日期：2026-12-05

package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// 合并冲突曾把已删除的"服务没有对外接口"说明带回压测文档
func TestStressReadmeHasNoStaleNotApplicableLine(t *testing.T) {
	readmePath := filepath.Join("..", "..", "..", "..", "test_cases", "stress", "README.md")
	content, err := os.ReadFile(readmePath)
	require.NoError(t, err)

	text := string(content)
	require.NotContains(t, text, "desk-link 服务还没有对外接口")
	require.NotContains(t, text, "ConnectRPC 只有接口定义没有实现")
	require.Contains(t, text, "remote_api.js")

	lines := strings.Split(text, "\n")
	for index, line := range lines {
		if !strings.HasPrefix(line, "压测：不适用") {
			continue
		}

		require.NotEmpty(t, line)
		require.Greater(t, index, 0)
		require.Empty(t, lines[index-1], "第 %d 行的不适用段落前必须空一行", index+1)
	}
}
