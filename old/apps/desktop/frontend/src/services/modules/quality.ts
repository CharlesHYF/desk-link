/**
 * 通过 Wails 绑定调用桌面 streaming.Service 并订阅画质事件的画质数据源
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import {
	QUALITY_BINDING_PREFIX,
	QUALITY_DIRECT_RESTORED_EVENT,
	QUALITY_OPTIONS_EVENT,
	QUALITY_RELAY_DOWNGRADED_EVENT,
} from "@/constants";

import type {
	DefaultPresetReqVO,
	DefaultQualityPreset,
	DeviceReqVO,
	DirectRestoredRespVO,
	InstallerEventHandler,
	InstallerUnsubscribe,
	QualityDataSource,
	QualityOptionsReqVO,
	QualityOptionsRespVO,
	RelayDowngradedRespVO,
	SaveQualitySelectionReqVO,
	SwitchDisplayReqVO,
} from "@/types";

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
 * 按方法名调用 streaming.Service
 * @param methodName 服务方法名，不含包路径前缀
 * @param args 方法参数
 */
async function callService<TResult>(methodName: string, ...args: unknown[]): Promise<TResult> {
	const runtime = await loadWailsRuntime();

	return await runtime.Call.ByName(`${QUALITY_BINDING_PREFIX}.${methodName}`, ...args) as TResult;
}

/**
 * 订阅一个 Wails 事件，运行时加载完成前取消订阅也有效
 * @param eventName 事件名
 * @param handler 事件载荷处理函数
 */
function subscribeEvent<TPayload>(eventName: string, handler: InstallerEventHandler<TPayload>): InstallerUnsubscribe {
	let isCancelled = false;
	let cancelSubscription: (() => void) | null = null;

	void loadWailsRuntime().then((runtime) => {
		if (isCancelled) {
			return;
		}

		cancelSubscription = runtime.Events.On(eventName, (event) => {
			handler(event.data as TPayload);
		});
	});

	return () => {
		isCancelled = true;

		if (cancelSubscription !== null) {
			cancelSubscription();
		}
	};
}

export const wailsQualityDataSource: QualityDataSource = {
	getQualityOptions(request: QualityOptionsReqVO) {
		return callService<QualityOptionsRespVO>("GetQualityOptions", request);
	},

	async stopWatchingHostInfo(request: DeviceReqVO) {
		await callService<void>("StopWatchingHostInfo", request);
	},

	saveQualitySelection(request: SaveQualitySelectionReqVO) {
		return callService<QualityOptionsRespVO>("SaveQualitySelection", request);
	},

	getDefaultPreset() {
		return callService<DefaultQualityPreset>("GetDefaultPreset");
	},

	async setDefaultPreset(request: DefaultPresetReqVO) {
		await callService<void>("SetDefaultPreset", request);
	},

	switchDisplay(request: SwitchDisplayReqVO) {
		return callService<QualityOptionsRespVO>("SwitchDisplay", request);
	},

	async restorePreset(request: DeviceReqVO) {
		await callService<void>("RestorePreset", request);
	},

	onQualityOptions(handler) {
		return subscribeEvent<QualityOptionsRespVO>(QUALITY_OPTIONS_EVENT, handler);
	},

	onRelayDowngraded(handler) {
		return subscribeEvent<RelayDowngradedRespVO>(QUALITY_RELAY_DOWNGRADED_EVENT, handler);
	},

	onDirectRestored(handler) {
		return subscribeEvent<DirectRestoredRespVO>(QUALITY_DIRECT_RESTORED_EVENT, handler);
	},
};
