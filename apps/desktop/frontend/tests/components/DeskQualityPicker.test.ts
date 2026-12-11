/**
 * 画质选择器、设置页画质区与串流页显示器面板的单元测试：渲染服务返回的选项、置灰与原因提示、码率提示、调整说明、中继锁定、恢复按钮、错误重试、保存失败后控件回退与设备卡片更多菜单
 * 创建日期：2026-12-06
 * 修改日期：2026-12-11
 */
import { DOMWrapper, flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI } from "@/components";
import ChTooltip from "@/components/ChTooltip/index.vue";
import DeskQualityPicker from "@/components/DeskQualityPicker/index.vue";
import { mockQualityDataSource } from "@/services/modules/mock";
import { deskData, getDeviceQuality, prototypeState, qualityState } from "@/store";
import { buildDeskDevice } from "@/utils/deskDevice";
import DeviceCard from "@/views/Devices/components/DeviceCard/index.vue";
import QualitySection from "@/views/Settings/components/QualitySection/index.vue";
import StreamView from "@/views/Stream/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { QualityOptionsRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	handlers: {} as Record<string, (payload: unknown) => void>,
	cancelers: [] as Array<ReturnType<typeof vi.fn>>,
	getQualityOptions: vi.fn(),
	stopWatchingHostInfo: vi.fn(),
	saveQualitySelection: vi.fn(),
	switchDisplay: vi.fn(),
	restorePreset: vi.fn(),
	getDefaultPreset: vi.fn(),
	setDefaultPreset: vi.fn(),
}));

vi.mock("@/services", () => {
	/**
	 * 登记事件处理函数并返回可观察的取消订阅函数
	 */
	function subscribe(eventName: string) {
		return (handler: (payload: unknown) => void) => {
			const canceler = vi.fn();

			fakeSource.handlers[eventName] = handler;
			fakeSource.cancelers.push(canceler);

			return canceler;
		};
	}

	return {
		deskDataSource: {
			getLocalStatus: vi.fn().mockRejectedValue(new Error("未提供本机状态")),
			endConnection: vi.fn().mockResolvedValue(undefined),
			onNodeState: subscribe("nodeState"),
			onServiceStatus: subscribe("serviceStatus"),
			onConnectProgress: subscribe("connectProgress"),
			onConnectFinished: subscribe("connectFinished"),
			onSessionEnded: subscribe("sessionEnded"),
		},
		installerDataSource: {},
		qualityDataSource: {
			getQualityOptions: fakeSource.getQualityOptions,
			stopWatchingHostInfo: fakeSource.stopWatchingHostInfo,
			saveQualitySelection: fakeSource.saveQualitySelection,
			switchDisplay: fakeSource.switchDisplay,
			restorePreset: fakeSource.restorePreset,
			getDefaultPreset: fakeSource.getDefaultPreset,
			setDefaultPreset: fakeSource.setDefaultPreset,
			onQualityOptions: subscribe("options"),
			onRelayDowngraded: subscribe("relay"),
			onDirectRestored: subscribe("direct"),
		},
	};
});

const BITRATE_HIGH_TEXT = "码率明显高于推荐值，可能超出网络带宽";

const RELAY_TEXT = "已切换到中继，画质降为流畅";

const DEVICE_ID = "render-box";

const DETAIL_SELECTOR = ".quality__detail";

let wrapper: VueWrapper | null = null;

/**
 * 读取模拟数据源的画质可选项作为测试数据
 * @param deviceId 设备编号
 */
function buildOptions(deviceId = DEVICE_ID): Promise<QualityOptionsRespVO> {
	return mockQualityDataSource.getQualityOptions({
		deviceId,
		displayId: "",
	});
}

/**
 * 挂载画质选择器并等待首次读取完成
 * @param isCompact 是否为紧凑模式
 */
async function mountPicker(isCompact = false): Promise<VueWrapper> {
	wrapper = mount(DeskQualityPicker, {
		props: {
			deviceId: DEVICE_ID,
			compact: isCompact,
		},
		global: {
			plugins: [
				ChUI,
			],
		},
		attachTo: document.body,
	});
	await flushPromises();

	return wrapper;
}

/**
 * 展开画质预设下拉框，返回菜单中的全部选项
 * @param picker 画质选择器
 */
async function openPresetOptions(picker: VueWrapper): Promise<DOMWrapper<Element>[]> {
	const trigger = picker.find("[data-testid=\"quality-presets\"] [role=\"combobox\"]");

	if (trigger.attributes("aria-expanded") !== "true") {
		await trigger.trigger("click");
	}

	return new DOMWrapper(document.body).findAll(".ch-select__menu [role=\"option\"]");
}

/**
 * 展开画质预设下拉框并查找文字以指定内容开头的选项
 * @param picker 画质选择器
 * @param text 选项文字
 */
async function findPresetOption(picker: VueWrapper, text: string): Promise<DOMWrapper<Element>> {
	const presetOptions = await openPresetOptions(picker);

	for (const presetOption of presetOptions) {
		if (presetOption.text().startsWith(text)) {
			return presetOption;
		}
	}

	throw new Error(`没有找到画质预设 ${text}`);
}

/**
 * 读取画质预设下拉框当前显示的文字
 * @param picker 画质选择器
 */
