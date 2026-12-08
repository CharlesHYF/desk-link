// 组装 Windows 安装器离线组件包的命令行工具
// 创建日期：2026-12-04
// 修改日期：2026-12-08

package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/payload"
)

// 命令行默认值与退出码。
const (
	defaultOutDir        = "apps/installer/internal/payload/bundle"
	defaultVersion       = "dev"
	defaultLicensePath   = "LICENSE"
	defaultLicenseName   = "GPL-3.0"
	exitCodeFailure      = 1
	exitCodeUsage        = 2
	outputDirMode        = 0o755
	outputFileMode       = 0o644
	sunshineLicensePath  = "licenses/sunshine.txt"
	moonlightLicensePath = "licenses/moonlight.txt"
	missingItemSeparator = "、"
	sunshineToolsDirName = "tools"
	sunshineServiceName  = "sunshinesvc.exe"
	rootSunshineService  = "sunshine/sunshinesvc.exe"
	usageRecommendation  = "推荐版本：Sunshine LizardByte v2026.914.233613（Sunshine-Windows-AMD64-lite.zip 解压目录）、Moonlight moonlight-qt v6.2.0（Windows 便携包解压目录）"
)

// 组件目录里自动查找许可文件时尝试的文件名。
var licenseCandidateNames = []string{"LICENSE", "LICENSE.txt", "LICENSE.md", "COPYING"}

// bundleOptions 是组装组件包需要的全部输入。
type bundleOptions struct {
	OutDir           string
	Version          string
	DesktopExe       string
	CoreExe          string
	Icon             string
	SunshineDir      string
	SunshineVersion  string
	SunshineLicense  string
	MoonlightDir     string
	MoonlightVersion string
	MoonlightLicense string
	ProductLicense   string
}

// bundleSource 是一个待写入压缩包的磁盘文件。
type bundleSource struct {
	ArchivePath string
	DiskPath    string
	Component   string
}

// bundleSummary 是组装完成后的统计信息。
type bundleSummary struct {
	FileCount  int
	TotalBytes int64
	OutDir     string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run 解析参数并组装组件包，返回进程退出码。
func run(args []string, stdout io.Writer, stderr io.Writer) int {
	options := bundleOptions{}
	flags := flag.NewFlagSet("desklink-bundle", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		_, _ = fmt.Fprintf(stderr, "Usage of desklink-bundle:\n%s\n\n", usageRecommendation)
		flags.PrintDefaults()
	}

	flags.StringVar(&options.OutDir, "out", defaultOutDir, "组件包输出目录")
	flags.StringVar(&options.Version, "version", defaultVersion, "DeskLink 产品版本号")
	flags.StringVar(&options.DesktopExe, "desktop-exe", "", "桌面应用 desklink.exe 路径")
	flags.StringVar(&options.CoreExe, "core-exe", "", "后台服务 desk-link.exe 路径")
	flags.StringVar(&options.Icon, "icon", "", "图标 desklink.ico 路径")
	flags.StringVar(&options.SunshineDir, "sunshine-dir", "", "Sunshine 程序目录，需含 sunshine.exe 与 sunshinesvc.exe，后者在根目录或 tools 子目录均可，组件包里统一放在 sunshine/tools，推荐 LizardByte v2026.914.233613 的 lite 包")
	flags.StringVar(&options.SunshineVersion, "sunshine-version", "", "Sunshine 版本号")
	flags.StringVar(&options.SunshineLicense, "sunshine-license", "", "Sunshine 许可文件路径，缺省时在 Sunshine 目录里查找")
	flags.StringVar(&options.MoonlightDir, "moonlight-dir", "", "Moonlight 程序目录，需含 Moonlight.exe，推荐 moonlight-qt v6.2.0 的 Windows 便携包")
	flags.StringVar(&options.MoonlightVersion, "moonlight-version", "", "Moonlight 版本号")
	flags.StringVar(&options.MoonlightLicense, "moonlight-license", "", "Moonlight 许可文件路径，缺省时在 Moonlight 目录里查找")
	flags.StringVar(&options.ProductLicense, "license", defaultLicensePath, "DeskLink 产品许可证路径")

	if err := flags.Parse(args); err != nil {
		return exitCodeUsage
	}

	summary, err := buildBundle(options)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "组装离线组件包失败: %v\n", err)

		return exitCodeFailure
	}

	_, _ = fmt.Fprintf(stdout, "已生成离线组件包: %s，共 %d 个文件，%d 字节\n", summary.OutDir, summary.FileCount, summary.TotalBytes)

	return 0
}

