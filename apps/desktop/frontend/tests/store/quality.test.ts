/**
 * 画质状态的单元测试：读取与保存、事件替换选项、中继锁定、恢复按钮、订阅引用计数与默认档位
 * 创建日期：2026-12-07
 * 修改日期：2026-12-08
 */
import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { mockQualityDataSource } from "@/services/modules/mock";
import {
	acquireQualityDevice,
	changeDefaultPreset,
	getDeviceQuality,
	loadDefaultPreset,
	loadQualityOptions,
	prototypeState,
	qualityState,
	restoreQualityPreset,
	saveQualitySelection,
	startQualityWatch,
	switchQualityDisplay,
} from "@/store";

import type { DirectRestoredRespVO, QualityOptionsRespVO, RelayDowngradedRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	handlers: {} as Record<string, (payload: unknown) => void>,
	cancelers: {} as Record<string, ReturnType<typeof vi.fn>>,
	getQualityOptions: vi.fn(),
	stopWatchingHostInfo: vi.fn(),
	saveQualitySelection: vi.fn(),
	getDefaultPreset: vi.fn(),
	setDefaultPreset: vi.fn(),
	switchDisplay: vi.fn(),
	restorePreset: vi.fn(),
	subscribeCount: {} as Record<string, number>,
}));

vi.mock("@/services", () => {
	/**
	 * 登记事件处理函数并返回可观察的取消订阅函数
	 */
	function subscribe(eventName: string) {
		return (handler: (payload: unknown) => void) => {
			fakeSource.handlers[eventName] = handler;
			fakeSource.cancelers[eventName] = vi.fn();
			fakeSource.subscribeCount[eventName] = (fakeSource.subscribeCount[eventName] ?? 0) + 1;

			return fakeSource.cancelers[eventName];
		};
	}

	return {
		deskDataSource: {},
		installerDataSource: {},
		qualityDataSource: {
			getQualityOptions: fakeSource.getQualityOptions,
			stopWatchingHostInfo: fakeSource.stopWatchingHostInfo,
			saveQualitySelection: fakeSource.saveQualitySelection,
			getDefaultPreset: fakeSource.getDefaultPreset,
			setDefaultPreset: fakeSource.setDefaultPreset,
			switchDisplay: fakeSource.switchDisplay,
			restorePreset: fakeSource.restorePreset,
			onQualityOptions: subscribe("options"),
			onRelayDowngraded: subscribe("relay"),
			onDirectRestored: subscribe("direct"),
		},
	};
});

/**
 * 读取模拟数据源的画质可选项作为测试数据
 * @param deviceId 设备编号
 */
function buildOptions(deviceId: string): Promise<QualityOptionsRespVO> {
	return mockQualityDataSource.getQualityOptions({
		deviceId,
		displayId: "",
		isPrivacyMode: false,
	});
}

beforeEach(() => {
	for (const mockFunction of [
		fakeSource.getQualityOptions,
		fakeSource.stopWatchingHostInfo,
		fakeSource.saveQualitySelection,
		fakeSource.getDefaultPreset,
		fakeSource.setDefaultPreset,
		fakeSource.switchDisplay,
		fakeSource.restorePreset,
	]) {
		mockFunction.mockReset();
	}

	fakeSource.stopWatchingHostInfo.mockResolvedValue(undefined);
	fakeSource.restorePreset.mockResolvedValue(undefined);
	fakeSource.subscribeCount = {};
	qualityState.devices = {};
	qualityState.defaultPreset = "balanced";
	qualityState.defaultPresetError = "";
	prototypeState.isPrivacyOn = false;
});

afterEach(() => {
	vi.restoreAllMocks();
});

