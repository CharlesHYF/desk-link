// 定义 Release 与安装包资产，并按平台选出安装包与校验文件
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"errors"
	"fmt"
)

const (
	// PlatformWindows 是 Windows 的 GOOS 取值。
	PlatformWindows = "windows"

	// PlatformMacOS 是 macOS 的 GOOS 取值。
	PlatformMacOS = "darwin"

	// ChecksumAssetName 是 Release 中 SHA-256 校验文件的名称。
	ChecksumAssetName = "SHA256SUMS"
)

var (
	// ErrAssetMissing 表示 Release 缺少本平台安装包或校验文件。
	ErrAssetMissing = errors.New("该版本缺少本平台安装包或 SHA-256 校验文件")

	// ErrPlatformUnsupported 表示当前系统没有对应的更新安装包。
	ErrPlatformUnsupported = errors.New("当前系统不支持自动更新")
)

// Asset 是 Release 附带的一个文件。
type Asset struct {
	Name string
	URL  string
	Size int64
}

// Release 是 GitHub 上的一个正式版发布。
type Release struct {
	Version Version
	Tag     string
	Notes   string
	PageURL string
	Assets  []Asset
}

// Package 是一次更新需要下载的安装包与它的校验文件。
type Package struct {
	Release   Release
	Installer Asset
	Checksums Asset
}

// BuildInstallerName 获取本平台安装包在 Release 中的文件名。
func BuildInstallerName(goos string, version Version) (string, error) {
	switch goos {
	case PlatformWindows:
		return fmt.Sprintf("DeskLink-Setup-%s-windows-x64.exe", version), nil
	case PlatformMacOS:
		return fmt.Sprintf("DeskLink-%s-macos-universal.dmg", version), nil
	}

	return "", fmt.Errorf("%w: %s", ErrPlatformUnsupported, goos)
}

// SelectPackage 从 Release 中选出本平台安装包与 SHA256SUMS，缺任何一个返回 ErrAssetMissing。
func SelectPackage(release Release, goos string) (Package, error) {
	installerName, err := BuildInstallerName(goos, release.Version)
	if err != nil {
		return Package{}, err
	}

	selected := Package{Release: release}
	isInstallerFound := false
	isChecksumFound := false

	for _, asset := range release.Assets {
		if asset.Name == installerName {
			selected.Installer = asset
			isInstallerFound = true
		}

		if asset.Name == ChecksumAssetName {
			selected.Checksums = asset
			isChecksumFound = true
		}
	}

	if !isInstallerFound || !isChecksumFound {
		return Package{}, fmt.Errorf("%w: 需要 %s 与 %s", ErrAssetMissing, installerName, ChecksumAssetName)
	}

	return selected, nil
}
