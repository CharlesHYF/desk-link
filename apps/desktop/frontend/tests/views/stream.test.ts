/**
 * 串流页的单元测试：真实设备显示器列表为空时回退默认显示器，设备不存在时跳转设备列表，断开、会话结束与被控端自动切换显示器的提示和跳转，以及串流统计的显示与无数据时的空状态
 * 创建日期：2026-12-07
 * 修改日期：2026-12-08
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI, toast } from "@/components";
import DeskQualityPicker from "@/components/DeskQualityPicker/index.vue";
import { deskData, deskStatus, loadDeskData, prototypeState, qualityState } from "@/store";
import { buildDeskDevice } from "@/utils/deskDevice";
import { mockQualityDataSource } from "@/services/modules/mock";
import { DEFAULT_DISPLAY } from "@/utils/streamQuality";
import StreamView from "@/views/Stream/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { DeskDevice, QualityOptionsRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	handlers: {} as Record<string, (payload: unknown) => void>,
	getLocalStatus: vi.fn(),
	endConnection: vi.fn(),
	getQualityOptions: vi.fn(),
	switchDisplay: vi.fn(),
}));

vi.mock("@/services", async () => {
	const mockModule = await vi.importActual<typeof import("@/services/modules/mock")>("@/services/modules/mock");

	/**
	 * 登记事件处理函数并返回取消订阅函数
	 */
	function subscribe(eventName: string) {
		return (handler: (payload: unknown) => void) => {
			fakeSource.handlers[eventName] = handler;

			return vi.fn();
		};
	}

	return {
		deskDataSource: {
			loadSnapshot: mockModule.mockDeskDataSource.loadSnapshot,
			getLocalStatus: fakeSource.getLocalStatus,
			endConnection: fakeSource.endConnection,
			onNodeState: subscribe("nodeState"),
			onServiceStatus: subscribe("serviceStatus"),
			onConnectProgress: subscribe("connectProgress"),
			onConnectFinished: subscribe("connectFinished"),
			onSessionEnded: subscribe("sessionEnded"),
		},
		installerDataSource: {},
		qualityDataSource: {
			getQualityOptions: fakeSource.getQualityOptions,
			switchDisplay: fakeSource.switchDisplay,
			stopWatchingHostInfo: vi.fn().mockResolvedValue(undefined),
			onQualityOptions: subscribe("qualityOptions"),
			onRelayDowngraded: subscribe("relayDowngraded"),
			onDirectRestored: subscribe("directRestored"),
		},
	};
});

const STALE_MONITOR_ID = "stale-monitor";

const PRIMARY_DISPLAY_ID = "display-1";

const SECONDARY_DISPLAY_ID = "display-2";

const RECONNECT_WAIT_MS = 5000;

const STATS_WAIT_MS = 5000;

let wrapper: VueWrapper | null = null;

/**
 * 组装后台提供的真实设备，显示器列表为空
 */
function buildRealDevice(): DeskDevice {
	return buildDeskDevice({
		deviceId: "peer-1",
		name: "Peer",
		dnsName: "peer.tail.example.com",
		regionName: "",
		kind: "direct",
		latencyMs: 12,
	});
}

/**
 * 读取模拟数据源的画质可选项，并指定当前选中的显示器
 * @param selectedDisplayId 选中的显示器编号
 */
async function buildQualityOptions(selectedDisplayId: string): Promise<QualityOptionsRespVO> {
	const options = await mockQualityDataSource.getQualityOptions({
		deviceId: "peer-1",
		displayId: selectedDisplayId,
	});

	options.host.activeDisplayId = selectedDisplayId;

	return options;
}

/**
 * 在指定路径挂载串流页并返回路由，便于检查跳转
 * @param path 初始路由路径
 */
