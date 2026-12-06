/**
 * 自动更新状态与更新数据源的类型
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */

export type UpdateStage = "idle" | "checking" | "available" | "downloading" | "waiting-session" | "installing" | "failed";

export interface UpdateStatusRespVO {
	state: UpdateStage;
	currentVersion: string;
	latestVersion: string;
	releaseNotes: string;
	releaseUrl: string;
	downloadedBytes: number;
	totalBytes: number;
	lastCheckedAt: string;
	isAutoCheckEnabled: boolean;
	message: string;
	errorMessage: string;
	installResultMessage: string;
	isInstallResultFailed: boolean;
}

export type UpdateStatusHandler = (status: UpdateStatusRespVO) => void;

export type UpdateUnsubscribe = () => void;

/**
 * 更新数据来源，Wails 中调用 update.Service，浏览器预览用模拟数据
 */
export interface UpdateDataSource {
	getStatus(): Promise<UpdateStatusRespVO>;
	checkNow(): Promise<UpdateStatusRespVO>;
	startUpdate(): Promise<void>;
	setAutoCheck(isEnabled: boolean): Promise<void>;
	onStatusChanged(handler: UpdateStatusHandler): UpdateUnsubscribe;
}