describe("读取画质选项", () => {
	it("读取时传入设备编号、空显示器与防窥状态，成功后保存选项", async () => {
		const options = await buildOptions("node-b");

		fakeSource.getQualityOptions.mockResolvedValue(options);
		prototypeState.isPrivacyOn = true;

		const loading = loadQualityOptions("node-b");

		expect(getDeviceQuality("node-b").isLoading).toBe(true);

		await loading;

		expect(fakeSource.getQualityOptions).toHaveBeenCalledWith({
			deviceId: "node-b",
			displayId: "",
			isPrivacyMode: true,
		});
		expect(getDeviceQuality("node-b").options).toEqual(options);
		expect(getDeviceQuality("node-b").isLoading).toBe(false);
		expect(getDeviceQuality("node-b").errorMessage).toBe("");
	});

	it("再次读取沿用上次选中的显示器", async () => {
		const options = await buildOptions("node-b");

		options.selectedDisplayId = "display-2";
		fakeSource.getQualityOptions.mockResolvedValue(options);

		await loadQualityOptions("node-b");
		await loadQualityOptions("node-b");

		expect(fakeSource.getQualityOptions).toHaveBeenLastCalledWith({
			deviceId: "node-b",
			displayId: "display-2",
			isPrivacyMode: false,
		});
	});

	it("读取失败时记录错误文案且不抛出，重试成功后清除错误", async () => {
		fakeSource.getQualityOptions.mockRejectedValueOnce(new Error("对方设备不在线"));

		await loadQualityOptions("node-b");

		expect(getDeviceQuality("node-b").errorMessage).toBe("对方设备不在线");
		expect(getDeviceQuality("node-b").options).toBeNull();
		expect(getDeviceQuality("node-b").isLoading).toBe(false);

		fakeSource.getQualityOptions.mockResolvedValueOnce(await buildOptions("node-b"));

		await loadQualityOptions("node-b");

		expect(getDeviceQuality("node-b").errorMessage).toBe("");
		expect(getDeviceQuality("node-b").options).not.toBeNull();
	});

	it("读取不会创建状态以外的设备记录，没有记录的设备返回空状态", () => {
		const emptyState = getDeviceQuality("never-loaded");

		expect(emptyState.options).toBeNull();
		expect(qualityState.devices["never-loaded"]).toBeUndefined();
	});
});

describe("防窥状态变化", () => {
	it("防窥开关切换后对已读取过选项的设备重新读取并带上新的防窥状态", async () => {
		const options = await buildOptions("node-b");

		fakeSource.getQualityOptions.mockResolvedValue(options);
		await loadQualityOptions("node-b");
		fakeSource.getQualityOptions.mockClear();

		prototypeState.isPrivacyOn = true;
		await flushPromises();

		expect(fakeSource.getQualityOptions).toHaveBeenCalledTimes(1);
		expect(fakeSource.getQualityOptions).toHaveBeenCalledWith({
			deviceId: "node-b",
			displayId: options.selectedDisplayId,
			isPrivacyMode: true,
		});

		prototypeState.isPrivacyOn = false;
		await flushPromises();

		expect(fakeSource.getQualityOptions).toHaveBeenCalledTimes(2);
		expect(fakeSource.getQualityOptions).toHaveBeenLastCalledWith({
			deviceId: "node-b",
			displayId: options.selectedDisplayId,
			isPrivacyMode: false,
		});
	});

	it("没有读取过选项的设备不会因防窥切换而读取", async () => {
		prototypeState.isPrivacyOn = true;
		await flushPromises();

		expect(fakeSource.getQualityOptions).not.toHaveBeenCalled();
	});

	it("防窥切换后重新读取失败时记录错误且不抛出", async () => {
		fakeSource.getQualityOptions.mockResolvedValueOnce(await buildOptions("node-b"));
		await loadQualityOptions("node-b");
		fakeSource.getQualityOptions.mockRejectedValueOnce(new Error("对方设备不在线"));

		prototypeState.isPrivacyOn = true;
		await flushPromises();

		expect(getDeviceQuality("node-b").errorMessage).toBe("对方设备不在线");
	});
});

