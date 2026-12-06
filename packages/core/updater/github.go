// 通过 GitHub Releases 接口获取 DeskLink 的最新正式版
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultRepository 是发布 DeskLink 的 GitHub 仓库。
	DefaultRepository = "CharlesHYF/desk-link"

	// DefaultReleasesPageURL 是 Releases 页面，更新失败时提示用户手动下载。
	DefaultReleasesPageURL = "https://github.com/" + DefaultRepository + "/releases"

	// DefaultAPIBaseURL 是 GitHub API 的根地址。
	DefaultAPIBaseURL = "https://api.github.com"

	// maxReleaseResponseBytes 是 Release 接口响应的大小上限，防止异常响应占满内存。
	maxReleaseResponseBytes = 4 << 20

	// releaseRequestTimeout 是请求最新 Release 的超时时间。
	releaseRequestTimeout = 30 * time.Second

	// requestUserAgent 是请求 GitHub 时使用的通用客户端名，不携带版本与设备信息。
	requestUserAgent = "DeskLink-Updater"
)

// ErrNoRelease 表示仓库还没有可用的正式版 Release。
var ErrNoRelease = errors.New("没有可用的正式版 Release")

// ReleaseSource 获取最新正式版 Release。
type ReleaseSource interface {
	GetLatestRelease(ctx context.Context) (Release, error)
}

// GitHubSource 从 GitHub Releases 接口读取最新正式版，APIBaseURL 与 Client 可在测试中替换。
type GitHubSource struct {
	Client     *http.Client
	APIBaseURL string
	Repository string
}

// NewGitHubSource 创建指向 DeskLink 仓库的 Release 来源。
func NewGitHubSource() *GitHubSource {
	return &GitHubSource{
		Client:     &http.Client{Timeout: releaseRequestTimeout},
		APIBaseURL: DefaultAPIBaseURL,
		Repository: DefaultRepository,
	}
}

// releaseAssetPayload 是 GitHub 接口返回的资产字段。
type releaseAssetPayload struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	DownloadURL string `json:"browser_download_url"`
}

// releasePayload 是 GitHub 接口返回的 Release 字段。
type releasePayload struct {
	TagName      string                `json:"tag_name"`
	Body         string                `json:"body"`
	HTMLURL      string                `json:"html_url"`
	IsDraft      bool                  `json:"draft"`
	IsPrerelease bool                  `json:"prerelease"`
	Assets       []releaseAssetPayload `json:"assets"`
}

// GetLatestRelease 获取最新正式版，404、草稿、预发布与带预发布后缀的版本号都返回 ErrNoRelease。
func (source *GitHubSource) GetLatestRelease(ctx context.Context) (Release, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(source.APIBaseURL, "/"), source.Repository)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Release{}, fmt.Errorf("创建 Release 请求失败: %w", err)
	}

	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	request.Header.Set("User-Agent", requestUserAgent)

	response, err := source.Client.Do(request)
	if err != nil {
		return Release{}, fmt.Errorf("请求 GitHub Releases 失败: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Release{}, ErrNoRelease
	case http.StatusForbidden, http.StatusTooManyRequests:
		return Release{}, fmt.Errorf("GitHub 拒绝了请求（状态码 %d），可能是请求过于频繁，请稍后重试", response.StatusCode)
	default:
		return Release{}, fmt.Errorf("GitHub Releases 返回状态码 %d", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxReleaseResponseBytes))
	if err != nil {
		return Release{}, fmt.Errorf("读取 Release 响应失败: %w", err)
	}

	return parseReleasePayload(body)
}

// parseReleasePayload 解析 Release 响应并过滤草稿、预发布与非正式版本号。
func parseReleasePayload(body []byte) (Release, error) {
	var payload releasePayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return Release{}, fmt.Errorf("解析 Release 响应失败: %w", err)
	}

	if payload.IsDraft || payload.IsPrerelease {
		return Release{}, ErrNoRelease
	}

	version, err := ParseVersion(payload.TagName)
	if err != nil {
		return Release{}, fmt.Errorf("Release 标签 %q 不是有效版本号: %w", payload.TagName, err)
	}

	if !version.IsStable() {
		return Release{}, ErrNoRelease
	}

	release := Release{
		Version: version,
		Tag:     payload.TagName,
		Notes:   payload.Body,
		PageURL: payload.HTMLURL,
	}

	for _, asset := range payload.Assets {
		release.Assets = append(release.Assets, Asset{Name: asset.Name, URL: asset.DownloadURL, Size: asset.Size})
	}

	return release, nil
}
