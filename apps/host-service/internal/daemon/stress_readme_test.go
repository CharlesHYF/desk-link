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

// ConnectionService 与 SubmitPairingPin 不做压测，说明必须写在同一段并带上不适用结论
func TestStressReadmeExplainsConnectionAndPairingNotApplicable(t *testing.T) {
	readmePath := filepath.Join("..", "..", "..", "..", "test_cases", "stress", "README.md")
	content, err := os.ReadFile(readmePath)
	require.NoError(t, err)

	paragraphs := strings.Split(string(content), "\n\n")
	foundParagraph := ""

	for _, paragraph := range paragraphs {
		if strings.Contains(paragraph, "ConnectionService") && strings.Contains(paragraph, "SubmitPairingPin") {
			foundParagraph = paragraph

			break
		}
	}

	require.NotEmpty(t, foundParagraph, "没有说明 ConnectionService 与 SubmitPairingPin 的压测结论")
	require.Contains(t, foundParagraph, "压测：不适用")
	require.Contains(t, foundParagraph, "Sunshine 与 Moonlight 握手")
	require.Contains(t, foundParagraph, "本机回环")
}
