// 验证 macOS 应用包签名、本地化与内置应用的完整性
// 创建日期：2026-12-09
// 修改日期：2026-12-09

package macdeploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const probeExecutableSource = `
#import <AppKit/AppKit.h>
#include <stdio.h>

int probeValue(void);

int main(void) {
	@autoreleasepool {
		NSOpenPanel *panel = [NSOpenPanel openPanel];
		panel.canChooseFiles = NO;
		panel.canChooseDirectories = YES;
		printf("localization=%s\n", [NSBundle.mainBundle.preferredLocalizations.firstObject UTF8String]);
		printf("prompt=%s\n", [panel.prompt UTF8String]);
		printf("library=%d\n", probeValue());
	}
	return 0;
}
`

const buildProbeExecutable = `#!/bin/bash
set -eu

while [ "$1" != "-o" ]; do
	shift
done

cp "${DESKLINK_TEST_EXECUTABLE}" "$2"
`

func TestBuildMacOSAppSignsBundleAndPreservesEmbeddedApps(t *testing.T) {
	buildDir := t.TempDir()
	probeExecutable := filepath.Join(buildDir, "probe")
	library := filepath.Join(buildDir, "libprobe.1.dylib")
	librarySource := filepath.Join(buildDir, "probe.c")
	executableSource := filepath.Join(buildDir, "probe.m")
	shimDir := filepath.Join(buildDir, "commands")
	outputDir := filepath.Join(buildDir, "signed apps")
	app := filepath.Join(outputDir, "DeskLink.app")
	appResources := filepath.Join(app, "Contents", "Resources")

	require.NoError(t, os.WriteFile(librarySource, []byte("int probeValue(void) { return 42; }\n"), 0o600))
	require.NoError(t, os.WriteFile(executableSource, []byte(probeExecutableSource), 0o600))
	runBundleCommand(t, "clang", "-dynamiclib", "-install_name", "@rpath/libprobe.1.dylib", "-o", library, librarySource)
	runBundleCommand(t, "clang", "-framework", "AppKit", "-Wl,-rpath,@executable_path/../Resources/Sunshine.app/Contents/Frameworks",
		"-Wl,-rpath,@executable_path/../Frameworks", "-o", probeExecutable, executableSource, library)

	sunshineApp := buildEmbeddedAppFixture(t, buildDir, "Sunshine", "com.desklink.test.sunshine", probeExecutable, library)
	moonlightApp := buildEmbeddedAppFixture(t, buildDir, "Moonlight", "com.desklink.test.moonlight", probeExecutable, library)
	require.NoError(t, os.Mkdir(shimDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(shimDir, "go"), []byte(buildProbeExecutable), 0o700))

	buildEnv := append(os.Environ(),
		"BIN_DIR="+outputDir,
		"MACOS_SIGN_IDENTITY=",
		"SUNSHINE_APP="+sunshineApp,
		"MOONLIGHT_APP="+moonlightApp,
		"PATH="+shimDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"DESKLINK_TEST_EXECUTABLE="+probeExecutable,
	)
	build := exec.Command("bash", "../../../scripts/build-macos-app.sh")
	build.Env = buildEnv
	buildOutput, err := build.CombinedOutput()
	require.NoError(t, err, "%s", buildOutput)

	t.Run("根应用的资源签名与标识", func(t *testing.T) {
		verification := runBundleCommand(t, "codesign", "--verify", "--deep", "--strict", "--verbose=2",
			"-R", `=identifier "com.desklink.app"`, app)
		require.Contains(t, verification, "satisfies its Designated Requirement")
		signature := runBundleCommand(t, "codesign", "--display", "--verbose=4", app)
		require.Contains(t, signature, "Signature=adhoc")
		require.Contains(t, signature, "flags=0x2(adhoc)")
		require.Equal(t, AppBundleID+"\n", runBundleCommand(t, "plutil", "-extract", "CFBundleIdentifier", "raw", "-o", "-",
			filepath.Join(app, "Contents", "Info.plist")))
	})

	t.Run("后台服务程序签名", func(t *testing.T) {
		runBundleCommand(t, "codesign", "--verify", "--strict", "-R", `=identifier "com.desklink.core"`, filepath.Join(appResources, "desk-link"))
	})

	t.Run("原生选择器本地化与动态库加载", func(t *testing.T) {
		plist := filepath.Join(app, "Contents", "Info.plist")
		probeOutput := runBundleCommand(t, filepath.Join(app, "Contents", "MacOS", "desklink"), "-AppleLanguages", "(zh-Hans)")
		require.Contains(t, probeOutput, "library=42")
		require.Contains(t, probeOutput, "prompt=打开")
		require.Contains(t, probeOutput, "localization=zh-Hans")
		require.Equal(t, "zh-Hans\n", runBundleCommand(t, "plutil", "-extract", "CFBundleLocalizations.0", "raw", "-o", "-", plist))
		require.Equal(t, "zh-Hans\n", runBundleCommand(t, "plutil", "-extract", "CFBundleDevelopmentRegion", "raw", "-o", "-", plist))
	})

	t.Run("内置应用保留签名与符号链接", func(t *testing.T) {
		for _, sourceApp := range []string{sunshineApp, moonlightApp} {
			embeddedApp := filepath.Join(appResources, filepath.Base(sourceApp))
			runBundleCommand(t, "codesign", "--verify", "--deep", "--strict", embeddedApp)
			signaturePath := filepath.Join("Contents", "_CodeSignature", "CodeResources")
			sourceSignature, err := os.ReadFile(filepath.Join(sourceApp, signaturePath))
			require.NoError(t, err)
			embeddedSignature, err := os.ReadFile(filepath.Join(embeddedApp, signaturePath))
			require.NoError(t, err)
			require.Equal(t, sourceSignature, embeddedSignature)
			runBundleCommand(t, "cmp", filepath.Join(sourceApp, "Contents", "MacOS", "probe"),
				filepath.Join(embeddedApp, "Contents", "MacOS", "probe"))
			linkTarget, err := os.Readlink(filepath.Join(embeddedApp, "Contents", "Frameworks", "libprobe.dylib"))
			require.NoError(t, err)
			require.Equal(t, "libprobe.1.dylib", linkTarget)
		}
	})

	t.Run("内置签名失效时保留上次验证通过的应用包", func(t *testing.T) {
		rootSignature := runBundleCommand(t, "codesign", "--display", "--verbose=4", app)
		resources := filepath.Join(sunshineApp, "Contents", "Resources")
		require.NoError(t, os.Mkdir(resources, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(resources, "change.txt"), []byte("签名后添加资源"), 0o600))

		invalidBuild := exec.Command("bash", "../../../scripts/build-macos-app.sh")
		invalidBuild.Env = buildEnv
		output, err := invalidBuild.CombinedOutput()
		require.Error(t, err)
		require.Contains(t, string(output), "SUNSHINE_APP 应用包签名校验失败")
		runBundleCommand(t, "codesign", "--verify", "--deep", "--strict", app)
		require.Equal(t, rootSignature, runBundleCommand(t, "codesign", "--display", "--verbose=4", app))
	})
}