function getSelectedPresetText(picker: VueWrapper): string {
	return picker.find("[data-testid=\"quality-presets\"] [role=\"combobox\"]").text();
}

/**
 * 获取详情行所在的折叠容器，它是组件内最后一个折叠容器
 * @param picker 画质选择器
 */
function getDetailExpand(picker: VueWrapper): DOMWrapper<Element> {
	return picker.findAll(".desk-expand").at(-1) as DOMWrapper<Element>;
}

/**
 * 获取提示区外层折叠容器，它是组件内第一个折叠容器
 * @param picker 画质选择器
 */
function getNotesExpand(picker: VueWrapper): DOMWrapper<Element> {
	return picker.findAll(".desk-expand")[0];
}

beforeEach(() => {
	fakeSource.getQualityOptions.mockReset();
	fakeSource.stopWatchingHostInfo.mockReset().mockResolvedValue(undefined);
	fakeSource.saveQualitySelection.mockReset();
	fakeSource.switchDisplay.mockReset();
	fakeSource.restorePreset.mockReset().mockResolvedValue(undefined);
	fakeSource.getDefaultPreset.mockReset().mockResolvedValue("balanced");
	fakeSource.setDefaultPreset.mockReset();
	fakeSource.cancelers = [];
	qualityState.devices = {};
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
});

describe("DeskQualityPicker 渲染服务返回的选项", () => {
	it("挂载时读取该设备的画质选项，三档预设直接显示服务返回的名称并追加自定义", async () => {
		const options = await buildOptions();

		fakeSource.getQualityOptions.mockResolvedValue(options);

		const picker = await mountPicker();

		expect(fakeSource.getQualityOptions).toHaveBeenCalledWith({
			deviceId: DEVICE_ID,
			displayId: "",
		});

		expect(getSelectedPresetText(picker)).toBe("均衡 · 2560×1440 · 60 fps · 40 Mbps");

		const presetOptions = await openPresetOptions(picker);

		expect(presetOptions.length).toBe(4);
		expect(presetOptions[0].text()).toBe("高清 · 3840×2160 · 120 fps · 113 Mbps");
		expect(presetOptions[1].text()).toBe("均衡 · 2560×1440 · 60 fps · 40 Mbps");
		expect(presetOptions[2].text()).toBe("流畅 · 1920×1080 · 60 fps · 20 Mbps");
		expect(presetOptions[3].text()).toBe("自定义");
		expect((await findPresetOption(picker, "均衡")).classes()).toContain("is-active");
	});

	it("分辨率、帧率、编码选项按服务返回的顺序渲染，当前选择高亮", async () => {
		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions());

		const picker = await mountPicker();

		expect(picker.find("[data-resolution=\"3840x2160\"]").text()).toBe("3840×2160");
		expect(picker.find("[data-resolution=\"2560x1440\"]").classes()).toContain("ch-btn--soft");
		expect(picker.find("[data-resolution=\"1280x720\"]").exists()).toBe(true);
		expect(picker.find("[data-fps=\"120\"]").text()).toBe("120 fps");
		expect(picker.find("[data-fps=\"60\"]").classes()).toContain("ch-btn--soft");
		expect(picker.find("[data-codec=\"auto\"]").text()).toBe("自动");
		expect(picker.find("[data-codec=\"auto\"]").classes()).toContain("ch-btn--soft");
	});

	it("目标与本机能力文案取自服务返回的显示器和控制端", async () => {
		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions());

		const picker = await mountPicker();
		const capsText = picker.find("[data-testid=\"quality-caps\"]").text();

		expect(capsText).toContain("主显示器 · 3840×2160 · 144 Hz · HDR");
		expect(capsText).toContain("120 Hz · 解码 H.264/HEVC");
	});

	it("读取中显示加载状态，读取完成后消失", async () => {
		let resolveOptions: (options: QualityOptionsRespVO) => void = () => undefined;

		fakeSource.getQualityOptions.mockReturnValue(new Promise<QualityOptionsRespVO>((resolve) => {
			resolveOptions = resolve;
		}));

		const picker = await mountPicker();

		expect(picker.find("[data-testid=\"quality-loading\"]").exists()).toBe(true);
		expect(picker.find("[data-testid=\"quality-presets\"]").exists()).toBe(false);

		resolveOptions(await buildOptions());
		await flushPromises();

		expect(picker.find("[data-testid=\"quality-loading\"]").exists()).toBe(false);
		expect(picker.find("[data-testid=\"quality-presets\"]").exists()).toBe(true);
	});
});

