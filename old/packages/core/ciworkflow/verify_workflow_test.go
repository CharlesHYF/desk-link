// verify.yml 构建 job 的自托管 runner 安全与提权约束测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package ciworkflow

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	workflowRelativePath  = "../../../.github/workflows/verify.yml"
	runnerDocRelativePath = "../../../docs/modules/core/ciworkflow.md"
	selfHostedLabel       = "desklink-win"
	requireElevatedEnv    = "DESKLINK_REQUIRE_ELEVATED"
)

var jobHeaderPattern = regexp.MustCompile(`^  [A-Za-z0-9_-]+:\s*$`)

// readBuildJob 读取 verify.yml 并截取 build job 的全部文本。
func readBuildJob(t *testing.T) string {
	t.Helper()

	content, err := os.ReadFile(filepath.FromSlash(workflowRelativePath))
	require.NoError(t, err)

	lines := strings.Split(string(content), "\n")
	buildLines := []string{}
	isInBuild := false

	for _, line := range lines {
		if line == "  build:" {
			isInBuild = true

			continue
		}

		if isInBuild && jobHeaderPattern.MatchString(line) {
			break
		}

		if isInBuild {
			buildLines = append(buildLines, line)
		}
	}

	require.NotEmpty(t, buildLines, "verify.yml 中没有找到 build job")

	return strings.Join(buildLines, "\n")
}

func TestBuildJobUsesSelfHostedWindowsRunner(t *testing.T) {
	buildJob := readBuildJob(t)

	assert.Contains(t, buildJob, "- os: "+selfHostedLabel)
	assert.Contains(t, buildJob, `'["self-hosted", "`+selfHostedLabel+`"]'`)
	assert.NotContains(t, buildJob, "- windows-latest", "Windows 矩阵项不应直接写 windows-latest")
}

func TestRunnerExpressionSelectsRunnerPerTrigger(t *testing.T) {
	expression := readWindowsRunnerExpression(t)

	assert.Empty(t, findRunnerMismatches(t, expression), "push、workflow_dispatch、同仓库 PR 必须用自托管 runner，fork PR 必须用 windows-latest")
}

func TestRunnerExpressionMutationsAreDetected(t *testing.T) {
	expression := readWindowsRunnerExpression(t)
	placeholder := "\x00"

	swappedExpression := strings.ReplaceAll(expression, "'"+selfHostedRunnerJSON+"'", placeholder)
	swappedExpression = strings.ReplaceAll(swappedExpression, "'"+hostedRunnerJSON+"'", "'"+selfHostedRunnerJSON+"'")
	swappedExpression = strings.ReplaceAll(swappedExpression, placeholder, "'"+hostedRunnerJSON+"'")
	require.NotEqual(t, expression, swappedExpression, "交换结果的变异未生效")
	assert.NotEmpty(t, findRunnerMismatches(t, swappedExpression), "两个结果交换后测试必须失败")

	unguardedExpression := "'" + selfHostedRunnerJSON + "'"
	assert.NotEmpty(t, findRunnerMismatches(t, unguardedExpression), "去掉 fork 守卫后测试必须失败")

	hostedOnlyExpression := "'" + hostedRunnerJSON + "'"
	assert.NotEmpty(t, findRunnerMismatches(t, hostedOnlyExpression), "全部回退托管 runner 时测试必须失败")
}

func TestBuildJobRunsOnMatrixRunner(t *testing.T) {
	buildJob := readBuildJob(t)

	assert.Contains(t, buildJob, "runs-on: ${{ fromJSON(matrix.runner) }}")
	assert.Contains(t, buildJob, `runner: '["macos-latest"]'`)
}

func TestElevatedWinsysCasesCannotSilentlySkipOnWindows(t *testing.T) {
	buildJob := readBuildJob(t)

	assert.Contains(t, buildJob, requireElevatedEnv+": ${{ matrix.os == '"+selfHostedLabel+"' && '1' || '' }}")
	assert.Contains(t, buildJob, "whoami.exe")
}

func TestElevationCheckRunsBeforeCheckout(t *testing.T) {
	buildJob := readBuildJob(t)

	elevationIndex := strings.Index(buildJob, "whoami.exe")
	checkoutIndex := strings.Index(buildJob, "actions/checkout")

	require.GreaterOrEqual(t, elevationIndex, 0)
	require.GreaterOrEqual(t, checkoutIndex, 0)
	assert.Less(t, elevationIndex, checkoutIndex, "提权核验应先于检出，未提权的机器不应执行 PR 代码")
}

func TestModuleDocStatesRunnerMustBeElevated(t *testing.T) {
	content, err := os.ReadFile(filepath.FromSlash(runnerDocRelativePath))
	require.NoError(t, err)

	doc := string(content)

	assert.Contains(t, doc, "LocalSystem")
	assert.Contains(t, doc, "NETWORK SERVICE")
	assert.Contains(t, doc, "管理员")
	assert.Contains(t, doc, "HKLM")
	assert.Contains(t, doc, selfHostedLabel)
}

func TestElevationFailureMessageMatchesModuleDoc(t *testing.T) {
	buildJob := readBuildJob(t)

	content, err := os.ReadFile(filepath.FromSlash(runnerDocRelativePath))
	require.NoError(t, err)

	assert.Contains(t, buildJob, "runner 进程未以管理员或 SYSTEM 身份运行")
	assert.Contains(t, string(content), "runner 进程未以管理员或 SYSTEM 身份运行")
}
