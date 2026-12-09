// 解析 Sunshine.app 内可执行文件名，供部署与服务运行时共用
// 创建日期：2026-12-07
// 修改日期：2026-12-09

package macdeploy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// bundleExecutableKey 是 Info.plist 中记录可执行文件名的键。
const bundleExecutableKey = "CFBundleExecutable"

// ErrSunshineExecutableMissing 表示 Sunshine.app 内找不到可执行文件。
var ErrSunshineExecutableMissing = errors.New("应用包内的 Sunshine.app 缺少可执行文件")

// ResolveSunshineExecutable 解析 Sunshine.app 内 Contents/MacOS 下的可执行文件名。
// 约定名称存在时直接返回，否则读取 Info.plist 的 CFBundleExecutable 并确认对应文件存在，失败时错误包装 ErrSunshineExecutableMissing。
func ResolveSunshineExecutable(ctx context.Context, runner CommandRunner, appBundle string) (string, error) {
	macosDir := filepath.Join(appBundle, "Contents", "MacOS")

	isDefaultPresent, err := checkRegularFile(filepath.Join(macosDir, SunshineExecutableName))
	if err != nil {
		return "", fmt.Errorf("检查 Sunshine 可执行文件失败: %w", err)
	}

	if isDefaultPresent {
		return SunshineExecutableName, nil
	}

	infoPlistPath := filepath.Join(appBundle, "Contents", "Info.plist")

	output, err := runner.Run(ctx, "plutil", "-extract", bundleExecutableKey, "raw", "-o", "-", infoPlistPath)
	if err != nil {
		return "", fmt.Errorf("读取 %s 失败 %w: %w", bundleExecutableKey, err, ErrSunshineExecutableMissing)
	}

	executableName := strings.TrimSpace(string(output))
	if !isValidSunshineExecutableName(executableName) {
		return "", fmt.Errorf("%s 的值 %q 不是有效的文件名: %w", bundleExecutableKey, executableName, ErrSunshineExecutableMissing)
	}

	isResolvedPresent, err := checkRegularFile(filepath.Join(macosDir, executableName))
	if err != nil {
		return "", fmt.Errorf("检查 Sunshine 可执行文件失败: %w", err)
	}

	if !isResolvedPresent {
		return "", fmt.Errorf("%s 下没有 %s: %w", macosDir, executableName, ErrSunshineExecutableMissing)
	}

	return executableName, nil
}

// ResolveSunshineStopLayout 获取上次部署的程序路径，即使文件已删除也能检查残留进程。
func ResolveSunshineStopLayout(ctx context.Context, runner CommandRunner, layout Layout, record InstallRecord) (Layout, bool, error) {
	if record.SunshineExecutable != "" {
		if !isValidSunshineExecutableName(record.SunshineExecutable) {
			return Layout{}, false, ErrRecordUntrusted
		}

		return layout.WithSunshineExecutable(record.SunshineExecutable), true, nil
	}

	if _, err := os.Lstat(layout.SunshineAppBundle()); errors.Is(err, os.ErrNotExist) {
		_, legacyPlistErr := os.Lstat(layout.SunshinePlist())
		hasPreviousInstall := record.Version != "" || record.AppBundlePath != "" || !record.InstalledAt.IsZero()

		if legacyPlistErr != nil && !errors.Is(legacyPlistErr, os.ErrNotExist) {
			return Layout{}, false, fmt.Errorf("无法读取旧 Sunshine 系统服务文件: %w", legacyPlistErr)
		}

		if record.SunshineUser != nil || legacyPlistErr == nil || (hasPreviousInstall && !record.IsSunshineSkipped) {
			return Layout{}, false, errors.New("无法核验旧 Sunshine 程序路径，请先恢复已安装的应用包")
		}

		return layout, false, nil
	} else if err != nil {
		return Layout{}, false, err
	}

	executable, err := ResolveSunshineExecutable(ctx, runner, layout.SunshineAppBundle())
	if err != nil {
		return Layout{}, false, err
	}

	return layout.WithSunshineExecutable(executable), true, nil
}

func isValidSunshineExecutableName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00")
}

// checkRegularFile 判断路径是否为普通文件，路径不存在返回 false。
func checkRegularFile(path string) (bool, error) {
	info, err := os.Stat(path)
	if err == nil {
		return info.Mode().IsRegular(), nil
	}

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	return false, err
}