// buildBundle 校验输入、写出 payload.zip 与 manifest.json，并用 payload.Open 回读校验。
func buildBundle(options bundleOptions) (bundleSummary, error) {
	if strings.TrimSpace(options.Version) == "" {
		return bundleSummary{}, errors.New("必须指定 -version")
	}

	missing := listMissingInputs(options)
	if len(missing) > 0 {
		return bundleSummary{}, fmt.Errorf("缺少必需文件: %s", strings.Join(missing, missingItemSeparator))
	}

	sources, err := collectSources(options)
	if err != nil {
		return bundleSummary{}, err
	}

	if err = os.MkdirAll(options.OutDir, outputDirMode); err != nil {
		return bundleSummary{}, fmt.Errorf("创建输出目录 %s 失败: %w", options.OutDir, err)
	}

	entries, err := writePayloadArchive(filepath.Join(options.OutDir, payload.PayloadFileName), sources)
	if err != nil {
		return bundleSummary{}, err
	}

	manifest := payload.Manifest{
		ProductVersion: options.Version,
		Components:     buildComponents(options, sources),
		Files:          entries,
	}

	if err = writeManifest(filepath.Join(options.OutDir, payload.ManifestFileName), manifest); err != nil {
		return bundleSummary{}, err
	}

	return verifyBundle(options.OutDir)
}

// listMissingInputs 返回缺失的必需输入，每项写明对应的命令行参数与包内路径。
func listMissingInputs(options bundleOptions) []string {
	var missing []string

	singleFiles := []struct {
		Flag        string
		DiskPath    string
		ArchivePath string
	}{
		{Flag: "-desktop-exe", DiskPath: options.DesktopExe, ArchivePath: payload.PathDesktopExe},
		{Flag: "-core-exe", DiskPath: options.CoreExe, ArchivePath: payload.PathCoreExe},
		{Flag: "-icon", DiskPath: options.Icon, ArchivePath: payload.PathIcon},
		{Flag: "-license", DiskPath: options.ProductLicense, ArchivePath: payload.PathProductLicense},
	}

	for _, input := range singleFiles {
		if !isRegularFile(input.DiskPath) {
			missing = append(missing, describeMissing(input.ArchivePath, input.Flag, input.DiskPath))
		}
	}

	componentFiles := []struct {
		Flag        string
		DirPath     string
		ArchivePath string
	}{
		{Flag: "-sunshine-dir", DirPath: options.SunshineDir, ArchivePath: payload.PathSunshineService},
		{Flag: "-sunshine-dir", DirPath: options.SunshineDir, ArchivePath: payload.PathSunshineExe},
		{Flag: "-moonlight-dir", DirPath: options.MoonlightDir, ArchivePath: payload.PathMoonlightExe},
	}

	for _, input := range componentFiles {
		diskPath := ""
		if input.DirPath != "" {
			diskPath = filepath.Join(input.DirPath, filepath.FromSlash(componentRelativePath(input.ArchivePath)))
		}

		if input.ArchivePath == payload.PathSunshineService && input.DirPath != "" {
			if resolveSunshineService(input.DirPath) == "" {
				missing = append(missing, describeMissingSunshineService(input.DirPath))
			}

			continue
		}

		if !isRegularFile(diskPath) {
			missing = append(missing, describeMissing(input.ArchivePath, input.Flag, diskPath))
		}
	}

	return missing
}

// resolveSunshineService 返回 Sunshine 服务程序在磁盘上的路径，先找 tools 子目录再找根目录，都没有返回空串。
func resolveSunshineService(sunshineDir string) string {
	toolsPath := filepath.Join(sunshineDir, sunshineToolsDirName, sunshineServiceName)
	if isRegularFile(toolsPath) {
		return toolsPath
	}

	rootPath := filepath.Join(sunshineDir, sunshineServiceName)
	if isRegularFile(rootPath) {
		return rootPath
	}

	return ""
}

// describeMissingSunshineService 生成 sunshinesvc.exe 的缺项说明，写明已查过的两个路径。
func describeMissingSunshineService(sunshineDir string) string {
	toolsPath := filepath.Join(sunshineDir, sunshineToolsDirName, sunshineServiceName)
	rootPath := filepath.Join(sunshineDir, sunshineServiceName)

	return fmt.Sprintf("%s (-sunshine-dir 下已查找 %s 与 %s，均不存在)", payload.PathSunshineService, toolsPath, rootPath)
}

// describeMissing 生成一条缺项说明。
func describeMissing(archivePath string, flagName string, diskPath string) string {
	if diskPath == "" {
		return fmt.Sprintf("%s (未指定 %s)", archivePath, flagName)
	}

	return fmt.Sprintf("%s (%s 指向的 %s 不存在)", archivePath, flagName, diskPath)
}

// componentRelativePath 去掉组件目录前缀，得到组件目录内的相对路径。
func componentRelativePath(archivePath string) string {
	_, relative, isCut := strings.Cut(archivePath, "/")
	if !isCut {
		return archivePath
	}

	return relative
}

// isRegularFile 判断路径是否是存在的普通文件。
func isRegularFile(path string) bool {
	if path == "" {
		return false
	}

	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}

