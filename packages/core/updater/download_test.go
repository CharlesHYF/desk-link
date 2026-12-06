// 校验下载、进度、校验失败删除文件与 https 限制
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testInstallerName = "DeskLink-Setup-1.4.0-windows-x64.exe"

// downloadFixture 提供安装包与校验文件两个下载地址。
type downloadFixture struct {
	server       *httptest.Server
	installer    []byte
	checksumBody string
	installerHit int
}

func newDownloadFixture(t *testing.T, installer []byte, checksumBody string) *downloadFixture {
	fixture := &downloadFixture{installer: installer, checksumBody: checksumBody}
	fixture.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/installer":
			fixture.installerHit++
			_, _ = writer.Write(fixture.installer)
		case "/sums":
			_, _ = writer.Write([]byte(fixture.checksumBody))
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(fixture.server.Close)

	return fixture
}

func (fixture *downloadFixture) newPackage(declaredSize int64) Package {
	release := buildTestRelease("1.4.0")

	return Package{
		Release:   release,
		Installer: Asset{Name: testInstallerName, URL: fixture.server.URL + "/installer", Size: declaredSize},
		Checksums: Asset{Name: ChecksumAssetName, URL: fixture.server.URL + "/sums", Size: 1},
	}
}

func (fixture *downloadFixture) newDownloader(dir string) *Downloader {
	downloader := NewDownloader(fixture.server.Client(), dir)
	downloader.IsInsecureAllowed = true

	return downloader
}

func buildChecksumBody(content []byte, name string) string {
	digest := sha256.Sum256(content)

	return hex.EncodeToString(digest[:]) + "  " + name + "\n"
}

func TestDownloadSavesVerifiedInstallerAndReportsProgress(t *testing.T) {
	content := []byte(strings.Repeat("desklink", 1000))
	fixture := newDownloadFixture(t, content, buildChecksumBody(content, testInstallerName))
	dir := t.TempDir()

	var lastDownloaded, lastTotal int64

	path, err := fixture.newDownloader(dir).Download(context.Background(), fixture.newPackage(int64(len(content))), func(downloaded int64, total int64) {
		lastDownloaded = downloaded
		lastTotal = total
	})
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(dir, "1.4.0", testInstallerName), path)
	saved, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, content, saved)
	assert.Equal(t, int64(len(content)), lastDownloaded)
	assert.Equal(t, int64(len(content)), lastTotal)

	entries, err := os.ReadDir(filepath.Dir(path))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "临时文件必须已改名")
}

func TestDownloadDeletesFileWhenDigestMismatches(t *testing.T) {
	content := []byte("被篡改的安装包")
	fixture := newDownloadFixture(t, content, buildChecksumBody([]byte("原始安装包"), testInstallerName))
	dir := t.TempDir()

	path, err := fixture.newDownloader(dir).Download(context.Background(), fixture.newPackage(int64(len(content))), nil)

	require.ErrorIs(t, err, ErrChecksumMismatch)
	assert.Equal(t, "下载的更新文件校验失败，已删除，请稍后重试", err.Error())
	assert.Empty(t, path)
	assertNoFiles(t, dir)
}

func TestDownloadDeletesFileWhenSizeDiffersFromRelease(t *testing.T) {
	content := []byte("安装包内容")
	fixture := newDownloadFixture(t, content, buildChecksumBody(content, testInstallerName))
	dir := t.TempDir()

	_, err := fixture.newDownloader(dir).Download(context.Background(), fixture.newPackage(int64(len(content))+5), nil)

	require.ErrorIs(t, err, ErrChecksumMismatch)
	assertNoFiles(t, dir)
}

func TestDownloadFailsWhenChecksumFileHasNoEntryForInstaller(t *testing.T) {
	content := []byte("安装包内容")
	fixture := newDownloadFixture(t, content, buildChecksumBody(content, "other.exe"))
	dir := t.TempDir()

	_, err := fixture.newDownloader(dir).Download(context.Background(), fixture.newPackage(0), nil)

	require.ErrorIs(t, err, ErrAssetMissing)
	assert.Zero(t, fixture.installerHit, "没有摘要时不应下载安装包")
	assertNoFiles(t, dir)
}

func TestDownloadRejectsNonHTTPSURLByDefault(t *testing.T) {
	content := []byte("x")
	fixture := newDownloadFixture(t, content, buildChecksumBody(content, testInstallerName))
	downloader := NewDownloader(fixture.server.Client(), t.TempDir())

	_, err := downloader.Download(context.Background(), fixture.newPackage(0), nil)

	assert.ErrorIs(t, err, ErrInsecureURL)
	assert.Zero(t, fixture.installerHit)
}

func TestDownloadReportsHTTPErrorsAndLeavesNoFiles(t *testing.T) {
	content := []byte("x")
	fixture := newDownloadFixture(t, content, buildChecksumBody(content, testInstallerName))
	dir := t.TempDir()
	selected := fixture.newPackage(0)
	selected.Installer.URL = fixture.server.URL + "/missing"

	_, err := fixture.newDownloader(dir).Download(context.Background(), selected, nil)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "404")
	assertNoFiles(t, dir)
}

func TestDownloadStopsWhenContextIsCanceled(t *testing.T) {
	content := []byte("x")
	fixture := newDownloadFixture(t, content, buildChecksumBody(content, testInstallerName))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := fixture.newDownloader(t.TempDir()).Download(ctx, fixture.newPackage(0), nil)

	assert.ErrorIs(t, err, context.Canceled)
}

// assertNoFiles 断言目录树下没有残留文件。
func assertNoFiles(t *testing.T, dir string) {
	t.Helper()

	var files []string

	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if !entry.IsDir() {
			files = append(files, path)
		}

		return nil
	})
	require.NoError(t, err)
	assert.Empty(t, files)
}

func TestDownloadRemovesOldVersionDirsButKeepsUnrelatedEntries(t *testing.T) {
	content := []byte("安装包内容")
	fixture := newDownloadFixture(t, content, buildChecksumBody(content, testInstallerName))
	dir := t.TempDir()

	oldDir := filepath.Join(dir, "1.0.0")
	unrelatedDir := filepath.Join(dir, "notes")
	require.NoError(t, os.MkdirAll(oldDir, 0o755))
	require.NoError(t, os.MkdirAll(unrelatedDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(oldDir, "old.exe"), []byte("old"), 0o644))

	_, err := fixture.newDownloader(dir).Download(context.Background(), fixture.newPackage(0), nil)
	require.NoError(t, err)

	assert.NoDirExists(t, oldDir)
	assert.DirExists(t, unrelatedDir)
	assert.DirExists(t, filepath.Join(dir, "1.4.0"))
}
