// 校验模块文档目录说明中每个应用目录只出现一行且列出对应模块文档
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

// 解析 README 的 text 代码块，返回目录名到整行内容的列表映射
func parseModulesReadmeDirectoryLines(t *testing.T) map[string][]string {
	readmePath := filepath.Join("..", "..", "..", "..", "docs", "modules", "README.md")
	content, err := os.ReadFile(readmePath)
	require.NoError(t, err)

	directoryLines := map[string][]string{}
	isInCodeBlock := false

	for _, line := range strings.Split(string(content), "\n") {
		trimmedLine := strings.TrimSpace(line)
		if strings.HasPrefix(trimmedLine, "```") {
			isInCodeBlock = !isInCodeBlock && trimmedLine == "```text"

			continue
		}

		if !isInCodeBlock {
			continue
		}

		fields := strings.Fields(trimmedLine)
		if len(fields) == 0 || !strings.HasSuffix(fields[0], "/") {
			continue
		}

		directoryLines[fields[0]] = append(directoryLines[fields[0]], trimmedLine)
	}

	return directoryLines
}

// 合并冲突曾把两边的 desktop/ 与 host-service/ 行同时追加进目录说明
func TestModulesReadmeDirectoryAppearsOnce(t *testing.T) {
	directoryLines := parseModulesReadmeDirectoryLines(t)
	require.NotEmpty(t, directoryLines)

	for directoryName, lines := range directoryLines {
		require.Len(t, lines, 1, "目录 %s 在 text 代码块中重复出现: %v", directoryName, lines)
	}
}

// desktop/ 行必须列出 overview.md 与 moonlight.md
func TestModulesReadmeDesktopLineListsModules(t *testing.T) {
	directoryLines := parseModulesReadmeDirectoryLines(t)

	lines := directoryLines["desktop/"]
	require.Len(t, lines, 1)
	require.Contains(t, lines[0], "overview.md")
	require.Contains(t, lines[0], "moonlight.md")
}

// host-service/ 行必须列出 overview.md、pairing.md 与 connection.md
func TestModulesReadmeHostServiceLineListsModules(t *testing.T) {
	directoryLines := parseModulesReadmeDirectoryLines(t)

	lines := directoryLines["host-service/"]
	require.Len(t, lines, 1)
	require.Contains(t, lines[0], "overview.md")
	require.Contains(t, lines[0], "pairing.md")
	require.Contains(t, lines[0], "connection.md")
}
