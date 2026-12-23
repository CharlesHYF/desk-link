// macOS 部署的服务标签常量与公共错误定义
// 创建日期：2026-12-04
// 修改日期：2026-12-07

// Package macdeploy 描述 DeskLink 在 macOS 上的部署布局，并提供 plist 生成、部署状态查询、安装记录与暂停监视标记。
package macdeploy

import "errors"

const (
	// CoreLabel 是 desk-link 后台服务的 LaunchDaemon 标签。
	CoreLabel = "com.desklink.core"

	// SunshineLabel 是 DeskLink 自有 Sunshine 实例的 LaunchDaemon 标签。
	SunshineLabel = "com.desklink.sunshine"

	// AppBundleID 是 DeskLink.app 的应用标识。
	AppBundleID = "com.desklink.app"

	// PrivacyLabel 是防窥辅助程序预留的标签，清理时一并处理。
	PrivacyLabel = "com.desklink.privacy"

	// SunshineBundleRelativePath 是完整 Sunshine.app 在 DeskLink.app 内的相对路径。
	SunshineBundleRelativePath = "Contents/Resources/Sunshine.app"

	// SunshineExecutableName 是 Sunshine.app 的 Contents/MacOS 下的可执行文件名，未经上游安装包核实，见 docs/notes.md。
	SunshineExecutableName = "sunshine"
)

// 以下错误供调用方用 errors.Is 判断。
var (
	// ErrPathInvalid 表示路径不是 DeskLink 自己的路径，清理逻辑不得处理。
	ErrPathInvalid = errors.New("路径不属于 DeskLink")

	// ErrNotDeployed 表示后台服务尚未部署。
	ErrNotDeployed = errors.New("后台服务未部署")

	// ErrRecordMissing 表示安装记录文件不存在。
	ErrRecordMissing = errors.New("安装记录不存在")
)
