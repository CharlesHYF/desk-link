// 文件接收器的单元测试
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package filerecv

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/CharlesHYF/desk-link/apps/host-service/internal/remoteapi"
	desklinkv1 "github.com/CharlesHYF/desk-link/packages/proto/gen/go/desklink/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testSessionID 是测试里默认使用的会话编号。
const testSessionID = "session-1"

// testFreeBytes 是注入的磁盘剩余空间。
const testFreeBytes = 1 << 30

// fakeClock 是可手动推进的测试时钟。
type fakeClock struct {
	mu      sync.Mutex
	current time.Time
}

func (clock *fakeClock) Now() time.Time {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	return clock.current
}

func (clock *fakeClock) Advance(duration time.Duration) {
	clock.mu.Lock()
	defer clock.mu.Unlock()

	clock.current = clock.current.Add(duration)
}

// receiverEnv 是一个接收器与它的接收目录、时钟。
type receiverEnv struct {
	receiver  *Receiver
	store     *DirectoryStore
	directory string
	clock     *fakeClock
	freeBytes uint64
}

// newReceiverEnv 创建已设置接收目录的接收器，磁盘剩余空间固定为 testFreeBytes。
func newReceiverEnv(t *testing.T) *receiverEnv {
	t.Helper()

	env := newUnsetReceiverEnv(t)
	env.directory = filepath.Join(t.TempDir(), "DeskLink")

	require.NoError(t, env.store.Set(env.directory))

	return env
}

// newUnsetReceiverEnv 创建没有设置接收目录的接收器，策略显式为非特权，避免依赖进程运行身份。
func newUnsetReceiverEnv(t *testing.T) *receiverEnv {
	t.Helper()

	env := &receiverEnv{
		store:     NewDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName)),
		clock:     &fakeClock{current: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)},
		freeBytes: testFreeBytes,
	}
	env.receiver = NewReceiver(env.store, Options{
		Now:         env.clock.Now,
		IdleTimeout: 10 * time.Minute,
		GetFreeBytes: func(_ string) (uint64, error) {
			return env.freeBytes, nil
		},
	})
	env.store.policy = directoryPolicy{}
	env.receiver.policy = directoryPolicy{}

	return env
}

// prepare 以默认会话预检一批文件，失败时终止测试。
func (env *receiverEnv) prepare(t *testing.T, fileCount uint32, totalBytes uint64) string {
	t.Helper()

	transferID, err := env.receiver.PrepareUpload(context.Background(), testSessionID, fileCount, totalBytes)
	require.NoError(t, err)

	return transferID
}

// receive 以默认会话接收一个文件，内容分成 chunkSize 大小的分块。
func (env *receiverEnv) receive(transferID string, relativePath string, content string, declaredSize uint64) (string, error) {
	return env.receiver.ReceiveFile(context.Background(), testSessionID, &desklinkv1.FileInfo{
		RelativePath: relativePath,
		SizeBytes:    declaredSize,
		TransferId:   transferID,
	}, newChunkReader(content, 4))
}

// newChunkReader 返回把 content 按 chunkSize 分块读取的函数，读完返回 io.EOF。
func newChunkReader(content string, chunkSize int) func() ([]byte, error) {
	remaining := []byte(content)

	return func() ([]byte, error) {
		if len(remaining) == 0 {
			return nil, io.EOF
		}

		size := min(chunkSize, len(remaining))
		chunk := remaining[:size]
		remaining = remaining[size:]

		return chunk, nil
	}
}

// requireDirectoryEmpty 断言目录下没有任何条目，包含临时文件与空目录。
func requireDirectoryEmpty(t *testing.T, directory string) {
	t.Helper()

	entries, err := os.ReadDir(directory)
	require.NoError(t, err)

	names := make([]string, 0, len(entries))

	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	require.Empty(t, names, "接收目录里不应留下任何条目")
}

// listFiles 返回目录下所有文件相对 directory 的路径，用 / 分隔。
func listFiles(t *testing.T, directory string) []string {
	t.Helper()

	paths := make([]string, 0, 4)
	walkErr := filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() {
			return nil
		}

		relativePath, relErr := filepath.Rel(directory, path)

		if relErr != nil {
			return relErr
		}

		paths = append(paths, filepath.ToSlash(relativePath))

		return nil
	})
	require.NoError(t, walkErr)

	return paths
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(content)
}

