/**
 * macOS 部署状态、系统权限状态与部署进度的界面状态
 * 创建日期：2026-12-04
 * 修改日期：2026-12-06
 */
import { computed, reactive } from "vue";

import { deskSetupSource } from "@/services";

import type {
	DeployStatusRespVO,
	PermissionKind,
	PermissionState,
	PermissionStatusRespVO,
} from "@/types";

export interface SetupState {
	deployStatus: DeployStatusRespVO;
	permissionStatus: PermissionStatusRespVO;
	isDeploying: boolean;
	deployError: string;
	permissionError: string;
	isServiceUpdateOpen: boolean;
	isReauthOpen: boolean;
}

export const setupState = reactive<SetupState>({
	deployStatus: {
		state: "unsupported",
		appVersion: "",
		serviceVersion: "",
		message: "",
	},
	permissionStatus: {
		screenRecording: "not-required",
		accessibility: "not-required",
		isReauthRequired: false,
		settingsEntryName: "DeskLink",
	},
	isDeploying: false,
	deployError: "",
	permissionError: "",
	isServiceUpdateOpen: false,
	isReauthOpen: false,
});

/**
 * 两项权限都是已授权或无需授权时，本机可以被远程控制
 */
export const isHostReady = computed(() => {
	return isPermissionPassed(setupState.permissionStatus.screenRecording) && isPermissionPassed(setupState.permissionStatus.accessibility);
});

/**
 * 判断单项权限是否满足被控要求
 * @param state 权限状态
 */
function isPermissionPassed(state: PermissionState): boolean {
	return state === "granted" || state === "not-required";
}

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
 * 查询部署状态并写入界面状态
 */
export async function loadDeployStatus(): Promise<void> {
	try {
		setupState.deployStatus = await deskSetupSource.getDeployStatus();
	} catch (error) {
		setupState.deployError = getErrorText(error);
	}
}

/**
 * 触发管理员授权部署，成功后更新部署状态，失败或取消时记录错误文案
 */
export async function runDeploy(): Promise<void> {
	if (setupState.isDeploying) {
		return;
	}

	setupState.isDeploying = true;
	setupState.deployError = "";

	try {
		setupState.deployStatus = await deskSetupSource.deploy();
	} catch (error) {
		setupState.deployError = getErrorText(error);
	} finally {
		setupState.isDeploying = false;
	}
}

/**
 * 重新检测两项系统权限与是否需要重新授权
 */
export async function refreshPermissionStatus(): Promise<void> {
	try {
		setupState.permissionStatus = await deskSetupSource.getPermissionStatus();
		setupState.permissionError = "";
	} catch (error) {
		setupState.permissionError = getErrorText(error);
	}
}

/**
 * 打开系统设置中对应权限的页面
 * @param kind 权限类型
 */
export async function openPermissionSettings(kind: PermissionKind): Promise<void> {
	try {
		await deskSetupSource.openPermissionSettings({
			kind,
		});
		setupState.permissionError = "";
	} catch (error) {
		setupState.permissionError = getErrorText(error);
	}
}

/**
 * 确认已知晓更新后需要重新授权，成功后重新检测权限状态
 */
export async function acknowledgeReauth(): Promise<void> {
	try {
		await deskSetupSource.acknowledgeReauth();
		setupState.permissionError = "";
	} catch (error) {
		setupState.permissionError = getErrorText(error);

		return;
	}

	await refreshPermissionStatus();
}