describe("DeskQualityPicker 置灰选项", () => {
	it("置灰的帧率、编码与 HDR 带 disabled，并用提示显示服务返回的原因", async () => {
		const options = await buildOptions();

		options.hdr = {
			isDisabled: true,
			reason: "被控端显示器未开启 HDR",
		};
		fakeSource.getQualityOptions.mockResolvedValue(options);

		const picker = await mountPicker();

		expect(picker.find("[data-fps=\"144\"]").attributes("disabled")).toBeDefined();
		expect(picker.find("[data-codec=\"AV1\"]").attributes("disabled")).toBeDefined();
		expect(picker.find("[data-fps=\"120\"]").attributes("disabled")).toBeUndefined();
		expect(picker.find("[data-testid=\"hdr-switch\"]").attributes("disabled")).toBeDefined();
		expect(picker.find("[data-testid=\"hdr-switch\"]").text()).toContain("被控端显示器未开启 HDR");

		const tooltipContents: string[] = [];

		for (const tooltip of picker.findAllComponents(ChTooltip)) {
			if (!tooltip.props("disabled")) {
				tooltipContents.push(tooltip.props("content") ?? "");
			}
		}

		expect(tooltipContents).toContain("本机显示器最高 120 Hz");
		expect(tooltipContents).toContain("本机不支持 AV1 硬件解码");
		expect(tooltipContents).toContain("被控端显示器未开启 HDR");
	});

	it("可选项的提示被禁用，不显示原因", async () => {
		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions());

		const picker = await mountPicker();
		const fpsTooltips = picker.findAllComponents(ChTooltip);
		let enabledTooltipCount = 0;

		for (const tooltip of fpsTooltips) {
			if (!tooltip.props("disabled")) {
				enabledTooltipCount += 1;
			}
		}

		expect(enabledTooltipCount).toBe(2);
	});

	it("置灰的分辨率带 disabled，点击不保存", async () => {
		const options = await buildOptions();

		options.resolutions[0].isDisabled = true;
		options.resolutions[0].reason = "被控端编码器最高 2560×1440";
		fakeSource.getQualityOptions.mockResolvedValue(options);

		const picker = await mountPicker();
		const button = picker.find("[data-resolution=\"3840x2160\"]");

		expect(button.attributes("disabled")).toBeDefined();

		await button.trigger("click");

		expect(fakeSource.saveQualitySelection).not.toHaveBeenCalled();
	});
});

describe("DeskQualityPicker 码率与调整说明", () => {
	it("码率偏高时显示提示文案，并显示推荐码率", async () => {
		const options = await buildOptions();

		options.bitrate.isHigh = true;
		fakeSource.getQualityOptions.mockResolvedValue(options);

		const picker = await mountPicker();

		expect(picker.find("[data-testid=\"bitrate-high\"]").text()).toBe(BITRATE_HIGH_TEXT);
		expect(picker.text()).toContain("当前设置推荐码率 40 Mbps");
	});

	it("码率不高时不显示提示文案", async () => {
		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions());

		const picker = await mountPicker();

		expect(picker.text()).not.toContain(BITRATE_HIGH_TEXT);
	});

	it("码率滑块的范围与步长取自服务返回的值", async () => {
		const options = await buildOptions();

		fakeSource.getQualityOptions.mockResolvedValue(options);

		const picker = await mountPicker();
		const slider = picker.find("input[type=\"range\"]");

		expect(slider.attributes("min")).toBe("1");
		expect(slider.attributes("max")).toBe("150");
		expect(slider.attributes("step")).toBe("0.5");
	});

	it("松开码率滑块后以自定义档位保存新的码率", async () => {
		const options = await buildOptions();

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.saveQualitySelection.mockResolvedValue(options);

		const picker = await mountPicker();
		const slider = picker.find("input[type=\"range\"]");

		await slider.setValue("90");
		await slider.trigger("change");
		await flushPromises();

		expect(fakeSource.saveQualitySelection).toHaveBeenCalledWith(expect.objectContaining({
			deviceId: DEVICE_ID,
			preset: "custom",
			bitrateMbps: 90,
			width: 2560,
			height: 1440,
		}));
	});

	it("adjustments 逐条展示", async () => {
		const options = await buildOptions();

		options.adjustments = [
			"帧率 已调整为 60 fps：被控端显示器最高 60 Hz",
			"编码 已调整为 自动：被控端不支持 AV1 编码",
		];
		fakeSource.getQualityOptions.mockResolvedValue(options);

		const picker = await mountPicker();
		const items = picker.findAll("[data-testid=\"quality-adjustment\"]");

		expect(items.length).toBe(2);
		expect(items[0].text()).toContain("帧率 已调整为 60 fps：被控端显示器最高 60 Hz");
		expect(items[1].text()).toContain("编码 已调整为 自动：被控端不支持 AV1 编码");
	});

	it("没有调整说明时不渲染提示区", async () => {
		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions());

		const picker = await mountPicker();

		expect(picker.find("[data-testid=\"quality-adjustment\"]").exists()).toBe(false);
	});
});