func TestPrepareUploadRejectsInvalidFileCount(t *testing.T) {
	env := newReceiverEnv(t)

	for _, fileCount := range []uint32{0, 1001, 4294967295} {
		_, err := env.receiver.PrepareUpload(context.Background(), testSessionID, fileCount, 10)

		assert.ErrorIs(t, err, remoteapi.ErrUploadInvalid, "fileCount=%d", fileCount)
	}

	_, err := env.receiver.PrepareUpload(context.Background(), testSessionID, 1000, 10)
	assert.NoError(t, err)
}

func TestPrepareUploadRejectsWhenDirectoryNotSet(t *testing.T) {
	env := newUnsetReceiverEnv(t)

	_, err := env.receiver.PrepareUpload(context.Background(), testSessionID, 1, 10)

	assert.ErrorIs(t, err, remoteapi.ErrReceiveDirectoryNotSet)
}

func TestPrepareUploadChecksFreeSpaceWithoutReserve(t *testing.T) {
	env := newReceiverEnv(t)
	env.freeBytes = 100

	_, err := env.receiver.PrepareUpload(context.Background(), testSessionID, 1, 101)

	require.ErrorIs(t, err, remoteapi.ErrInsufficientSpace)
	assert.Contains(t, err.Error(), "101")
	assert.Contains(t, err.Error(), "100")

	_, err = env.receiver.PrepareUpload(context.Background(), testSessionID, 1, 100)
	assert.NoError(t, err)
}

func TestPrepareUploadReportsFreeSpaceQueryFailure(t *testing.T) {
	env := newReceiverEnv(t)
	queryErr := errors.New("磁盘不可用")
	env.receiver.getFreeBytes = func(_ string) (uint64, error) {
		return 0, queryErr
	}

	_, err := env.receiver.PrepareUpload(context.Background(), testSessionID, 1, 1)

	assert.ErrorIs(t, err, queryErr)
}

func TestPrepareUploadRecreatesDeletedDirectory(t *testing.T) {
	env := newReceiverEnv(t)
	require.NoError(t, os.RemoveAll(env.directory))

	env.prepare(t, 1, 1)

	info, err := os.Stat(env.directory)
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestPrepareUploadReturnsUniqueHexIdentifiers(t *testing.T) {
	env := newReceiverEnv(t)

	firstID := env.prepare(t, 1, 1)
	secondID := env.prepare(t, 1, 1)

	assert.Len(t, firstID, 32)
	assert.Regexp(t, "^[0-9a-f]{32}$", firstID)
	assert.NotEqual(t, firstID, secondID)
}

func TestReceiveFileSavesContentAndLeavesNoPartFile(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 1, 11)

	savedPath, err := env.receive(transferID, "hello.txt", "hello world", 11)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(env.directory, "hello.txt"), savedPath)
	assert.Equal(t, "hello world", readTestFile(t, savedPath))
	assert.Equal(t, []string{"hello.txt"}, listFiles(t, env.directory))
}

func TestReceiveFileSavesEmptyFile(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 1, 0)

	savedPath, err := env.receive(transferID, "empty.txt", "", 0)

	require.NoError(t, err)
	assert.Equal(t, "", readTestFile(t, savedPath))
}

func TestReceiveFileRenamesDuplicateFileBeforeExtension(t *testing.T) {
	env := newReceiverEnv(t)
	require.NoError(t, os.WriteFile(filepath.Join(env.directory, "a.txt"), []byte("old"), 0o644))
	transferID := env.prepare(t, 2, 6)

	firstPath, err := env.receive(transferID, "a.txt", "one", 3)
	require.NoError(t, err)

	secondPath, err := env.receive(transferID, "a.txt", "two", 3)
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(env.directory, "a (1).txt"), firstPath)
	assert.Equal(t, filepath.Join(env.directory, "a (2).txt"), secondPath)
	assert.Equal(t, "old", readTestFile(t, filepath.Join(env.directory, "a.txt")))
	assert.Equal(t, "one", readTestFile(t, firstPath))
	assert.Equal(t, "two", readTestFile(t, secondPath))
}

