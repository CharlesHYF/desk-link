// 校验诊断压缩包条目写入时的脱敏与日志文件末尾截取
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package diagnostics

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/redact"
)

// readZipEntries 解压压缩包的全部条目，返回条目名到内容的映射。
func readZipEntries(t *testing.T, archive []byte) map[string]string {
	t.Helper()

	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	require.NoError(t, err)

	entries := map[string]string{}

	for _, file := range reader.File {
		opened, openErr := file.Open()
		require.NoError(t, openErr)

		content, readErr := io.ReadAll(opened)
		require.NoError(t, readErr)
		require.NoError(t, opened.Close())

		entries[file.Name] = string(content)
	}

	return entries
}

func TestArchiveBuilderRedactsTextAndJSON(t *testing.T) {
	builder := newArchiveBuilder(time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local))

	require.NoError(t, builder.AddText("a.log", "mail alice@example.com code=123456"))
	require.NoError(t, builder.AddJSON("b.json", map[string]string{"password": "abc12345"}))

	archive, err := builder.Finish()
	require.NoError(t, err)

	entries := readZipEntries(t, archive)

	assert.Equal(t, "mail a***@example.com code=***", entries["a.log"])
	assert.Contains(t, entries["b.json"], `"password": "***"`)
}

func TestReadFileTailReturnsWholeShortFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "short.log")
	require.NoError(t, os.WriteFile(path, []byte("hello"), 0o600))

	content, err := readFileTail(path, 100)

	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))
}

func TestReadFileTailDropsPartialFirstLine(t *testing.T) {
	testCases := []struct {
		name     string
		content  string
		maxBytes int64
		expected string
	}{
		{name: "截断点在行中间时丢弃该行", content: "0123456789\nabcd\nefgh\n", maxBytes: 9, expected: "efgh\n"},
		{name: "截断点恰在换行符上时只丢弃换行符", content: "0123456789\nabcd\n", maxBytes: 6, expected: "abcd\n"},
		{name: "截断后没有换行符时返回空内容", content: "0123456789", maxBytes: 4, expected: ""},
		{name: "截断点在凭据字段名中间", content: "line one\nconnect code=654321 ok\n", maxBytes: 22, expected: ""},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "long.log")
			require.NoError(t, os.WriteFile(path, []byte(testCase.content), 0o600))

			content, err := readFileTail(path, testCase.maxBytes)

			require.NoError(t, err)
			assert.Equal(t, testCase.expected, string(content))
		})
	}
}

func TestReadFileTailCutInsideSecretsNeverLeaksFragments(t *testing.T) {
	secretLines := "boot ok\nconnect code=654321 from 100.64.1.23 done\nnext line\n"

	for maxBytes := int64(1); maxBytes < int64(len(secretLines)); maxBytes++ {
		path := filepath.Join(t.TempDir(), "secret.log")
		require.NoError(t, os.WriteFile(path, []byte(secretLines), 0o600))

		content, err := readFileTail(path, maxBytes)
		require.NoError(t, err)

		redacted := redact.RedactText(string(content))

		assert.NotContains(t, redacted, "654321", "截断大小 %d", maxBytes)
		assert.NotContains(t, redacted, "4.1.23", "截断大小 %d", maxBytes)
		assert.NotContains(t, redacted, "1.23", "截断大小 %d", maxBytes)
	}
}

func TestReadFileTailReturnsErrorForMissingFile(t *testing.T) {
	_, err := readFileTail(filepath.Join(t.TempDir(), "missing.log"), 10)

	assert.Error(t, err)
}
