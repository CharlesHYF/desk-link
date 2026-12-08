/**
 * 每台设备的画质可选项、默认档位、中继降档提示与恢复按钮状态，以及对应的读取、保存和订阅动作
 * 创建日期：2026-12-07
 * 修改日期：2026-12-08
 */
import { reactive, watch } from "vue";

import { qualityDataSource } from "@/services";
import { prototypeState } from "@/store/modules/prototype";

import type {
	DefaultQualityPreset,
	DeviceQualityState,
	DirectRestoredRespVO,
	InstallerUnsubscribe,
	QualityOptionsRespVO,
	QualitySelectionRespVO,
	RelayDowngradedRespVO,
} from "@/types";

export interface QualityViewState {
	devices: Record<string, DeviceQualityState>;
	defaultPreset: DefaultQualityPreset;
	defaultPresetError: string;
}

const DEFAULT_PRESET_FALLBACK: DefaultQualityPreset = "balanced";

export const qualityState = reactive<QualityViewState>({
	devices: {},
	defaultPreset: DEFAULT_PRESET_FALLBACK,
	defaultPresetError: "",
});

const EMPTY_DEVICE_STATE: DeviceQualityState = {
	options: null,
	isLoading: false,
	errorMessage: "",
	isRelayLocked: false,
	relayMessage: "",
	restorePreset: "",
};

const deviceWatchCounts = new Map<string, number>();

let eventWatchCount = 0;

let cancelEventWatchers: InstallerUnsubscribe[] = [];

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
 * 获取设备的画质状态，没有记录时创建一条空记录
 * @param deviceId 设备编号
 */
function ensureDeviceState(deviceId: string): DeviceQualityState {
	if (!qualityState.devices[deviceId]) {
		qualityState.devices[deviceId] = {
			...EMPTY_DEVICE_STATE,
		};
	}

	return qualityState.devices[deviceId];
}

/**
 * 获取设备的画质状态，没有记录时返回空状态，不修改全局状态，可在模板与计算属性中调用
 * @param deviceId 设备编号
 */
export function getDeviceQuality(deviceId: string): DeviceQualityState {
	return qualityState.devices[deviceId] ?? EMPTY_DEVICE_STATE;
}

/**
 * 记录设备最新的画质可选项并清除错误
 * @param options 被控端返回的画质可选项
 */
function applyQualityOptions(options: QualityOptionsRespVO): void {
	const deviceState = ensureDeviceState(options.deviceId);

	deviceState.options = options;
	deviceState.errorMessage = "";
}

/**
 * 执行一次会返回画质可选项的调用，成功后替换设备选项，失败时记录错误文案
 * @param deviceId 设备编号
 * @param request 发起调用并返回新可选项的函数
 */
async function runOptionsRequest(deviceId: string, request: () => Promise<QualityOptionsRespVO>): Promise<void> {
	const deviceState = ensureDeviceState(deviceId);

	deviceState.isLoading = true;
	deviceState.errorMessage = "";

	try {
		applyQualityOptions(await request());
	} catch (error) {
		deviceState.errorMessage = getErrorText(error);
	} finally {
		deviceState.isLoading = false;
	}
}

/**
 * 读取设备的画质可选项，未指定显示器时沿用上次选中的显示器
 * @param deviceId 设备编号
 * @param displayId 显示器编号
 */
export async function loadQualityOptions(deviceId: string, displayId = ""): Promise<void> {
	const lastDisplayId = getDeviceQuality(deviceId).options?.selectedDisplayId ?? "";

	await runOptionsRequest(deviceId, () => qualityDataSource.getQualityOptions({
		deviceId,
		displayId: displayId === "" ? lastDisplayId : displayId,
		isPrivacyMode: prototypeState.isPrivacyOn,
	}));
}

/**
 * 防窥模式切换后，对所有已读取过可选项的设备重新读取，使分辨率上限与虚拟显示器说明跟随变化
 */
function reloadLoadedDevices(): void {
	for (const deviceId of Object.keys(qualityState.devices)) {
		if (qualityState.devices[deviceId].options === null) {
			continue;
		}

		void loadQualityOptions(deviceId);
	}
}

watch(() => prototypeState.isPrivacyOn, reloadLoadedDevices);

/**
 * 保存设备的画质选择，并用返回的可选项刷新界面
 * @param deviceId 设备编号
 * @param selection 要保存的画质选择
 */
export async function saveQualitySelection(deviceId: string, selection: QualitySelectionRespVO): Promise<void> {
	const displayId = getDeviceQuality(deviceId).options?.selectedDisplayId ?? "";

	await runOptionsRequest(deviceId, () => qualityDataSource.saveQualitySelection({
		deviceId,
		displayId,
		isPrivacyMode: prototypeState.isPrivacyOn,
		preset: selection.preset,
		width: selection.width,
		height: selection.height,
		fps: selection.fps,
		bitrateMbps: selection.bitrateMbps,
		codec: selection.codec,
		isHdr: selection.isHdr,
	}));

	const deviceState = getDeviceQuality(deviceId);

	// 直连下保存成功时会话已按新档位串流，原恢复目标失效。
	if (deviceState.errorMessage === "" && deviceState.options?.isRelay === false) {
		ensureDeviceState(deviceId).restorePreset = "";
	}
}