describe("DeskQualityPicker 保存选择", () => {
	it("切换预设档位时保存该档位并用返回值刷新", async () => {
		const options = await buildOptions();
		const saved = await buildOptions();

		saved.selection = {
			preset: "hd",
			width: 3840,
			height: 2160,
			fps: 120,
			bitrateMbps: 113,
			codec: "auto",
			isHdr: false,
		};
		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.saveQualitySelection.mockResolvedValue(saved);

		const picker = await mountPicker();

		await (await findPresetOption(picker, "高清")).trigger("click");
		await flushPromises();

		expect(fakeSource.saveQualitySelection).toHaveBeenCalledWith(expect.objectContaining({
			deviceId: DEVICE_ID,
			displayId: "display-1",
			preset: "hd",
		}));
		expect((await findPresetOption(picker, "高清")).classes()).toContain("is-active");
		expect(picker.find("input[type=\"range\"]").element).toHaveProperty("value", "113");
	});

	it("选择分辨率时以自定义档位保存新的宽高并沿用其他数值", async () => {
		const options = await buildOptions();

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.saveQualitySelection.mockResolvedValue(options);

		const picker = await mountPicker();

		await picker.find("[data-resolution=\"1920x1080\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.saveQualitySelection).toHaveBeenCalledWith({
			deviceId: DEVICE_ID,
			displayId: "display-1",
			preset: "custom",
			width: 1920,
			height: 1080,
			fps: 60,
			bitrateMbps: 40,
			codec: "auto",
			isHdr: false,
		});
	});

	it("选择帧率与编码时分别保存对应字段", async () => {
		const options = await buildOptions();

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.saveQualitySelection.mockResolvedValue(options);

		const picker = await mountPicker();

		await picker.find("[data-fps=\"90\"]").trigger("click");
		await flushPromises();
		await picker.find("[data-codec=\"HEVC\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.saveQualitySelection).toHaveBeenNthCalledWith(1, expect.objectContaining({
			preset: "custom",
			fps: 90,
		}));
		expect(fakeSource.saveQualitySelection).toHaveBeenNthCalledWith(2, expect.objectContaining({
			preset: "custom",
			codec: "HEVC",
		}));
	});

	it("开启 HDR 时以自定义档位保存", async () => {
		const options = await buildOptions();

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.saveQualitySelection.mockResolvedValue(options);

		const picker = await mountPicker();

		await picker.find("[data-testid=\"hdr-switch\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.saveQualitySelection).toHaveBeenCalledWith(expect.objectContaining({
			preset: "custom",
			isHdr: true,
		}));
	});

	it("保存失败时显示错误态与重试，不抛出未处理的拒绝", async () => {
		const options = await buildOptions();

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.saveQualitySelection.mockRejectedValue(new Error("读取被控端信息失败: 超时"));

		const picker = await mountPicker();

		await picker.find("[data-fps=\"90\"]").trigger("click");
		await flushPromises();

		expect(picker.find("[data-testid=\"quality-error\"]").text()).toContain("读取被控端信息失败: 超时");
		expect(picker.find("[data-testid=\"quality-retry\"]").exists()).toBe(true);
		expect(picker.find("[data-testid=\"quality-presets\"]").exists()).toBe(true);
	});
});

describe("DeskQualityPicker 保存失败后控件回到实际生效的选择", () => {
	it("保存预设失败后，选中的预设标签仍是服务返回的档位", async () => {
		const options = await buildOptions();

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.saveQualitySelection.mockRejectedValue(new Error("无法连接本机 DeskLink 服务"));

		const picker = await mountPicker();
		const activeBefore = getSelectedPresetText(picker);

		await (await findPresetOption(picker, "高清")).trigger("click");
		await flushPromises();

		expect(getDeviceQuality(DEVICE_ID).options?.selection.preset).toBe(options.selection.preset);
		expect(getSelectedPresetText(picker)).toBe(activeBefore);
		expect((await findPresetOption(picker, "高清")).classes()).not.toContain("is-active");
	});

	it("保存 HDR 失败后，开关回到原状态", async () => {
		const options = await buildOptions();

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.saveQualitySelection.mockRejectedValue(new Error("保存失败"));

		const picker = await mountPicker();
		const hdrSwitch = picker.find("[data-testid=\"hdr-switch\"]");
		const isOnBefore = hdrSwitch.attributes("aria-checked");

		await hdrSwitch.trigger("click");
		await flushPromises();

		expect(picker.find("[data-testid=\"hdr-switch\"]").attributes("aria-checked")).toBe(isOnBefore);
	});

	it("保存码率失败后，滑块与数值回到原码率", async () => {
		const options = await buildOptions();
		const originalBitrate = options.selection.bitrateMbps;

		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.saveQualitySelection.mockRejectedValue(new Error("保存失败"));

		const picker = await mountPicker();
		const slider = picker.find("input[type=\"range\"]");

		await slider.setValue(originalBitrate + 10);
		await slider.trigger("change");
		await flushPromises();

		expect(fakeSource.saveQualitySelection).toHaveBeenCalled();
		expect(picker.find("input[type=\"range\"]").element).toHaveProperty("value", String(originalBitrate));
		expect(picker.find(".quality__bitrate").text()).toContain(originalBitrate.toFixed(1));
	});
});

