// 接收目录记录的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package filerecv

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDirectoryStoreGetReturnsEmptyWhenNeverSet(t *testing.T) {
	store := NewDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName))

	directory, err := store.Get()

	require.NoError(t, err)
	assert.Empty(t, directory)
}

func TestDirectoryStoreSetCreatesNestedDirectoryAndPersists(t *testing.T) {
	dataDirectory := t.TempDir()
	recordPath := filepath.Join(dataDirectory, "service", DirectoryFileName)
	receiveDirectory := filepath.Join(t.TempDir(), "Downloads", "DeskLink")

	require.NoError(t, NewDirectoryStore(recordPath).Set(receiveDirectory))

	info, err := os.Stat(receiveDirectory)
	require.NoError(t, err)
	assert.True(t, info.IsDir())

	directory, err := NewDirectoryStore(recordPath).Get()
	require.NoError(t, err)
	assert.Equal(t, receiveDirectory, directory)
}

func TestDirectoryStoreSetRejectsRelativePath(t *testing.T) {
	store := NewDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName))

	err := store.Set("Downloads/DeskLink")

	assert.ErrorIs(t, err, ErrDirectoryNotAbsolute)

	directory, getErr := store.Get()
	require.NoError(t, getErr)
	assert.Empty(t, directory)
}

func TestDirectoryStoreSetRejectsPathThatIsFile(t *testing.T) {
	store := NewDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName))
	filePath := filepath.Join(t.TempDir(), "occupied")
	require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o600))

	err := store.Set(filePath)

	assert.Error(t, err)
}

func TestDirectoryStoreSetReplacesRecordWithoutLeavingTemporaryFiles(t *testing.T) {
	dataDirectory := t.TempDir()
	store := NewDirectoryStore(filepath.Join(dataDirectory, DirectoryFileName))
	firstDirectory := filepath.Join(t.TempDir(), "first")
	secondDirectory := filepath.Join(t.TempDir(), "second")

	require.NoError(t, store.Set(firstDirectory))
	require.NoError(t, store.Set(secondDirectory))

	directory, err := store.Get()
	require.NoError(t, err)
	assert.Equal(t, secondDirectory, directory)

	entries, err := os.ReadDir(dataDirectory)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, DirectoryFileName, entries[0].Name())
}

func TestDirectoryStoreGetReportsCorruptedRecord(t *testing.T) {
	recordPath := filepath.Join(t.TempDir(), DirectoryFileName)
	require.NoError(t, os.WriteFile(recordPath, []byte("{not json"), 0o600))

	_, err := NewDirectoryStore(recordPath).Get()

	assert.Error(t, err)
}

func TestCreateDirectoriesReturnsOnlyNewDirectories(t *testing.T) {
	root := t.TempDir()

	created, err := createDirectories(filepath.Join(root, "a", "b"))

	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(root, "a"), filepath.Join(root, "a", "b")}, created)

	created, err = createDirectories(filepath.Join(root, "a", "b"))

	require.NoError(t, err)
	assert.Empty(t, created)
}

func TestCreateDirectoriesKeepsOwnerOfExistingParent(t *testing.T) {
	root := t.TempDir()
	parentOwner, err := getFileOwner(root)
	require.NoError(t, err)

	_, err = createDirectories(filepath.Join(root, "a"))
	require.NoError(t, err)

	childOwner, err := getFileOwner(filepath.Join(root, "a"))
	require.NoError(t, err)
	assert.Equal(t, parentOwner, childOwner)
}
