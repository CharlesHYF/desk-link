// 桌面应用单实例配置，重复启动时由已运行的实例打开主窗口
// 创建日期：2026-12-10
// 修改日期：2026-12-10

package main

import (
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/CharlesHYF/desk-link/apps/desktop/internal/presence"
	"github.com/CharlesHYF/desk-link/packages/core/updater"
)

// desktopInstanceID 是桌面应用的单实例标识，与 macOS 应用包的 Bundle ID 一致。
const desktopInstanceID = "com.desklink.app"

// buildSingleInstanceOptions 组装单实例配置，更新后的重新打开返回 nil，避免旧实例尚未退出时新实例被拦下。
// 第二次启动不带后台参数时，通过 schedule 在主线程调用 openMainWindow。
func buildSingleInstanceOptions(launchArguments []string, schedule func(func()), openMainWindow func()) *application.SingleInstanceOptions {
	if slices.Contains(launchArguments, updater.MaintenanceRelaunchArgument) {
		return nil
	}

	return &application.SingleInstanceOptions{
		UniqueID: desktopInstanceID,
		OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
			if !shouldOpenForSecondInstance(data.Args) {
				return
			}

			schedule(openMainWindow)
		},
	}
}

// shouldOpenForSecondInstance 判断第二次启动是否需要打开主窗口，args 第一项是程序路径，登录项的后台启动不打开。
func shouldOpenForSecondInstance(args []string) bool {
	if len(args) == 0 {
		return true
	}

	return !presence.ParseBackgroundArg(args[1:])
}