func TestReceiveFileRenamesDuplicateAcrossTransfers(t *testing.T) {
	env := newReceiverEnv(t)

	firstPath, err := env.receive(env.prepare(t, 1, 1), "a.txt", "1", 1)
	require.NoError(t, err)

	secondPath, err := env.receive(env.prepare(t, 1, 1), "a.txt", "2", 1)
	require.NoError(t, err)

	thirdPath, err := env.receive(env.prepare(t, 1, 1), "a.txt", "3", 1)
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(env.directory, "a.txt"), firstPath)
	assert.Equal(t, filepath.Join(env.directory, "a (1).txt"), secondPath)
	assert.Equal(t, filepath.Join(env.directory, "a (2).txt"), thirdPath)
}

func TestAddNameSuffixHandlesExtensionsAndFolders(t *testing.T) {
	assert.Equal(t, "a (1).txt", addNameSuffix("a.txt", 1, false))
	assert.Equal(t, "a.tar (2).gz", addNameSuffix("a.tar.gz", 2, false))
	assert.Equal(t, "README (1)", addNameSuffix("README", 1, false))
	assert.Equal(t, ".bashrc (1)", addNameSuffix(".bashrc", 1, false))
	assert.Equal(t, "photos (1)", addNameSuffix("photos", 1, true))
	assert.Equal(t, "v1.0 (3)", addNameSuffix("v1.0", 3, true))
}

func TestReceiveFileKeepsFolderFilesTogetherWhenFolderExists(t *testing.T) {
	env := newReceiverEnv(t)
	require.NoError(t, os.MkdirAll(filepath.Join(env.directory, "photos"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(env.directory, "photos", "old.jpg"), []byte("old"), 0o644))
	transferID := env.prepare(t, 3, 9)

	firstPath, err := env.receive(transferID, "photos/a.jpg", "aaa", 3)
	require.NoError(t, err)

	secondPath, err := env.receive(transferID, "photos/2026/b.jpg", "bbb", 3)
	require.NoError(t, err)

	thirdPath, err := env.receive(transferID, "photos/c.jpg", "ccc", 3)
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(env.directory, "photos (1)", "a.jpg"), firstPath)
	assert.Equal(t, filepath.Join(env.directory, "photos (1)", "2026", "b.jpg"), secondPath)
	assert.Equal(t, filepath.Join(env.directory, "photos (1)", "c.jpg"), thirdPath)
	assert.ElementsMatch(t, []string{
		"photos/old.jpg",
		"photos (1)/a.jpg",
		"photos (1)/2026/b.jpg",
		"photos (1)/c.jpg",
	}, listFiles(t, env.directory))

	nextPath, err := env.receive(env.prepare(t, 1, 1), "photos/d.jpg", "d", 1)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(env.directory, "photos (2)", "d.jpg"), nextPath)
}

func TestReceiveFileKeepsBothFilesWhenSamePathArrivesTwiceInBatch(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 2, 8)

	firstPath, err := env.receive(transferID, "docs/readme.txt", "AAAA", 4)
	require.NoError(t, err)

	secondPath, err := env.receive(transferID, "docs/readme.txt", "BBBB", 4)
	require.NoError(t, err)

	assert.NotEqual(t, firstPath, secondPath)
	assert.Equal(t, filepath.Join(env.directory, "docs", "readme.txt"), firstPath)
	assert.Equal(t, filepath.Join(env.directory, "docs", "readme (1).txt"), secondPath)
	assert.Equal(t, "AAAA", readTestFile(t, firstPath))
	assert.Equal(t, "BBBB", readTestFile(t, secondPath))
	assert.ElementsMatch(t, []string{
		"docs/readme.txt",
		"docs/readme (1).txt",
	}, listFiles(t, env.directory))
}

func TestReceiveFileRenamesWhenLeafExistsInResolvedFolder(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 2, 8)

	_, err := env.receive(transferID, "docs/other.txt", "keep", 4)
	require.NoError(t, err)

	existingPath := filepath.Join(env.directory, "docs", "readme.txt")
	require.NoError(t, os.WriteFile(existingPath, []byte("OLD!"), 0o644))

	savedPath, err := env.receive(transferID, "docs/readme.txt", "NEW!", 4)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(env.directory, "docs", "readme (1).txt"), savedPath)
	assert.Equal(t, "OLD!", readTestFile(t, existingPath))
	assert.Equal(t, "NEW!", readTestFile(t, savedPath))
}

