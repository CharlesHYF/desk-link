// 文件清单扫描的单元测试，覆盖文件夹递归、符号链接跳过与数量上限
// 创建日期：2026-12-08
// 修改日期：2026-12-08

package transfer

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
)

// writeTestFile 在 path 写入内容并按需创建上级目录。
func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

// collectRelativePaths 提取清单中的相对路径。
func collectRelativePaths(entries []FileEntry) []string {
	paths := []string{}

	for _, entry := range entries {
		paths = append(paths, entry.RelativePath)
	}

	return paths
}

func TestScanKeepsFileNameAndFolderStructure(t *testing.T) {
	root := t.TempDir()
	singleFile := filepath.Join(root, "notes.txt")
	folder := filepath.Join(root, "photos")

	writeTestFile(t, singleFile, "hello")
	writeTestFile(t, filepath.Join(folder, "a.jpg"), "aa")
	writeTestFile(t, filepath.Join(folder, "trip", "b.jpg"), "bbb")
	writeTestFile(t, filepath.Join(folder, "trip", "day1", "c.jpg"), "c")

	entries, err := Scan([]string{singleFile, folder})

	require.NoError(t, err)
	assert.Equal(t, []string{
		"notes.txt",
		"photos/a.jpg",
		"photos/trip/b.jpg",
		"photos/trip/day1/c.jpg",
	}, collectRelativePaths(entries))
	assert.Equal(t, "notes.txt", entries[0].Name)
	assert.Equal(t, int64(5), entries[0].SizeBytes)
	assert.Equal(t, singleFile, entries[0].AbsolutePath)
	assert.Equal(t, "c.jpg", entries[3].Name)
	assert.Equal(t, int64(1), entries[3].SizeBytes)
}

func TestScanSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "docs")
	target := filepath.Join(root, "outside.txt")

	writeTestFile(t, filepath.Join(folder, "real.txt"), "real")
	writeTestFile(t, target, "outside")

	if err := os.Symlink(target, filepath.Join(folder, "link.txt")); err != nil {
		t.Skipf("当前环境不支持创建符号链接: %v", err)
	}

	require.NoError(t, os.Symlink(target, filepath.Join(root, "top-link.txt")))

	entries, err := Scan([]string{folder, filepath.Join(root, "top-link.txt")})

	require.NoError(t, err)
	assert.Equal(t, []string{"docs/real.txt"}, collectRelativePaths(entries))
}

func TestScanReturnsErrNoFiles(t *testing.T) {
	emptyFolder := t.TempDir()

	testCases := []struct {
		name  string
		paths []string
	}{
		{name: "空输入", paths: nil},
		{name: "空文件夹", paths: []string{emptyFolder}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			entries, err := Scan(testCase.paths)

			assert.Nil(t, entries)
			assert.ErrorIs(t, err, ErrNoFiles)
		})
	}
}

func TestScanReturnsErrorForMissingPath(t *testing.T) {
	_, err := Scan([]string{filepath.Join(t.TempDir(), "missing.txt")})

	assert.Error(t, err)
	assert.NotErrorIs(t, err, ErrNoFiles)
}

func TestScanEnforcesFileCountLimit(t *testing.T) {
	testCases := []struct {
		name        string
		fileCount   int
		expectedErr error
	}{
		{name: "恰好 1000 个文件", fileCount: transferlimit.MaxFilesPerTransfer, expectedErr: nil},
		{name: "1001 个文件", fileCount: transferlimit.MaxFilesPerTransfer + 1, expectedErr: ErrTooManyFiles},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "many")

			for index := 0; index < testCase.fileCount; index++ {
				writeTestFile(t, filepath.Join(folder, "f"+strconv.Itoa(index)+".txt"), "x")
			}

			entries, err := Scan([]string{folder})

			if testCase.expectedErr != nil {
				assert.ErrorIs(t, err, testCase.expectedErr)
				assert.Equal(t, "单次最多发送 1000 个文件，请分批发送", err.Error())

				return
			}

			require.NoError(t, err)
			assert.Len(t, entries, testCase.fileCount)
		})
	}
}

func TestScanCountsFilesAcrossTopLevelPaths(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "many")

	for index := 0; index < transferlimit.MaxFilesPerTransfer; index++ {
		writeTestFile(t, filepath.Join(folder, "f"+strconv.Itoa(index)+".txt"), "x")
	}

	extra := filepath.Join(root, "extra.txt")

	writeTestFile(t, extra, "x")

	_, err := Scan([]string{folder, extra})

	assert.ErrorIs(t, err, ErrTooManyFiles)
}
