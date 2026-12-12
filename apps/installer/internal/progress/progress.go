// 安装与卸载共用的步骤进度类型与步骤标题
// 创建日期：2026-12-04
// 修改日期：2026-12-12

package progress

// StepState 是一个步骤当前所处的状态。
type StepState string

// 步骤状态取值。
const (
	StateRunning    StepState = "running"
	StateDone       StepState = "done"
	StateFailed     StepState = "failed"
	StateSkipped    StepState = "skipped"
	StateRolledBack StepState = "rolled-back"
)

// 安装步骤 ID，stop-processes 与卸载共用。
const (
	StepCheckSpace          = "check-space"
	StepStopServices        = "stop-services"
	StepStopProcesses       = "stop-processes"
	StepCopyFiles           = "copy-files"
	StepCreateDataDir       = "create-data-dir"
	StepRegisterServices    = "register-services"
	StepAddFirewallRules    = "add-firewall-rules"
	StepWriteUninstallEntry = "write-uninstall-entry"
	StepCreateShortcuts     = "create-shortcuts"
	StepStartServices       = "start-services"
)

// 卸载步骤 ID。
const (
	StepRemoveServiceSunshine = "remove-service-sunshine"
	StepRemoveServiceCore     = "remove-service-core"
	StepRemoveFirewallRules   = "remove-firewall-rules"
	StepRemoveVirtualDisplay  = "remove-virtual-display"
	StepRemoveProgramFiles    = "remove-program-files"
	StepRemoveShortcuts       = "remove-shortcuts"
	StepRemoveUninstallEntry  = "remove-uninstall-entry"
	StepRemoveWebViewCache    = "remove-webview-cache"
	StepRemoveData            = "remove-data"
)

// Progress 是一次步骤进度事件。
type Progress struct {
	StepID  string
	Title   string
	State   StepState
	Percent int
	Message string
}

// Reporter 接收进度事件，由界面或日志实现。
type Reporter func(Progress)

// stepTitles 保存每个步骤 ID 对应的中文标题。
var stepTitles = map[string]string{
	StepCheckSpace:            "检查磁盘空间",
	StepStopServices:          "停止已有服务",
	StepStopProcesses:         "结束相关进程",
	StepCopyFiles:             "复制程序文件",
	StepCreateDataDir:         "创建数据目录",
	StepRegisterServices:      "注册后台服务",
	StepAddFirewallRules:      "添加防火墙规则",
	StepWriteUninstallEntry:   "写入卸载项",
	StepCreateShortcuts:       "创建快捷方式",
	StepStartServices:         "启动后台服务",
	StepRemoveServiceSunshine: "删除 Sunshine 服务",
	StepRemoveServiceCore:     "删除 DeskLink 服务",
	StepRemoveFirewallRules:   "删除防火墙规则",
	StepRemoveVirtualDisplay:  "卸载虚拟显示驱动",
	StepRemoveProgramFiles:    "删除程序文件",
	StepRemoveShortcuts:       "删除快捷方式",
	StepRemoveUninstallEntry:  "删除卸载项",
	StepRemoveWebViewCache:    "删除界面缓存",
	StepRemoveData:            "删除数据目录",
}

// InstallSteps 按执行顺序返回安装步骤 ID。
func InstallSteps() []string {
	return []string{
		StepCheckSpace,
		StepStopServices,
		StepStopProcesses,
		StepCopyFiles,
		StepCreateDataDir,
		StepRegisterServices,
		StepAddFirewallRules,
		StepWriteUninstallEntry,
		StepCreateShortcuts,
		StepStartServices,
	}
}

// UninstallSteps 按执行顺序返回卸载步骤 ID。
func UninstallSteps() []string {
	return []string{
		StepStopProcesses,
		StepRemoveServiceSunshine,
		StepRemoveServiceCore,
		StepRemoveFirewallRules,
		StepRemoveVirtualDisplay,
		StepRemoveProgramFiles,
		StepRemoveShortcuts,
		StepRemoveUninstallEntry,
		StepRemoveWebViewCache,
		StepRemoveData,
	}
}

// TitleOf 返回步骤 ID 的中文标题，未登记的 ID 原样返回。
func TitleOf(stepID string) string {
	title, isKnown := stepTitles[stepID]
	if !isKnown {
		return stepID
	}

	return title
}

// Noop 返回丢弃全部进度事件的 Reporter。
func Noop() Reporter {
	return func(Progress) {}
}
