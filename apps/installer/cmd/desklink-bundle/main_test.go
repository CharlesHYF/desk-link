// 离线组件包组装工具的单元测试
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/payload"
)

// writeInputFile 在 root 下写入测试文件，自动创建父目录。
func writeInputFile(t *testing.T, root string, relative string, content string) string {
	t.Helper()

	path := filepath.Join(root, filepath.FromSlash(relative))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))

	return path
}

// newTestOptions 在临时目录里准备齐全的输入文件并返回对应参数。
func newTestOptions(t *testing.T) bundleOptions {
	t.Helper()

	root := t.TempDir()
	inputs := filepath.Join(root, "inputs")

	return bundleOptions{
		OutDir:           filepath.Join(root, "bundle"),
		Version:          "1.2.3",
		DesktopExe:       writeInputFile(t, inputs, "desklink.exe", "desktop"),
		CoreExe:          writeInputFile(t, inputs, "desk-link.exe", "core"),
		Icon:             writeInputFile(t, inputs, "desklink.ico", "icon"),
		ProductLicense:   writeInputFile(t, inputs, "LICENSE", "GPL-3.0 全文"),
		SunshineDir:      filepath.Join(inputs, "sunshine-dist"),
		SunshineVersion:  "2025.1",
		MoonlightDir:     filepath.Join(inputs, "moonlight-dist"),
		MoonlightVersion: "6.0",
	}
}

// fillComponentDirs 写入 Sunshine 与 Moonlight 目录里的程序文件。
func fillComponentDirs(t *testing.T, options bundleOptions) {
	t.Helper()

	writeInputFile(t, options.SunshineDir, "sunshinesvc.exe", "sunshine service")
	writeInputFile(t, options.SunshineDir, "sunshine.exe", "sunshine")
	writeInputFile(t, options.SunshineDir, "assets/web/index.html", "<html></html>")
	writeInputFile(t, options.MoonlightDir, "Moonlight.exe", "moonlight")
	writeInputFile(t, options.MoonlightDir, "platforms/qwindows.dll", "qt")
}

func TestBuildBundleProducesOpenableBundle(t *testing.T) {
	options := newTestOptions(t)
	fillComponentDirs(t, options)
	options.SunshineLicense = writeInputFile(t, filepath.Dir(options.OutDir), "inputs/sunshine-license.txt", "Sunshine 许可")
	options.MoonlightLicense = writeInputFile(t, filepath.Dir(options.OutDir), "inputs/moonlight-license.txt", "Moonlight 许可")

	summary, err := buildBundle(options)
	require.NoError(t, err)

	assert.Equal(t, 11, summary.FileCount)
	assert.Equal(t, options.OutDir, summary.OutDir)

	bundle, err := payload.Open(os.DirFS(options.OutDir))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	manifest := bundle.Manifest()
	assert.Equal(t, "1.2.3", manifest.ProductVersion)
	assert.Len(t, manifest.Components, 4)
	assert.Equal(t, summary.TotalBytes, bundle.RequiredBytes())

	paths := map[string]payload.FileEntry{}
	for _, entry := range manifest.Files {
		paths[entry.Path] = entry
	}

	for _, requiredPath := range payload.RequiredFilePaths() {
		assert.Contains(t, paths, requiredPath)
	}

	assert.Contains(t, paths, "sunshine/assets/web/index.html")
	assert.Equal(t, payload.ComponentSunshine, paths["sunshine/sunshine.exe"].Component)
	assert.Equal(t, payload.ComponentMoonlight, paths["moonlight/platforms/qwindows.dll"].Component)

	productText, err := bundle.ProductLicenseText()
	require.NoError(t, err)
	assert.Equal(t, "GPL-3.0 全文", productText)

	sunshineText, err := bundle.LicenseText(payload.ComponentSunshine)
	require.NoError(t, err)
	assert.Equal(t, "Sunshine 许可", sunshineText)

	destDir := filepath.Join(t.TempDir(), "DeskLink")
	written, err := bundle.Extract(context.Background(), destDir, nil)
	require.NoError(t, err)
	assert.Len(t, written, 11)
}

func TestBuildBundleFindsComponentLicenseInComponentDir(t *testing.T) {
	options := newTestOptions(t)
	fillComponentDirs(t, options)
	writeInputFile(t, options.SunshineDir, "LICENSE", "目录内的 Sunshine 许可")

	_, err := buildBundle(options)
	require.NoError(t, err)

	bundle, err := payload.Open(os.DirFS(options.OutDir))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	text, err := bundle.LicenseText(payload.ComponentSunshine)
	require.NoError(t, err)
	assert.Equal(t, "目录内的 Sunshine 许可", text)

	_, err = bundle.LicenseText(payload.ComponentMoonlight)
	assert.ErrorIs(t, err, payload.ErrLicenseMissing)
}

