/**
 * 被控权限引导的界面状态：打开被控开关时检测权限、引导授权，授权完成后自动允许被控
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { reactive } from "vue";

import { toast } from "@/components";
import { PERMISSION_POLL_MS } from "@/constants";
import { setRemoteControlAllowed } from "@/store/modules/desk";
import { isHostReady, refreshPermissionStatus } from "@/store/modules/setup";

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

let isGuideChecking = false;

/**
 * 保存允许被控开关并提示结果，失败时由 setRemoteControlAllowed 回滚开关，这里只提示原因
 * @param isAllowed 是否允许
 */
async function applyRemoteControlAllowed(isAllowed: boolean): Promise<void> {
	try {
		await setRemoteControlAllowed(isAllowed);
	} catch (error) {
		const reason = error instanceof Error ? error.message : String(error);

		toast.error(`设置失败：${reason}`);

		return;
	}

	if (isAllowed) {
		toast.success("已允许本机被远程控制");
	} else {
		toast.info("已关闭被控，其他设备将无法连接本机");
	}
}

/**
 * 引导打开期间窗口重新获得焦点或页面回到前台时立即检测权限
 */
function handleGuideWakeUp(): void {
	if (document.visibilityState === "hidden") {
		return;
	}

	void checkPermissionGuide();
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
	if (!permissionGuideState.isOpen || isGuideChecking) {
		return;
	}

	isGuideChecking = true;

	try {
		await refreshPermissionStatus();
	} finally {
		isGuideChecking = false;
	}

	if (!permissionGuideState.isOpen || !isHostReady.value) {
		return;
	}

	const shouldAllow = permissionGuideState.pendingAllow;

	toast.success("可以被远程控制了");
	closePermissionGuide();

	if (shouldAllow) {
		await applyRemoteControlAllowed(true);
	}
}

/**
 * 只打开权限引导，不记录待允许的开关，授权完成后不修改被控开关
 */
export function openPermissionGuide(): void {
	permissionGuideState.isOpen = true;
	startGuideWatch();
	void checkPermissionGuide();
}

/**
 * 关闭权限引导并清除待允许标记，开关保持当前状态
 */
export function closePermissionGuide(): void {
	permissionGuideState.isOpen = false;
	permissionGuideState.pendingAllow = false;
	stopGuideWatch();
}

/**
 * 请求修改允许被控开关：关闭直接生效，打开时先检测权限，缺权限则不调用后台并打开引导
 * @param isAllowed 开关的目标状态
 */
export async function requestRemoteControlAllowed(isAllowed: boolean): Promise<void> {
	if (!isAllowed) {
		await applyRemoteControlAllowed(false);

		return;
	}

	await refreshPermissionStatus();

	if (isHostReady.value) {
		await applyRemoteControlAllowed(true);

		return;
	}

	permissionGuideState.pendingAllow = true;
	permissionGuideState.resetNonce += 1;
	permissionGuideState.isOpen = true;
	startGuideWatch();
}
