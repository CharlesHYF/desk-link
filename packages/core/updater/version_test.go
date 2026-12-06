// 校验版本号解析与比较
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseVersionAcceptsSupportedForms(t *testing.T) {
	testCases := []struct {
		text     string
		expected Version
	}{
		{text: "1.2.3", expected: Version{Major: 1, Minor: 2, Patch: 3}},
		{text: "v1.2.3", expected: Version{Major: 1, Minor: 2, Patch: 3}},
		{text: " V10.20.30 ", expected: Version{Major: 10, Minor: 20, Patch: 30}},
		{text: "1.0.0-rc.1", expected: Version{Major: 1, Prerelease: "rc.1"}},
		{text: "1.0.0+build5", expected: Version{Major: 1}},
		{text: "0.0.0-dev", expected: Version{Prerelease: "dev"}},
		{text: "v1.0.0-3-gabc123-dirty", expected: Version{Major: 1, Prerelease: "3-gabc123-dirty"}},
	}

	for _, testCase := range testCases {
		parsed, err := ParseVersion(testCase.text)
		require.NoError(t, err, testCase.text)
		assert.Equal(t, testCase.expected, parsed, testCase.text)
	}
}

func TestParseVersionRejectsInvalidForms(t *testing.T) {
	for _, text := range []string{"", "1", "1.2", "1.2.3.4", "a.b.c", "1.2.x", "1..3", "-1.2.3", "1.2.3-", "latest"} {
		_, err := ParseVersion(text)
		assert.ErrorIs(t, err, ErrVersionInvalid, text)
	}
}

func TestVersionStringAndStable(t *testing.T) {
	stable := Version{Major: 1, Minor: 2, Patch: 3}
	assert.Equal(t, "1.2.3", stable.String())
	assert.True(t, stable.IsStable())

	prerelease := Version{Major: 1, Minor: 2, Patch: 3, Prerelease: "beta.1"}
	assert.Equal(t, "1.2.3-beta.1", prerelease.String())
	assert.False(t, prerelease.IsStable())
}

func TestCompareVersionsOrdersAccordingToSemver(t *testing.T) {
	testCases := []struct {
		left     string
		right    string
		expected int
	}{
		{left: "1.0.0", right: "1.0.0", expected: 0},
		{left: "1.0.1", right: "1.0.0", expected: 1},
		{left: "1.2.0", right: "1.10.0", expected: -1},
		{left: "2.0.0", right: "1.99.99", expected: 1},
		{left: "1.0.0", right: "1.0.0-rc.1", expected: 1},
		{left: "1.0.0-rc.1", right: "1.0.0-rc.2", expected: -1},
		{left: "1.0.0-rc.2", right: "1.0.0-rc.10", expected: -1},
		{left: "1.0.0-1", right: "1.0.0-alpha", expected: -1},
		{left: "1.0.0-alpha", right: "1.0.0-alpha.1", expected: -1},
		{left: "0.0.0-dev", right: "0.0.1", expected: -1},
	}

	for _, testCase := range testCases {
		left, err := ParseVersion(testCase.left)
		require.NoError(t, err)

		right, err := ParseVersion(testCase.right)
		require.NoError(t, err)

		assert.Equal(t, testCase.expected, CompareVersions(left, right), testCase.left+" 对比 "+testCase.right)
		assert.Equal(t, -testCase.expected, CompareVersions(right, left), testCase.right+" 对比 "+testCase.left)
	}
}