// readBundleFiles 打开输出目录里的组件包，返回清单文件项与解压到临时目录后的位置。
func readBundleFiles(t *testing.T, options bundleOptions) (map[string]payload.FileEntry, string) {
	t.Helper()

	bundle, err := payload.Open(os.DirFS(options.OutDir))
	require.NoError(t, err)

	defer func() { _ = bundle.Close() }()

	paths := map[string]payload.FileEntry{}
	for _, entry := range bundle.Manifest().Files {
		paths[entry.Path] = entry
	}

	destDir := filepath.Join(t.TempDir(), "DeskLink")
	_, err = bundle.Extract(context.Background(), destDir, nil)
	require.NoError(t, err)

	return paths, destDir
}

func TestBuildBundleRegistersRootSunshineServiceUnderToolsDir(t *testing.T) {
	options := newTestOptions(t)
	fillComponentDirs(t, options)

	_, err := buildBundle(options)
	require.NoError(t, err)

	paths, destDir := readBundleFiles(t, options)

	require.Contains(t, paths, payload.PathSunshineService)
	assert.Equal(t, "sunshine/tools/sunshinesvc.exe", payload.PathSunshineService)
	assert.Equal(t, payload.ComponentSunshine, paths[payload.PathSunshineService].Component)
	assert.NotContains(t, paths, "sunshine/sunshinesvc.exe", "根目录来源不应再在 sunshine 根目录留一份")

	content, err := os.ReadFile(filepath.Join(destDir, "sunshine", "tools", "sunshinesvc.exe"))
	require.NoError(t, err)
	assert.Equal(t, "sunshine service", string(content))
	assert.NoFileExists(t, filepath.Join(destDir, "sunshine", "sunshinesvc.exe"))
}

func TestBuildBundleKeepsSunshineServiceFromToolsDir(t *testing.T) {
	options := newTestOptions(t)
	fillComponentDirs(t, options)
	require.NoError(t, os.Remove(filepath.Join(options.SunshineDir, "sunshinesvc.exe")))
	writeInputFile(t, options.SunshineDir, "tools/sunshinesvc.exe", "tools sunshine service")

	_, err := buildBundle(options)
	require.NoError(t, err)

	paths, destDir := readBundleFiles(t, options)

	require.Contains(t, paths, payload.PathSunshineService)
	assert.Equal(t, int64(len("tools sunshine service")), paths[payload.PathSunshineService].Size)

	content, err := os.ReadFile(filepath.Join(destDir, "sunshine", "tools", "sunshinesvc.exe"))
	require.NoError(t, err)
	assert.Equal(t, "tools sunshine service", string(content))
	assert.NoFileExists(t, filepath.Join(destDir, "sunshine", "sunshinesvc.exe"))
}

func TestBuildBundlePrefersToolsSunshineServiceOverRootDir(t *testing.T) {
	options := newTestOptions(t)
	fillComponentDirs(t, options)
	writeInputFile(t, options.SunshineDir, "tools/sunshinesvc.exe", "tools sunshine service")

	_, err := buildBundle(options)
	require.NoError(t, err)

	paths, destDir := readBundleFiles(t, options)

	content, err := os.ReadFile(filepath.Join(destDir, "sunshine", "tools", "sunshinesvc.exe"))
	require.NoError(t, err)
	assert.Equal(t, "tools sunshine service", string(content), "两处都有时以 tools 下的文件为准")
	assert.NotContains(t, paths, "sunshine/sunshinesvc.exe")

	serviceEntryCount := 0

	for path := range paths {
		if path == payload.PathSunshineService {
			serviceEntryCount++
		}
	}

	assert.Equal(t, 1, serviceEntryCount)
}

func TestBuildBundleReportsBothCheckedPathsWhenSunshineServiceMissing(t *testing.T) {
	options := newTestOptions(t)
	fillComponentDirs(t, options)
	require.NoError(t, os.Remove(filepath.Join(options.SunshineDir, "sunshinesvc.exe")))

	_, err := buildBundle(options)

	require.Error(t, err)
	assert.Contains(t, err.Error(), payload.PathSunshineService)
	assert.Contains(t, err.Error(), filepath.Join(options.SunshineDir, "sunshinesvc.exe"))
	assert.Contains(t, err.Error(), filepath.Join(options.SunshineDir, "tools", "sunshinesvc.exe"))

	_, statErr := os.Stat(options.OutDir)
	assert.True(t, os.IsNotExist(statErr), "缺项时不能创建输出目录")
}

