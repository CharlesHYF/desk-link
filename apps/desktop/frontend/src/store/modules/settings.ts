/**
 * 桌面设置的界面状态，读取、保存全量设置并选择文件接收目录
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { reactive } from "vue";

import { toast } from "@/components";
import { settingsDataSource } from "@/services";

import type { SettingsRespVO, SettingsSaveReqVO } from "@/types";

export interface SettingsState {
	settings: SettingsRespVO;
	isLoaded: boolean;
	errorMessage: string;
}

export const settingsState = reactive<SettingsState>({
	settings: {
		isOpenWindowAtLogin: false,
		isCloseToTray: true,
		language: "zh-CN",
		isPrivacyAutoOn: false,
		fileReceiveDir: "",
	},
	isLoaded: false,
	errorMessage: "",
});

/**
 * 取出错误的可读文案
 * @param error 捕获到的错误
 */
function getSettingsErrorText(error: unknown): string {
	if (error instanceof Error && error.message !== "") {
		return error.message;
	}

	return String(error);
}

/**
 * 读取全部设置并写入界面状态，失败时记录原因
 */
export async function loadSettings(): Promise<void> {
	try {
		settingsState.settings = await settingsDataSource.getSettings();
		settingsState.isLoaded = true;
		settingsState.errorMessage = "";
	} catch (error) {
		settingsState.errorMessage = getSettingsErrorText(error);
	}
}

/**
 * 保存设置：先把改动写入界面，失败时回滚界面值并提示错误原文
 * @param changes 需要修改的设置项，其余项沿用当前值
 */
export async function saveSettings(changes: Partial<SettingsSaveReqVO>): Promise<boolean> {
	const previousSettings = {
		...settingsState.settings,
	};
	const request: SettingsSaveReqVO = {
		...previousSettings,
		...changes,
	};

	settingsState.settings = request;

	try {
		settingsState.settings = await settingsDataSource.saveSettings(request);
	} catch (error) {
		settingsState.settings = previousSettings;
		toast.error(getSettingsErrorText(error));

		return false;
	}

	return true;
}

/**
 * 打开系统目录选择框并保存所选的文件接收目录，用户取消时不修改，失败时提示错误原文
 */
export async function chooseFileReceiveDir(): Promise<void> {
	let chosenDir = "";

	try {
		chosenDir = await settingsDataSource.chooseFileReceiveDir();
	} catch (error) {
		toast.error(getSettingsErrorText(error));

		return;
	}

	if (chosenDir === "") {
		return;
	}

	await saveSettings({
		fileReceiveDir: chosenDir,
	});
}
