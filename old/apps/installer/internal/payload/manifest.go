// 离线组件包清单的数据结构、解析与完整性校验
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package payload

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// 组件包内的固定文件名。
const (
	ManifestFileName = "manifest.json"
	PayloadFileName  = "payload.zip"
)

// 组件 ID。
const (
	ComponentDeskLink  = "desklink"
	ComponentCore      = "desk-link"
	ComponentSunshine  = "sunshine"
	ComponentMoonlight = "moonlight"
)

// 组件包内必需文件的相对路径，斜杠分隔。
// sunshinesvc.exe 必须在 sunshine/tools/ 下，它以去掉两级后的目录为工作目录启动 sunshine.exe。
const (
	PathDesktopExe      = "desklink.exe"
	PathCoreExe         = "desk-link.exe"
	PathIcon            = "desklink.ico"
	PathSunshineService = "sunshine/tools/sunshinesvc.exe"
	PathSunshineExe     = "sunshine/sunshine.exe"
	PathMoonlightExe    = "moonlight/Moonlight.exe"
	PathProductLicense  = "licenses/LICENSE"
)

// 清单校验使用的常量。
const (
	sha256HexLength      = 64
	pathSeparator        = "/"
	missingItemSeparator = "、"
)

// ErrBundleMissing 表示缺少 manifest.json 或 payload.zip。
var ErrBundleMissing = errors.New("离线组件包不存在")

// ErrManifestInvalid 表示清单不是合法 JSON、路径不安全、路径重复或字段不合法。
var ErrManifestInvalid = errors.New("组件包清单无效")

// ErrBundleIncomplete 表示缺少必需的组件或文件。
var ErrBundleIncomplete = errors.New("离线组件包不完整")

// sha256Pattern 匹配小写十六进制的 SHA-256 摘要。
var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{` + fmt.Sprint(sha256HexLength) + `}$`)

// Manifest 描述离线组件包的版本、组件与文件清单。
type Manifest struct {
	ProductVersion string      `json:"productVersion"`
	Components     []Component `json:"components"`
	Files          []FileEntry `json:"files"`
}

// Component 描述一个打包组件及其许可证。
type Component struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	License     string `json:"license"`
	LicenseFile string `json:"licenseFile"`
}

// FileEntry 描述 payload.zip 内的一个文件。
type FileEntry struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Component string `json:"component"`
}

// RequiredComponentIDs 返回组件包必须包含的组件 ID。
func RequiredComponentIDs() []string {
	return []string{ComponentDeskLink, ComponentCore, ComponentSunshine, ComponentMoonlight}
}

// RequiredFilePaths 返回组件包必须包含的文件相对路径。
func RequiredFilePaths() []string {
	return []string{
		PathDesktopExe,
		PathCoreExe,
		PathIcon,
		PathSunshineService,
		PathSunshineExe,
		PathMoonlightExe,
		PathProductLicense,
	}
}

// parseManifest 解析并校验清单 JSON，不检查必需项。
func parseManifest(content []byte) (Manifest, error) {
	var manifest Manifest

	if err := json.Unmarshal(content, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("%w: JSON 解析失败: %w", ErrManifestInvalid, err)
	}

	if strings.TrimSpace(manifest.ProductVersion) == "" {
		return Manifest{}, fmt.Errorf("%w: 缺少 productVersion", ErrManifestInvalid)
	}

	componentIDs := map[string]bool{}

	for _, component := range manifest.Components {
		if component.ID == "" {
			return Manifest{}, fmt.Errorf("%w: 组件缺少 id", ErrManifestInvalid)
		}

		if componentIDs[component.ID] {
			return Manifest{}, fmt.Errorf("%w: 组件 id 重复 %s", ErrManifestInvalid, component.ID)
		}

		componentIDs[component.ID] = true
	}

	seenPaths := map[string]bool{}

	for _, entry := range manifest.Files {
		if err := validateRelativePath(entry.Path); err != nil {
			return Manifest{}, fmt.Errorf("%w: %w", ErrManifestInvalid, err)
		}

		pathKey := strings.ToLower(entry.Path)
		if seenPaths[pathKey] {
			return Manifest{}, fmt.Errorf("%w: 路径重复 %s", ErrManifestInvalid, entry.Path)
		}

		seenPaths[pathKey] = true

		if entry.Size < 0 {
			return Manifest{}, fmt.Errorf("%w: 文件大小为负数 %s", ErrManifestInvalid, entry.Path)
		}

		if !sha256Pattern.MatchString(entry.SHA256) {
			return Manifest{}, fmt.Errorf("%w: SHA-256 摘要格式错误 %s", ErrManifestInvalid, entry.Path)
		}

		if entry.Component != "" && !componentIDs[entry.Component] {
			return Manifest{}, fmt.Errorf("%w: 文件 %s 引用了不存在的组件 %s", ErrManifestInvalid, entry.Path, entry.Component)
		}
	}

	return manifest, nil
}

// validateRelativePath 校验清单与压缩包里的路径：斜杠分隔的相对路径，不含 .. 与盘符。
func validateRelativePath(path string) error {
	if path == "" {
		return errors.New("路径为空")
	}

	if strings.Contains(path, `\`) {
		return fmt.Errorf("路径不能含反斜杠 %s", path)
	}

	if strings.HasPrefix(path, pathSeparator) || strings.Contains(path, ":") {
		return fmt.Errorf("路径不能是绝对路径 %s", path)
	}

	for _, segment := range strings.Split(path, pathSeparator) {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("路径含非法段 %s", path)
		}
	}

	return nil
}

// listMissingItems 返回清单里缺少的必需组件、必需文件与组件许可文件。
func listMissingItems(manifest Manifest) []string {
	var missing []string

	componentIDs := map[string]bool{}
	for _, component := range manifest.Components {
		componentIDs[component.ID] = true
	}

	for _, componentID := range RequiredComponentIDs() {
		if !componentIDs[componentID] {
			missing = append(missing, "组件 "+componentID)
		}
	}

	filePaths := map[string]bool{}
	for _, entry := range manifest.Files {
		filePaths[entry.Path] = true
	}

	for _, requiredPath := range RequiredFilePaths() {
		if !filePaths[requiredPath] {
			missing = append(missing, "文件 "+requiredPath)
		}
	}

	for _, component := range manifest.Components {
		if component.LicenseFile != "" && !filePaths[component.LicenseFile] {
			missing = append(missing, "许可文件 "+component.LicenseFile)
		}
	}

	return missing
}

// newIncompleteError 组装列出全部缺项的 ErrBundleIncomplete。
func newIncompleteError(missing []string) error {
	return fmt.Errorf("%w: 缺少 %s", ErrBundleIncomplete, strings.Join(missing, missingItemSeparator))
}
