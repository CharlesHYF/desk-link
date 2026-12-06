// 卸载程序从安装目录复制到临时目录再运行所需的路径判断与文件复制
// 创建日期：2026-12-04
// 修改日期：2026-12-04

package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/CharlesHYF/desk-link/apps/installer/internal/layout"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/setup"
	"github.com/CharlesHYF/desk-link/apps/installer/internal/winsys"
)

// 临时副本的命名与权限。
const (
	tempCopyNamePattern = "DeskLink-Uninstall-%d.exe"
	tempCopyMode        = 0o700
)

// IsInsideInstallDir 判断卸载程序自身路径是否位于安装目录之内。
func IsInsideInstallDir(selfExePath string, installDir string) bool {
	return winsys.IsPathUnderDir(selfExePath, installDir)
}

// ResolveSelfInstallDir 返回卸载程序所属的安装目录：优先取卸载项登记的目录，没有登记时取自身所在目录并要求存在安装标记。
func ResolveSelfInstallDir(registry winsys.RegistryController, selfExePath string) (string, bool) {
	existing, isFound, err := setup.DetectExisting(registry)
	if err == nil && isFound {
		return existing.InstallDir, true
	}

	selfDir := filepath.Dir(selfExePath)
	if _, statErr := os.Stat(filepath.Join(selfDir, layout.InstallMarkerFile)); statErr == nil {
		return selfDir, true
	}

	return "", false
}

// BuildTempCopyPath 返回临时目录下卸载程序副本的路径，文件名带进程号避免多次卸载互相覆盖。
func BuildTempCopyPath(tempDir string, processID int) string {
	return filepath.Join(tempDir, fmt.Sprintf(tempCopyNamePattern, processID))
}

// CopySelfToTemp 把卸载程序复制到临时目录并返回副本路径，已有同名副本时覆盖。
func CopySelfToTemp(selfExePath string, tempDir string, processID int) (string, error) {
	targetPath := BuildTempCopyPath(tempDir, processID)

	source, err := os.Open(selfExePath)
	if err != nil {
		return "", fmt.Errorf("读取卸载程序 %s 失败: %w", selfExePath, err)
	}
	defer func() { _ = source.Close() }()

	target, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, tempCopyMode)
	if err != nil {
		return "", fmt.Errorf("创建临时副本 %s 失败: %w", targetPath, err)
	}

	_, copyErr := io.Copy(target, source)
	closeErr := target.Close()

	if copyErr != nil {
		return "", fmt.Errorf("写入临时副本 %s 失败: %w", targetPath, copyErr)
	}

	if closeErr != nil {
		return "", fmt.Errorf("写入临时副本 %s 失败: %w", targetPath, closeErr)
	}

	return targetPath, nil
}
