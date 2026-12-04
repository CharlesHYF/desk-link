/**
 * 界面展示的设备、账号与本机数据，启动时从数据源读取一次
 * 创建日期：2026-12-04
 * 修改日期：2026-12-04
 */
import { reactive } from "vue";

import { deskDataSource, installerDataSource } from "@/services";
import { prototypeState } from "@/store/modules/prototype";

import type {
	DeskSnapshot,
	InstallerEventHandler,
	InstallerUnsubscribe,
	InstallFinishedRespVO,
	InstallInfoRespVO,
	InstallProgressRespVO,
	InstallReqVO,
	UninstallFinishedRespVO,
	UninstallInfoRespVO,
	UninstallReqVO,
	ValidateInstallDirReqVO,
	ValidateInstallDirRespVO,
} from "@/types";

export const deskData = reactive<DeskSnapshot>({
	account: {
		email: "",
		tailnetName: "",
	},
	localMachine: {
		name: "",
		os: "macos",
		lanIp: "",
		tailnetIp: "",
		connectCode: "",
		hasFixedPassword: false,
	},
	devices: [],
	connectionRecords: [],
	transfers: [],
	incomingFileNames: [],
	controller: {
		displayText: "",
		nativeResolution: "1080p",
		refreshHz: 60,
		hasHdrDisplay: false,
		decoderCodecs: [],
	},
	componentVersions: [],
	releaseNotes: [],
	installTasks: [],
	uninstallTasks: [],
});

/**
 * 从数据源读取界面数据，并用本机信息初始化连接码与固定密码状态
 */
export async function loadDeskData(): Promise<void> {
	const snapshot = await deskDataSource.loadSnapshot();

	Object.assign(deskData, snapshot);
	prototypeState.connectCode = snapshot.localMachine.connectCode;
	prototypeState.hasFixedPassword = snapshot.localMachine.hasFixedPassword;
}

/**
 * 读取安装信息：产品版本、默认目录、是否覆盖安装、所需空间与组件清单
 */
export function getInstallInfo(): Promise<InstallInfoRespVO> {
	return installerDataSource.getInstallInfo();
}

/**
 * 读取组件许可文本，组件 ID 为 product 时为产品许可全文
 * @param componentId 组件 ID
 */
export function getLicenseText(componentId: string): Promise<string> {
	return installerDataSource.getLicenseText(componentId);
}

/**
 * 校验安装目录并返回归一化路径与可用空间
 * @param request 待校验的目录
 */
export function validateInstallDir(request: ValidateInstallDirReqVO): Promise<ValidateInstallDirRespVO> {
	return installerDataSource.validateInstallDir(request);
}

/**
 * 打开目录选择对话框，用户取消时返回空字符串
 */
export function browseInstallDir(): Promise<string> {
	return installerDataSource.browseInstallDir();
}

/**
 * 开始安装，进度与结果经订阅函数推送
 * @param request 安装目录与桌面快捷方式选项
 */
export function startInstall(request: InstallReqVO): Promise<void> {
	return installerDataSource.install(request);
}

/**
 * 订阅安装进度事件
 * @param handler 进度处理函数
 */
export function subscribeInstallProgress(handler: InstallerEventHandler<InstallProgressRespVO>): InstallerUnsubscribe {
	return installerDataSource.onInstallProgress(handler);
}

/**
 * 订阅安装结束事件
 * @param handler 结束处理函数
 */
export function subscribeInstallFinished(handler: InstallerEventHandler<InstallFinishedRespVO>): InstallerUnsubscribe {
	return installerDataSource.onInstallFinished(handler);
}

/**
 * 以普通权限启动已安装的 DeskLink 桌面应用
 */
export function launchDesktop(): Promise<void> {
	return installerDataSource.launchDesktop();
}

/**
 * 读取卸载信息：安装目录与是否有正在进行的远程会话
 */
export function getUninstallInfo(): Promise<UninstallInfoRespVO> {
	return installerDataSource.getUninstallInfo();
}

/**
 * 开始卸载，进度与结果经订阅函数推送
 * @param request 是否保留用户数据
 */
export function startUninstall(request: UninstallReqVO): Promise<void> {
	return installerDataSource.uninstall(request);
}

/**
 * 订阅卸载进度事件
 * @param handler 进度处理函数
 */
export function subscribeUninstallProgress(handler: InstallerEventHandler<InstallProgressRespVO>): InstallerUnsubscribe {
	return installerDataSource.onUninstallProgress(handler);
}

/**
 * 订阅卸载结束事件
 * @param handler 结束处理函数
 */
export function subscribeUninstallFinished(handler: InstallerEventHandler<UninstallFinishedRespVO>): InstallerUnsubscribe {
	return installerDataSource.onUninstallFinished(handler);
}

/**
 * 退出安装器窗口
 */
export function quitInstaller(): Promise<void> {
	return installerDataSource.quit();
}