// collectSources 汇总全部要写入压缩包的文件，结果按包内路径排序以保证输出稳定。
func collectSources(options bundleOptions) ([]bundleSource, error) {
	sources := []bundleSource{
		{ArchivePath: payload.PathDesktopExe, DiskPath: options.DesktopExe, Component: payload.ComponentDeskLink},
		{ArchivePath: payload.PathIcon, DiskPath: options.Icon, Component: payload.ComponentDeskLink},
		{ArchivePath: payload.PathProductLicense, DiskPath: options.ProductLicense, Component: payload.ComponentDeskLink},
		{ArchivePath: payload.PathCoreExe, DiskPath: options.CoreExe, Component: payload.ComponentCore},
	}

	sunshineSources, err := collectDirSources(options.SunshineDir, payload.ComponentSunshine)
	if err != nil {
		return nil, err
	}

	moonlightSources, err := collectDirSources(options.MoonlightDir, payload.ComponentMoonlight)
	if err != nil {
		return nil, err
	}

	sunshineSources = normalizeSunshineService(options.SunshineDir, sunshineSources)

	sources = append(sources, sunshineSources...)
	sources = append(sources, moonlightSources...)

	sunshineLicense := resolveComponentLicense(options.SunshineLicense, options.SunshineDir)
	if sunshineLicense != "" {
		sources = append(sources, bundleSource{ArchivePath: sunshineLicensePath, DiskPath: sunshineLicense, Component: payload.ComponentSunshine})
	}

	moonlightLicense := resolveComponentLicense(options.MoonlightLicense, options.MoonlightDir)
	if moonlightLicense != "" {
		sources = append(sources, bundleSource{ArchivePath: moonlightLicensePath, DiskPath: moonlightLicense, Component: payload.ComponentMoonlight})
	}

	sort.Slice(sources, func(left int, right int) bool {
		return sources[left].ArchivePath < sources[right].ArchivePath
	})

	return sources, nil
}

// normalizeSunshineService 把 sunshinesvc.exe 统一登记到 sunshine/tools，根目录来源改登记到 tools 路径且不再在根目录留一份。
func normalizeSunshineService(sunshineDir string, sources []bundleSource) []bundleSource {
	isToolsPresent := false
	normalized := make([]bundleSource, 0, len(sources)+1)

	for _, source := range sources {
		if source.ArchivePath == rootSunshineService {
			continue
		}

		if source.ArchivePath == payload.PathSunshineService {
			isToolsPresent = true
		}

		normalized = append(normalized, source)
	}

	if isToolsPresent {
		return normalized
	}

	servicePath := resolveSunshineService(sunshineDir)
	if servicePath == "" {
		return normalized
	}

	return append(normalized, bundleSource{
		ArchivePath: payload.PathSunshineService,
		DiskPath:    servicePath,
		Component:   payload.ComponentSunshine,
	})
}

// collectDirSources 递归收集组件目录里的普通文件，包内路径为 组件ID/相对路径。
func collectDirSources(dirPath string, componentID string) ([]bundleSource, error) {
	var sources []bundleSource

	walkErr := filepath.WalkDir(dirPath, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() {
			return nil
		}

		if !entry.Type().IsRegular() {
			return fmt.Errorf("不支持的文件类型: %s", path)
		}

		relative, relErr := filepath.Rel(dirPath, path)
		if relErr != nil {
			return relErr
		}

		sources = append(sources, bundleSource{
			ArchivePath: componentID + "/" + filepath.ToSlash(relative),
			DiskPath:    path,
			Component:   componentID,
		})

		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("读取组件目录 %s 失败: %w", dirPath, walkErr)
	}

	return sources, nil
}

// resolveComponentLicense 返回组件许可文件路径，指定路径不存在或未指定时在组件目录里查找，找不到返回空串。
func resolveComponentLicense(specifiedPath string, componentDir string) string {
	if isRegularFile(specifiedPath) {
		return specifiedPath
	}

	if componentDir == "" {
		return ""
	}

	for _, name := range licenseCandidateNames {
		candidate := filepath.Join(componentDir, name)
		if isRegularFile(candidate) {
			return candidate
		}
	}

	return ""
}

