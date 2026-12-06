// 下载更新安装包与校验文件，核对大小与 SHA-256，不一致时删除文件
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

const (
	// maxChecksumFileBytes 是校验文件的大小上限。
	maxChecksumFileBytes = 1 << 20

	// partialFileSuffix 是下载未完成时的临时文件后缀，校验通过后才改名。
	partialFileSuffix = ".part"
)

// ErrInsecureURL 表示下载地址不是 https。
var ErrInsecureURL = errors.New("下载地址必须是 https")

// ProgressFunc 报告下载进度，totalBytes 为 0 表示总大小未知。
type ProgressFunc func(downloadedBytes int64, totalBytes int64)

// PackageDownloader 下载并校验一个更新包，返回校验通过的本地文件路径。
type PackageDownloader interface {
	Download(ctx context.Context, selected Package, report ProgressFunc) (string, error)
}

// Downloader 把安装包下载到 Dir 下以版本号命名的子目录，IsInsecureAllowed 仅测试使用。
type Downloader struct {
	Client            *http.Client
	Dir               string
	IsInsecureAllowed bool
}

// NewDownloader 创建下载器，client 为 nil 时使用 http.DefaultClient。
func NewDownloader(client *http.Client, dir string) *Downloader {
	if client == nil {
		client = http.DefaultClient
	}

	return &Downloader{Client: client, Dir: dir}
}

// Download 先读取校验文件取得摘要，再下载安装包并核对，成功返回安装包路径。
// 大小或摘要不一致时删除文件并返回 ErrChecksumMismatch。
func (downloader *Downloader) Download(ctx context.Context, selected Package, report ProgressFunc) (string, error) {
	expectedDigest, err := downloader.getExpectedDigest(ctx, selected)
	if err != nil {
		return "", err
	}

	versionDir := filepath.Join(downloader.Dir, selected.Release.Version.String())
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		return "", fmt.Errorf("创建下载目录 %s 失败: %w", versionDir, err)
	}

	removeStaleVersionDirs(downloader.Dir, versionDir)

	finalPath := filepath.Join(versionDir, selected.Installer.Name)
	partialPath := finalPath + partialFileSuffix

	actualDigest, writtenBytes, err := downloader.saveAsset(ctx, selected.Installer, partialPath, report)
	if err != nil {
		_ = os.Remove(partialPath)

		return "", err
	}

	isSizeWrong := selected.Installer.Size > 0 && writtenBytes != selected.Installer.Size
	if isSizeWrong || actualDigest != expectedDigest {
		_ = os.Remove(partialPath)

		return "", ErrChecksumMismatch
	}

	_ = os.Remove(finalPath)

	if err := os.Rename(partialPath, finalPath); err != nil {
		_ = os.Remove(partialPath)

		return "", fmt.Errorf("保存安装包 %s 失败: %w", finalPath, err)
	}

	return finalPath, nil
}

// removeStaleVersionDirs 删除下载目录里其他版本的安装包目录，只处理目录名是版本号的子目录。
func removeStaleVersionDirs(baseDir string, keepDir string) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		entryPath := filepath.Join(baseDir, entry.Name())
		if !entry.IsDir() || entryPath == keepDir {
			continue
		}

		if _, parseErr := ParseVersion(entry.Name()); parseErr != nil {
			continue
		}

		_ = os.RemoveAll(entryPath)
	}
}

// getExpectedDigest 下载 SHA256SUMS 并取出安装包对应的摘要。
func (downloader *Downloader) getExpectedDigest(ctx context.Context, selected Package) (string, error) {
	response, err := downloader.openAsset(ctx, selected.Checksums)
	if err != nil {
		return "", err
	}
	defer func() { _ = response.Body.Close() }()

	checksums, err := ParseChecksums(io.LimitReader(response.Body, maxChecksumFileBytes))
	if err != nil {
		return "", err
	}

	digest, isFound := checksums[selected.Installer.Name]
	if !isFound {
		return "", fmt.Errorf("%w: %s 中没有 %s 的条目", ErrAssetMissing, ChecksumAssetName, selected.Installer.Name)
	}

	return digest, nil
}

// saveAsset 把资产写入目标文件，同时计算摘要，返回摘要与写入字节数。
func (downloader *Downloader) saveAsset(ctx context.Context, asset Asset, targetPath string, report ProgressFunc) (string, int64, error) {
	response, err := downloader.openAsset(ctx, asset)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = response.Body.Close() }()

	file, err := os.Create(targetPath)
	if err != nil {
		return "", 0, fmt.Errorf("创建文件 %s 失败: %w", targetPath, err)
	}

	totalBytes := asset.Size
	if totalBytes <= 0 && response.ContentLength > 0 {
		totalBytes = response.ContentLength
	}

	hasher := sha256.New()
	counter := &progressWriter{total: totalBytes, report: report}

	writtenBytes, copyErr := io.Copy(io.MultiWriter(file, hasher, counter), response.Body)
	closeErr := file.Close()

	if copyErr != nil {
		return "", 0, fmt.Errorf("下载 %s 失败: %w", asset.Name, copyErr)
	}

	if closeErr != nil {
		return "", 0, fmt.Errorf("写入文件 %s 失败: %w", targetPath, closeErr)
	}

	return hex.EncodeToString(hasher.Sum(nil)), writtenBytes, nil
}

// openAsset 校验地址为 https 后发起 GET 请求，状态码不是 200 时返回错误。
func (downloader *Downloader) openAsset(ctx context.Context, asset Asset) (*http.Response, error) {
	parsed, err := url.Parse(asset.URL)
	if err != nil {
		return nil, fmt.Errorf("下载地址 %q 无效: %w", asset.URL, err)
	}

	if parsed.Scheme != "https" && !downloader.IsInsecureAllowed {
		return nil, fmt.Errorf("%w: %s", ErrInsecureURL, asset.URL)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("创建下载请求失败: %w", err)
	}

	request.Header.Set("User-Agent", requestUserAgent)

	response, err := downloader.Client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("下载 %s 失败: %w", asset.Name, err)
	}

	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()

		return nil, fmt.Errorf("下载 %s 返回状态码 %d", asset.Name, response.StatusCode)
	}

	return response, nil
}

// progressWriter 统计已写入字节数并回调进度。
type progressWriter struct {
	total      int64
	downloaded int64
	report     ProgressFunc
}

// Write 累加字节数并报告进度。
func (writer *progressWriter) Write(chunk []byte) (int, error) {
	writer.downloaded += int64(len(chunk))

	if writer.report != nil {
		writer.report(writer.downloaded, writer.total)
	}

	return len(chunk), nil
}
