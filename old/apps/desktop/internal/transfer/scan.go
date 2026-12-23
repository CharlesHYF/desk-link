// 扫描待发送的文件与文件夹并生成带相对路径的文件清单
// 创建日期：2026-12-08
// 修改日期：2026-12-08

// Package transfer 在桌面端扫描待发送文件，经本机服务逐个上传到被控端并计算传输进度。
package transfer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/CharlesHYF/desk-link/packages/core/transferlimit"
)

// ErrTooManyFiles 表示单次发送的文件数超过上限，消息直接显示给用户。
var ErrTooManyFiles = errors.New("单次最多发送 1000 个文件，请分批发送")

// ErrNoFiles 表示选择的路径下没有可发送的普通文件。
var ErrNoFiles = errors.New("没有可发送的文件")

// FileEntry 是一个待发送的文件。
type FileEntry struct {
	// AbsolutePath 是本机上的文件路径。
	AbsolutePath string
	// Name 是文件名。
	Name string
	// RelativePath 是接收目录下的相对路径，分隔符统一为 /。
	RelativePath string
	SizeBytes    int64
}

// Scan 展开路径列表得到文件清单，文件夹递归保留 顶层名/子路径，跳过符号链接与非普通文件。
// 文件数超过上限返回 ErrTooManyFiles，没有文件返回 ErrNoFiles。
func Scan(paths []string) ([]FileEntry, error) {
	entries := []FileEntry{}
	usedTopNames := make(map[string]bool)

	for _, path := range paths {
		info, err := os.Lstat(path)

		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败: %w", path, err)
		}

		if info.Mode()&fs.ModeSymlink != 0 {
			continue
		}

		if info.Mode().IsRegular() {
			usedTopNames[strings.ToLower(info.Name())] = true

			entries = append(entries, FileEntry{
				AbsolutePath: path,
				Name:         info.Name(),
				RelativePath: info.Name(),
				SizeBytes:    info.Size(),
			})

			if len(entries) > transferlimit.MaxFilesPerTransfer {
				return nil, ErrTooManyFiles
			}

			continue
		}

		if !info.IsDir() {
			continue
		}

		topName := pickTopFolderName(usedTopNames, filepath.Base(path))
		folderEntries, err := scanFolder(path, topName, len(entries))

		if err != nil {
			return nil, err
		}

		entries = append(entries, folderEntries...)
	}

	if len(entries) == 0 {
		return nil, ErrNoFiles
	}

	return entries, nil
}

// pickTopFolderName 返回本批次内不重名的顶层文件夹名并登记，重名时依次加 " (1)"、" (2)"，比较忽略大小写。
// 忽略大小写是因为 macOS 与 Windows 默认文件系统会把 Docs 与 docs 合并成同一个目录。
func pickTopFolderName(usedTopNames map[string]bool, baseName string) string {
	candidate := baseName

	for suffixCount := 1; usedTopNames[strings.ToLower(candidate)]; suffixCount++ {
		candidate = fmt.Sprintf("%s (%d)", baseName, suffixCount)
	}

	usedTopNames[strings.ToLower(candidate)] = true

	return candidate
}

// scanFolder 递归遍历文件夹，folderName 是它在相对路径中的顶层名，existingCount 是此前已收集的文件数，用于提前判断数量超限。
func scanFolder(root string, folderName string, existingCount int) ([]FileEntry, error) {
	entries := []FileEntry{}

	walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !entry.Type().IsRegular() {
			return nil
		}

		info, infoErr := entry.Info()

		if infoErr != nil {
			return infoErr
		}

		relative, relErr := filepath.Rel(root, path)

		if relErr != nil {
			return relErr
		}

		entries = append(entries, FileEntry{
			AbsolutePath: path,
			Name:         entry.Name(),
			RelativePath: folderName + "/" + filepath.ToSlash(relative),
			SizeBytes:    info.Size(),
		})

		if existingCount+len(entries) > transferlimit.MaxFilesPerTransfer {
			return ErrTooManyFiles
		}

		return nil
	})

	if walkErr != nil {
		if errors.Is(walkErr, ErrTooManyFiles) {
			return nil, ErrTooManyFiles
		}

		return nil, fmt.Errorf("遍历文件夹 %s 失败: %w", root, walkErr)
	}

	return entries, nil
}
