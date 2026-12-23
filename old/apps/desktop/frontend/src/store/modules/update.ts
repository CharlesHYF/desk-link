/**
 * 自动更新状态与检查、下载安装、自动检查开关操作的界面状态
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { computed, reactive } from "vue";

import { updateDataSource } from "@/services";

import type { UpdateStage, UpdateStatusRespVO, UpdateUnsubscribe } from "@/types";

export interface UpdateViewState {
	status: UpdateStatusRespVO;
	isChecking: boolean;
	actionError: string;
}

const NEW_VERSION_STAGES = new Set<UpdateStage>([
	"available",
	"downloading",
	"waiting-session",
	"installing",
	"failed",
]);

export const updateState = reactive<UpdateViewState>({
	status: {
		state: "idle",
		currentVersion: "",
		latestVersion: "",
		releaseNotes: "",
		releaseUrl: "",
		downloadedBytes: 0,
		totalBytes: 0,
		lastCheckedAt: "",
		isAutoCheckEnabled: true,
		message: "",
		errorMessage: "",
		installResultMessage: "",
		isInstallResultFailed: false,
	},
	isChecking: false,
	actionError: "",
});

let stopWatching: UpdateUnsubscribe | null = null;

/**
 * 已发现新版本且流程尚未结束时，界面右上角显示新版本入口
 */
export const hasNewVersion = computed(() => {
	return NEW_VERSION_STAGES.has(updateState.status.state) && updateState.status.latestVersion !== "";
});

/**
 * 下载进度百分比，总大小未知时为 0
 */
export const updateDownloadPercent = computed(() => {
	const { downloadedBytes, totalBytes } = updateState.status;

	if (totalBytes <= 0) {
		return 0;
	}

	return Math.min(100, Math.floor(downloadedBytes * 100 / totalBytes));
});

/**
 * 从错误对象取出给用户看的文案
 * @param error 捕获到的错误
 */
function getErrorText(error: unknown): string {
	if (error instanceof Error && error.message !== "") {
		return error.message;
	}

	return String(error);
}

/**
 * 查询当前更新状态并写入界面状态
 */
export async function loadUpdateStatus(): Promise<void> {
	try {
		updateState.status = await updateDataSource.getStatus();
	} catch (error) {
		updateState.actionError = getErrorText(error);
	}
}

/**
 * 读取一次状态并订阅 update:status 事件，重复调用只订阅一次
 * @returns 取消订阅函数
 */
export function startUpdateWatch(): UpdateUnsubscribe {
	if (stopWatching === null) {
		const cancelSubscription = updateDataSource.onStatusChanged((status) => {
			updateState.status = status;
		});

		stopWatching = () => {
			cancelSubscription();
			stopWatching = null;
		};

		void loadUpdateStatus();
	}

	return stopWatching;
}

/**
 * 立即检查一次更新，失败时记录文案并重新读取状态
 */
export async function checkUpdateNow(): Promise<void> {
	if (updateState.isChecking) {
		return;
	}

	updateState.isChecking = true;
	updateState.actionError = "";

	try {
		updateState.status = await updateDataSource.checkNow();
	} catch (error) {
		updateState.actionError = getErrorText(error);
		await loadUpdateStatus();
	} finally {
		updateState.isChecking = false;
	}
}

/**
 * 下载并安装已发现的新版本，会话进行中时下载后等待会话结束再安装
 */
export async function startUpdateInstall(): Promise<void> {
	updateState.actionError = "";

	try {
		await updateDataSource.startUpdate();
	} catch (error) {
		updateState.actionError = getErrorText(error);
	}
}

/**
 * 修改自动检查开关，保存失败时记录文案并恢复为后端的实际值
 * @param isEnabled 是否每 24 小时自动检查
 */
export async function changeAutoCheck(isEnabled: boolean): Promise<void> {
	updateState.actionError = "";
	updateState.status.isAutoCheckEnabled = isEnabled;

	try {
		await updateDataSource.setAutoCheck(isEnabled);
	} catch (error) {
		updateState.actionError = getErrorText(error);
		await loadUpdateStatus();
	}
}
