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

func TestReadFileTailKeepsOnlyLastBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "long.log")
	require.NoError(t, os.WriteFile(path, []byte("0123456789"), 0o600))

	content, err := readFileTail(path, 4)

	require.NoError(t, err)
	assert.Equal(t, "6789", string(content))
}

func TestReadFileTailReturnsErrorForMissingFile(t *testing.T) {
	_, err := readFileTail(filepath.Join(t.TempDir(), "missing.log"), 10)

	assert.Error(t, err)
}