func TestReceiveFileRejectsLeafWhenRenameAttemptsExhausted(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 2, 8)

	_, err := env.receive(transferID, "docs/other.txt", "keep", 4)
	require.NoError(t, err)

	env.receiver.renameAttemptLimit = 2

	existingPath := filepath.Join(env.directory, "docs", "readme.txt")
	require.NoError(t, os.WriteFile(existingPath, []byte("OLD!"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(env.directory, "docs", "readme (1).txt"), []byte("OLD1"), 0o644))

	_, err = env.receive(transferID, "docs/readme.txt", "NEW!", 4)

	require.ErrorIs(t, err, remoteapi.ErrUploadInvalid)
	assert.ElementsMatch(t, []string{
		"docs/other.txt",
		"docs/readme.txt",
		"docs/readme (1).txt",
	}, listFiles(t, env.directory))
	assert.Equal(t, "OLD!", readTestFile(t, existingPath))
}

func TestReceiveFileRejectsUnsafePathsWithoutConsumingQuota(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 1, 1)

	for _, relativePath := range []string{"../x", "/etc/passwd", "C:\\x", "C:/x", "a/../../x", "", "a\x00b"} {
		_, err := env.receive(transferID, relativePath, "x", 1)

		assert.ErrorIs(t, err, remoteapi.ErrUploadInvalid, "path=%q", relativePath)
	}

	requireDirectoryEmpty(t, env.directory)

	_, err := env.receive(transferID, "ok.txt", "x", 1)
	assert.NoError(t, err)
}

func TestReceiveFileRejectsSizeMismatchWithoutLeftovers(t *testing.T) {
	testCases := []struct {
		name         string
		content      string
		declaredSize uint64
	}{
		{name: "实收少于声明", content: "abc", declaredSize: 10},
		{name: "实收多于声明", content: "abcdefghijkl", declaredSize: 5},
		{name: "声明非零实收为空", content: "", declaredSize: 1},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			env := newReceiverEnv(t)
			transferID := env.prepare(t, 1, 100)

			_, err := env.receive(transferID, "dir/a.bin", testCase.content, testCase.declaredSize)

			require.ErrorIs(t, err, remoteapi.ErrUploadInvalid)
			requireDirectoryEmpty(t, env.directory)

			savedPath, err := env.receive(transferID, "dir/a.bin", "12345", 5)
			require.NoError(t, err)
			assert.Equal(t, "12345", readTestFile(t, savedPath))
		})
	}
}

func TestReceiveFileRejectsCumulativeBytesOverDeclaredTotal(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 3, 10)

	_, err := env.receive(transferID, "a.bin", "123456", 6)
	require.NoError(t, err)

	_, err = env.receive(transferID, "b.bin", "12345", 5)
	require.ErrorIs(t, err, remoteapi.ErrUploadInvalid)

	assert.Equal(t, []string{"a.bin"}, listFiles(t, env.directory))

	_, err = env.receive(transferID, "c.bin", "1234", 4)
	assert.NoError(t, err)
}

func TestReceiveFileRejectsMoreFilesThanDeclared(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 1, 100)

	_, err := env.receive(transferID, "a.bin", "1", 1)
	require.NoError(t, err)

	_, err = env.receive(transferID, "b.bin", "1", 1)

	require.ErrorIs(t, err, remoteapi.ErrUploadInvalid)
	assert.Equal(t, []string{"a.bin"}, listFiles(t, env.directory))
}

func TestReceiveFileDeletesIncompleteFileWhenContextCanceled(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 1, 100)
	ctx, cancel := context.WithCancel(context.Background())
	chunkCount := 0

	_, err := env.receiver.ReceiveFile(ctx, testSessionID, &desklinkv1.FileInfo{
		RelativePath: "folder/sub/big.bin",
		SizeBytes:    100,
		TransferId:   transferID,
	}, func() ([]byte, error) {
		chunkCount++

		if chunkCount == 2 {
			cancel()
		}

		return []byte("0123456789"), nil
	})

	require.ErrorIs(t, err, context.Canceled)
	requireDirectoryEmpty(t, env.directory)
}

func TestReceiveFileDeletesIncompleteFileWhenStreamFails(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 1, 100)
	streamErr := errors.New("连接中断")
	chunkCount := 0

	_, err := env.receiver.ReceiveFile(context.Background(), testSessionID, &desklinkv1.FileInfo{
		RelativePath: "big.bin",
		SizeBytes:    100,
		TransferId:   transferID,
	}, func() ([]byte, error) {
		chunkCount++

		if chunkCount == 3 {
			return nil, streamErr
		}

		return []byte("0123456789"), nil
	})

	require.ErrorIs(t, err, streamErr)
	requireDirectoryEmpty(t, env.directory)
}