async function mountStream(path: string) {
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

	await router.push(path);
	await router.isReady();

	wrapper = mount(StreamView, {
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

	return {
		page: wrapper,
		router,
	};
}

beforeEach(async () => {
	fakeSource.getLocalStatus.mockReset().mockRejectedValue(new Error("未提供本机状态"));
	fakeSource.endConnection.mockReset().mockResolvedValue(undefined);
	fakeSource.getQualityOptions.mockReset().mockRejectedValue(new Error("未提供画质选项"));
	fakeSource.switchDisplay.mockReset().mockRejectedValue(new Error("未提供显示器切换"));
	qualityState.devices = {};
	await loadDeskData();
	prototypeState.qualityHostId = "";
	prototypeState.qualityMonitorId = STALE_MONITOR_ID;
	prototypeState.viewState = "success";
	deskStatus.connect.status = "idle";
	deskData.devices = [];
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.useRealTimers();
	vi.restoreAllMocks();
});

describe("串流页兼容真实设备", () => {
	it("显示器列表为空的设备挂载不抛错，显示器编号回退到默认显示器", async () => {
		deskData.devices = [
			buildRealDevice(),
		];

		const { page, router } = await mountStream("/stream/peer-1");

		expect(prototypeState.qualityHostId).toBe("peer-1");
		expect(prototypeState.qualityMonitorId).toBe(DEFAULT_DISPLAY.id);
		expect(page.text()).toContain("Peer");
		expect(router.currentRoute.value.path).toBe("/stream/peer-1");
	});

	it("显示器列表为空时打开画质面板仍能渲染画质选择器", async () => {
		deskData.devices = [
			buildRealDevice(),
		];

		const { page } = await mountStream("/stream/peer-1");

		await page.find("[data-tool=\"quality\"]").trigger("click");
		await flushPromises();

		expect(page.find(".quality").exists()).toBe(true);
		expect(page.text()).toContain(DEFAULT_DISPLAY.label);
	});

	it("显示器列表为空时打开显示器面板列出默认显示器", async () => {
		deskData.devices = [
			buildRealDevice(),
		];

		const { page } = await mountStream("/stream/peer-1");

		await page.find("[data-tool=\"monitor\"]").trigger("click");
		await flushPromises();

		expect(page.text()).toContain(DEFAULT_DISPLAY.label);
	});
});

describe("串流页统计显示", () => {
	it("没有真实统计时显示暂无数据，不出现 ms 与 Mbps 数值", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		deskData.streamStats = null;

		const { page } = await mountStream("/stream/peer-1");
		const statsText = page.find("[data-testid=\"stream-stats\"]").text();

		expect(statsText).toContain("暂无数据");
		expect(statsText).not.toMatch(/\d\s*ms/);
		expect(statsText).not.toMatch(/\d\s*Mbps/);
	});

	it("没有真实统计时挂载后经过多个统计周期仍不生成数值", async () => {
		vi.useFakeTimers();
		deskData.devices = [
			buildRealDevice(),
		];
		deskData.streamStats = null;

		const { page } = await mountStream("/stream/peer-1");
		await vi.advanceTimersByTimeAsync(STATS_WAIT_MS);

		expect(page.find("[data-testid=\"stream-stats\"]").text()).toContain("暂无数据");
		expect(page.find("[data-testid=\"stream-stats\"]").text()).not.toMatch(/Mbps/);
	});

	it("数据源提供统计时显示延迟与码率", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		deskData.streamStats = {
			latencyMs: 12,
			bitrateMbps: 18.5,
			bitrateHistory: [
				18,
				19,
			],
		};

		const { page } = await mountStream("/stream/peer-1");
		const statsText = page.find("[data-testid=\"stream-stats\"]").text();

		expect(statsText).toContain("12 ms");
		expect(statsText).toContain("18.5 Mbps");
		expect(statsText).not.toContain("暂无数据");
	});
});

describe("串流页工具栏", () => {
	it("只提供画质、显示器与文件传输三个工具，不再提供防窥入口", async () => {
		deskData.devices = [
			buildRealDevice(),
		];

		const { page } = await mountStream("/stream/peer-1");

		expect(page.find("[data-tool=\"quality\"]").exists()).toBe(true);
		expect(page.find("[data-tool=\"monitor\"]").exists()).toBe(true);
		expect(page.find("[data-tool=\"files\"]").exists()).toBe(true);
		expect(page.find("[data-tool=\"privacy\"]").exists()).toBe(false);
		expect(page.find("[data-testid=\"privacy-switch\"]").exists()).toBe(false);
		expect(page.text()).not.toContain("防窥");
	});
});

