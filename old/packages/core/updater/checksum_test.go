// 校验 SHA256SUMS 解析与文件摘要计算
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testDigestHello = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	testDigestOther = "486ea46224d1bb4fb680f34f7c9ad96a8f24ec88be73ea8e5a6c65260e9cb8a7"
)

func TestParseChecksumsReadsSha256sumFormat(t *testing.T) {
	content := testDigestHello + "  DeskLink-Setup.exe\n\n" +
		strings.ToUpper(testDigestOther) + " *DeskLink.dmg\n"

	checksums, err := ParseChecksums(strings.NewReader(content))
	require.NoError(t, err)

	assert.Equal(t, map[string]string{
		"DeskLink-Setup.exe": testDigestHello,
		"DeskLink.dmg":       testDigestOther,
	}, checksums)
}

func TestParseChecksumsRejectsBadLines(t *testing.T) {
	for _, content := range []string{
		"onlyonefield\n",
		"zzzz  file.exe\n",
		testDigestHello[:60] + "  file.exe\n",
		testDigestHello + " a b\n",
	} {
		_, err := ParseChecksums(strings.NewReader(content))
		assert.Error(t, err, content)
	}
}

func TestComputeSHA256ReturnsLowercaseHex(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "hello.txt")
	require.NoError(t, os.WriteFile(filePath, []byte("hello"), 0o644))

	digest, err := ComputeSHA256(filePath)
	require.NoError(t, err)
	assert.Equal(t, testDigestHello, digest)

	_, err = ComputeSHA256(filepath.Join(t.TempDir(), "missing"))
	assert.Error(t, err)
}