describe("DeskQualityPicker 中继锁定", () => {
	it("服务返回 isRelay 时显示中继提示，除流畅外的预设与自定义不可切换", async () => {
		const options = await buildOptions("meeting-room");

		fakeSource.getQualityOptions.mockResolvedValue(options);
		wrapper = mount(DeskQualityPicker, {
			props: {
				deviceId: "meeting-room",
			},
			global: {
				plugins: [
					ChUI,
				],
			},
			attachTo: document.body,
		});
		await flushPromises();

		const picker = wrapper;

		expect(picker.find("[data-testid=\"quality-relay\"]").text()).toContain(RELAY_TEXT);
		expect((await findPresetOption(picker, "高清")).classes()).toContain("is-disabled");
		expect((await findPresetOption(picker, "均衡")).classes()).toContain("is-disabled");
		expect((await findPresetOption(picker, "自定义")).classes()).toContain("is-disabled");
		expect((await findPresetOption(picker, "流畅")).classes()).not.toContain("is-disabled");
		expect((await findPresetOption(picker, "流畅")).classes()).toContain("is-active");
		expect(picker.find("[data-fps=\"60\"]").attributes("disabled")).toBeDefined();
		expect(picker.find("input[type=\"range\"]").attributes("disabled")).toBeDefined();

		await (await findPresetOption(picker, "高清")).trigger("click");

		expect(fakeSource.saveQualitySelection).not.toHaveBeenCalled();
	});

	it("会话中收到 relay-downgraded 事件后锁定为流畅并显示事件携带的提示", async () => {
		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions());

		const picker = await mountPicker();

		expect(picker.find("[data-testid=\"quality-relay\"]").element.closest(".desk-expand")?.classList.contains("is-open")).toBe(false);
		expect((await findPresetOption(picker, "均衡")).classes()).toContain("is-active");

		const relayOptions = await buildOptions("meeting-room");

		relayOptions.deviceId = DEVICE_ID;
		fakeSource.getQualityOptions.mockClear();
		fakeSource.getQualityOptions.mockResolvedValue(relayOptions);
		fakeSource.handlers.relay({
			deviceId: DEVICE_ID,
			previousPreset: "balanced",
			message: RELAY_TEXT,
		});
		await flushPromises();

		expect(fakeSource.getQualityOptions).toHaveBeenCalledTimes(1);
		expect(picker.find("[data-testid=\"quality-relay\"]").text()).toContain(RELAY_TEXT);
		expect(picker.find("[data-testid=\"quality-relay\"]").element.closest(".desk-expand")?.classList.contains("is-open")).toBe(true);
		expect((await findPresetOption(picker, "流畅")).classes()).toContain("is-active");
		expect((await findPresetOption(picker, "均衡")).classes()).not.toContain("is-active");
		expect((await findPresetOption(picker, "高清")).classes()).toContain("is-disabled");
		expect(picker.find("[data-resolution=\"1920x1080\"]").attributes("disabled")).toBeDefined();
	});

	it("收到 direct-restored 事件后显示恢复为原档位按钮，点击后调用 restorePreset 并清除按钮", async () => {
		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions());

		const picker = await mountPicker();

		fakeSource.handlers.relay({
			deviceId: DEVICE_ID,
			previousPreset: "hd",
			message: RELAY_TEXT,
		});
		fakeSource.handlers.direct({
			deviceId: DEVICE_ID,
			previousPreset: "hd",
		});
		await flushPromises();

		const restoreButton = picker.find("[data-testid=\"quality-restore\"]");

		expect(restoreButton.text()).toBe("恢复为 高清");
		expect(picker.find("[data-testid=\"quality-relay\"]").element.closest(".desk-expand")?.classList.contains("is-open")).toBe(false);
		expect((await findPresetOption(picker, "高清")).classes()).not.toContain("is-disabled");

		await restoreButton.trigger("click");
		await flushPromises();

		expect(fakeSource.restorePreset).toHaveBeenCalledWith({
			deviceId: DEVICE_ID,
		});
		expect(picker.find("[data-testid=\"quality-restore\"]").exists()).toBe(false);
		expect(getDeviceQuality(DEVICE_ID).restorePreset).toBe("");
	});

	it("恢复失败时保留按钮并显示错误", async () => {
		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions());
		fakeSource.restorePreset.mockRejectedValue(new Error("当前仍为中继连接"));

		const picker = await mountPicker();

		fakeSource.handlers.direct({
			deviceId: DEVICE_ID,
			previousPreset: "custom",
		});
		await flushPromises();

		expect(picker.find("[data-testid=\"quality-restore\"]").text()).toBe("恢复为 自定义");

		await picker.find("[data-testid=\"quality-restore\"]").trigger("click");
		await flushPromises();

		expect(picker.find("[data-testid=\"quality-restore\"]").exists()).toBe(true);
		expect(picker.find("[data-testid=\"quality-error\"]").text()).toContain("当前仍为中继连接");
	});
});

describe("DeskQualityPicker 虚拟显示器", () => {
	it("isVirtualDisplay 时显示虚拟显示器（防窥）说明并作为目标显示", async () => {
		const options = await buildOptions();

		options.isVirtualDisplay = true;
		options.selectedDisplayId = "virtual-privacy";
		fakeSource.getQualityOptions.mockResolvedValue(options);

		const picker = await mountPicker();

		expect(picker.find("[data-testid=\"quality-virtual\"]").text()).toContain("虚拟显示器（防窥）");
		expect(picker.find("[data-testid=\"quality-caps\"]").text()).toContain("虚拟显示器（防窥）");
	});

	it("不是虚拟显示器时不显示该说明", async () => {
		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions());

		const picker = await mountPicker();

		expect(picker.find("[data-testid=\"quality-virtual\"]").element.closest(".desk-expand")?.classList.contains("is-open")).toBe(false);
	});
});