func TestRunHelpMentionsRecommendedVersions(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"-h"}, &stdout, &stderr)

	assert.Equal(t, 2, exitCode)
	assert.Contains(t, stderr.String(), "v2026.914.233613")
	assert.Contains(t, stderr.String(), "Sunshine-Windows-AMD64-lite.zip")
	assert.Contains(t, stderr.String(), "v6.2.0")
}

func TestBuildBundleIsReproducible(t *testing.T) {
	options := newTestOptions(t)
	fillComponentDirs(t, options)

	_, err := buildBundle(options)
	require.NoError(t, err)

	firstArchive, err := os.ReadFile(filepath.Join(options.OutDir, payload.PayloadFileName))
	require.NoError(t, err)

	_, err = buildBundle(options)
	require.NoError(t, err)

	secondArchive, err := os.ReadFile(filepath.Join(options.OutDir, payload.PayloadFileName))
	require.NoError(t, err)

	assert.Equal(t, firstArchive, secondArchive)
}

func TestBuildBundleListsMissingSunshineFiles(t *testing.T) {
	options := newTestOptions(t)
	options.SunshineDir = ""
	options.SunshineVersion = ""
	writeInputFile(t, options.MoonlightDir, "Moonlight.exe", "moonlight")

	_, err := buildBundle(options)

	require.Error(t, err)
	assert.Contains(t, err.Error(), payload.PathSunshineService)
	assert.Contains(t, err.Error(), "sunshine/sunshine.exe")
	assert.Contains(t, err.Error(), "-sunshine-dir")
	assert.NotContains(t, err.Error(), "moonlight/Moonlight.exe")

	_, statErr := os.Stat(options.OutDir)
	assert.True(t, os.IsNotExist(statErr), "缺项时不能创建输出目录")
}

func TestBuildBundleListsEveryMissingInput(t *testing.T) {
	options := newTestOptions(t)

	_, err := buildBundle(options)

	require.Error(t, err)

	for _, archivePath := range []string{
		payload.PathSunshineService,
		payload.PathSunshineExe,
		payload.PathMoonlightExe,
	} {
		assert.Contains(t, err.Error(), archivePath)
	}

	options.DesktopExe = filepath.Join(t.TempDir(), "missing.exe")
	options.CoreExe = ""
	options.Icon = ""
	options.ProductLicense = ""

	_, err = buildBundle(options)

	require.Error(t, err)

	for _, archivePath := range []string{
		payload.PathDesktopExe,
		payload.PathCoreExe,
		payload.PathIcon,
		payload.PathProductLicense,
	} {
		assert.Contains(t, err.Error(), archivePath)
	}
}

func TestBuildBundleRequiresVersion(t *testing.T) {
	options := newTestOptions(t)
	fillComponentDirs(t, options)
	options.Version = " "

	_, err := buildBundle(options)

	assert.ErrorContains(t, err, "-version")
}

func TestRunReturnsFailureCodeAndListsMissing(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"-out", filepath.Join(t.TempDir(), "bundle"), "-license", filepath.Join(t.TempDir(), "none")}, &stdout, &stderr)

	assert.Equal(t, 1, exitCode)
	assert.Contains(t, stderr.String(), payload.PathSunshineService)
	assert.Empty(t, stdout.String())
}

func TestRunBuildsBundleFromArguments(t *testing.T) {
	options := newTestOptions(t)
	fillComponentDirs(t, options)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{
		"-out", options.OutDir,
		"-version", options.Version,
		"-desktop-exe", options.DesktopExe,
		"-core-exe", options.CoreExe,
		"-icon", options.Icon,
		"-license", options.ProductLicense,
		"-sunshine-dir", options.SunshineDir,
		"-sunshine-version", options.SunshineVersion,
		"-moonlight-dir", options.MoonlightDir,
		"-moonlight-version", options.MoonlightVersion,
	}, &stdout, &stderr)

	assert.Equal(t, 0, exitCode, stderr.String())
	assert.Contains(t, stdout.String(), "已生成离线组件包")
	assert.FileExists(t, filepath.Join(options.OutDir, payload.ManifestFileName))
	assert.FileExists(t, filepath.Join(options.OutDir, payload.PayloadFileName))
}

func TestRunReturnsUsageCodeForUnknownFlag(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"-unknown"}, &stdout, &stderr)

	assert.Equal(t, 2, exitCode)
}
