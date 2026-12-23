// verify.yml 触发条件与自托管构建缓存设置测试
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package ciworkflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// workflowTriggers 是 verify.yml 中 on 字段关心的部分。
type workflowTriggers struct {
	On struct {
		Push struct {
			Branches []string `yaml:"branches"`
		} `yaml:"push"`
		PullRequest struct {
			Branches []string `yaml:"branches"`
		} `yaml:"pull_request"`
	} `yaml:"on"`
}

func TestVerifyWorkflowRunsPushOnlyOnMain(t *testing.T) {
	content, err := os.ReadFile(filepath.FromSlash(workflowRelativePath))
	require.NoError(t, err)

	var triggers workflowTriggers
	require.NoError(t, yaml.Unmarshal(content, &triggers))

	assert.Equal(t, []string{"main"}, triggers.On.Push.Branches, "子任务合并进集成分支时不触发云端 CI，只有 main 的 push 触发")
	assert.Equal(t, []string{"main"}, triggers.On.PullRequest.Branches, "对 main 的 PR 必须触发云端 CI")
}

func TestBuildJobSkipsActionsCacheOnSelfHostedRunner(t *testing.T) {
	buildJob := readBuildJob(t)

	assert.True(t, strings.Contains(buildJob, "cache: ${{ matrix.os != 'desklink-win' }}"), "自托管 runner 的 setup-go 不使用 GitHub 缓存服务")
	assert.True(t, strings.Contains(buildJob, "cache: ${{ matrix.os != 'desklink-win' && 'npm' || '' }}"), "自托管 runner 的 setup-node 不使用 GitHub 缓存服务")
}
