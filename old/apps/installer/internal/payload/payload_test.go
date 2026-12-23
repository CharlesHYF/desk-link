// 离线组件包打开、清单校验与许可文本读取的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package payload

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 测试用文件内容。
const (
	testProductLicense  = "GPL-3.0 全文"
	testSunshineLicense = "Sunshine GPL-3.0"
)

// newTestFiles 返回一套齐全的测试文件内容，键为斜杠相对路径。
func newTestFiles() map[string]string {
	return map[string]string{
		PathDesktopExe:                "desktop exe",
		PathCoreExe:                   "core exe",
		PathIcon:                      "icon",
		PathSunshineService:           "sunshine service",
		PathSunshineExe:               "sunshine exe",
		PathMoonlightExe:              "moonlight exe",
		PathProductLicense:            testProductLicense,
		"licenses/sunshine.txt":       testSunshineLicense,
		"sunshine/assets/config.json": "{}",
	}
}

// newTestComponents 返回四个必需组件，sunshine 带独立许可文件。
func newTestComponents() []Component {
	return []Component{
		{ID: ComponentDeskLink, Name: "DeskLink 桌面应用", Version: "1.0.0", License: "GPL-3.0", LicenseFile: PathProductLicense},
		{ID: ComponentCore, Name: "DeskLink 后台服务", Version: "1.0.0", License: "GPL-3.0", LicenseFile: PathProductLicense},
		{ID: ComponentSunshine, Name: "Sunshine", Version: "2025.1", License: "GPL-3.0", LicenseFile: "licenses/sunshine.txt"},
		{ID: ComponentMoonlight, Name: "Moonlight", Version: "6.0", License: "GPL-3.0"},
	}
}

// newTestManifest 按文件内容生成清单，哈希与大小取自 files。
func newTestManifest(files map[string]string) Manifest {
	manifest := Manifest{ProductVersion: "1.0.0", Components: newTestComponents()}

	for path, content := range files {
		sum := sha256.Sum256([]byte(content))
		manifest.Files = append(manifest.Files, FileEntry{
			Path:      path,
			Size:      int64(len(content)),
			SHA256:    hex.EncodeToString(sum[:]),
			Component: ComponentDeskLink,
		})
	}

	return manifest
}

// newTestZip 把 files 压缩成 deflate 格式的 zip。
func newTestZip(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)

	for path, content := range files {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: path, Method: zip.Deflate})
		require.NoError(t, err)

		_, err = entry.Write([]byte(content))
		require.NoError(t, err)
	}

	require.NoError(t, writer.Close())

	return buffer.Bytes()
}

// newTestFS 用清单与 zip 内容生成内存文件系统。
func newTestFS(t *testing.T, manifest Manifest, archive []byte) fstest.MapFS {
	t.Helper()

	manifestJSON, err := json.Marshal(manifest)
	require.NoError(t, err)

	return fstest.MapFS{
		ManifestFileName: {Data: manifestJSON},
		PayloadFileName:  {Data: archive},
	}
}

// newValidTestFS 返回清单与压缩包一致的齐全组件包。
func newValidTestFS(t *testing.T) fstest.MapFS {
	t.Helper()

	files := newTestFiles()

	return newTestFS(t, newTestManifest(files), newTestZip(t, files))
}

func TestOpenValidBundle(t *testing.T) {
	bundle, err := Open(newValidTestFS(t))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	manifest := bundle.Manifest()
	assert.Equal(t, "1.0.0", manifest.ProductVersion)
	assert.Len(t, manifest.Components, 4)
	assert.Len(t, manifest.Files, len(newTestFiles()))
}

func TestOpenReturnsMissingWithoutManifest(t *testing.T) {
	fsys := newValidTestFS(t)
	delete(fsys, ManifestFileName)

	_, err := Open(fsys)

	assert.ErrorIs(t, err, ErrBundleMissing)
}

func TestOpenReturnsMissingWithoutPayload(t *testing.T) {
	fsys := newValidTestFS(t)
	delete(fsys, PayloadFileName)

	_, err := Open(fsys)

	assert.ErrorIs(t, err, ErrBundleMissing)
}

func TestOpenReturnsMissingForEmptyDirectory(t *testing.T) {
	_, err := Open(fstest.MapFS{".gitkeep": {Data: nil}})

	assert.ErrorIs(t, err, ErrBundleMissing)
}