func TestReceiveFileKeepsEarlierFilesWhenLaterFileIsCanceled(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 2, 20)

	_, err := env.receive(transferID, "folder/a.bin", "aaaa", 4)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = env.receiver.ReceiveFile(ctx, testSessionID, &desklinkv1.FileInfo{
		RelativePath: "folder/sub/b.bin",
		SizeBytes:    4,
		TransferId:   transferID,
	}, newChunkReader("bbbb", 4))

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, []string{"folder/a.bin"}, listFiles(t, env.directory))

	entries, err := os.ReadDir(filepath.Join(env.directory, "folder"))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "取消的文件新建的子目录应被清理")
}

func TestReceiveFileRejectsUnknownTransferAndWrongSession(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 1, 1)

	_, err := env.receive("unknown", "a.txt", "x", 1)
	assert.ErrorIs(t, err, remoteapi.ErrTransferNotFound)

	_, err = env.receiver.ReceiveFile(context.Background(), "other-session", &desklinkv1.FileInfo{
		RelativePath: "a.txt",
		SizeBytes:    1,
		TransferId:   transferID,
	}, newChunkReader("x", 4))
	assert.ErrorIs(t, err, remoteapi.ErrTransferNotFound)

	_, err = env.receive(transferID, "a.txt", "x", 1)
	assert.NoError(t, err)
}

func TestReceiveFileRejectsMissingFileInfoAndDirectory(t *testing.T) {
	env := newReceiverEnv(t)

	_, err := env.receiver.ReceiveFile(context.Background(), testSessionID, nil, newChunkReader("", 4))
	assert.ErrorIs(t, err, remoteapi.ErrUploadInvalid)

	unsetEnv := newUnsetReceiverEnv(t)
	_, err = unsetEnv.receive("any", "a.txt", "x", 1)
	assert.ErrorIs(t, err, remoteapi.ErrReceiveDirectoryNotSet)
}

func TestTransferExpiresAfterIdleTimeout(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 2, 10)

	env.clock.Advance(9*time.Minute + 59*time.Second)
	_, err := env.receive(transferID, "a.txt", "x", 1)
	require.NoError(t, err)

	env.clock.Advance(9*time.Minute + 59*time.Second)
	_, err = env.receive(transferID, "b.txt", "x", 1)
	require.NoError(t, err, "每次接收都刷新空闲时间")

	env.clock.Advance(10 * time.Minute)
	_, err = env.receive(transferID, "c.txt", "x", 1)
	assert.ErrorIs(t, err, remoteapi.ErrTransferNotFound)
}

func TestExpiredTransfersAreRemovedOnNextPrepare(t *testing.T) {
	env := newReceiverEnv(t)
	expiredID := env.prepare(t, 1, 1)

	env.clock.Advance(11 * time.Minute)
	env.prepare(t, 1, 1)

	env.receiver.mu.Lock()
	_, isKept := env.receiver.transfers[expiredID]
	env.receiver.mu.Unlock()

	assert.False(t, isKept)
}

func TestTransfersOfOldSessionAreDroppedWhenSessionChanges(t *testing.T) {
	env := newReceiverEnv(t)
	oldTransferID := env.prepare(t, 1, 1)

	newTransferID, err := env.receiver.PrepareUpload(context.Background(), "session-2", 1, 1)
	require.NoError(t, err)

	_, err = env.receive(oldTransferID, "a.txt", "x", 1)
	assert.ErrorIs(t, err, remoteapi.ErrTransferNotFound)

	_, err = env.receiver.ReceiveFile(context.Background(), "session-2", &desklinkv1.FileInfo{
		RelativePath: "a.txt",
		SizeBytes:    1,
		TransferId:   oldTransferID,
	}, newChunkReader("x", 4))
	assert.ErrorIs(t, err, remoteapi.ErrTransferNotFound)

	_, err = env.receiver.ReceiveFile(context.Background(), "session-2", &desklinkv1.FileInfo{
		RelativePath: "a.txt",
		SizeBytes:    1,
		TransferId:   newTransferID,
	}, newChunkReader("x", 4))
	assert.NoError(t, err)
}