describe("DeskQualityPicker 加载失败", () => {
	it("读取失败时显示错误消息与重试按钮，不渲染选项，点击重试后恢复", async () => {
		fakeSource.getQualityOptions.mockRejectedValueOnce(new Error("对方设备不在线"));

		const picker = await mountPicker();

		expect(picker.find("[data-testid=\"quality-error\"]").text()).toContain("对方设备不在线");
		expect(picker.find("[data-testid=\"quality-loading\"]").exists()).toBe(false);
		expect(picker.find("[data-testid=\"quality-presets\"]").exists()).toBe(false);

		fakeSource.getQualityOptions.mockResolvedValueOnce(await buildOptions());

		await picker.find("[data-testid=\"quality-retry\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.getQualityOptions).toHaveBeenCalledTimes(2);
		expect(picker.find("[data-testid=\"quality-error\"]").exists()).toBe(false);
		expect(picker.find("[data-testid=\"quality-presets\"]").exists()).toBe(true);
	});
});

describe("DeskQualityPicker 订阅生命周期", () => {
	it("挂载时订阅三个事件，卸载时全部取消并取消设备订阅", async () => {
		fakeSource.getQualityOptions.mockResolvedValue(await buildOptions());

		const picker = await mountPicker();

		expect(fakeSource.cancelers.length).toBe(3);

		picker.unmount();
		wrapper = null;
		await flushPromises();

		for (const canceler of fakeSource.cancelers) {
			expect(canceler).toHaveBeenCalledTimes(1);
		}

		expect(fakeSource.stopWatchingHostInfo).toHaveBeenCalledWith({
			deviceId: DEVICE_ID,
		});
	});

	it("设备编号变化时读取新设备并取消旧设备订阅", async () => {
		fakeSource.getQualityOptions.mockResolvedValueOnce(await buildOptions(DEVICE_ID));
		fakeSource.getQualityOptions.mockResolvedValueOnce(await buildOptions("office-pc"));

		const picker = await mountPicker();

		await picker.setProps({
			deviceId: "office-pc",
		});
		await flushPromises();

		expect(fakeSource.getQualityOptions).toHaveBeenLastCalledWith(expect.objectContaining({
			deviceId: "office-pc",
		}));
		expect(fakeSource.stopWatchingHostInfo).toHaveBeenCalledWith({
			deviceId: DEVICE_ID,
		});
		expect(picker.find("[data-testid=\"quality-caps\"]").text()).toContain("主显示器 · 2560×1440 · 60 Hz");
	});
});

describe("DeskQualityPicker 收起动画", () => {
	it("紧凑模式且预设为自定义时详情行展开", async () => {
		const options = await buildOptions();

		options.selection.preset = "custom";
		fakeSource.getQualityOptions.mockResolvedValue(options);

		const picker = await mountPicker(true);

		expect(getDetailExpand(picker).classes()).toContain("is-open");
	});

	it("紧凑模式从自定义点击预设时详情行收起但内容节点保留", async () => {
		const custom = await buildOptions();
		const saved = await buildOptions();

		custom.selection.preset = "custom";
		fakeSource.getQualityOptions.mockResolvedValue(custom);
		fakeSource.saveQualitySelection.mockResolvedValue(saved);

		const picker = await mountPicker(true);

		await (await findPresetOption(picker, "均衡")).trigger("click");
		await flushPromises();

		expect(getDetailExpand(picker).classes()).not.toContain("is-open");
		expect(picker.find(DETAIL_SELECTOR).exists()).toBe(true);
	});

	it("紧凑模式预设态切到自定义时详情行展开", async () => {
		const options = await buildOptions();
		const custom = await buildOptions();

		custom.selection.preset = "custom";
		fakeSource.getQualityOptions.mockResolvedValue(options);
		fakeSource.saveQualitySelection.mockResolvedValue(custom);

		const picker = await mountPicker(true);

		expect(getDetailExpand(picker).classes()).not.toContain("is-open");

		await (await findPresetOption(picker, "自定义")).trigger("click");
		await flushPromises();

		expect(getDetailExpand(picker).classes()).toContain("is-open");
	});

	it("中继状态由锁定变为解除时提示区外层与中继容器收起，提示文字保留", async () => {
		const options = await buildOptions("meeting-room");

		fakeSource.getQualityOptions.mockResolvedValue(options);
		wrapper = mount(DeskQualityPicker, {
			props: {
				deviceId: "meeting-room",
			},
			global: {
				plugins: [
					ChUI,
				],
			},
			attachTo: document.body,
		});
		await flushPromises();

		const picker = wrapper;
		const relayExpand = picker.find("[data-testid=\"quality-relay\"]").element.closest(".desk-expand");

		expect(getNotesExpand(picker).classes()).toContain("is-open");
		expect(relayExpand?.classList.contains("is-open")).toBe(true);
		expect(relayExpand?.getAttribute("aria-hidden")).toBe("false");

		const direct = await buildOptions("meeting-room");

		direct.isRelay = false;
		fakeSource.handlers.options(direct);
		await flushPromises();

		expect(getNotesExpand(picker).classes()).not.toContain("is-open");
		expect(relayExpand?.classList.contains("is-open")).toBe(false);
		expect(relayExpand?.getAttribute("aria-hidden")).toBe("true");
		expect(picker.text()).toContain(RELAY_TEXT);
	});
});

/**
 * 挂载指定设备的设备卡片
 * @param kind 链路类型，离线设备没有更多按钮
 */
function mountCard(kind: "direct" | "offline"): VueWrapper {
	const device = buildDeskDevice({
		deviceId: "office-pc",
		name: "办公室台式机",
		dnsName: "office-pc.tail.example.com",
		regionName: "",
		kind,
		latencyMs: kind === "offline" ? 0 : 12,
	});

	wrapper = mount(DeviceCard, {
		props: {
			device,
		},
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
			components: {
				DeskQualityPicker,
			},
		},
	});

	return wrapper;
}

