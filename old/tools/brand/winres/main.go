// 把 desklink.ico 生成为 Windows 资源目标文件，供桌面应用与安装器的 exe 内嵌图标
// 创建日期：2026-12-10
// 修改日期：2026-12-10

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tc-hib/winres"
)

// wailsWindowIconID 是 Wails v3 在 Windows 上加载窗口与托盘图标的资源编号。
const wailsWindowIconID = 3

// windowClassIconID 是 Wails v3 注册窗口类时按 IDI_APPLICATION 加载的资源编号。
const windowClassIconID = 32512

func main() {
	iconPath := flag.String("icon", "", "desklink.ico 路径")
	flag.Parse()

	if *iconPath == "" || flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "用法：winres -icon <desklink.ico> <输出目录>...")
		os.Exit(2)
	}

	if err := writeResourceObjects(*iconPath, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// writeResourceObjects 读取图标并为每个输出目录写入 amd64 与 arm64 的资源目标文件。
func writeResourceObjects(iconPath string, outputDirs []string) error {
	resources, err := buildIconResources(iconPath)
	if err != nil {
		return err
	}

	archs := map[string]winres.Arch{
		"amd64": winres.ArchAMD64,
		"arm64": winres.ArchARM64,
	}

	for _, outputDir := range outputDirs {
		for archName, arch := range archs {
			path := filepath.Join(outputDir, "rsrc_windows_"+archName+".syso")
			if err := writeResourceObject(resources, arch, path); err != nil {
				return err
			}
		}
	}

	return nil
}

// buildIconResources 用同一个图标登记窗口图标与窗口类图标两个资源编号。
func buildIconResources(iconPath string) (*winres.ResourceSet, error) {
	file, err := os.Open(iconPath)
	if err != nil {
		return nil, fmt.Errorf("打开图标失败: %w", err)
	}
	defer file.Close()

	icon, err := winres.LoadICO(file)
	if err != nil {
		return nil, fmt.Errorf("解析图标失败: %w", err)
	}

	resources := &winres.ResourceSet{}
	if err := resources.SetIcon(winres.ID(wailsWindowIconID), icon); err != nil {
		return nil, fmt.Errorf("登记窗口图标失败: %w", err)
	}

	if err := resources.SetIcon(winres.ID(windowClassIconID), icon); err != nil {
		return nil, fmt.Errorf("登记窗口类图标失败: %w", err)
	}

	return resources, nil
}

// writeResourceObject 按目标架构写入一个资源目标文件。
func writeResourceObject(resources *winres.ResourceSet, arch winres.Arch, path string) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("创建 %s 失败: %w", path, err)
	}

	writeErr := resources.WriteObject(file, arch)
	closeErr := file.Close()

	if writeErr != nil {
		return fmt.Errorf("写入 %s 失败: %w", path, writeErr)
	}

	if closeErr != nil {
		return fmt.Errorf("关闭 %s 失败: %w", path, closeErr)
	}

	return nil
}
