/**
 * 串流页的单元测试：真实设备显示器列表为空时回退默认显示器，设备不存在时跳转设备列表，断开与会话结束的提示和跳转
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI, toast } from "@/components";
import DeskQualityPicker from "@/components/DeskQualityPicker/index.vue";
import { deskData, deskStatus, loadDeskData, prototypeState } from "@/store";
import { buildDeskDevice } from "@/utils/deskDevice";
import { DEFAULT_DISPLAY } from "@/utils/streamQuality";
import StreamView from "@/views/Stream/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { DeskDevice } from "@/types";

const fakeSource = vi.hoisted(() => ({
	handlers: {} as Record<string, (payload: unknown) => void>,
	getLocalStatus: vi.fn(),
	endConnection: vi.fn(),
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
	};
});

const STALE_MONITOR_ID = "stale-monitor";

const RECONNECT_WAIT_MS = 5000;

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
	await loadDeskData();
	prototypeState.qualityHostId = "";
	prototypeState.qualityMonitorId = STALE_MONITOR_ID;
	prototypeState.viewState = "success";
	prototypeState.isPrivacyOn = false;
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
		prototypeState.isPrivacyOn = true;
		const infoSpy = vi.spyOn(toast, "info");

		const { page, router } = await mountStream("/stream/peer-1");
		infoSpy.mockClear();

		await page.find("[data-action=\"disconnect\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.endConnection).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledWith("已断开与 Peer 的连接");
		expect(prototypeState.isPrivacyOn).toBe(false);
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
		prototypeState.isPrivacyOn = true;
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
		expect(prototypeState.isPrivacyOn).toBe(true);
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
