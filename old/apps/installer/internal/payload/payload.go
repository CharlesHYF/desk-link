// 离线组件包的打开、清单校验与许可文本读取
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package payload

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
)

// maxLicenseBytes 限制单个许可文件的读取大小，防止异常压缩包占满内存。
const maxLicenseBytes = 4 << 20

// ErrPayloadInvalid 表示 payload.zip 无法按 zip 格式读取。
var ErrPayloadInvalid = errors.New("payload.zip 无法读取")

// ErrUnsafePath 表示压缩包条目路径会逃出目标目录。
var ErrUnsafePath = errors.New("压缩包条目路径不安全")

// ErrChecksumMismatch 表示文件内容与清单里的 SHA-256 或大小不一致。
var ErrChecksumMismatch = errors.New("文件校验失败")

// ErrComponentNotFound 表示清单里没有指定的组件。
var ErrComponentNotFound = errors.New("组件不存在")

// ErrLicenseMissing 表示组件没有登记许可文件。
var ErrLicenseMissing = errors.New("组件没有许可文件")

// Bundle 是一个已打开并通过完整性检查的离线组件包。
type Bundle struct {
	manifest Manifest
	files    map[string]FileEntry
	entries  map[string]*zip.File
	closer   io.Closer
}

// Open 打开 fsys 根目录下的 manifest.json 与 payload.zip，并校验清单与必需文件。
// 缺少任一文件返回 ErrBundleMissing，清单不合法返回 ErrManifestInvalid，缺必需项返回 ErrBundleIncomplete。
func Open(fsys fs.FS) (*Bundle, error) {
	manifestContent, err := fs.ReadFile(fsys, ManifestFileName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: 缺少 %s", ErrBundleMissing, ManifestFileName)
	}

	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败: %w", ManifestFileName, err)
	}

	if _, err = fs.Stat(fsys, PayloadFileName); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: 缺少 %s", ErrBundleMissing, PayloadFileName)
	}

	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败: %w", PayloadFileName, err)
	}

	manifest, err := parseManifest(manifestContent)
	if err != nil {
		return nil, err
	}

	missing := listMissingItems(manifest)
	if len(missing) > 0 {
		return nil, newIncompleteError(missing)
	}

	return openArchive(fsys, manifest)
}

// Manifest 返回清单的副本。
func (bundle *Bundle) Manifest() Manifest {
	copied := Manifest{ProductVersion: bundle.manifest.ProductVersion}

	copied.Components = append(copied.Components, bundle.manifest.Components...)
	copied.Files = append(copied.Files, bundle.manifest.Files...)

	return copied
}

// RequiredBytes 返回全部文件解压后的大小合计，用于安装前检查磁盘空间。
func (bundle *Bundle) RequiredBytes() int64 {
	var total int64

	for _, entry := range bundle.manifest.Files {
		total += entry.Size
	}

	return total
}

// ProductLicenseText 返回产品许可证 licenses/LICENSE 的全文。
func (bundle *Bundle) ProductLicenseText() (string, error) {
	return bundle.readText(PathProductLicense)
}

// LicenseText 返回指定组件的许可文本，组件不存在返回 ErrComponentNotFound。
func (bundle *Bundle) LicenseText(componentID string) (string, error) {
	for _, component := range bundle.manifest.Components {
		if component.ID != componentID {
			continue
		}

		if component.LicenseFile == "" {
			return "", fmt.Errorf("%w: %s", ErrLicenseMissing, componentID)
		}

		return bundle.readText(component.LicenseFile)
	}

	return "", fmt.Errorf("%w: %s", ErrComponentNotFound, componentID)
}

// Close 释放底层的 payload.zip 文件句柄。
func (bundle *Bundle) Close() error {
	return bundle.closer.Close()
}

// openArchive 打开 payload.zip，登记全部条目并核对清单里的文件都在压缩包内。
func openArchive(fsys fs.FS, manifest Manifest) (*Bundle, error) {
	file, err := fsys.Open(PayloadFileName)
	if err != nil {
		return nil, fmt.Errorf("打开 %s 失败: %w", PayloadFileName, err)
	}

	reader, err := newZipReader(file)
	if err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("%w: %w", ErrPayloadInvalid, err)
	}

	entries := map[string]*zip.File{}

	for _, zipFile := range reader.File {
		name := strings.TrimSuffix(zipFile.Name, "/")
		if pathErr := validateRelativePath(name); pathErr != nil {
			_ = file.Close()

			return nil, fmt.Errorf("%w: %w", ErrUnsafePath, pathErr)
		}

		if strings.HasSuffix(zipFile.Name, "/") {
			continue
		}

		entries[name] = zipFile
	}

	files := map[string]FileEntry{}
	var missing []string

	for _, entry := range manifest.Files {
		files[entry.Path] = entry

		if entries[entry.Path] == nil {
			missing = append(missing, "压缩包内文件 "+entry.Path)
		}
	}

	if len(missing) > 0 {
		_ = file.Close()

		return nil, newIncompleteError(missing)
	}

	return &Bundle{manifest: manifest, files: files, entries: entries, closer: file}, nil
}

// newZipReader 优先按随机读取方式打开文件，文件不支持时读入内存。
func newZipReader(file fs.File) (*zip.Reader, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("读取文件信息失败: %w", err)
	}

	if readerAt, isReaderAt := file.(io.ReaderAt); isReaderAt {
		return zip.NewReader(readerAt, info.Size())
	}

	content, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("读取文件失败: %w", err)
	}

	return zip.NewReader(bytes.NewReader(content), int64(len(content)))
}

// readText 读取压缩包内的文本文件并核对大小与 SHA-256。
func (bundle *Bundle) readText(path string) (string, error) {
	entry, isListed := bundle.files[path]
	if !isListed {
		return "", fmt.Errorf("%w: 清单里没有 %s", ErrBundleIncomplete, path)
	}

	if entry.Size > maxLicenseBytes {
		return "", fmt.Errorf("%w: 文本文件过大 %s", ErrPayloadInvalid, path)
	}

	reader, err := bundle.entries[path].Open()
	if err != nil {
		return "", fmt.Errorf("打开压缩包内文件 %s 失败: %w", path, err)
	}
	defer func() { _ = reader.Close() }()

	content, err := io.ReadAll(io.LimitReader(reader, entry.Size+1))
	if err != nil {
		return "", fmt.Errorf("%w: 读取 %s 失败: %w", ErrChecksumMismatch, path, err)
	}

	sum := sha256.Sum256(content)
	if int64(len(content)) != entry.Size || hex.EncodeToString(sum[:]) != entry.SHA256 {
		return "", fmt.Errorf("%w: %s", ErrChecksumMismatch, path)
	}

	return string(content), nil
}
