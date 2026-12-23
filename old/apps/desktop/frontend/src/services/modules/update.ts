/**
 * 通过 Wails 绑定调用桌面 update.Service 并订阅 update:status 事件的更新数据源
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { UPDATE_BINDING_PREFIX, UPDATE_STATUS_EVENT } from "@/constants";

import type { UpdateDataSource, UpdateStatusRespVO } from "@/types";

type WailsRuntime = typeof import("@wailsio/runtime");

let wailsRuntimePromise: Promise<WailsRuntime> | null = null;

/**
 * 首次使用时才加载 Wails 运行时，浏览器开发模式与单元测试不会启动它的轮询定时器
 */
function loadWailsRuntime(): Promise<WailsRuntime> {
	if (wailsRuntimePromise === null) {
		wailsRuntimePromise = import("@wailsio/runtime");
	}

	return wailsRuntimePromise;
}

/**
 * 按方法名调用 update.Service
 * @param methodName 服务方法名，不含包路径前缀
 * @param args 方法参数
 */
async function callService<TResult>(methodName: string, ...args: unknown[]): Promise<TResult> {
	const runtime = await loadWailsRuntime();

	return await runtime.Call.ByName(`${UPDATE_BINDING_PREFIX}.${methodName}`, ...args) as TResult;
}

export const wailsUpdateDataSource: UpdateDataSource = {
	getStatus() {
		return callService<UpdateStatusRespVO>("GetUpdateStatus");
	},

	checkNow() {
		return callService<UpdateStatusRespVO>("CheckUpdate");
	},

	async startUpdate() {
		await callService<void>("StartUpdate");
	},

	async setAutoCheck(isEnabled: boolean) {
		await callService<void>("SetAutoCheck", isEnabled);
	},

	onStatusChanged(handler) {
		let isCancelled = false;
		let cancelSubscription: (() => void) | null = null;

		void loadWailsRuntime().then((runtime) => {
			if (isCancelled) {
				return;
			}

			cancelSubscription = runtime.Events.On(UPDATE_STATUS_EVENT, (event) => {
				handler(event.data as UpdateStatusRespVO);
			});
		});

		return () => {
			isCancelled = true;

			if (cancelSubscription !== null) {
				cancelSubscription();
			}
		};
	},
};
