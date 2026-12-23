// 解析 verify.yml 的 runner 选择表达式并按触发场景求值的测试辅助
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package ciworkflow

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const (
	selfHostedRunnerJSON = `["self-hosted", "desklink-win"]`
	hostedRunnerJSON     = `["windows-latest"]`
)

type workflowFile struct {
	Jobs map[string]workflowJob `yaml:"jobs"`
}

type workflowJob struct {
	Strategy struct {
		Matrix struct {
			Include []map[string]string `yaml:"include"`
		} `yaml:"matrix"`
	} `yaml:"strategy"`
}

// triggerScenario 描述一次触发事件的上下文与期望落到的 runner。
type triggerScenario struct {
	name           string
	eventName      string
	headRepoName   string
	expectedRunner string
}

type expressionParser struct {
	tokens   []string
	position int
	context  map[string]string
}

var triggerScenarios = []triggerScenario{
	{name: "push", eventName: "push", headRepoName: "", expectedRunner: selfHostedRunnerJSON},
	{name: "workflow_dispatch", eventName: "workflow_dispatch", headRepoName: "", expectedRunner: selfHostedRunnerJSON},
	{name: "同仓库 PR", eventName: "pull_request", headRepoName: "CharlesHYF/desk-link", expectedRunner: selfHostedRunnerJSON},
	{name: "fork PR", eventName: "pull_request", headRepoName: "stranger/desk-link", expectedRunner: hostedRunnerJSON},
}

// readWindowsRunnerExpression 读取 build 矩阵中 desklink-win 项的 runner 表达式，去掉 ${{ }} 外壳。
func readWindowsRunnerExpression(t *testing.T) string {
	t.Helper()

	content, err := os.ReadFile(filepath.FromSlash(workflowRelativePath))
	require.NoError(t, err)

	var workflow workflowFile
	require.NoError(t, yaml.Unmarshal(content, &workflow))

	for _, entry := range workflow.Jobs["build"].Strategy.Matrix.Include {
		if entry["os"] != selfHostedLabel {
			continue
		}

		expression := strings.TrimSpace(entry["runner"])
		require.True(t, strings.HasPrefix(expression, "${{") && strings.HasSuffix(expression, "}}"), "runner 应为表达式: %s", expression)

		return strings.TrimSpace(expression[len("${{") : len(expression)-len("}}")])
	}

	require.Fail(t, "build 矩阵中没有 os 为 desklink-win 的项")

	return ""
}

// tokenizeExpression 把表达式拆成字符串字面量、运算符、括号与标识符。
func tokenizeExpression(expression string) ([]string, error) {
	tokens := []string{}
	index := 0

	for index < len(expression) {
		current := expression[index]

		switch {
		case current == ' ' || current == '\t':
			index++
		case current == '(' || current == ')':
			tokens = append(tokens, string(current))
			index++
		case current == '\'':
			end := strings.IndexByte(expression[index+1:], '\'')
			if end < 0 {
				return nil, fmt.Errorf("字符串字面量未闭合: %s", expression)
			}

			tokens = append(tokens, expression[index:index+end+2])
			index += end + 2
		case strings.HasPrefix(expression[index:], "&&") || strings.HasPrefix(expression[index:], "||") ||
			strings.HasPrefix(expression[index:], "==") || strings.HasPrefix(expression[index:], "!="):
			tokens = append(tokens, expression[index:index+2])
			index += 2
		default:
			start := index
			for index < len(expression) && strings.IndexByte(" \t()'&|=!", expression[index]) < 0 {
				index++
			}

			if start == index {
				return nil, fmt.Errorf("无法解析的字符 %q: %s", current, expression)
			}

			tokens = append(tokens, expression[start:index])
		}
	}

	return tokens, nil
}

// evaluateRunnerExpression 按 GitHub Actions 语义求值，&& 与 || 返回操作数本身，空字符串与 false 为假。
func evaluateRunnerExpression(expression string, context map[string]string) (string, error) {
	tokens, err := tokenizeExpression(expression)
	if err != nil {
		return "", err
	}

	parser := &expressionParser{tokens: tokens, context: context}
	result, err := parser.parseOr()
	if err != nil {
		return "", err
	}

	if parser.position != len(parser.tokens) {
		return "", fmt.Errorf("表达式存在多余内容: %s", parser.tokens[parser.position])
	}

	return result, nil
}

func (parser *expressionParser) peek() string {
	if parser.position < len(parser.tokens) {
		return parser.tokens[parser.position]
	}

	return ""
}

func isTruthyValue(value string) bool {
	return value != "" && value != "false"
}

func (parser *expressionParser) parseOr() (string, error) {
	result, err := parser.parseAnd()
	if err != nil {
		return "", err
	}

	for parser.peek() == "||" {
		parser.position++

		right, err := parser.parseAnd()
		if err != nil {
			return "", err
		}

		if !isTruthyValue(result) {
			result = right
		}
	}

	return result, nil
}

func (parser *expressionParser) parseAnd() (string, error) {
	result, err := parser.parseEquality()
	if err != nil {
		return "", err
	}

	for parser.peek() == "&&" {
		parser.position++

		right, err := parser.parseEquality()
		if err != nil {
			return "", err
		}

		if isTruthyValue(result) {
			result = right
		}
	}

	return result, nil
}

func (parser *expressionParser) parseEquality() (string, error) {
	left, err := parser.parsePrimary()
	if err != nil {
		return "", err
	}

	operator := parser.peek()
	if operator != "==" && operator != "!=" {
		return left, nil
	}

	parser.position++

	right, err := parser.parsePrimary()
	if err != nil {
		return "", err
	}

	isEqual := strings.EqualFold(left, right)
	if operator == "!=" {
		isEqual = !isEqual
	}

	if isEqual {
		return "true", nil
	}

	return "false", nil
}

func (parser *expressionParser) parsePrimary() (string, error) {
	token := parser.peek()
	if token == "" {
		return "", fmt.Errorf("表达式意外结束")
	}

	parser.position++

	if token == "(" {
		result, err := parser.parseOr()
		if err != nil {
			return "", err
		}

		if parser.peek() != ")" {
			return "", fmt.Errorf("缺少右括号")
		}

		parser.position++

		return result, nil
	}

	if strings.HasPrefix(token, "'") {
		return token[1 : len(token)-1], nil
	}

	return parser.context[token], nil
}

// findRunnerMismatches 对四种触发场景求值，返回实际 runner 与期望不符的场景描述。
func findRunnerMismatches(t *testing.T, expression string) []string {
	t.Helper()

	mismatches := []string{}

	for _, scenario := range triggerScenarios {
		context := map[string]string{
			"github.event_name":                             scenario.eventName,
			"github.repository":                             "CharlesHYF/desk-link",
			"github.event.pull_request.head.repo.full_name": scenario.headRepoName,
		}

		actualRunner, err := evaluateRunnerExpression(expression, context)
		require.NoError(t, err)

		if actualRunner != scenario.expectedRunner {
			mismatches = append(mismatches, fmt.Sprintf("%s: 期望 %s，实际 %s", scenario.name, scenario.expectedRunner, actualRunner))
		}
	}

	return mismatches
}
