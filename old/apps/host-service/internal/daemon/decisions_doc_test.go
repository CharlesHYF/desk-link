// 校验决策文档的二级标题编号不重复且严格递增
// 创建日期：2026-12-06
// 修改日期：2026-12-06

package daemon

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var decisionHeadingPattern = regexp.MustCompile(`^## (\d+)\.`)

// 解析决策文档中形如 "## 16. 标题" 的二级标题，返回按出现顺序排列的编号
func parseDecisionNumbers(t *testing.T) []int {
	decisionsPath := filepath.Join("..", "..", "..", "..", "docs", "decisions.md")
	content, err := os.ReadFile(decisionsPath)
	require.NoError(t, err)

	decisionNumbers := []int{}

	for _, line := range strings.Split(string(content), "\n") {
		matches := decisionHeadingPattern.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		decisionNumber, err := strconv.Atoi(matches[1])
		require.NoError(t, err)

		decisionNumbers = append(decisionNumbers, decisionNumber)
	}

	return decisionNumbers
}

// 合并冲突曾让安装器取舍与本地接口取舍同为第 16 条
func TestDecisionsNumbersAreUnique(t *testing.T) {
	decisionNumbers := parseDecisionNumbers(t)
	require.NotEmpty(t, decisionNumbers)

	seenNumbers := map[int]bool{}

	for _, decisionNumber := range decisionNumbers {
		require.False(t, seenNumbers[decisionNumber], "决策编号 %d 重复出现", decisionNumber)

		seenNumbers[decisionNumber] = true
	}
}

// 编号按文档顺序严格递增，安装器取舍必须排在第 19 条之后
func TestDecisionsNumbersAreStrictlyIncreasing(t *testing.T) {
	decisionNumbers := parseDecisionNumbers(t)
	require.NotEmpty(t, decisionNumbers)

	for index := 1; index < len(decisionNumbers); index++ {
		require.Greater(t, decisionNumbers[index], decisionNumbers[index-1], "第 %d 个决策标题的编号 %d 没有大于前一个编号 %d", index+1, decisionNumbers[index], decisionNumbers[index-1])
	}
}
