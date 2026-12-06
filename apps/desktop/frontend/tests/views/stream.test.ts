/**
 * 串流页的单元测试：真实设备显示器列表为空时回退默认显示器，设备不存在时跳转设备列表
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI } from "@/components";
import DeskQualityPicker from "@/components/DeskQualityPicker/index.vue";
import { deskData, prototypeState } from "@/store";
import { buildDeskDevice } from "@/utils/deskDevice";
import { DEFAULT_DISPLAY } from "@/utils/streamQuality";
import StreamView from "@/views/Stream/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { DeskDevice } from "@/types";

vi.mock("@/services", () => ({
	deskDataSource: {},
	installerDataSource: {},
}));

const STALE_MONITOR_ID = "stale-monitor";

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

beforeEach(() => {
	prototypeState.qualityHostId = "";
	prototypeState.qualityMonitorId = STALE_MONITOR_ID;
	deskData.devices = [];
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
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