/**
 * 点击更多菜单中的某一项
 * @param card 设备卡片
 * @param label 菜单项文字
 */
async function pickMoreItem(card: VueWrapper, label: string): Promise<void> {
	await card.find("[data-action=\"more\"]").trigger("click");
	await flushPromises();

	const items = document.body.querySelectorAll<HTMLButtonElement>("[role=\"menuitem\"]");
	let target: HTMLButtonElement | null = null;

	for (const item of items) {
		if (item.textContent?.trim() === label) {
			target = item;
		}
	}

	if (target === null) {
		throw new Error(`没有找到菜单项 ${label}`);
	}

	target.click();
	await flushPromises();
}

describe("设备卡片更多菜单", () => {
	beforeEach(() => {
		fakeSource.getQualityOptions.mockImplementation((request) => mockQualityDataSource.getQualityOptions(request));
		fakeSource.switchDisplay.mockImplementation((request) => mockQualityDataSource.switchDisplay(request));
	});

	it("在线设备有更多按钮，菜单只有显示器与画质两项", async () => {
		const card = mountCard("direct");

		await card.find("[data-action=\"more\"]").trigger("click");
		await flushPromises();

		const labels: string[] = [];

		for (const item of document.body.querySelectorAll("[role=\"menuitem\"]")) {
			labels.push(item.textContent?.trim() ?? "");
		}

		expect(labels).toEqual([
			"显示器",
			"画质",
		]);
	});

	it("离线设备没有更多按钮", () => {
		const card = mountCard("offline");

		expect(card.find("[data-action=\"more\"]").exists()).toBe(false);
	});

	it("选择显示器后列出被控端显示器的名称、分辨率、刷新率与主屏", async () => {
		const card = mountCard("direct");

		await pickMoreItem(card, "显示器");

		expect(fakeSource.getQualityOptions).toHaveBeenCalledWith({
			deviceId: "office-pc",
			displayId: "",
		});

		const listText = document.body.querySelector("[data-testid=\"display-list\"]")?.textContent ?? "";

		expect(listText).toContain("主显示器（主屏）");
		expect(listText).toContain("2560×1440 · 60 Hz");
		expect(listText).toContain("副显示器");
		expect(listText).toContain("1920×1080 · 60 Hz");
	});

	it("选择另一块显示器时调用切换显示器并用返回值刷新", async () => {
		const card = mountCard("direct");

		await pickMoreItem(card, "显示器");

		const radios = document.body.querySelectorAll<HTMLInputElement>("[data-testid=\"display-list\"] input[type=\"radio\"]");

		radios[1].click();
		await flushPromises();

		expect(fakeSource.switchDisplay).toHaveBeenCalledWith({
			deviceId: "office-pc",
			displayId: "display-2",
		});
		expect(qualityState.devices["office-pc"].options?.selectedDisplayId).toBe("display-2");
	});

	it("切换显示器失败后，单选仍停在服务返回的显示器", async () => {
		fakeSource.switchDisplay.mockRejectedValue(new Error("会话中无法切换到虚拟显示器，请使用防窥开关"));

		const card = mountCard("direct");

		await pickMoreItem(card, "显示器");

		const radiosBefore = document.body.querySelectorAll<HTMLInputElement>("[data-testid=\"display-list\"] input[type=\"radio\"]");

		expect(radiosBefore[0].checked).toBe(true);

		radiosBefore[1].click();
		await flushPromises();

		const radiosAfter = document.body.querySelectorAll<HTMLInputElement>("[data-testid=\"display-list\"] input[type=\"radio\"]");

		expect(qualityState.devices["office-pc"].options?.selectedDisplayId).toBe("display-1");
		expect(radiosAfter[0].checked).toBe(true);
		expect(radiosAfter[1].checked).toBe(false);
	});

	it("读取显示器失败时显示错误，点击重试后恢复列表", async () => {
		fakeSource.getQualityOptions.mockRejectedValueOnce(new Error("对方设备不在线"));

		const card = mountCard("direct");

		await pickMoreItem(card, "显示器");

		expect(document.body.querySelector("[data-testid=\"display-error\"]")?.textContent).toContain("对方设备不在线");
		expect(document.body.querySelector("[data-testid=\"display-list\"]")).toBeNull();

		document.body.querySelector<HTMLButtonElement>("[data-testid=\"display-retry\"]")?.click();
		await flushPromises();

		expect(document.body.querySelector("[data-testid=\"display-error\"]")).toBeNull();
		expect(document.body.querySelector("[data-testid=\"display-list\"]")).not.toBeNull();
	});

	it("关闭显示器对话框时取消设备订阅与事件订阅", async () => {
		const card = mountCard("direct");

		await pickMoreItem(card, "显示器");

		expect(fakeSource.stopWatchingHostInfo).not.toHaveBeenCalled();

		document.body.querySelector<HTMLButtonElement>("button[aria-label=\"关闭\"]")?.click();
		await flushPromises();

		expect(fakeSource.stopWatchingHostInfo).toHaveBeenCalledWith({
			deviceId: "office-pc",
		});

		for (const canceler of fakeSource.cancelers) {
			expect(canceler).toHaveBeenCalledTimes(1);
		}
	});

	it("选择画质后打开画质选择器并读取该设备的选项", async () => {
		const card = mountCard("direct");

		await pickMoreItem(card, "画质");

		expect(fakeSource.getQualityOptions).toHaveBeenCalledWith(expect.objectContaining({
			deviceId: "office-pc",
		}));
		expect(document.body.querySelector(".quality")).not.toBeNull();
		expect(document.body.querySelector("[data-testid=\"quality-presets\"]")).not.toBeNull();
	});
});