describe("串流页设备不存在", () => {
	it("设备列表为空时挂载不抛错并跳转到设备列表", async () => {
		const { page, router } = await mountStream("/stream/peer-1");

		expect(router.currentRoute.value.path).toBe("/devices");
		expect(page.find(".stream").exists()).toBe(false);
	});

	it("路由设备编号不在列表中时不回退到第一台设备，跳转到设备列表", async () => {
		deskData.devices = [
			buildRealDevice(),
		];

		const { page, router } = await mountStream("/stream/missing");

		expect(router.currentRoute.value.path).toBe("/devices");
		expect(prototypeState.qualityHostId).toBe("");
		expect(prototypeState.qualityMonitorId).toBe(STALE_MONITOR_ID);
		expect(page.find(".stream").exists()).toBe(false);
	});
});

describe("串流页会话结束", () => {
	it.each([
		{
			title: "没有原因时提示连接已断开并跳转到设备列表",
			errorMessage: "",
			expectedText: "与 Peer 的连接已断开",
		},

		{
			title: "带原因时提示连接已断开与原因并跳转到设备列表",
			errorMessage: "对端退出了 Moonlight",
			expectedText: "与 Peer 的连接已断开：对端退出了 Moonlight",
		},
	])("$title", async ({ errorMessage, expectedText }) => {
		vi.useFakeTimers();
		deskData.devices = [
			buildRealDevice(),
		];
		const successSpy = vi.spyOn(toast, "success");
		const infoSpy = vi.spyOn(toast, "info");
		const errorSpy = vi.spyOn(toast, "error");

		const { router } = await mountStream("/stream/peer-1");
		infoSpy.mockClear();

		fakeSource.handlers.sessionEnded({
			deviceId: "peer-1",
			errorMessage,
		});
		await flushPromises();
		await vi.advanceTimersByTimeAsync(RECONNECT_WAIT_MS);
		await flushPromises();

		expect(successSpy).not.toHaveBeenCalledWith("已重新连接");
		expect(successSpy).not.toHaveBeenCalled();

		const endedSpy = errorMessage === "" ? infoSpy : errorSpy;

		expect(endedSpy).toHaveBeenCalledTimes(1);
		expect(endedSpy).toHaveBeenCalledWith(expectedText);
		expect(expectedText).toContain("连接已断开");
		expect(router.currentRoute.value.path).toBe("/devices");
	});

	it("会话结束事件的设备不是当前串流设备时不提示也不跳转", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		const infoSpy = vi.spyOn(toast, "info");
		const errorSpy = vi.spyOn(toast, "error");

		const { router } = await mountStream("/stream/peer-1");
		infoSpy.mockClear();

		fakeSource.handlers.sessionEnded({
			deviceId: "peer-other",
			errorMessage: "",
		});
		await flushPromises();

		expect(infoSpy).not.toHaveBeenCalled();
		expect(errorSpy).not.toHaveBeenCalled();
		expect(router.currentRoute.value.path).toBe("/stream/peer-1");
	});
});

