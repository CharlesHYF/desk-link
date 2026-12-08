// 接收目录记录的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package filerecv

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newUnprivilegedDirectoryStore 创建使用非特权策略的接收目录记录，避免测试结果依赖进程运行身份。
func newUnprivilegedDirectoryStore(path string) *DirectoryStore {
	store := NewDirectoryStore(path)
	store.policy = directoryPolicy{}

	return store
}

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

	require.NoError(t, newUnprivilegedDirectoryStore(recordPath).Set(receiveDirectory))

	info, err := os.Stat(receiveDirectory)
	require.NoError(t, err)
	assert.True(t, info.IsDir())

	directory, err := NewDirectoryStore(recordPath).Get()
	require.NoError(t, err)
	assert.Equal(t, receiveDirectory, directory)
}

func TestDirectoryStoreSetRejectsRelativePath(t *testing.T) {
	store := newUnprivilegedDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName))

	err := store.Set("Downloads/DeskLink")

	assert.ErrorIs(t, err, ErrDirectoryNotAbsolute)

	directory, getErr := store.Get()
	require.NoError(t, getErr)
	assert.Empty(t, directory)
}

func TestDirectoryStoreSetRejectsPathThatIsFile(t *testing.T) {
	store := newUnprivilegedDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName))
	filePath := filepath.Join(t.TempDir(), "occupied")
	require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o600))

	err := store.Set(filePath)

	assert.Error(t, err)
}

func TestDirectoryStoreSetReplacesRecordWithoutLeavingTemporaryFiles(t *testing.T) {
	dataDirectory := t.TempDir()
	store := newUnprivilegedDirectoryStore(filepath.Join(dataDirectory, DirectoryFileName))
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

	created, err := createDirectories(filepath.Join(root, "a", "b"), directoryPolicy{})

	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(root, "a"), filepath.Join(root, "a", "b")}, created)

	created, err = createDirectories(filepath.Join(root, "a", "b"), directoryPolicy{})

	require.NoError(t, err)
	assert.Empty(t, created)
}

func TestCreateDirectoriesKeepsOwnerOfExistingParent(t *testing.T) {
	root := t.TempDir()
	parentOwner := getTestOwner(t, root)

	_, err := createDirectories(filepath.Join(root, "a"), directoryPolicy{})
	require.NoError(t, err)

	childOwner := getTestOwner(t, filepath.Join(root, "a"))
	assert.Equal(t, parentOwner, childOwner)
}

// getTestOwner 打开 directory 并返回它的属主，失败时终止测试。
func getTestOwner(t *testing.T, directory string) fileOwner {
	t.Helper()

	root, err := os.OpenRoot(directory)
	require.NoError(t, err)

	defer func() {
		_ = root.Close()
	}()

	owner, err := getRootOwner(root)
	require.NoError(t, err)

	return owner
}

func TestDirectoryStoreSetRejectsRootOwnedDirectoryWhenPrivileged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 的位置校验依赖控制台用户，由 policy_test 的路径判断覆盖")
	}

	recordPath := filepath.Join(t.TempDir(), DirectoryFileName)
	store := NewDirectoryStore(recordPath)
	store.policy = directoryPolicy{isPrivileged: true}

	err := store.Set("/usr")

	assert.ErrorIs(t, err, ErrDirectoryNotAllowed)
	assert.NoFileExists(t, recordPath)

	err = store.Set("/")

	assert.ErrorIs(t, err, ErrDirectoryNotAllowed)
	assert.NoFileExists(t, recordPath)
}

func TestDirectoryStoreSetRejectsSymlinkToRootOwnedDirectoryWhenPrivileged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 创建符号链接需要特权")
	}

	recordPath := filepath.Join(t.TempDir(), DirectoryFileName)
	linkPath := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink("/usr", linkPath))
	store := NewDirectoryStore(recordPath)
	store.policy = directoryPolicy{isPrivileged: true}

	err := store.Set(linkPath)

	assert.ErrorIs(t, err, ErrDirectoryNotAllowed)
	assert.NoFileExists(t, recordPath)
}

func TestDirectoryStoreSetDoesNotCreateDirectoriesUnderRootOwnedAncestorWhenPrivileged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 的位置校验依赖控制台用户")
	}

	missingDirectory := filepath.Join("/usr", "desklink-policy-test", "incoming")
	store := NewDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName))
	store.policy = directoryPolicy{isPrivileged: true}

	err := store.Set(missingDirectory)

	assert.ErrorIs(t, err, ErrDirectoryNotAllowed)
	assert.NoDirExists(t, filepath.Dir(missingDirectory))
}

func TestDirectoryStoreSetAcceptsUserOwnedDirectoryWhenPrivileged(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("需要在非 root 的类 Unix 账号下运行")
	}

	store := NewDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName))
	store.policy = directoryPolicy{isPrivileged: true}
	receiveDirectory := filepath.Join(t.TempDir(), "incoming")

	require.NoError(t, store.Set(receiveDirectory))

	directory, err := store.Get()
	require.NoError(t, err)
	assert.Equal(t, receiveDirectory, directory)
}

func TestNewDirectoryStoreWithPolicyUsesGivenPolicy(t *testing.T) {
	policy := NewUnprivilegedPolicy()
	store := NewDirectoryStoreWithPolicy(filepath.Join(t.TempDir(), DirectoryFileName), policy)

	assert.False(t, store.policy.isPrivileged)
	require.NoError(t, store.Set(filepath.Join(t.TempDir(), "incoming")))
}

func TestNewDirectoryStoreKeepsProcessDefaultPolicy(t *testing.T) {
	store := NewDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName))

	assert.Equal(t, newDirectoryPolicy().isPrivileged, store.policy.isPrivileged)
}