func TestOpenReturnsIncompleteListingMissingItems(t *testing.T) {
	files := newTestFiles()
	delete(files, PathSunshineExe)
	delete(files, PathMoonlightExe)

	manifest := newTestManifest(files)
	manifest.Components = manifest.Components[:2]

	_, err := Open(newTestFS(t, manifest, newTestZip(t, files)))

	require.ErrorIs(t, err, ErrBundleIncomplete)
	assert.Contains(t, err.Error(), "文件 sunshine/sunshine.exe")
	assert.Contains(t, err.Error(), "文件 moonlight/Moonlight.exe")
	assert.Contains(t, err.Error(), "组件 sunshine")
	assert.Contains(t, err.Error(), "组件 moonlight")
}

func TestOpenReturnsIncompleteWhenLicenseFileNotListed(t *testing.T) {
	files := newTestFiles()
	delete(files, "licenses/sunshine.txt")

	_, err := Open(newTestFS(t, newTestManifest(files), newTestZip(t, files)))

	require.ErrorIs(t, err, ErrBundleIncomplete)
	assert.Contains(t, err.Error(), "licenses/sunshine.txt")
}

func TestOpenReturnsIncompleteWhenArchiveLacksListedFile(t *testing.T) {
	files := newTestFiles()
	archiveFiles := newTestFiles()
	delete(archiveFiles, PathCoreExe)

	_, err := Open(newTestFS(t, newTestManifest(files), newTestZip(t, archiveFiles)))

	require.ErrorIs(t, err, ErrBundleIncomplete)
	assert.Contains(t, err.Error(), PathCoreExe)
}

func TestOpenRejectsInvalidManifest(t *testing.T) {
	files := newTestFiles()
	archive := newTestZip(t, files)

	tests := []struct {
		name   string
		modify func(manifest *Manifest)
	}{
		{name: "路径穿越", modify: func(manifest *Manifest) { manifest.Files[0].Path = "../evil.exe" }},
		{name: "中间含父目录", modify: func(manifest *Manifest) { manifest.Files[0].Path = "sunshine/../../evil.exe" }},
		{name: "绝对路径", modify: func(manifest *Manifest) { manifest.Files[0].Path = "/etc/passwd" }},
		{name: "盘符路径", modify: func(manifest *Manifest) { manifest.Files[0].Path = "C:/Windows/evil.exe" }},
		{name: "反斜杠路径", modify: func(manifest *Manifest) { manifest.Files[0].Path = `sunshine\evil.exe` }},
		{name: "空路径", modify: func(manifest *Manifest) { manifest.Files[0].Path = "" }},
		{name: "重复路径", modify: func(manifest *Manifest) { manifest.Files[1].Path = manifest.Files[0].Path }},
		{name: "大小写重复路径", modify: func(manifest *Manifest) {
			manifest.Files[1].Path = "DESKLINK.EXE"
			manifest.Files[0].Path = PathDesktopExe
		}},
		{name: "摘要格式错误", modify: func(manifest *Manifest) { manifest.Files[0].SHA256 = "abc" }},
		{name: "负数大小", modify: func(manifest *Manifest) { manifest.Files[0].Size = -1 }},
		{name: "缺少版本", modify: func(manifest *Manifest) { manifest.ProductVersion = "" }},
		{name: "引用未知组件", modify: func(manifest *Manifest) { manifest.Files[0].Component = "ghost" }},
		{name: "组件 ID 重复", modify: func(manifest *Manifest) { manifest.Components[1].ID = manifest.Components[0].ID }},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			manifest := newTestManifest(files)
			testCase.modify(&manifest)

			_, err := Open(newTestFS(t, manifest, archive))

			assert.ErrorIs(t, err, ErrManifestInvalid)
		})
	}
}

func TestOpenRejectsMalformedManifestJSON(t *testing.T) {
	fsys := newValidTestFS(t)
	fsys[ManifestFileName] = &fstest.MapFile{Data: []byte("{not json")}

	_, err := Open(fsys)

	assert.ErrorIs(t, err, ErrManifestInvalid)
}