describe("quality:options 事件", () => {
	it("收到事件后只替换对应设备的选项并清除错误", async () => {
		fakeSource.getQualityOptions.mockResolvedValueOnce(await buildOptions("node-a"));
		fakeSource.getQualityOptions.mockResolvedValueOnce(await buildOptions("node-b"));
		await loadQualityOptions("node-a");
		await loadQualityOptions("node-b");

		const stopWatch = startQualityWatch();
		const updated = await buildOptions("node-b");

		updated.selection.fps = 30;
		getDeviceQuality("node-b").errorMessage = "旧错误";
		fakeSource.handlers.options(updated);

		expect(getDeviceQuality("node-b").options?.selection.fps).toBe(30);
		expect(getDeviceQuality("node-b").errorMessage).toBe("");
		expect(getDeviceQuality("node-a").options?.selection.fps).toBe(60);

		stopWatch();
	});

	it("事件对应的设备还没有记录时创建记录", async () => {
		const stopWatch = startQualityWatch();

		fakeSource.handlers.options(await buildOptions("node-new"));

		expect(getDeviceQuality("node-new").options?.deviceId).toBe("node-new");

		stopWatch();
	});
});

describe("中继降档与恢复", () => {
	it("relay-downgraded 后进入锁定流畅状态并记录提示", () => {
		const stopWatch = startQualityWatch();
		const payload: RelayDowngradedRespVO = {
			deviceId: "node-b",
			previousPreset: "hd",
			message: "已切换到中继，画质降为流畅",
		};

		fakeSource.handlers.relay(payload);

		expect(getDeviceQuality("node-b").isRelayLocked).toBe(true);
		expect(getDeviceQuality("node-b").relayMessage).toBe("已切换到中继，画质降为流畅");
		expect(getDeviceQuality("node-b").restorePreset).toBe("");

		stopWatch();
	});

	it("relay-downgraded 后重新读取可选项，当前档位变为流畅", async () => {
		const stopWatch = startQualityWatch();
		const relayOptions = await buildOptions("meeting-room");

		relayOptions.deviceId = "node-b";
		fakeSource.getQualityOptions.mockResolvedValue(relayOptions);
		fakeSource.handlers.relay({
			deviceId: "node-b",
			previousPreset: "balanced",
			message: "已切换到中继，画质降为流畅",
		});
		await flushPromises();

		expect(fakeSource.getQualityOptions).toHaveBeenCalledTimes(1);
		expect(getDeviceQuality("node-b").options?.selection.preset).toBe("smooth");
		expect(getDeviceQuality("node-b").options?.isRelay).toBe(true);

		stopWatch();
	});

	it("direct-restored 后重新读取可选项，中继标记随之清除", async () => {
		const stopWatch = startQualityWatch();
		const directOptions = await buildOptions("node-b");

		fakeSource.getQualityOptions.mockResolvedValue(directOptions);
		fakeSource.handlers.direct({
			deviceId: "node-b",
			previousPreset: "hd",
		});
		await flushPromises();

		expect(fakeSource.getQualityOptions).toHaveBeenCalledTimes(1);
		expect(getDeviceQuality("node-b").options?.isRelay).toBe(false);

		stopWatch();
	});

	it("direct-restored 后解除锁定并出现恢复为原档位的按钮状态", () => {
		const stopWatch = startQualityWatch();
		const downgraded: RelayDowngradedRespVO = {
			deviceId: "node-b",
			previousPreset: "custom",
			message: "已切换到中继，画质降为流畅",
		};
		const restored: DirectRestoredRespVO = {
			deviceId: "node-b",
			previousPreset: "custom",
		};

		fakeSource.handlers.relay(downgraded);
		fakeSource.handlers.direct(restored);

		expect(getDeviceQuality("node-b").isRelayLocked).toBe(false);
		expect(getDeviceQuality("node-b").relayMessage).toBe("");
		expect(getDeviceQuality("node-b").restorePreset).toBe("custom");

		stopWatch();
	});

	it("再次降档会清除上一次的恢复按钮", () => {
		const stopWatch = startQualityWatch();

		fakeSource.handlers.direct({
			deviceId: "node-b",
			previousPreset: "hd",
		});
		fakeSource.handlers.relay({
			deviceId: "node-b",
			previousPreset: "hd",
			message: "已切换到中继，画质降为流畅",
		});

		expect(getDeviceQuality("node-b").restorePreset).toBe("");
		expect(getDeviceQuality("node-b").isRelayLocked).toBe(true);

		stopWatch();
	});

	it("relay-downgraded 后重新读取失败时仍保持锁定与提示，并记录错误", async () => {
		const stopWatch = startQualityWatch();

		fakeSource.getQualityOptions.mockRejectedValue(new Error("被控端无响应"));
		fakeSource.handlers.relay({
			deviceId: "node-b",
			previousPreset: "hd",
			message: "已切换到中继，画质降为流畅",
		});
		await flushPromises();

		expect(getDeviceQuality("node-b").isRelayLocked).toBe(true);
		expect(getDeviceQuality("node-b").relayMessage).toBe("已切换到中继，画质降为流畅");
		expect(getDeviceQuality("node-b").errorMessage).toBe("被控端无响应");
		expect(getDeviceQuality("node-b").isLoading).toBe(false);

		stopWatch();
	});

	it("direct-restored 后重新读取失败时仍保留恢复按钮，并记录错误", async () => {
		const stopWatch = startQualityWatch();

		fakeSource.getQualityOptions.mockRejectedValue(new Error("被控端无响应"));
		fakeSource.handlers.direct({
			deviceId: "node-b",
			previousPreset: "balanced",
		});
		await flushPromises();

		expect(getDeviceQuality("node-b").restorePreset).toBe("balanced");
		expect(getDeviceQuality("node-b").isRelayLocked).toBe(false);
		expect(getDeviceQuality("node-b").errorMessage).toBe("被控端无响应");

		stopWatch();
	});

	it("一台设备降档不影响另一台设备的锁定与恢复按钮状态", () => {
		const stopWatch = startQualityWatch();

		fakeSource.handlers.direct({
			deviceId: "node-a",
			previousPreset: "hd",
		});
		fakeSource.handlers.relay({
			deviceId: "node-b",
			previousPreset: "balanced",
			message: "已切换到中继，画质降为流畅",
		});

		expect(getDeviceQuality("node-a").isRelayLocked).toBe(false);
		expect(getDeviceQuality("node-a").restorePreset).toBe("hd");
		expect(getDeviceQuality("node-b").isRelayLocked).toBe(true);
		expect(getDeviceQuality("node-b").restorePreset).toBe("");

		stopWatch();
	});

	it("restorePreset 调用成功后清除恢复按钮与中继提示，并重新读取选项", async () => {
		const stopWatch = startQualityWatch();

		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions("node-b"));
		fakeSource.handlers.direct({
			deviceId: "node-b",
			previousPreset: "hd",
		});
		await flushPromises();
		fakeSource.getQualityOptions.mockClear();

		await restoreQualityPreset("node-b");

		expect(fakeSource.restorePreset).toHaveBeenCalledWith({
			deviceId: "node-b",
		});
		expect(getDeviceQuality("node-b").restorePreset).toBe("");
		expect(getDeviceQuality("node-b").isRelayLocked).toBe(false);
		expect(getDeviceQuality("node-b").errorMessage).toBe("");
		expect(fakeSource.getQualityOptions).toHaveBeenCalledTimes(1);

		stopWatch();
	});

	it("restorePreset 失败时保留恢复按钮并记录错误", async () => {
		const stopWatch = startQualityWatch();

		fakeSource.handlers.direct({
			deviceId: "node-b",
			previousPreset: "hd",
		});
		await flushPromises();
		fakeSource.getQualityOptions.mockClear();
		fakeSource.restorePreset.mockRejectedValue(new Error("当前仍为中继连接"));

		await restoreQualityPreset("node-b");

		expect(getDeviceQuality("node-b").restorePreset).toBe("hd");
		expect(getDeviceQuality("node-b").errorMessage).toBe("当前仍为中继连接");
		expect(getDeviceQuality("node-b").isLoading).toBe(false);
		expect(fakeSource.getQualityOptions).not.toHaveBeenCalled();

		stopWatch();
	});
});