describe("串流页断开", () => {
	it("点击断开按钮调用一次 endConnection，成功后跳转设备列表并只提示一次", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		const infoSpy = vi.spyOn(toast, "info");

		const { page, router } = await mountStream("/stream/peer-1");
		infoSpy.mockClear();

		await page.find("[data-action=\"disconnect\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.endConnection).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledWith("已断开与 Peer 的连接");
		expect(router.currentRoute.value.path).toBe("/devices");
	});

	it("断开期间收到会话结束事件不再重复提示", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		fakeSource.endConnection.mockImplementation(async () => {
			fakeSource.handlers.sessionEnded({
				deviceId: "peer-1",
				errorMessage: "",
			});
		});
		const infoSpy = vi.spyOn(toast, "info");
		const errorSpy = vi.spyOn(toast, "error");

		const { page, router } = await mountStream("/stream/peer-1");
		infoSpy.mockClear();

		await page.find("[data-action=\"disconnect\"]").trigger("click");
		await flushPromises();

		expect(infoSpy).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledWith("已断开与 Peer 的连接");
		expect(errorSpy).not.toHaveBeenCalled();
		expect(router.currentRoute.value.path).toBe("/devices");
	});

	it("点击放弃并断开按钮同样调用一次 endConnection 并跳转设备列表", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		prototypeState.viewState = "error";
		const infoSpy = vi.spyOn(toast, "info");

		const { page, router } = await mountStream("/stream/peer-1");
		infoSpy.mockClear();

		const buttons = page.findAll(".stream__overlay-box button");

		expect(buttons.length).toBe(1);

		await buttons[0].trigger("click");
		await flushPromises();

		expect(fakeSource.endConnection).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledWith("已断开与 Peer 的连接");
		expect(router.currentRoute.value.path).toBe("/devices");
	});

	it("endConnection 抛错时提示错误原因并停留在串流页", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		fakeSource.endConnection.mockRejectedValue(new Error("结束会话失败"));
		const infoSpy = vi.spyOn(toast, "info");
		const errorSpy = vi.spyOn(toast, "error");

		const { page, router } = await mountStream("/stream/peer-1");
		infoSpy.mockClear();

		await page.find("[data-action=\"disconnect\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.endConnection).toHaveBeenCalledTimes(1);
		expect(errorSpy).toHaveBeenCalledTimes(1);
		expect(errorSpy.mock.calls[0][0]).toContain("结束会话失败");
		expect(infoSpy).not.toHaveBeenCalled();
		expect(router.currentRoute.value.path).toBe("/stream/peer-1");
	});

	it("endConnection 失败后再次收到会话结束事件仍提示连接已断开", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		fakeSource.endConnection.mockRejectedValue(new Error("结束会话失败"));
		const infoSpy = vi.spyOn(toast, "info");
		vi.spyOn(toast, "error");

		const { page, router } = await mountStream("/stream/peer-1");
		infoSpy.mockClear();

		await page.find("[data-action=\"disconnect\"]").trigger("click");
		await flushPromises();

		fakeSource.handlers.sessionEnded({
			deviceId: "peer-1",
			errorMessage: "",
		});
		await flushPromises();

		expect(infoSpy).toHaveBeenCalledWith("与 Peer 的连接已断开");
		expect(router.currentRoute.value.path).toBe("/devices");
	});
});

describe("串流页被控端自动切换显示器", () => {
	it("推送中 selectedDisplayId 由 A 变为主屏时提示被控端显示器已断开", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		fakeSource.getQualityOptions.mockResolvedValue(await buildQualityOptions(SECONDARY_DISPLAY_ID));
		const infoSpy = vi.spyOn(toast, "info");

		await mountStream("/stream/peer-1");

		expect(prototypeState.qualityMonitorId).toBe(SECONDARY_DISPLAY_ID);

		infoSpy.mockClear();
		fakeSource.handlers.qualityOptions(await buildQualityOptions(PRIMARY_DISPLAY_ID));
		await flushPromises();

		expect(infoSpy).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledWith("被控端显示器已断开，已切换到 主显示器");
		expect(prototypeState.qualityMonitorId).toBe(PRIMARY_DISPLAY_ID);
	});

	it("首次加载选项时由默认显示器变为真实显示器不提示", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		fakeSource.getQualityOptions.mockResolvedValue(await buildQualityOptions(PRIMARY_DISPLAY_ID));
		const infoSpy = vi.spyOn(toast, "info");

		await mountStream("/stream/peer-1");

		expect(prototypeState.qualityMonitorId).toBe(PRIMARY_DISPLAY_ID);
		expect(infoSpy).not.toHaveBeenCalled();
	});

	it("用户经 changeMonitor 切换显示器只提示已切换一条，不提示被控端显示器已断开", async () => {
		deskData.devices = [
			buildRealDevice(),
		];
		fakeSource.getQualityOptions.mockResolvedValue(await buildQualityOptions(PRIMARY_DISPLAY_ID));
		fakeSource.switchDisplay.mockResolvedValue(await buildQualityOptions(SECONDARY_DISPLAY_ID));
		const infoSpy = vi.spyOn(toast, "info");

		const { page } = await mountStream("/stream/peer-1");

		await page.find("[data-tool=\"monitor\"]").trigger("click");
		await flushPromises();
		infoSpy.mockClear();

		const radios = page.findAll("[data-testid=\"monitor-list\"] input[type=\"radio\"]");

		expect(radios.length).toBe(2);

		await radios[1].trigger("change");
		await flushPromises();

		expect(fakeSource.switchDisplay).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledWith("已切换到 副显示器，画质选项已更新");
		expect(prototypeState.qualityMonitorId).toBe(SECONDARY_DISPLAY_ID);
	});
});