func TestOpenRejectsBrokenArchive(t *testing.T) {
	fsys := newValidTestFS(t)
	fsys[PayloadFileName] = &fstest.MapFile{Data: []byte("not a zip")}

	_, err := Open(fsys)

	assert.ErrorIs(t, err, ErrPayloadInvalid)
}

func TestOpenRejectsUnsafeArchiveEntry(t *testing.T) {
	files := newTestFiles()
	archiveFiles := newTestFiles()
	archiveFiles["../evil.txt"] = "evil"

	_, err := Open(newTestFS(t, newTestManifest(files), newTestZip(t, archiveFiles)))

	assert.ErrorIs(t, err, ErrUnsafePath)
}

func TestRequiredBytesSumsFileSizes(t *testing.T) {
	files := newTestFiles()

	var want int64
	for _, content := range files {
		want += int64(len(content))
	}

	bundle, err := Open(newTestFS(t, newTestManifest(files), newTestZip(t, files)))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	assert.Equal(t, want, bundle.RequiredBytes())
}

func TestProductLicenseText(t *testing.T) {
	bundle, err := Open(newValidTestFS(t))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	text, err := bundle.ProductLicenseText()

	require.NoError(t, err)
	assert.Equal(t, testProductLicense, text)
}

func TestLicenseText(t *testing.T) {
	bundle, err := Open(newValidTestFS(t))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	sunshineText, err := bundle.LicenseText(ComponentSunshine)
	require.NoError(t, err)
	assert.Equal(t, testSunshineLicense, sunshineText)

	coreText, err := bundle.LicenseText(ComponentCore)
	require.NoError(t, err)
	assert.Equal(t, testProductLicense, coreText)
}

func TestLicenseTextReportsUnknownComponent(t *testing.T) {
	bundle, err := Open(newValidTestFS(t))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	_, err = bundle.LicenseText("ghost")

	assert.ErrorIs(t, err, ErrComponentNotFound)
}

func TestLicenseTextReportsMissingLicenseFile(t *testing.T) {
	bundle, err := Open(newValidTestFS(t))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	_, err = bundle.LicenseText(ComponentMoonlight)

	assert.ErrorIs(t, err, ErrLicenseMissing)
}

func TestLicenseTextDetectsTamperedContent(t *testing.T) {
	files := newTestFiles()
	archiveFiles := newTestFiles()
	archiveFiles[PathProductLicense] = "被篡改的许可证"

	bundle, err := Open(newTestFS(t, newTestManifest(files), newTestZip(t, archiveFiles)))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	_, err = bundle.ProductLicenseText()

	assert.ErrorIs(t, err, ErrChecksumMismatch)
}

func TestManifestReturnsCopy(t *testing.T) {
	bundle, err := Open(newValidTestFS(t))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	manifest := bundle.Manifest()
	manifest.Files[0].Path = "changed"
	manifest.Components[0].ID = "changed"

	assert.NotEqual(t, "changed", bundle.Manifest().Files[0].Path)
	assert.NotEqual(t, "changed", bundle.Manifest().Components[0].ID)
}

func TestEmbeddedWithoutBundleReturnsMissing(t *testing.T) {
	bundle, err := Embedded()
	if err == nil {
		_ = bundle.Close()
		t.Skip("本机 bundle 目录已有真实组件包")
	}

	assert.ErrorIs(t, err, ErrBundleMissing)
}

func TestRequiredFilePathsPlacesSunshineServiceUnderToolsDir(t *testing.T) {
	assert.Equal(t, "sunshine/tools/sunshinesvc.exe", PathSunshineService)
	assert.Contains(t, RequiredFilePaths(), "sunshine/tools/sunshinesvc.exe")
	assert.NotContains(t, RequiredFilePaths(), "sunshine/sunshinesvc.exe")
}

func TestOpenReturnsIncompleteWhenSunshineServiceOnlyInRootDir(t *testing.T) {
	files := newTestFiles()
	delete(files, PathSunshineService)
	files["sunshine/sunshinesvc.exe"] = "legacy sunshine service"

	_, err := Open(newTestFS(t, newTestManifest(files), newTestZip(t, files)))

	require.ErrorIs(t, err, ErrBundleIncomplete)
	assert.Contains(t, err.Error(), "文件 sunshine/tools/sunshinesvc.exe")
}