describe("保存选择与切换显示器", () => {
	it("保存时传入完整选择与当前显示器，并用返回值刷新选项", async () => {
		const options = await buildOptions("node-b");

		fakeSource.getQualityOptions.mockResolvedValue(options);
		await loadQualityOptions("node-b");

		const saved = await buildOptions("node-b");

		saved.selection.preset = "custom";
		saved.selection.bitrateMbps = 80;
		saved.bitrate.isHigh = true;
		fakeSource.saveQualitySelection.mockResolvedValue(saved);

		await saveQualitySelection("node-b", {
			preset: "custom",
			width: 1920,
			height: 1080,
			fps: 60,
			bitrateMbps: 80,
			codec: "HEVC",
			isHdr: false,
		});

		expect(fakeSource.saveQualitySelection).toHaveBeenCalledWith({
			deviceId: "node-b",
			displayId: options.selectedDisplayId,
			isPrivacyMode: false,
			preset: "custom",
			width: 1920,
			height: 1080,
			fps: 60,
			bitrateMbps: 80,
			codec: "HEVC",
			isHdr: false,
		});
		expect(getDeviceQuality("node-b").options?.bitrate.isHigh).toBe(true);
	});

	it("会话中直连保存成功后清空恢复按钮", async () => {
		const stopWatch = startQualityWatch();
		const options = await buildOptions("node-b");

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.handlers.direct({
			deviceId: "node-b",
			previousPreset: "hd",
		});
		await loadQualityOptions("node-b");

		expect(getDeviceQuality("node-b").restorePreset).toBe("hd");

		const saved = await buildOptions("node-b");

		saved.isRelay = false;
		fakeSource.saveQualitySelection.mockResolvedValue(saved);

		await saveQualitySelection("node-b", saved.selection);

		expect(getDeviceQuality("node-b").restorePreset).toBe("");

		stopWatch();
	});

	it("中继下保存成功后保留恢复按钮", async () => {
		const stopWatch = startQualityWatch();
		const options = await buildOptions("node-b");

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.handlers.direct({
			deviceId: "node-b",
			previousPreset: "hd",
		});
		await loadQualityOptions("node-b");

		const saved = await buildOptions("node-b");

		saved.isRelay = true;
		fakeSource.saveQualitySelection.mockResolvedValue(saved);

		await saveQualitySelection("node-b", saved.selection);

		expect(getDeviceQuality("node-b").restorePreset).toBe("hd");

		stopWatch();
	});

	it("保存失败时保留恢复按钮", async () => {
		const stopWatch = startQualityWatch();
		const options = await buildOptions("node-b");

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.handlers.direct({
			deviceId: "node-b",
			previousPreset: "hd",
		});
		await loadQualityOptions("node-b");
		fakeSource.saveQualitySelection.mockRejectedValue(new Error("按新档位重新串流失败: 串流进程已退出"));

		await saveQualitySelection("node-b", options.selection);

		expect(getDeviceQuality("node-b").restorePreset).toBe("hd");

		stopWatch();
	});

	it("保存失败时保留原选项并记录错误", async () => {
		const options = await buildOptions("node-b");

		fakeSource.getQualityOptions.mockResolvedValue(options);
		await loadQualityOptions("node-b");
		fakeSource.saveQualitySelection.mockRejectedValue(new Error("读取被控端信息失败: 超时"));

		await saveQualitySelection("node-b", options.selection);

		expect(getDeviceQuality("node-b").errorMessage).toBe("读取被控端信息失败: 超时");
		expect(getDeviceQuality("node-b").options).toEqual(options);
	});

	it("切换显示器传入设备与显示器编号并刷新选项", async () => {
		const switched = await buildOptions("node-b");

		switched.selectedDisplayId = "display-2";
		fakeSource.switchDisplay.mockResolvedValue(switched);

		await switchQualityDisplay("node-b", "display-2");

		expect(fakeSource.switchDisplay).toHaveBeenCalledWith({
			deviceId: "node-b",
			displayId: "display-2",
		});
		expect(getDeviceQuality("node-b").options?.selectedDisplayId).toBe("display-2");
	});

	it("会话中切换到虚拟显示器被拒绝时记录错误且保留原选项", async () => {
		const options = await buildOptions("node-b");

		fakeSource.getQualityOptions.mockResolvedValue(options);
		await loadQualityOptions("node-b");
		fakeSource.switchDisplay.mockRejectedValue(new Error("会话中无法切换到虚拟显示器，请使用防窥开关"));

		await switchQualityDisplay("node-b", "virtual-privacy");

		expect(getDeviceQuality("node-b").errorMessage).toBe("会话中无法切换到虚拟显示器，请使用防窥开关");
		expect(getDeviceQuality("node-b").options?.selectedDisplayId).toBe(options.selectedDisplayId);
	});
});

