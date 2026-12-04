/**
 * 函数式消息提示的调用入口
 * 创建日期：2026-10-13
 * 修改日期：2026-10-14
 */
import { createApp } from "vue";

import ChToast from "@/components/ChToast/index.vue";
import { closeToast, toastState } from "@/utils/toastStore";

import type { ToastOptions, ToastType } from "@/types";
import type { ToastRecord } from "@/utils/toastStore";

export interface ToastApi {
	(options: ToastOptions | string): () => void;
	info: (message: string) => () => void;
	success: (message: string) => () => void;
	warning: (message: string) => () => void;
	error: (message: string) => () => void;
}

const DEFAULT_DURATION_MS = 2600;

const MAX_VISIBLE_TOASTS = 4;

let sequence = 0;

let isHostMounted = false;

/**
 * 首次调用时在 body 下挂载提示容器
 */
function mountHost(): void {
	if (isHostMounted || typeof document === "undefined") {
		return;
	}

	isHostMounted = true;
	const container = document.createElement("div");
	document.body.appendChild(container);
	createApp(ChToast).mount(container);
}

/**
 * 显示一条提示，返回手动关闭函数
 * @param options 提示文案或配置
 */
function showToast(options: ToastOptions | string): () => void {
	const config: ToastOptions = typeof options === "string" ? {
		message: options,
	} : options;
	mountHost();
	sequence++;
	const duration = config.duration ?? DEFAULT_DURATION_MS;
	const record: ToastRecord = {
		id: sequence,
		message: config.message,
		type: config.type ?? "info",
		duration,
		remain: duration,
		startedAt: Date.now(),
		timer: null,
	};
	toastState.list.push(record);

	if (toastState.list.length > MAX_VISIBLE_TOASTS) {
		closeToast(toastState.list[0].id);
	}

	const stored = toastState.list[toastState.list.length - 1];

	if (duration > 0) {
		stored.timer = setTimeout(() => {
			closeToast(record.id);
		}, duration);
	}

	return () => closeToast(record.id);
}

/**
 * 创建指定类型的快捷调用
 * @param type 提示类型
 */
function createTypedToast(type: ToastType): (message: string) => () => void {
	return (message: string) => showToast({
		message,
		type,
	});
}

export const toast: ToastApi = Object.assign(showToast, {
	info: createTypedToast("info"),
	success: createTypedToast("success"),
	warning: createTypedToast("warning"),
	error: createTypedToast("error"),
});
