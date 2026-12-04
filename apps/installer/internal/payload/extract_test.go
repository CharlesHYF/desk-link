// 离线组件包解压、校验与取消的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package payload

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openTestBundle 打开齐全的测试组件包并在测试结束时关闭。
func openTestBundle(t *testing.T) *Bundle {
	t.Helper()

	bundle, err := Open(newValidTestFS(t))
	require.NoError(t, err)

	t.Cleanup(func() { _ = bundle.Close() })

	return bundle
}

func TestExtractWritesAllFiles(t *testing.T) {
	bundle := openTestBundle(t)
	destDir := filepath.Join(t.TempDir(), "DeskLink")

	paths, err := bundle.Extract(context.Background(), destDir, nil)

	require.NoError(t, err)
	assert.Len(t, paths, len(newTestFiles()))

	for relative, content := range newTestFiles() {
		got, readErr := os.ReadFile(filepath.Join(destDir, filepath.FromSlash(relative)))

		require.NoError(t, readErr, relative)
		assert.Equal(t, content, string(got), relative)
	}

	for _, path := range paths {
		assert.True(t, filepath.IsAbs(path))
		assert.True(t, strings.HasPrefix(path, destDir))
	}
}

func TestExtractLeavesNoTempFiles(t *testing.T) {
	bundle := openTestBundle(t)
	destDir := t.TempDir()

	_, err := bundle.Extract(context.Background(), destDir, nil)
	require.NoError(t, err)

	walkErr := filepath.WalkDir(destDir, func(path string, entry os.DirEntry, err error) error {
		require.NoError(t, err)
		assert.NotContains(t, entry.Name(), ".desklink-extract-")

		return nil
	})
	require.NoError(t, walkErr)
}

func TestExtractReplacesExistingFile(t *testing.T) {
	bundle := openTestBundle(t)
	destDir := t.TempDir()
	targetPath := filepath.Join(destDir, PathDesktopExe)

	require.NoError(t, os.WriteFile(targetPath, []byte("旧版本"), 0o644))

	_, err := bundle.Extract(context.Background(), destDir, nil)
	require.NoError(t, err)

	got, err := os.ReadFile(targetPath)
	require.NoError(t, err)
	assert.Equal(t, "desktop exe", string(got))
}

func TestExtractReportsProgress(t *testing.T) {
	bundle := openTestBundle(t)

	var lastWritten int64
	var lastTotal int64
	callCount := 0

	_, err := bundle.Extract(context.Background(), t.TempDir(), func(written int64, total int64) {
		assert.GreaterOrEqual(t, written, lastWritten, "进度不能后退")

		lastWritten = written
		lastTotal = total
		callCount++
	})

	require.NoError(t, err)
	assert.Positive(t, callCount)
	assert.Equal(t, bundle.RequiredBytes(), lastTotal)
	assert.Equal(t, bundle.RequiredBytes(), lastWritten)
}

func TestExtractDetectsTamperedByte(t *testing.T) {
	files := newTestFiles()
	manifest := newTestManifest(files)

	tamperedFiles := newTestFiles()
	tamperedFiles[PathCoreExe] = "core exf"

	bundle, err := Open(newTestFS(t, manifest, newTestZip(t, tamperedFiles)))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	destDir := t.TempDir()

	_, err = bundle.Extract(context.Background(), destDir, nil)

	require.ErrorIs(t, err, ErrChecksumMismatch)
	assert.Contains(t, err.Error(), PathCoreExe)

	_, statErr := os.Stat(filepath.Join(destDir, PathCoreExe))
	assert.True(t, os.IsNotExist(statErr), "校验失败的文件不能留在目标位置")
}

