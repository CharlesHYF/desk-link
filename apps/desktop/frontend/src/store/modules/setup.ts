/**
 * macOS 部署状态、系统权限状态与部署进度的界面状态
 * 创建日期：2026-12-04
 * 修改日期：2026-12-10
 */
import { computed, reactive } from "vue";

import { deskSetupSource } from "@/services";

import type {
	DeployStatusRespVO,
	PermissionCheckAction,
	PermissionKind,
	PermissionStatusRespVO,
} from "@/types";

export interface SetupState {
	deployStatus: DeployStatusRespVO;
	permissionStatus: PermissionStatusRespVO;
	isDeploying: boolean;
	isPermissionActionPending: boolean;
	isAwaitingPermissionGrant: boolean;
	deployError: string;
	runtimeRecoveryMessage: string;
	permissionError: string;
	isServiceUpdateOpen: boolean;
	isReauthOpen: boolean;
}

const UNKNOWN_PERMISSION = {
	status: "unknown",
	isRequired: false,
	isVerifiable: false,
	isRequestable: false,
	settingsEntryName: "Sunshine",
} as const;

const UNKNOWN_PERMISSIONS: PermissionStatusRespVO = {
	screenRecording: UNKNOWN_PERMISSION,
	input: UNKNOWN_PERMISSION,
	checkStatus: "unavailable",
	isHostReady: false,
	isRestartRequired: false,
	isReauthRequired: false,
};

let permissionRequestVersion = 0;
let permissionActionError = "";

export const setupState = reactive<SetupState>({
	deployStatus: {
		state: "unsupported",
		appVersion: "",
		serviceVersion: "",
		message: "",
	},
	permissionStatus: UNKNOWN_PERMISSIONS,
	isDeploying: false,
	isPermissionActionPending: false,
	isAwaitingPermissionGrant: false,
	deployError: "",
	runtimeRecoveryMessage: "",
	permissionError: "",
	isServiceUpdateOpen: false,
	isReauthOpen: false,
});

/**
 * 两项权限都是已授权或无需授权时，本机可以被远程控制
 */
export const isHostReady = computed(() => setupState.permissionStatus.isHostReady);

/**
 * 是否有必需且可验证的权限仍为未授权或尚未申请
 */
export const hasMissingPermission = computed(() => {
	for (const item of [setupState.permissionStatus.screenRecording, setupState.permissionStatus.input]) {
		if (!item.isRequired || !item.isVerifiable) {
			continue;
		}

		if (item.status === "missing" || item.status === "not-determined") {
			return true;
		}
	}

	return false;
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

// 同步明确打开的恢复提示，收到成功状态时清除上一次失败。
export function startRuntimeRecoveryWatch(): () => void {
	return deskSetupSource.watchRuntimeRecovery((status) => {
		setupState.runtimeRecoveryMessage = status.message;
	});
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
		const status = await deskSetupSource.deploy();
		setupState.deployStatus = status;

		if (status.state === "stopped" || status.state === "not-deployed" || status.state === "outdated") {
			setupState.deployError = status.message || "无法确认后台服务已就绪";
		}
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
	permissionRequestVersion += 1;
	const requestVersion = permissionRequestVersion;

	try {
		const status = await deskSetupSource.getPermissionStatus();

		if (requestVersion === permissionRequestVersion) {
			setupState.permissionStatus = status;

			if (setupState.permissionError !== permissionActionError) {
				setupState.permissionError = "";
			}
		}
	} catch (error) {
		if (requestVersion === permissionRequestVersion) {
			setupState.permissionStatus = UNKNOWN_PERMISSIONS;
			setupState.permissionError = getErrorText(error);
		}
	}
}

/**
 * 启动或结束临时检查，或重新启动 Sunshine
 */
export async function updatePermissionCheck(action: PermissionCheckAction): Promise<void> {
	if (action === "cancel") {
		try {
			await deskSetupSource.updatePermissionCheck({
				action,
			});
		} catch (error) {
			permissionActionError = getErrorText(error);
			setupState.permissionError = permissionActionError;
		}

		return;
	}

	if (setupState.isPermissionActionPending) {
		return;
	}

	setupState.isPermissionActionPending = true;

	try {
		await deskSetupSource.updatePermissionCheck({
			action,
		});
		permissionActionError = "";
		setupState.permissionError = "";
		await refreshPermissionStatus();
	} catch (error) {
		permissionActionError = getErrorText(error);
		setupState.permissionError = permissionActionError;
	} finally {
		setupState.isPermissionActionPending = false;
	}
}

/**
 * 打开系统设置中对应权限的页面
 * @param kind 权限类型
 */
export async function openPermissionSettings(kind: PermissionKind): Promise<void> {
	if (setupState.isPermissionActionPending) {
		return;
	}

	setupState.isPermissionActionPending = true;

	try {
		await deskSetupSource.openPermissionSettings({
			kind,
		});
		setupState.isAwaitingPermissionGrant = true;
		permissionActionError = "";
		setupState.permissionError = "";
		await refreshPermissionStatus();
	} catch (error) {
		permissionActionError = getErrorText(error);
		setupState.permissionError = permissionActionError;
	} finally {
		setupState.isPermissionActionPending = false;
	}
}

/**
 * 去系统设置授权后回到窗口时重启 Sunshine 复查，每次去系统设置只复查一次
 * 运行中的 Sunshine 读不到之后授予的权限，只有新进程能读到授权结果
 */
export async function recheckPermissionsAfterSettings(): Promise<void> {
	if (!setupState.isAwaitingPermissionGrant) {
		return;
	}

	setupState.isAwaitingPermissionGrant = false;
	await refreshPermissionStatus();

	if (hasMissingPermission.value) {
		await updatePermissionCheck("restart");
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