describe("设置页与串流页保存失败后控件回到实际生效的选择", () => {
	beforeEach(() => {
		fakeSource.getQualityOptions.mockImplementation((request) => mockQualityDataSource.getQualityOptions(request));
		deskData.devices = [
			buildDeskDevice({
				deviceId: "office-pc",
				name: "办公室台式机",
				dnsName: "office-pc.tail.example.com",
				regionName: "",
				kind: "direct",
				latencyMs: 12,
			}),
		];
		prototypeState.qualityHostId = "office-pc";
	});

	it("保存默认档位失败后，档位标签仍停在已保存的档位并显示错误", async () => {
		fakeSource.setDefaultPreset.mockRejectedValue(new Error("无法连接本机 DeskLink 服务"));
		wrapper = mount(QualitySection, {
			attachTo: document.body,
			global: {
				plugins: [
					ChUI,
				],
				components: {
					DeskQualityPicker,
				},
			},
		});
		await flushPromises();

		const defaultTabs = "[data-testid=\"quality-default-preset\"] [role=\"tab\"]";
		const activeBefore = wrapper.find(`${defaultTabs}.is-active`).text();

		for (const tab of wrapper.findAll(defaultTabs)) {
			if (tab.text() !== activeBefore) {
				await tab.trigger("click");
				break;
			}
		}

		await flushPromises();

		expect(fakeSource.setDefaultPreset).toHaveBeenCalledTimes(1);
		expect(qualityState.defaultPreset).toBe("balanced");
		expect(wrapper.find(`${defaultTabs}.is-active`).text()).toBe(activeBefore);
		expect(wrapper.find("[data-testid=\"quality-default-error\"]").text()).toContain("无法连接本机 DeskLink 服务");
	});

	it("设置页切换显示器失败后，显示器标签仍停在服务返回的显示器", async () => {
		fakeSource.switchDisplay.mockRejectedValue(new Error("切换失败"));
		wrapper = mount(QualitySection, {
			attachTo: document.body,
			global: {
				plugins: [
					ChUI,
				],
				components: {
					DeskQualityPicker,
				},
			},
		});
		await flushPromises();

		const displayTabs = "[data-testid=\"quality-displays\"] [role=\"tab\"]";
		const activeBefore = wrapper.find(`${displayTabs}.is-active`).text();

		for (const tab of wrapper.findAll(displayTabs)) {
			if (tab.text() !== activeBefore) {
				await tab.trigger("click");
				break;
			}
		}

		await flushPromises();

		expect(fakeSource.switchDisplay).toHaveBeenCalledTimes(1);
		expect(wrapper.find(`${displayTabs}.is-active`).text()).toBe(activeBefore);
	});

	it("串流页切换显示器失败后，单选仍停在服务返回的显示器并显示错误", async () => {
		fakeSource.switchDisplay.mockRejectedValue(new Error("会话中无法切换到虚拟显示器，请使用防窥开关"));

		const router = createRouter({
			history: createMemoryHistory(),
			routes: [
				{
					path: "/devices",
					component: {
						template: "<div></div>",
					},
				},

				{
					path: "/stream/:deviceId",
					component: StreamView,
				},
			],
		});

		await router.push("/stream/office-pc");
		await router.isReady();

		wrapper = mount(StreamView, {
			attachTo: document.body,
			global: {
				plugins: [
					ChUI,
					router,
				],
				components: {
					DeskQualityPicker,
				},
			},
		});
		await flushPromises();
		await wrapper.find("[data-tool=\"monitor\"]").trigger("click");
		await flushPromises();

		const radioSelector = "[data-testid=\"monitor-list\"] input[type=\"radio\"]";
		const radiosBefore = wrapper.findAll(radioSelector);

		expect(radiosBefore.length).toBeGreaterThan(1);
		expect((radiosBefore[0].element as HTMLInputElement).checked).toBe(true);

		(radiosBefore[1].element as HTMLInputElement).click();
		await flushPromises();

		const radiosAfter = wrapper.findAll(radioSelector);

		expect(fakeSource.switchDisplay).toHaveBeenCalledTimes(1);
		expect((radiosAfter[0].element as HTMLInputElement).checked).toBe(true);
		expect((radiosAfter[1].element as HTMLInputElement).checked).toBe(false);
		expect(wrapper.find("[data-testid=\"monitor-error\"]").text()).toContain("会话中无法切换到虚拟显示器");
	});
});
