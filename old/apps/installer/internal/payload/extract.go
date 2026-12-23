// 把离线组件包解压到目标目录并逐文件校验 SHA-256
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package payload

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// extractBufferBytes 是解压时每次读写的缓冲区大小，同时决定进度回调的粒度。
const extractBufferBytes = 256 << 10

// 解压产生的目录与文件权限。
const (
	extractDirMode  os.FileMode = 0o755
	extractFileMode os.FileMode = 0o644
)

// extractProgress 记录一次解压的累计进度。
type extractProgress struct {
	written    int64
	total      int64
	onProgress func(written int64, total int64)
}

// Extract 把全部文件解压到 destDir，每个文件先写临时文件，校验通过后重命名到目标位置。
// 返回已写入的文件绝对路径，出错时也返回出错前已写入的部分，供调用方回滚。
func (bundle *Bundle) Extract(ctx context.Context, destDir string, onProgress func(written int64, total int64)) ([]string, error) {
	absoluteDest, err := filepath.Abs(destDir)
	if err != nil {
		return nil, fmt.Errorf("解析目标目录 %s 失败: %w", destDir, err)
	}

	if err = os.MkdirAll(absoluteDest, extractDirMode); err != nil {
		return nil, fmt.Errorf("创建目标目录 %s 失败: %w", absoluteDest, err)
	}

	progress := &extractProgress{total: bundle.RequiredBytes(), onProgress: onProgress}
	var writtenPaths []string

	for _, entry := range bundle.manifest.Files {
		if err = ctx.Err(); err != nil {
			return writtenPaths, fmt.Errorf("解压已取消: %w", err)
		}

		targetPath, resolveErr := resolveTargetPath(absoluteDest, entry.Path)
		if resolveErr != nil {
			return writtenPaths, resolveErr
		}

		if err = bundle.extractFile(ctx, entry, targetPath, progress); err != nil {
			return writtenPaths, err
		}

		writtenPaths = append(writtenPaths, targetPath)
	}

	if progress.onProgress != nil {
		progress.onProgress(progress.written, progress.total)
	}

	return writtenPaths, nil
}

// resolveTargetPath 把清单路径拼到目标目录下，路径会逃出目标目录时返回 ErrUnsafePath。
func resolveTargetPath(destDir string, entryPath string) (string, error) {
	if err := validateRelativePath(entryPath); err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnsafePath, err)
	}

	targetPath := filepath.Join(destDir, filepath.FromSlash(entryPath))

	relative, err := filepath.Rel(destDir, targetPath)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %s", ErrUnsafePath, entryPath)
	}

	return targetPath, nil
}

// extractFile 解压单个文件：写临时文件、校验大小与 SHA-256、重命名到目标路径。
func (bundle *Bundle) extractFile(ctx context.Context, entry FileEntry, targetPath string, progress *extractProgress) error {
	zipFile := bundle.entries[entry.Path]
	if zipFile == nil {
		return fmt.Errorf("%w: 压缩包缺少 %s", ErrBundleIncomplete, entry.Path)
	}

	if err := os.MkdirAll(filepath.Dir(targetPath), extractDirMode); err != nil {
		return fmt.Errorf("创建目录 %s 失败: %w", filepath.Dir(targetPath), err)
	}

	reader, err := zipFile.Open()
	if errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrAlgorithm) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: %s 的压缩数据已损坏: %w", ErrChecksumMismatch, entry.Path, err)
	}

	if err != nil {
		return fmt.Errorf("打开压缩包内文件 %s 失败: %w", entry.Path, err)
	}
	defer func() { _ = reader.Close() }()

	tempFile, err := os.CreateTemp(filepath.Dir(targetPath), ".desklink-extract-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}

	tempPath := tempFile.Name()
	isRenamed := false

	defer func() {
		if !isRenamed {
			_ = os.Remove(tempPath)
		}
	}()

	copyErr := copyVerified(ctx, tempFile, reader, entry, progress)
	closeErr := tempFile.Close()

	if copyErr != nil {
		return copyErr
	}

	if closeErr != nil {
		return fmt.Errorf("写入 %s 失败: %w", entry.Path, closeErr)
	}

	if err = os.Chmod(tempPath, extractFileMode); err != nil {
		return fmt.Errorf("设置 %s 权限失败: %w", entry.Path, err)
	}

	if err = os.Rename(tempPath, targetPath); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", targetPath, err)
	}

	isRenamed = true

	return nil
}

// copyVerified 分块复制内容，边复制边计算 SHA-256，并在每块之前检查 ctx 是否取消。
func copyVerified(ctx context.Context, destination io.Writer, source io.Reader, entry FileEntry, progress *extractProgress) error {
	hasher := sha256.New()
	limited := io.LimitReader(source, entry.Size+1)
	buffer := make([]byte, extractBufferBytes)

	var copied int64

	for {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("解压已取消: %w", err)
		}

		count, readErr := limited.Read(buffer)

		if count > 0 {
			chunk := buffer[:count]
			hasher.Write(chunk)

			if _, err := destination.Write(chunk); err != nil {
				return fmt.Errorf("写入 %s 失败: %w", entry.Path, err)
			}

			copied += int64(count)
			progress.written += int64(count)

			if progress.onProgress != nil {
				progress.onProgress(progress.written, progress.total)
			}
		}

		if errors.Is(readErr, io.EOF) {
			break
		}

		// 压缩数据读取失败只可能来自压缩包损坏，统一按校验不符处理
		if readErr != nil {
			return fmt.Errorf("%w: %s 的压缩数据已损坏: %w", ErrChecksumMismatch, entry.Path, readErr)
		}
	}

	if copied != entry.Size {
		return fmt.Errorf("%w: %s 大小应为 %d，实际 %d", ErrChecksumMismatch, entry.Path, entry.Size, copied)
	}

	if hex.EncodeToString(hasher.Sum(nil)) != entry.SHA256 {
		return fmt.Errorf("%w: %s", ErrChecksumMismatch, entry.Path)
	}

	return nil
}
