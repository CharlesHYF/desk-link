// 核验 ciworkflow 模块文档引用的自托管 runner 决定已记录在 decisions.md
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package ciworkflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const decisionsRelativePath = "../../../docs/decisions.md"

// readDecisionSection 读取 decisions.md 中 Windows 自托管 runner 决定所在的小节。
func readDecisionSection(t *testing.T) string {
	t.Helper()

	content, err := os.ReadFile(filepath.FromSlash(decisionsRelativePath))
	require.NoError(t, err)

	sections := strings.Split(string(content), "\n## ")
	for _, section := range sections {
		if strings.Contains(section, "自托管 runner") && strings.Contains(section, selfHostedLabel) {
			return section
		}
	}

	return ""
}

func TestDecisionsRecordsSelfHostedRunnerDecision(t *testing.T) {
	section := readDecisionSection(t)
	require.NotEmpty(t, section, "docs/decisions.md 缺少 Windows 自托管 runner 的决定")

	assert.Contains(t, section, "管理员或 LocalSystem")
	assert.Contains(t, section, "fork")
	assert.Contains(t, section, "windows-latest")
	assert.Contains(t, section, requireElevatedEnv)
}

func TestModuleDocCitesExistingDecision(t *testing.T) {
	doc, err := os.ReadFile(filepath.FromSlash(runnerDocRelativePath))
	require.NoError(t, err)

	section := readDecisionSection(t)
	require.NotEmpty(t, section)

	heading := strings.SplitN(section, "\n", 2)[0]
	number := strings.SplitN(heading, ".", 2)[0]
	assert.Contains(t, string(doc), "docs/decisions.md 第 "+number+" 条")
}

func TestDecisionsRecordsOwnerConfirmationStatus(t *testing.T) {
	section := readDecisionSection(t)
	require.NotEmpty(t, section)

	assert.Contains(t, section, "**确认记录**")
	assert.Contains(t, section, "确认前只能发起 PR，不能合并")
	assert.Contains(t, section, "不得注册自托管 runner")
	assert.Contains(t, section, "确认人")
	assert.Contains(t, section, "确认日期")
}
