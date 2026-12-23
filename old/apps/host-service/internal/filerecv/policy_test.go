// 接收目录校验策略的单元测试
// 创建日期：2026-12-08
// 修改日期：2026-12-11

package filerecv

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenReceiveRootAcceptsDirectoryWithoutPrivilege(t *testing.T) {
	root, err := openReceiveRoot(t.TempDir(), directoryPolicy{})

	require.NoError(t, err)
	assert.NoError(t, root.Close())
}

func TestOpenReceiveRootReportsMissingDirectoryAndFile(t *testing.T) {
	directory := t.TempDir()
	filePath := filepath.Join(directory, "occupied")
	require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o600))

	_, missingErr := openReceiveRoot(filepath.Join(directory, "missing"), directoryPolicy{})
	_, fileErr := openReceiveRoot(filePath, directoryPolicy{})

	assert.Error(t, missingErr)
	assert.Error(t, fileErr)
}