describe("订阅与取消订阅", () => {
	it("多个调用方共用一组事件订阅，全部取消后才真正取消", () => {
		const stopFirst = startQualityWatch();
		const stopSecond = startQualityWatch();

		expect(fakeSource.subscribeCount.options).toBe(1);
		expect(fakeSource.subscribeCount.relay).toBe(1);
		expect(fakeSource.subscribeCount.direct).toBe(1);

		stopFirst();

		expect(fakeSource.cancelers.options).not.toHaveBeenCalled();

		stopFirst();

		expect(fakeSource.cancelers.options).not.toHaveBeenCalled();

		stopSecond();

		expect(fakeSource.cancelers.options).toHaveBeenCalledTimes(1);
		expect(fakeSource.cancelers.relay).toHaveBeenCalledTimes(1);
		expect(fakeSource.cancelers.direct).toHaveBeenCalledTimes(1);
	});

	it("全部取消后再次订阅会重新订阅三个事件", () => {
		startQualityWatch()();

		const stopWatch = startQualityWatch();

		expect(fakeSource.subscribeCount.options).toBe(2);

		stopWatch();
	});

	it("设备的被控端信息订阅在最后一个使用方释放后才取消", async () => {
		const releaseFirst = acquireQualityDevice("node-b");
		const releaseSecond = acquireQualityDevice("node-b");

		releaseFirst();
		await Promise.resolve();

		expect(fakeSource.stopWatchingHostInfo).not.toHaveBeenCalled();

		releaseSecond();
		releaseSecond();
		await Promise.resolve();

		expect(fakeSource.stopWatchingHostInfo).toHaveBeenCalledTimes(1);
		expect(fakeSource.stopWatchingHostInfo).toHaveBeenCalledWith({
			deviceId: "node-b",
		});
	});

	it("取消设备订阅失败时不抛出未处理的拒绝", async () => {
		fakeSource.stopWatchingHostInfo.mockRejectedValue(new Error("无法连接本机 DeskLink 服务"));

		acquireQualityDevice("node-b")();
		await Promise.resolve();
		await Promise.resolve();

		expect(fakeSource.stopWatchingHostInfo).toHaveBeenCalledTimes(1);
		expect(getDeviceQuality("node-b").errorMessage).toBe("");
	});
});