func TestReceiveFileRejectsConcurrentUploadsOnSameTransfer(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 2, 10)
	reading := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)

	go func() {
		_, err := env.receiver.ReceiveFile(context.Background(), testSessionID, &desklinkv1.FileInfo{
			RelativePath: "slow.bin",
			SizeBytes:    1,
			TransferId:   transferID,
		}, func() ([]byte, error) {
			select {
			case reading <- struct{}{}:
			default:
			}

			<-release

			return nil, io.EOF
		})
		done <- err
	}()

	<-reading

	_, err := env.receive(transferID, "other.bin", "x", 1)
	assert.ErrorIs(t, err, remoteapi.ErrUploadInvalid)

	close(release)

	assert.ErrorIs(t, <-done, remoteapi.ErrUploadInvalid, "slow.bin 声明 1 字节实收 0 字节")
	requireDirectoryEmpty(t, env.directory)
}

func TestConvertWriteErrorMapsDiskFullToInsufficientSpace(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 的磁盘写满错误码不同，由 isNoSpaceError 单独识别")
	}

	diskFullErr := &os.PathError{Op: "write", Path: "a.desklink-part", Err: syscall.ENOSPC}

	converted := convertWriteError(diskFullErr)

	assert.ErrorIs(t, converted, remoteapi.ErrInsufficientSpace)
	assert.ErrorIs(t, converted, syscall.ENOSPC)

	otherErr := errors.New("其他错误")
	assert.Equal(t, otherErr, convertWriteError(otherErr))
}

func TestGetFreeBytesReportsSpaceOfExistingDirectory(t *testing.T) {
	freeBytes, err := getFreeBytes(t.TempDir())

	require.NoError(t, err)
	assert.Positive(t, freeBytes)

	_, err = getFreeBytes(filepath.Join(t.TempDir(), "missing"))
	assert.Error(t, err)
}

// TestUnsetReceiverEnvUsesUnprivilegedPolicy 校验测试环境的策略不随进程身份变化。
func TestUnsetReceiverEnvUsesUnprivilegedPolicy(t *testing.T) {
	env := newUnsetReceiverEnv(t)

	assert.False(t, env.store.policy.isPrivileged)
	assert.False(t, env.receiver.policy.isPrivileged)
}

func TestNewReceiverUsesDefaults(t *testing.T) {
	receiver := NewReceiver(NewDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName)), Options{})

	assert.Equal(t, DefaultIdleTimeout, receiver.idleTimeout)
	assert.NotNil(t, receiver.now)
	assert.NotNil(t, receiver.getFreeBytes)
	assert.NotNil(t, receiver.logger)
}

func TestFileOwnerCanBeAppliedToNewFile(t *testing.T) {
	directory := t.TempDir()
	filePath := filepath.Join(directory, "a.txt")
	require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o644))

	owner := getTestOwner(t, directory)
	file, err := os.OpenFile(filePath, os.O_WRONLY, 0)
	require.NoError(t, err)

	defer func() {
		_ = file.Close()
	}()

	assert.NoError(t, applyFileOwner(file, owner))
}

func TestReceiveFileSavedPathStaysInsideReceiveDirectory(t *testing.T) {
	env := newReceiverEnv(t)
	transferID := env.prepare(t, 1, 3)

	savedPath, err := env.receive(transferID, "a/b/./c.txt", "abc", 3)

	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(savedPath, env.directory+string(filepath.Separator)))
	assert.Equal(t, []string{"a/b/c.txt"}, listFiles(t, env.directory))
}

func TestPrepareUploadReportsCorruptedDirectoryRecord(t *testing.T) {
	env := newReceiverEnv(t)
	require.NoError(t, os.WriteFile(env.store.path, []byte("{坏掉的记录"), 0o600))

	_, err := env.receiver.PrepareUpload(context.Background(), testSessionID, 1, 1)

	require.Error(t, err)
	assert.NotErrorIs(t, err, remoteapi.ErrReceiveDirectoryNotSet)
}

func TestFindUniqueNameReportsPathCheckFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 上检查文件下的子路径返回的错误码不同")
	}

	directory := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(directory, "blocker"), []byte("x"), 0o600))
	root, err := os.OpenRoot(directory)
	require.NoError(t, err)

	defer func() {
		_ = root.Close()
	}()

	_, err = findUniqueName(root, "blocker/a.txt", false)

	require.Error(t, err)
	assert.NotErrorIs(t, err, remoteapi.ErrUploadInvalid)
}

