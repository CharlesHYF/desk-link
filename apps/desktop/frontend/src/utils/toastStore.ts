/**
 * 消息提示列表的共享状态与计时控制
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import { reactive } from "vue";

import type { ToastType } from "@/types";

export interface ToastRecord {
	id: number;
	message: string;
	type: ToastType;
	duration: number;
	remain: number;
	startedAt: number;
	timer: ReturnType<typeof setTimeout> | null;
}

const MIN_RESUME_MS = 400;

export const toastState = reactive({
	list: [] as ToastRecord[],
});

/**
 * 关闭指定提示
 * @param toastId 提示编号
 */
export function closeToast(toastId: number): void {
	const index = toastState.list.findIndex((record) => record.id === toastId);

	if (index < 0) {
		return;
	}

	const record = toastState.list[index];

	if (record.timer !== null) {
		clearTimeout(record.timer);
	}

	toastState.list.splice(index, 1);
}

/**
 * 悬停时暂停自动关闭计时
 * @param record 提示记录
 */
export function pauseToast(record: ToastRecord): void {
	if (record.timer === null) {
		return;
	}

	clearTimeout(record.timer);
	record.timer = null;
	record.remain -= Date.now() - record.startedAt;
}

/**
 * 移出时恢复自动关闭计时
 * @param record 提示记录
 */
export function resumeToast(record: ToastRecord): void {
	if (record.duration <= 0 || record.timer !== null) {
		return;
	}

	record.startedAt = Date.now();
	record.timer = setTimeout(() => {
		closeToast(record.id);
	}, Math.max(MIN_RESUME_MS, record.remain));
}