describe("默认档位", () => {
	it("读取默认档位写入状态", async () => {
		fakeSource.getDefaultPreset.mockResolvedValue("hd");

		await loadDefaultPreset();

		expect(qualityState.defaultPreset).toBe("hd");
		expect(qualityState.defaultPresetError).toBe("");
	});

	it("读取失败时保留当前值并记录错误", async () => {
		fakeSource.getDefaultPreset.mockRejectedValue(new Error("无法连接本机 DeskLink 服务"));

		await loadDefaultPreset();

		expect(qualityState.defaultPreset).toBe("balanced");
		expect(qualityState.defaultPresetError).toBe("无法连接本机 DeskLink 服务");
	});

	it("修改默认档位只传档位名，成功后更新状态", async () => {
		fakeSource.setDefaultPreset.mockResolvedValue(undefined);

		await changeDefaultPreset("smooth");

		expect(fakeSource.setDefaultPreset).toHaveBeenCalledWith({
			preset: "smooth",
		});
		expect(qualityState.defaultPreset).toBe("smooth");
	});

	it("修改失败时保留原值并记录错误", async () => {
		fakeSource.setDefaultPreset.mockRejectedValue(new Error("不支持的档位"));

		await changeDefaultPreset("hd");

		expect(qualityState.defaultPreset).toBe("balanced");
		expect(qualityState.defaultPresetError).toBe("不支持的档位");
	});
});
