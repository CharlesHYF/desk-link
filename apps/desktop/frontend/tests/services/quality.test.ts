/**
 * 画质数据源选择、Wails 绑定调用、事件订阅与取消订阅，以及模拟实现的单元测试
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { mockQualityDataSource } from "@/services/modules/mock";
import { wailsQualityDataSource } from "@/services/modules/quality";

import type { QualityDataSource, QualityOptionsRespVO, SaveQualitySelectionReqVO } from "@/types";

const mocks = vi.hoisted(() => ({
	callByName: vi.fn(),
	eventsOn: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
	Call: {
		ByName: mocks.callByName,
	},
	Events: {
		On: mocks.eventsOn,
	},
}));

const BINDING_PREFIX = "github.com/CharlesHYF/desk-link/apps/desktop/internal/streaming.Service";

const SAVE_REQUEST: SaveQualitySelectionReqVO = {
	deviceId: "node-b",
	displayId: "display-1",
	isPrivacyMode: false,
	preset: "custom",
	width: 2560,
	height: 1440,
	fps: 90,
	bitrateMbps: 40,
	codec: "HEVC",
	isHdr: true,
};

beforeEach(() => {
	mocks.callByName.mockReset();
	mocks.eventsOn.mockReset();
	vi.resetModules();
});

afterEach(() => {
	Reflect.deleteProperty(window, "_wails");
});

describe("wailsQualityDataSource 方法调用", () => {
	it("getQualityOptions 调用 GetQualityOptions 并传入请求对象", async () => {
		const options = await mockQualityDataSource.getQualityOptions({
			deviceId: "node-b",
			displayId: "",
			isPrivacyMode: false,
		});

		mocks.callByName.mockResolvedValue(options);

		const request = {
			deviceId: "node-b",
			displayId: "display-1",
			isPrivacyMode: true,
		};
		const result = await wailsQualityDataSource.getQualityOptions(request);

		expect(result).toEqual(options);
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.GetQualityOptions`, request);
	});

	it("stopWatchingHostInfo 调用 StopWatchingHostInfo", async () => {
		mocks.callByName.mockResolvedValue(undefined);

		await wailsQualityDataSource.stopWatchingHostInfo({
			deviceId: "node-b",
		});

		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.StopWatchingHostInfo`, {
			deviceId: "node-b",
		});
	});

	it("saveQualitySelection 调用 SaveQualitySelection 并返回重算结果", async () => {
		const options = await mockQualityDataSource.getQualityOptions({
			deviceId: "node-b",
			displayId: "",
			isPrivacyMode: false,
		});

		mocks.callByName.mockResolvedValue(options);

		const result = await wailsQualityDataSource.saveQualitySelection(SAVE_REQUEST);

		expect(result).toEqual(options);
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.SaveQualitySelection`, SAVE_REQUEST);
	});

	it("getDefaultPreset 调用 GetDefaultPreset 且不传参数", async () => {
		mocks.callByName.mockResolvedValue("hd");

		const preset = await wailsQualityDataSource.getDefaultPreset();

		expect(preset).toBe("hd");
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.GetDefaultPreset`);
	});

	it("setDefaultPreset 调用 SetDefaultPreset，后端拒绝时抛出", async () => {
		mocks.callByName.mockResolvedValueOnce(undefined);

		await wailsQualityDataSource.setDefaultPreset({
			preset: "smooth",
		});

		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.SetDefaultPreset`, {
			preset: "smooth",
		});

		mocks.callByName.mockRejectedValueOnce(new Error("不支持的档位"));

		await expect(wailsQualityDataSource.setDefaultPreset({
			preset: "hd",
		})).rejects.toThrow("不支持的档位");
	});

	it("switchDisplay 调用 SwitchDisplay 并返回重算结果", async () => {
		const options = await mockQualityDataSource.getQualityOptions({
			deviceId: "node-b",
			displayId: "display-2",
			isPrivacyMode: false,
		});

		mocks.callByName.mockResolvedValue(options);

		const result = await wailsQualityDataSource.switchDisplay({
			deviceId: "node-b",
			displayId: "display-2",
		});

		expect(result.selectedDisplayId).toBe("display-2");
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.SwitchDisplay`, {
			deviceId: "node-b",
			displayId: "display-2",
		});
	});

	it("restorePreset 调用 RestorePreset，后端返回错误时抛出", async () => {
		mocks.callByName.mockResolvedValueOnce(undefined);

		await wailsQualityDataSource.restorePreset({
			deviceId: "node-b",
		});

		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.RestorePreset`, {
			deviceId: "node-b",
		});

		mocks.callByName.mockRejectedValueOnce(new Error("当前仍为中继连接"));

		await expect(wailsQualityDataSource.restorePreset({
			deviceId: "node-b",
		})).rejects.toThrow("当前仍为中继连接");
	});
});

describe("wailsQualityDataSource 事件订阅", () => {
	const SUBSCRIPTIONS: Array<{
		eventName: string;
		subscribe: (source: QualityDataSource, handler: (payload: unknown) => void) => () => void;
		payload: unknown;
	}> = [
		{
			eventName: "quality:options",
			subscribe: (source, handler) => source.onQualityOptions(handler),
			payload: {
				deviceId: "node-b",
			},
		},

		{
			eventName: "quality:relay-downgraded",
			subscribe: (source, handler) => source.onRelayDowngraded(handler),
			payload: {
				deviceId: "node-b",
				previousPreset: "hd",
				message: "已切换到中继，画质降为流畅",
			},
		},

		{
			eventName: "quality:direct-restored",
			subscribe: (source, handler) => source.onDirectRestored(handler),
			payload: {
				deviceId: "node-b",
				previousPreset: "hd",
			},
		},
	];

	for (const subscription of SUBSCRIPTIONS) {
		it(`订阅 ${subscription.eventName} 并转发载荷，取消后释放订阅`, async () => {
			const cancelEvent = vi.fn();

			mocks.eventsOn.mockReturnValue(cancelEvent);

			const handler = vi.fn();
			const cancelSubscription = subscription.subscribe(wailsQualityDataSource, handler);

			await vi.waitFor(() => {
				expect(mocks.eventsOn).toHaveBeenCalledTimes(1);
			});

			const [eventName, listener] = mocks.eventsOn.mock.calls[0];

			expect(eventName).toBe(subscription.eventName);

			listener({
				data: subscription.payload,
			});

			expect(handler).toHaveBeenCalledWith(subscription.payload);

			cancelSubscription();

			expect(cancelEvent).toHaveBeenCalledTimes(1);
		});

		it(`订阅 ${subscription.eventName} 完成前就取消时不再注册事件`, async () => {
			const cancelSubscription = subscription.subscribe(wailsQualityDataSource, vi.fn());

			cancelSubscription();
			await Promise.resolve();
			await Promise.resolve();

			expect(mocks.eventsOn).not.toHaveBeenCalled();
		});
	}
});

describe("qualityDataSource 选择", () => {
	it("Wails 已注入 environment 时使用 Wails 实现", async () => {
		Reflect.set(window, "_wails", {
			environment: {},
		});
		mocks.callByName.mockResolvedValue("balanced");

		const { qualityDataSource } = await import("@/services");
		const preset = await qualityDataSource.getDefaultPreset();

		expect(preset).toBe("balanced");
		expect(mocks.callByName).toHaveBeenCalledWith(`${BINDING_PREFIX}.GetDefaultPreset`);
	});

	it("没有 Wails 时使用模拟实现且不调用 Wails", async () => {
		const { qualityDataSource } = await import("@/services");
		const options = await qualityDataSource.getQualityOptions({
			deviceId: "render-box",
			displayId: "",
			isPrivacyMode: false,
		});

		expect(options.deviceId).toBe("render-box");
		expect(mocks.callByName).not.toHaveBeenCalled();
	});

	it("Wails 环境下事件订阅走 Wails 事件", async () => {
		Reflect.set(window, "_wails", {
			environment: {},
		});
		mocks.eventsOn.mockReturnValue(vi.fn());

		const { qualityDataSource } = await import("@/services");

		qualityDataSource.onDirectRestored(vi.fn());

		await vi.waitFor(() => {
			expect(mocks.eventsOn).toHaveBeenCalledWith("quality:direct-restored", expect.any(Function));
		});
	});
});

describe("mockQualityDataSource", () => {
	/**
	 * 读取模拟数据源某台设备的画质可选项
	 * @param deviceId 设备编号
	 */
	function getMockOptions(deviceId: string): Promise<QualityOptionsRespVO> {
		return mockQualityDataSource.getQualityOptions({
			deviceId,
			displayId: "",
			isPrivacyMode: false,
		});
	}

	it("4K 144 Hz 被控端与 1440p 120 Hz 控制端：帧率 144 置灰并写明原因，高清档为 4K 120 fps", async () => {
		const options = await getMockOptions("render-box");
		const frameRate144 = options.frameRates[options.frameRates.length - 1];

		expect(frameRate144.value).toBe(144);
		expect(frameRate144.isDisabled).toBe(true);
		expect(frameRate144.reason).toBe("本机显示器最高 120 Hz");
		expect(options.presets[0].label).toBe("高清 · 3840×2160 · 120 fps · 113 Mbps");
		expect(options.presets[1].label).toBe("均衡 · 2560×1440 · 60 fps · 40 Mbps");
		expect(options.presets[2].label).toBe("流畅 · 1920×1080 · 60 fps · 20 Mbps");
		expect(options.isRelay).toBe(false);
	});

	it("1440p 60 Hz 被控端与 1080p 60 Hz 控制端：HDR 置灰并写明原因，三档为 1440p、1080p、720p", async () => {
		const options = await getMockOptions("office-pc");

		expect(options.hdr.isDisabled).toBe(true);
		expect(options.hdr.reason).toBe("被控端显示器未开启 HDR");
		expect(options.presets[0].label).toBe("高清 · 2560×1440 · 60 fps · 40 Mbps");
		expect(options.presets[1].label).toBe("均衡 · 1920×1080 · 60 fps · 20 Mbps");
		expect(options.presets[2].label).toBe("流畅 · 1280×720 · 60 fps · 10 Mbps");
		expect(options.host.displays.length).toBe(2);
	});

	it("1080p 60 Hz 被控端为中继：选择为流畅档，码率上限 10 Mbps", async () => {
		const options = await getMockOptions("meeting-room");

		expect(options.isRelay).toBe(true);
		expect(options.selection.preset).toBe("smooth");
		expect(options.bitrate.maxMbps).toBe(10);
		expect(options.presets[1].label).toBe("均衡 · 1920×1080 · 60 fps · 12 Mbps");
	});

	it("没有专门数据的设备使用办公室台式机的数据并写入设备编号", async () => {
		const options = await getMockOptions("unknown-device");

		expect(options.deviceId).toBe("unknown-device");
		expect(options.presets[0].width).toBe(2560);
	});

	it("保存画质选择只回填请求值，不改变可选项", async () => {
		const options = await mockQualityDataSource.saveQualitySelection({
			...SAVE_REQUEST,
			deviceId: "render-box",
			width: 1920,
			height: 1080,
			fps: 30,
		});

		expect(options.selection.preset).toBe("custom");
		expect(options.selection.width).toBe(1920);
		expect(options.selection.fps).toBe(30);
		expect(options.resolutions.length).toBe(4);
	});

	it("保存预设档位时选择取该档位的数值", async () => {
		const options = await mockQualityDataSource.saveQualitySelection({
			...SAVE_REQUEST,
			deviceId: "render-box",
			preset: "hd",
		});

		expect(options.selection.width).toBe(3840);
		expect(options.selection.fps).toBe(120);
		expect(options.selection.bitrateMbps).toBe(113);
	});

	it("中继设备保存画质选择仍保持流畅档", async () => {
		const options = await mockQualityDataSource.saveQualitySelection({
			...SAVE_REQUEST,
			deviceId: "meeting-room",
			preset: "hd",
		});

		expect(options.selection.preset).toBe("smooth");
	});

	it("默认档位可以读取与修改", async () => {
		expect(await mockQualityDataSource.getDefaultPreset()).toBe("balanced");

		await mockQualityDataSource.setDefaultPreset({
			preset: "smooth",
		});

		expect(await mockQualityDataSource.getDefaultPreset()).toBe("smooth");
	});

	it("切换显示器返回新的选中显示器", async () => {
		const options = await mockQualityDataSource.switchDisplay({
			deviceId: "office-pc",
			displayId: "display-2",
		});

		expect(options.selectedDisplayId).toBe("display-2");
		expect(options.host.activeDisplayId).toBe("display-2");
	});
});