func TestReceiveFileRejectsSymlinkedSubdirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 创建符号链接需要特权，联接逃逸由 os.Root 同一机制拦截")
	}

	env := newReceiverEnv(t)
	outsideDirectory := t.TempDir()
	transferID := env.prepare(t, 2, 2)

	_, err := env.receive(transferID, "sub/a.txt", "a", 1)
	require.NoError(t, err)

	subDirectory := filepath.Join(env.directory, "sub")
	require.NoError(t, os.RemoveAll(subDirectory))
	require.NoError(t, os.Symlink(outsideDirectory, subDirectory))

	_, err = env.receive(transferID, "sub/b.txt", "b", 1)

	require.Error(t, err)
	requireDirectoryEmpty(t, outsideDirectory)
}

func TestReceiveFileRenamesPreexistingSymlinkedFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 创建符号链接需要特权")
	}

	env := newReceiverEnv(t)
	outsideDirectory := t.TempDir()
	transferID := env.prepare(t, 1, 1)
	require.NoError(t, os.Symlink(outsideDirectory, filepath.Join(env.directory, "sub")))

	savedPath, err := env.receive(transferID, "sub/a.txt", "x", 1)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(env.directory, "sub (1)", "a.txt"), savedPath)
	requireDirectoryEmpty(t, outsideDirectory)
}

func TestReceiveFileRejectsStoredDirectoryNotAllowed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 的位置校验依赖控制台用户")
	}

	env := newReceiverEnv(t)
	transferID := env.prepare(t, 1, 1)
	require.NoError(t, os.WriteFile(env.store.path, []byte(`{"receive_directory":"/usr"}`), 0o600))
	env.receiver.policy = directoryPolicy{isPrivileged: true}

	_, prepareErr := env.receiver.PrepareUpload(context.Background(), testSessionID, 1, 1)
	_, receiveErr := env.receive(transferID, "a.txt", "x", 1)

	assert.ErrorIs(t, prepareErr, remoteapi.ErrReceiveDirectoryNotSet)
	assert.ErrorIs(t, receiveErr, remoteapi.ErrReceiveDirectoryNotSet)
	assert.NoFileExists(t, "/usr/a.txt")
	requireDirectoryEmpty(t, env.directory)
}

func TestReceiveFileKeepsWorkingWhenPrivilegedAndDirectoryIsUserOwned(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("需要在非 root 的类 Unix 账号下运行")
	}

	env := newReceiverEnv(t)
	env.receiver.policy = directoryPolicy{isPrivileged: true}

	savedPath, err := env.receive(env.prepare(t, 1, 1), "sub/a.txt", "x", 1)

	require.NoError(t, err)
	assert.Equal(t, filepath.Join(env.directory, "sub", "a.txt"), savedPath)
}

func TestApplyDirectoryOwnerRejectsHardlinkedFileReplacingDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不修改属主")
	}

	baseDirectory := t.TempDir()
	rootDirectory := filepath.Join(baseDirectory, "root")
	outsideFile := filepath.Join(baseDirectory, "outside.txt")
	require.NoError(t, os.Mkdir(rootDirectory, 0o755))
	require.NoError(t, os.WriteFile(outsideFile, []byte("x"), 0o644))

	root, err := os.OpenRoot(rootDirectory)
	require.NoError(t, err)

	defer func() {
		_ = root.Close()
	}()

	owner, err := getRootOwner(root)
	require.NoError(t, err)
	require.NoError(t, root.Mkdir("sub", 0o755))
	require.NoError(t, root.Remove("sub"))
	require.NoError(t, os.Link(outsideFile, filepath.Join(rootDirectory, "sub")))

	err = applyDirectoryOwner(root, "sub", owner)

	require.Error(t, err)
}

func TestNewReceiverUsesPolicyFromOptions(t *testing.T) {
	policy := directoryPolicy{isPrivileged: true}
	receiver := NewReceiver(NewDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName)), Options{Policy: &policy})

	assert.True(t, receiver.policy.isPrivileged)
}

func TestNewReceiverKeepsProcessDefaultPolicyWhenOptionIsNil(t *testing.T) {
	receiver := NewReceiver(NewDirectoryStore(filepath.Join(t.TempDir(), DirectoryFileName)), Options{})

	assert.Equal(t, newDirectoryPolicy().isPrivileged, receiver.policy.isPrivileged)
}