func buildEmbeddedAppFixture(t *testing.T, buildDir, name, identifier, executable, library string) string {
	t.Helper()

	app := filepath.Join(buildDir, name+".app")
	contents := filepath.Join(app, "Contents")
	frameworks := filepath.Join(contents, "Frameworks")
	macOS := filepath.Join(contents, "MacOS")

	require.NoError(t, os.MkdirAll(frameworks, 0o700))
	require.NoError(t, os.Mkdir(macOS, 0o700))
	runBundleCommand(t, "cp", executable, filepath.Join(macOS, "probe"))
	installedLibrary := filepath.Join(frameworks, filepath.Base(library))
	runBundleCommand(t, "cp", library, installedLibrary)
	require.NoError(t, os.Symlink(filepath.Base(library), filepath.Join(frameworks, "libprobe.dylib")))

	plist := filepath.Join(contents, "Info.plist")
	runBundleCommand(t, "plutil", "-create", "xml1", plist)
	runBundleCommand(t, "plutil", "-insert", "CFBundleIdentifier", "-string", identifier, plist)
	runBundleCommand(t, "plutil", "-insert", "CFBundleExecutable", "-string", "probe", plist)
	runBundleCommand(t, "plutil", "-insert", "CFBundlePackageType", "-string", "APPL", plist)
	runBundleCommand(t, "codesign", "--force", "--sign", "-", "--options", "0", installedLibrary)
	runBundleCommand(t, "codesign", "--force", "--sign", "-", "--options", "0", app)

	return app
}

func runBundleCommand(t *testing.T, name string, args ...string) string {
	t.Helper()

	output, err := exec.Command(name, args...).CombinedOutput()
	require.NoError(t, err, "%s %v\n%s", name, args, output)

	return string(output)
}
