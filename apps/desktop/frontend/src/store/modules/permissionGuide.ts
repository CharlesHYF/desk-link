/**
 * 被控权限引导的界面状态：打开被控开关时检测权限、引导授权，授权完成后自动允许被控
 * 创建日期：2026-12-08
 * 修改日期：2026-12-10
 */
import { reactive } from "vue";

import { toast } from "@/components";
import { PERMISSION_POLL_MS } from "@/constants";
import { setRemoteControlAllowed } from "@/store/modules/desk";
import { isHostReady, recheckPermissionsAfterSettings, refreshPermissionStatus, setupState, updatePermissionCheck } from "@/store/modules/setup";

export interface PermissionGuideState {
	isOpen: boolean;
	pendingAllow: boolean;
	resetNonce: number;
}

export const permissionGuideState = reactive<PermissionGuideState>({
	isOpen: false,
	pendingAllow: false,
	resetNonce: 0,
});

let guidePollTimer: ReturnType<typeof setInterval> | null = null;

let remoteControlIntentVersion = 0;
let checkingIntentVersion: number | null = null;
let remoteControlSave: Promise<void> = Promise.resolve();

/**
 * 引导打开期间窗口重新获得焦点或页面回到前台时，去过系统设置则先重启 Sunshine 复查，再检测权限
 */
function handleGuideWakeUp(): void {
	if (document.visibilityState === "hidden") {
		return;
	}

	void recheckPermissionsAfterSettings().finally(() => {
		void checkPermissionGuide();
	});
}

/**
 * 开始轮询权限并监听窗口焦点，重复调用时不重复登记
 */
function startGuideWatch(): void {
	if (guidePollTimer !== null) {
		return;
	}

	guidePollTimer = setInterval(() => {
		void checkPermissionGuide();
	}, PERMISSION_POLL_MS);
	window.addEventListener("focus", handleGuideWakeUp);
	document.addEventListener("visibilitychange", handleGuideWakeUp);
}

/**
 * 停止轮询权限并取消窗口焦点监听
 */
function stopGuideWatch(): void {
	if (guidePollTimer === null) {
		return;
	}

	clearInterval(guidePollTimer);
	guidePollTimer = null;
	window.removeEventListener("focus", handleGuideWakeUp);
	document.removeEventListener("visibilitychange", handleGuideWakeUp);
}

/**
 * 检测权限，两项都通过后提示可以被控，有待允许的开关时自动允许，然后关闭引导
 */
export async function checkPermissionGuide(): Promise<void> {
	const intentVersion = remoteControlIntentVersion;
	if (!permissionGuideState.isOpen || checkingIntentVersion === intentVersion) {
		return;
	}

	checkingIntentVersion = intentVersion;

	try {
		await refreshPermissionStatus();

		if (intentVersion !== remoteControlIntentVersion || !permissionGuideState.isOpen || !isHostReady.value) {
			return;
		}

		toast.success("可以被远程控制了");

		if (permissionGuideState.pendingAllow) {
			await applyRemoteControlAllowed(true, intentVersion);
		}

		if (intentVersion === remoteControlIntentVersion) {
			closePermissionGuide();
		}
	} finally {
		if (checkingIntentVersion === intentVersion) {
			checkingIntentVersion = null;
		}
	}
}

/**
 * 手动打开权限引导，授权完成后保持被控开关
 */
export function openPermissionGuide(): void {
	remoteControlIntentVersion += 1;
	permissionGuideState.pendingAllow = false;
	permissionGuideState.isOpen = true;
	startGuideWatch();
	void checkPermissionGuide();
}

/**
 * 关闭权限引导并使未完成的申请失效
 */
export function closePermissionGuide(): void {
	remoteControlIntentVersion += 1;

	const wasOpen = permissionGuideState.isOpen;
	permissionGuideState.isOpen = false;
	permissionGuideState.pendingAllow = false;
	stopGuideWatch();

	if (wasOpen && setupState.permissionStatus.checkStatus !== "not-required") {
		void updatePermissionCheck("cancel");
	}
}

/**
 * 请求修改被控开关，打开前查询权限并进入引导
 */
export async function requestRemoteControlAllowed(isAllowed: boolean): Promise<void> {
	if (!isAllowed) {
		closePermissionGuide();
		await applyRemoteControlAllowed(false, remoteControlIntentVersion);

		return;
	}

	remoteControlIntentVersion += 1;
	const intentVersion = remoteControlIntentVersion;
	permissionGuideState.pendingAllow = false;
	stopGuideWatch();

	await refreshPermissionStatus();
	if (intentVersion !== remoteControlIntentVersion) {
		return;
	}

	if (isHostReady.value) {
		await applyRemoteControlAllowed(true, intentVersion);

		if (intentVersion === remoteControlIntentVersion && permissionGuideState.isOpen) {
			closePermissionGuide();
		}

		return;
	}

	permissionGuideState.pendingAllow = true;
	permissionGuideState.resetNonce += 1;
	permissionGuideState.isOpen = true;
	startGuideWatch();
}

/**
 * 按意图顺序保存被控开关，跳过已经失效的开启操作
 */
function applyRemoteControlAllowed(isAllowed: boolean, intentVersion: number): Promise<void> {
	remoteControlSave = remoteControlSave.then(async () => {
		if (isAllowed && intentVersion !== remoteControlIntentVersion) {
			return;
		}

		try {
			await setRemoteControlAllowed(isAllowed);
		} catch (error) {
			if (intentVersion === remoteControlIntentVersion) {
				const reason = error instanceof Error ? error.message : String(error);

				toast.error(`设置失败：${reason}`);
			}

			return;
		}

		if (intentVersion !== remoteControlIntentVersion) {
			return;
		}

		if (isAllowed) {
			toast.success("已允许本机被远程控制");
		} else {
			toast.info("已关闭被控，其他设备将无法连接本机");
		}
	});

	return remoteControlSave;
}