// buildComponents 生成清单里的组件列表，许可文件只登记实际写入压缩包的。
func buildComponents(options bundleOptions, sources []bundleSource) []payload.Component {
	archivePaths := map[string]bool{}
	for _, source := range sources {
		archivePaths[source.ArchivePath] = true
	}

	sunshineLicenseFile := ""
	if archivePaths[sunshineLicensePath] {
		sunshineLicenseFile = sunshineLicensePath
	}

	moonlightLicenseFile := ""
	if archivePaths[moonlightLicensePath] {
		moonlightLicenseFile = moonlightLicensePath
	}

	return []payload.Component{
		{ID: payload.ComponentDeskLink, Name: "DeskLink 桌面应用", Version: options.Version, License: defaultLicenseName, LicenseFile: payload.PathProductLicense},
		{ID: payload.ComponentCore, Name: "DeskLink 后台服务", Version: options.Version, License: defaultLicenseName, LicenseFile: payload.PathProductLicense},
		{ID: payload.ComponentSunshine, Name: "Sunshine", Version: options.SunshineVersion, License: defaultLicenseName, LicenseFile: sunshineLicenseFile},
		{ID: payload.ComponentMoonlight, Name: "Moonlight", Version: options.MoonlightVersion, License: defaultLicenseName, LicenseFile: moonlightLicenseFile},
	}
}

// writePayloadArchive 以 deflate 压缩写出 payload.zip，先写临时文件再重命名，返回按包内路径排序的文件清单。
func writePayloadArchive(archivePath string, sources []bundleSource) ([]payload.FileEntry, error) {
	tempPath := archivePath + ".part"

	entries, err := writeArchiveFile(tempPath, sources)
	if err != nil {
		_ = os.Remove(tempPath)

		return nil, err
	}

	if err = os.Rename(tempPath, archivePath); err != nil {
		_ = os.Remove(tempPath)

		return nil, fmt.Errorf("写入 %s 失败: %w", archivePath, err)
	}

	return entries, nil
}

// writeArchiveFile 把 sources 逐个压缩写入 archivePath，同时计算每个文件的大小与 SHA-256。
func writeArchiveFile(archivePath string, sources []bundleSource) ([]payload.FileEntry, error) {
	archiveFile, err := os.OpenFile(archivePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, outputFileMode)
	if err != nil {
		return nil, fmt.Errorf("创建 %s 失败: %w", archivePath, err)
	}

	writer := zip.NewWriter(archiveFile)
	entries := make([]payload.FileEntry, 0, len(sources))

	for _, source := range sources {
		entry, addErr := addSourceToArchive(writer, source)
		if addErr != nil {
			_ = archiveFile.Close()

			return nil, addErr
		}

		entries = append(entries, entry)
	}

	if err = writer.Close(); err != nil {
		_ = archiveFile.Close()

		return nil, fmt.Errorf("写入压缩包目录失败: %w", err)
	}

	if err = archiveFile.Close(); err != nil {
		return nil, fmt.Errorf("关闭 %s 失败: %w", archivePath, err)
	}

	return entries, nil
}

// addSourceToArchive 压缩单个文件并返回清单条目，不写修改时间以保证相同输入得到相同压缩包。
func addSourceToArchive(writer *zip.Writer, source bundleSource) (payload.FileEntry, error) {
	input, err := os.Open(source.DiskPath)
	if err != nil {
		return payload.FileEntry{}, fmt.Errorf("打开 %s 失败: %w", source.DiskPath, err)
	}
	defer func() { _ = input.Close() }()

	output, err := writer.CreateHeader(&zip.FileHeader{Name: source.ArchivePath, Method: zip.Deflate})
	if err != nil {
		return payload.FileEntry{}, fmt.Errorf("写入压缩包条目 %s 失败: %w", source.ArchivePath, err)
	}

	hasher := sha256.New()

	size, err := io.Copy(io.MultiWriter(output, hasher), input)
	if err != nil {
		return payload.FileEntry{}, fmt.Errorf("压缩 %s 失败: %w", source.DiskPath, err)
	}

	return payload.FileEntry{
		Path:      source.ArchivePath,
		Size:      size,
		SHA256:    hex.EncodeToString(hasher.Sum(nil)),
		Component: source.Component,
	}, nil
}

// writeManifest 把清单写成缩进 JSON，先写临时文件再重命名。
func writeManifest(manifestPath string, manifest payload.Manifest) error {
	content, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("生成清单失败: %w", err)
	}

	tempPath := manifestPath + ".part"

	if err = os.WriteFile(tempPath, append(content, '\n'), outputFileMode); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", tempPath, err)
	}

	if err = os.Rename(tempPath, manifestPath); err != nil {
		_ = os.Remove(tempPath)

		return fmt.Errorf("写入 %s 失败: %w", manifestPath, err)
	}

	return nil
}

// verifyBundle 用 payload.Open 回读输出目录，确认生成的组件包能被安装器打开。
func verifyBundle(outDir string) (bundleSummary, error) {
	bundle, err := payload.Open(os.DirFS(outDir))
	if err != nil {
		return bundleSummary{}, fmt.Errorf("校验生成的组件包失败: %w", err)
	}
	defer func() { _ = bundle.Close() }()

	return bundleSummary{
		FileCount:  len(bundle.Manifest().Files),
		TotalBytes: bundle.RequiredBytes(),
		OutDir:     outDir,
	}, nil
}