/**
 * 切换设备正在使用或将要使用的显示器，并用返回的可选项刷新界面
 * @param deviceId 设备编号
 * @param displayId 显示器编号
 */
export async function switchQualityDisplay(deviceId: string, displayId: string): Promise<void> {
	await runOptionsRequest(deviceId, () => qualityDataSource.switchDisplay({
		deviceId,
		displayId,
	}));
}

/**
 * 链路恢复直连后，按降档前的档位重新串流，成功后清除恢复按钮与中继提示
 * @param deviceId 设备编号
 */
export async function restoreQualityPreset(deviceId: string): Promise<void> {
	const deviceState = ensureDeviceState(deviceId);

	deviceState.isLoading = true;
	deviceState.errorMessage = "";

	try {
		await qualityDataSource.restorePreset({
			deviceId,
		});
	} catch (error) {
		deviceState.errorMessage = getErrorText(error);
		deviceState.isLoading = false;

		return;
	}

	deviceState.isLoading = false;
	deviceState.restorePreset = "";
	deviceState.relayMessage = "";
	deviceState.isRelayLocked = false;
	await loadQualityOptions(deviceId);
}

/**
 * 读取默认档位，读取失败时保留当前值并记录错误
 */
export async function loadDefaultPreset(): Promise<void> {
	qualityState.defaultPresetError = "";

	try {
		qualityState.defaultPreset = await qualityDataSource.getDefaultPreset();
	} catch (error) {
		qualityState.defaultPresetError = getErrorText(error);
	}
}

/**
 * 保存默认档位，只保存档位名，保存失败时保留原值并记录错误
 * @param preset 默认档位名
 */
export async function changeDefaultPreset(preset: DefaultQualityPreset): Promise<void> {
	qualityState.defaultPresetError = "";

	try {
		await qualityDataSource.setDefaultPreset({
			preset,
		});
		qualityState.defaultPreset = preset;
	} catch (error) {
		qualityState.defaultPresetError = getErrorText(error);
	}
}

/**
 * 处理会话中直连变中继：锁定为流畅并记录提示，清除旧的恢复按钮，并重新读取已降为流畅的可选项
 * @param payload 降档事件载荷
 */
function handleRelayDowngraded(payload: RelayDowngradedRespVO): void {
	const deviceState = ensureDeviceState(payload.deviceId);

	deviceState.isRelayLocked = true;
	deviceState.relayMessage = payload.message;
	deviceState.restorePreset = "";
	void loadQualityOptions(payload.deviceId);
}

/**
 * 处理会话中中继变直连：解除锁定并记录降档前的档位，重新读取可选项以清除中继标记
 * @param payload 恢复直连事件载荷
 */
function handleDirectRestored(payload: DirectRestoredRespVO): void {
	const deviceState = ensureDeviceState(payload.deviceId);

	deviceState.isRelayLocked = false;
	deviceState.relayMessage = "";
	deviceState.restorePreset = payload.previousPreset;
	void loadQualityOptions(payload.deviceId);
}

/**
 * 订阅 quality:options、quality:relay-downgraded、quality:direct-restored 三个事件，多个调用方共用同一组订阅
 * @returns 取消订阅函数，所有调用方都取消后才真正取消订阅
 */
export function startQualityWatch(): InstallerUnsubscribe {
	let isReleased = false;

	eventWatchCount += 1;

	if (eventWatchCount === 1) {
		// 订阅失败时降级为只读取不接收推送
		try {
			cancelEventWatchers = [
				qualityDataSource.onQualityOptions(applyQualityOptions),
				qualityDataSource.onRelayDowngraded(handleRelayDowngraded),
				qualityDataSource.onDirectRestored(handleDirectRestored),
			];
		} catch {
			eventWatchCount -= 1;

			return () => undefined;
		}
	}

	return () => {
		if (isReleased) {
			return;
		}

		isReleased = true;
		eventWatchCount -= 1;

		if (eventWatchCount > 0) {
			return;
		}

		for (const cancelWatcher of cancelEventWatchers) {
			cancelWatcher();
		}

		cancelEventWatchers = [];
	};
}

/**
 * 登记某台设备正在使用画质数据，所有使用方都释放后取消该设备的被控端信息订阅
 * @param deviceId 设备编号
 * @returns 释放函数
 */
export function acquireQualityDevice(deviceId: string): InstallerUnsubscribe {
	let isReleased = false;

	deviceWatchCounts.set(deviceId, (deviceWatchCounts.get(deviceId) ?? 0) + 1);

	return () => {
		if (isReleased) {
			return;
		}

		isReleased = true;

		const remainingCount = (deviceWatchCounts.get(deviceId) ?? 1) - 1;

		if (remainingCount > 0) {
			deviceWatchCounts.set(deviceId, remainingCount);

			return;
		}

		deviceWatchCounts.delete(deviceId);
		void stopWatchingDevice(deviceId);
	};
}

/**
 * 取消设备的被控端信息订阅，失败时不提示，下次读取可选项会重新订阅
 * @param deviceId 设备编号
 */
async function stopWatchingDevice(deviceId: string): Promise<void> {
	try {
		await qualityDataSource.stopWatchingHostInfo({
			deviceId,
		});
	} catch {
		return;
	}
}
