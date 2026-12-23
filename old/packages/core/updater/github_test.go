// 校验 GitHub Releases 来源的请求格式与正式版过滤
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testReleaseJSON = `{
  "tag_name": "v1.4.0",
  "body": "修复若干问题",
  "html_url": "https://github.com/CharlesHYF/desk-link/releases/tag/v1.4.0",
  "draft": false,
  "prerelease": false,
  "assets": [
    {"name": "DeskLink-Setup-1.4.0-windows-x64.exe", "size": 123, "browser_download_url": "https://example.test/a.exe"},
    {"name": "SHA256SUMS", "size": 99, "browser_download_url": "https://example.test/SHA256SUMS"}
  ]
}`

// releaseServer 记录收到的请求，并按 status 与 body 应答。
type releaseServer struct {
	mutex    sync.Mutex
	requests []*http.Request
	server   *httptest.Server
}

func newReleaseServer(t *testing.T, status int, body string) *releaseServer {
	recorder := &releaseServer{}
	recorder.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		recorder.mutex.Lock()
		recorder.requests = append(recorder.requests, request)
		recorder.mutex.Unlock()

		writer.WriteHeader(status)
		_, _ = writer.Write([]byte(body))
	}))
	t.Cleanup(recorder.server.Close)

	return recorder
}

func (recorder *releaseServer) newSource() *GitHubSource {
	return &GitHubSource{Client: recorder.server.Client(), APIBaseURL: recorder.server.URL + "/", Repository: DefaultRepository}
}

func TestGitHubSourceReadsLatestStableRelease(t *testing.T) {
	recorder := newReleaseServer(t, http.StatusOK, testReleaseJSON)

	release, err := recorder.newSource().GetLatestRelease(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "1.4.0", release.Version.String())
	assert.Equal(t, "v1.4.0", release.Tag)
	assert.Equal(t, "修复若干问题", release.Notes)
	assert.Equal(t, "https://github.com/CharlesHYF/desk-link/releases/tag/v1.4.0", release.PageURL)
	require.Len(t, release.Assets, 2)
	assert.Equal(t, Asset{Name: "SHA256SUMS", URL: "https://example.test/SHA256SUMS", Size: 99}, release.Assets[1])
}

func TestGitHubSourceOnlyQueriesDeskLinkLatestRelease(t *testing.T) {
	recorder := newReleaseServer(t, http.StatusOK, testReleaseJSON)

	_, err := recorder.newSource().GetLatestRelease(context.Background())
	require.NoError(t, err)

	require.Len(t, recorder.requests, 1)
	request := recorder.requests[0]
	assert.Equal(t, "/repos/CharlesHYF/desk-link/releases/latest", request.URL.Path)
	assert.Equal(t, "application/vnd.github+json", request.Header.Get("Accept"))
	assert.Equal(t, "DeskLink-Updater", request.Header.Get("User-Agent"))
	assert.Empty(t, request.Header.Get("Authorization"))
}

func TestGitHubSourceIgnoresNonStableReleases(t *testing.T) {
	bodies := map[string]string{
		"草稿":     `{"tag_name":"v2.0.0","draft":true,"prerelease":false}`,
		"预发布":    `{"tag_name":"v2.0.0","draft":false,"prerelease":true}`,
		"预发布版本号": `{"tag_name":"v2.0.0-rc.1","draft":false,"prerelease":false}`,
	}

	for name, body := range bodies {
		recorder := newReleaseServer(t, http.StatusOK, body)
		_, err := recorder.newSource().GetLatestRelease(context.Background())
		assert.ErrorIs(t, err, ErrNoRelease, name)
	}
}

func TestGitHubSourceMapsHTTPFailures(t *testing.T) {
	notFound := newReleaseServer(t, http.StatusNotFound, "")
	_, err := notFound.newSource().GetLatestRelease(context.Background())
	assert.ErrorIs(t, err, ErrNoRelease)

	limited := newReleaseServer(t, http.StatusForbidden, "")
	_, err = limited.newSource().GetLatestRelease(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "请求过于频繁")

	broken := newReleaseServer(t, http.StatusInternalServerError, "")
	_, err = broken.newSource().GetLatestRelease(context.Background())
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrNoRelease)
}

func TestGitHubSourceRejectsMalformedBodyAndTag(t *testing.T) {
	malformed := newReleaseServer(t, http.StatusOK, "{")
	_, err := malformed.newSource().GetLatestRelease(context.Background())
	require.Error(t, err)

	badTag := newReleaseServer(t, http.StatusOK, `{"tag_name":"nightly"}`)
	_, err = badTag.newSource().GetLatestRelease(context.Background())
	assert.ErrorIs(t, err, ErrVersionInvalid)
}

func TestNewGitHubSourceUsesDeskLinkRepository(t *testing.T) {
	source := NewGitHubSource()
	assert.Equal(t, "CharlesHYF/desk-link", source.Repository)
	assert.Equal(t, "https://api.github.com", source.APIBaseURL)
}
