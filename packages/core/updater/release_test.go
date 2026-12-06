// 校验按平台选择安装包与校验文件
// 创建日期：2026-12-07
// 修改日期：2026-12-07

package updater

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildTestRelease(version string, assetNames ...string) Release {
	parsed, err := ParseVersion(version)
	if err != nil {
		panic(err)
	}

	release := Release{Version: parsed, Tag: "v" + version, Notes: "更新说明", PageURL: "https://example.test/releases/v" + version}

	for _, name := range assetNames {
		release.Assets = append(release.Assets, Asset{Name: name, URL: "https://example.test/download/" + name, Size: 10})
	}

	return release
}

func TestBuildInstallerNameFollowsReleaseNaming(t *testing.T) {
	version := Version{Major: 1, Minor: 2, Patch: 3}

	windowsName, err := BuildInstallerName(PlatformWindows, version)
	require.NoError(t, err)
	assert.Equal(t, "DeskLink-Setup-1.2.3-windows-x64.exe", windowsName)

	macName, err := BuildInstallerName(PlatformMacOS, version)
	require.NoError(t, err)
	assert.Equal(t, "DeskLink-1.2.3-macos-universal.dmg", macName)

	_, err = BuildInstallerName("linux", version)
	assert.ErrorIs(t, err, ErrPlatformUnsupported)
}

func TestSelectPackagePicksPlatformAssetAndChecksums(t *testing.T) {
	release := buildTestRelease("1.2.3",
		"DeskLink-Setup-1.2.3-windows-x64.exe",
		"DeskLink-1.2.3-macos-universal.dmg",
		"SHA256SUMS",
		"Source.zip",
	)

	windowsPackage, err := SelectPackage(release, PlatformWindows)
	require.NoError(t, err)
	assert.Equal(t, "DeskLink-Setup-1.2.3-windows-x64.exe", windowsPackage.Installer.Name)
	assert.Equal(t, "SHA256SUMS", windowsPackage.Checksums.Name)

	macPackage, err := SelectPackage(release, PlatformMacOS)
	require.NoError(t, err)
	assert.Equal(t, "DeskLink-1.2.3-macos-universal.dmg", macPackage.Installer.Name)
}

func TestSelectPackageRequiresInstallerAndChecksums(t *testing.T) {
	withoutChecksums := buildTestRelease("1.2.3", "DeskLink-Setup-1.2.3-windows-x64.exe")
	_, err := SelectPackage(withoutChecksums, PlatformWindows)
	assert.ErrorIs(t, err, ErrAssetMissing)

	withoutInstaller := buildTestRelease("1.2.3", "SHA256SUMS", "DeskLink-1.2.3-macos-universal.dmg")
	_, err = SelectPackage(withoutInstaller, PlatformWindows)
	assert.ErrorIs(t, err, ErrAssetMissing)

	wrongVersion := buildTestRelease("1.2.3", "SHA256SUMS", "DeskLink-Setup-1.2.2-windows-x64.exe")
	_, err = SelectPackage(wrongVersion, PlatformWindows)
	assert.ErrorIs(t, err, ErrAssetMissing)
}
