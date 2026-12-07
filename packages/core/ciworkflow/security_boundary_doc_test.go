// 核验自托管 runner 的安全边界在决定记录与模块文档中如实描述并交由项目负责人确认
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

const triggerScopeHeading = "\n## 触发范围"

// falseGuardClaims 是已被证伪的表述：fork PR 回退托管 runner 并不能阻止外部代码在自托管机器上执行。
var falseGuardClaims = []string{
	"不在自托管机器上执行外部代码",
	"不在自托管机器上执行代码",
}

// requiredSecurityTerms 是两处文档都必须写明的真实防护与确认事项。
var requiredSecurityTerms = []string{
	"私有仓库",
	"Require approval for all outside collaborators",
	"runner 组",
	"不是安全边界",
	"待项目负责人确认",
	"仓库可见性",
}

// readTriggerScopeSection 读取模块文档中的触发范围小节。
func readTriggerScopeSection(t *testing.T) string {
	t.Helper()

	content, err := os.ReadFile(filepath.FromSlash(runnerDocRelativePath))
	require.NoError(t, err)

	_, afterHeading, isFound := strings.Cut(string(content), triggerScopeHeading)
	require.True(t, isFound, "ciworkflow.md 缺少触发范围小节")

	section, _, _ := strings.Cut(afterHeading, "\n## ")

	return section
}

func assertSecurityBoundaryDescribed(t *testing.T, text string) {
	t.Helper()

	for _, claim := range falseGuardClaims {
		assert.NotContains(t, text, claim)
	}

	for _, term := range requiredSecurityTerms {
		assert.Contains(t, text, term)
	}
}

func TestDecisionDescribesRealRunnerProtection(t *testing.T) {
	section := readDecisionSection(t)
	require.NotEmpty(t, section)

	assertSecurityBoundaryDescribed(t, section)
}

func TestTriggerScopeDescribesRealRunnerProtection(t *testing.T) {
	assertSecurityBoundaryDescribed(t, readTriggerScopeSection(t))
}

func TestFalseClaimDetectionRejectsOldWording(t *testing.T) {
	oldTriggerScope := "- 来自 fork 的 PR 回退到 GitHub 托管的 `windows-latest`，不在自托管机器上执行代码。"

	hasFalseClaim := false
	for _, claim := range falseGuardClaims {
		if strings.Contains(oldTriggerScope, claim) {
			hasFalseClaim = true
		}
	}

	assert.True(t, hasFalseClaim, "旧表述必须被识别为已证伪的说法")
}