func TestExtractDetectsFlippedCompressedByte(t *testing.T) {
	files := newTestFiles()
	files[PathCoreExe] = strings.Repeat("DeskLink core service 0123456789 abcdefghij\n", 40)

	archive := newTestZip(t, files)
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	require.NoError(t, err)

	var dataStart, dataEnd int64

	for _, entry := range reader.File {
		if entry.Name != PathCoreExe {
			continue
		}

		offset, offsetErr := entry.DataOffset()
		require.NoError(t, offsetErr)

		dataStart = offset
		dataEnd = offset + int64(entry.CompressedSize64)
	}

	require.Greater(t, dataEnd, dataStart)

	for position := dataStart; position < dataEnd; position++ {
		corrupted := bytes.Clone(archive)
		corrupted[position] ^= 0x01

		bundle, openErr := Open(newTestFS(t, newTestManifest(files), corrupted))
		require.NoError(t, openErr)

		destDir := t.TempDir()
		_, extractErr := bundle.Extract(context.Background(), destDir, nil)
		_ = bundle.Close()

		if extractErr == nil {
			// 翻转的是压缩流末尾无效填充位，解压结果不变
			got, readErr := os.ReadFile(filepath.Join(destDir, PathCoreExe))
			require.NoError(t, readErr)
			require.Equal(t, files[PathCoreExe], string(got), "翻转压缩数据第 %d 字节后内容被改变却未报错", position)

			continue
		}

		require.ErrorIs(t, extractErr, ErrChecksumMismatch, "翻转压缩数据第 %d 字节", position)
	}
}

func TestExtractDetectsSizeMismatch(t *testing.T) {
	files := newTestFiles()
	manifest := newTestManifest(files)

	tamperedFiles := newTestFiles()
	tamperedFiles[PathIcon] = "icon 被追加的内容"

	bundle, err := Open(newTestFS(t, manifest, newTestZip(t, tamperedFiles)))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	_, err = bundle.Extract(context.Background(), t.TempDir(), nil)

	require.ErrorIs(t, err, ErrChecksumMismatch)
	assert.Contains(t, err.Error(), PathIcon)
}

func TestExtractReturnsWrittenPathsOnFailure(t *testing.T) {
	files := newTestFiles()
	manifest := newTestManifest(files)

	tamperedFiles := newTestFiles()
	tamperedFiles[manifest.Files[len(manifest.Files)-1].Path] = "tampered"

	bundle, err := Open(newTestFS(t, manifest, newTestZip(t, tamperedFiles)))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	paths, err := bundle.Extract(context.Background(), t.TempDir(), nil)

	require.ErrorIs(t, err, ErrChecksumMismatch)
	assert.Len(t, paths, len(manifest.Files)-1)

	for _, path := range paths {
		assert.FileExists(t, path)
	}
}

func TestExtractRejectsZipSlipPath(t *testing.T) {
	bundle := openTestBundle(t)
	bundle.manifest.Files[0].Path = "../evil.exe"

	parentDir := t.TempDir()
	destDir := filepath.Join(parentDir, "DeskLink")

	_, err := bundle.Extract(context.Background(), destDir, nil)

	require.ErrorIs(t, err, ErrUnsafePath)

	_, statErr := os.Stat(filepath.Join(parentDir, "evil.exe"))
	assert.True(t, os.IsNotExist(statErr), "不能写出目标目录")
}

func TestResolveTargetPathRejectsEscapes(t *testing.T) {
	destDir := t.TempDir()

	for _, entryPath := range []string{"../evil", "a/../../evil", "/abs/evil", "C:/evil", `a\b`, "", "a//b"} {
		_, err := resolveTargetPath(destDir, entryPath)

		assert.ErrorIs(t, err, ErrUnsafePath, entryPath)
	}

	got, err := resolveTargetPath(destDir, "sunshine/sunshine.exe")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(destDir, "sunshine", "sunshine.exe"), got)
}

func TestExtractStopsWhenContextCanceled(t *testing.T) {
	bundle := openTestBundle(t)
	destDir := t.TempDir()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	paths, err := bundle.Extract(ctx, destDir, nil)

	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, paths)
}

func TestExtractStopsWhenCanceledDuringProgress(t *testing.T) {
	bundle := openTestBundle(t)
	destDir := t.TempDir()

	ctx, cancel := context.WithCancel(context.Background())

	paths, err := bundle.Extract(ctx, destDir, func(written int64, total int64) {
		cancel()
	})

	require.ErrorIs(t, err, context.Canceled)
	assert.Less(t, len(paths), len(newTestFiles()))

	walkErr := filepath.WalkDir(destDir, func(path string, entry os.DirEntry, err error) error {
		require.NoError(t, err)
		assert.NotContains(t, entry.Name(), ".desklink-extract-", "取消后不能残留临时文件")

		return nil
	})
	require.NoError(t, walkErr)
}
