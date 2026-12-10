/**
 * 设备列表页的单元测试：未登录引导、轮询生命周期、关键字过滤、空列表与列表错误提示
 * 创建日期：2026-12-06
 * 修改日期：2026-12-10
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI, toast } from "@/components";
import { deskData, deskStatus, prototypeState, startDevicePolling, stopDevicePolling } from "@/store";
import { buildDeskDevice } from "@/utils/deskDevice";
import DevicesView from "@/views/Devices/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { DeskDevice, PeerLinkRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	setRemoteControlAllowed: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		setRemoteControlAllowed: fakeSource.setRemoteControlAllowed,
	},
	installerDataSource: {},
}));

vi.mock("@/store", async (importOriginal) => {
	const actual = await importOriginal<typeof import("@/store")>();

	return {
		...actual,
		startDevicePolling: vi.fn(),
		stopDevicePolling: vi.fn(),
		connectDevice: vi.fn().mockResolvedValue(undefined),
	};
});

const EMPTY_LIST_TEXT = "同一账号下还没有其他设备。在另一台电脑上安装 DeskLink 并登录同一个 Tailscale 账号，它会自动出现在这里。";

let wrapper: VueWrapper | null = null;

/**
 * 组装测试用设备
 */
function buildDevice(overrides: Partial<PeerLinkRespVO>): DeskDevice {
	return buildDeskDevice({
		deviceId: "peer-1",
		name: "Peer",
		dnsName: "peer.tail.example.com",
		regionName: "",
		kind: "direct",
		latencyMs: 12,
		...overrides,
	});
}

/**
 * 挂载设备页并返回路由，便于检查跳转
 */
async function mountDevices() {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/",
				component: {
					template: "<div></div>",
				},
			},

			{
				path: "/devices",
				component: DevicesView,
			},

			{
				path: "/onboarding",
				component: {
					template: "<div></div>",
				},
			},

			{
				path: "/connect-code",
				component: {
					template: "<div></div>",
				},
			},
		],
	});
	const pushSpy = vi.spyOn(router, "push");

	await router.push("/devices");
	await router.isReady();
	pushSpy.mockClear();

	wrapper = mount(DevicesView, {
		global: {
			plugins: [
				ChUI,
				router,
			],
		},
	});
	await flushPromises();

	return {
		page: wrapper,
		pushSpy,
	};
}

beforeEach(() => {
	fakeSource.setRemoteControlAllowed.mockReset().mockResolvedValue(undefined);
	prototypeState.isSignedIn = true;
	prototypeState.isAllowRemote = true;
	deskStatus.isRemoteControlAllowed = true;
	deskData.localMachine.name = "Lin 的 MacBook Pro";
	deskData.localMachine.tailnetIp = "100.101.12.8";
	deskData.account.email = "lin@example.com";
	deskData.devices = [
		buildDevice({
			deviceId: "office-pc",
			name: "办公室台式机",
			dnsName: "office-pc.tail.example.com",
		}),

		buildDevice({
			deviceId: "home-nuc",
			name: "家里 NUC",
			dnsName: "home-nuc.tail.example.com",
			kind: "relay",
			regionName: "香港",
			latencyMs: 86,
		}),

		buildDevice({
			deviceId: "old-laptop",
			name: "旧笔记本",
			dnsName: "old-laptop.tail.example.com",
			kind: "offline",
			latencyMs: 0,
		}),
	];
	deskStatus.devicesError = "";
	deskStatus.isDevicesLoaded = true;
	deskStatus.isServiceAvailable = true;
	deskStatus.serviceMessage = "";
});

afterEach(() => {
	vi.restoreAllMocks();
	wrapper?.unmount();
	wrapper = null;
	vi.mocked(startDevicePolling).mockClear();
	vi.mocked(stopDevicePolling).mockClear();
	prototypeState.isSignedIn = false;
	deskData.devices = [];
	deskStatus.devicesError = "";
});

describe("设备页未登录", () => {
	it("不渲染设备标题、搜索框与设备卡片，显示登录引导与连接码入口", async () => {
		prototypeState.isSignedIn = false;

		const { page } = await mountDevices();

		expect(page.find(".devices__title").exists()).toBe(false);
		expect(page.text()).not.toContain("我的设备");
		expect(page.find(".devices__search").exists()).toBe(false);
		expect(page.find(".devices__grid").exists()).toBe(false);
		expect(page.findAll(".device").length).toBe(0);
		expect(page.text()).not.toContain(EMPTY_LIST_TEXT);
		expect(page.text()).toContain("未登录 Tailscale");
		expect(page.text()).toContain("去登录");
		expect(page.text()).toContain("用连接码连接");
	});

	it("去登录与用连接码连接按钮是提示框的后代节点", async () => {
		prototypeState.isSignedIn = false;

		const { page } = await mountDevices();
		const alertElement = page.find(".ch-alert");

		expect(alertElement.exists()).toBe(true);
		expect(alertElement.find("[data-action=\"go-login\"]").exists()).toBe(true);
		expect(alertElement.find("[data-action=\"go-connect-code\"]").exists()).toBe(true);
		expect(alertElement.text()).toContain("去登录");
		expect(alertElement.text()).toContain("用连接码连接");
	});

	it("点击去登录与用连接码连接分别跳转引导页与连接码页", async () => {
		prototypeState.isSignedIn = false;

		const { page, pushSpy } = await mountDevices();

		await page.find("[data-action=\"go-login\"]").trigger("click");
		expect(pushSpy).toHaveBeenLastCalledWith("/onboarding");

		await page.find("[data-action=\"go-connect-code\"]").trigger("click");
		expect(pushSpy).toHaveBeenLastCalledWith("/connect-code");
	});

	it("已登录时不显示登录引导", async () => {
		const { page } = await mountDevices();

		expect(page.text()).not.toContain("未登录 Tailscale");
		expect(page.find("[data-action=\"go-login\"]").exists()).toBe(false);
		expect(page.text()).toContain("我的设备");
	});
});

describe("设备页列表", () => {
	it("挂载时开始轮询，卸载时停止轮询", async () => {
		const { page } = await mountDevices();

		expect(startDevicePolling).toHaveBeenCalledTimes(1);
		expect(stopDevicePolling).not.toHaveBeenCalled();

		page.unmount();
		wrapper = null;

		expect(stopDevicePolling).toHaveBeenCalledTimes(1);
	});

	it("展示 deskData.devices 中的全部设备，搜索框占位为搜索设备名", async () => {
		const { page } = await mountDevices();

		expect(page.findAll(".device").length).toBe(3);
		expect(page.text()).toContain("办公室台式机");
		expect(page.text()).toContain("家里 NUC");
		expect(page.text()).toContain("旧笔记本");
		expect(page.find(".devices__search input").attributes("placeholder")).toBe("搜索设备名");
	});

	it("关键字过滤设备名并显示没有匹配的设备", async () => {
		const { page } = await mountDevices();
		const searchInput = page.find(".devices__search input");

		await searchInput.setValue("nuc");
		expect(page.findAll(".device").length).toBe(1);
		expect(page.text()).toContain("家里 NUC");
		expect(page.text()).not.toContain("办公室台式机");

		await searchInput.setValue("不存在的设备");
		expect(page.findAll(".device").length).toBe(0);
		expect(page.text()).toContain("没有匹配的设备");
		expect(page.text()).not.toContain(EMPTY_LIST_TEXT);
	});

	it("在线与离线筛选标签只保留对应设备", async () => {
		const { page } = await mountDevices();
		const tabButtons = page.findAll(".ch-tabs button");
		let offlineButtonIndex = -1;

		for (const [buttonIndex, tabButton] of tabButtons.entries()) {
			if (tabButton.text() === "离线") {
				offlineButtonIndex = buttonIndex;
			}
		}

		expect(offlineButtonIndex).toBeGreaterThanOrEqual(0);

		await tabButtons[offlineButtonIndex].trigger("click");
		expect(page.findAll(".device").length).toBe(1);
		expect(page.text()).toContain("旧笔记本");
	});

	it("已登录且列表为空时显示 PRD 空列表原文", async () => {
		deskData.devices = [];

		const { page } = await mountDevices();

		expect(page.text()).toContain(EMPTY_LIST_TEXT);
		expect(page.findAll(".device").length).toBe(0);
		expect(page.text()).not.toContain("没有匹配的设备");
	});

	it("设备列表尚未加载完成时显示加载中，不显示空列表文案", async () => {
		deskData.devices = [];
		deskStatus.isDevicesLoaded = false;

		const { page } = await mountDevices();

		expect(page.find(".devices__loading").exists()).toBe(true);
		expect(page.text()).toContain("正在加载设备");
		expect(page.text()).not.toContain(EMPTY_LIST_TEXT);
	});

	it("devicesError 非空时保留旧列表并在列表上方显示警告", async () => {
		deskStatus.devicesError = "dial tcp: connection refused";

		const { page } = await mountDevices();
		const warning = page.find(".devices__warning");

		expect(warning.exists()).toBe(true);
		expect(warning.text()).toContain("无法连接 Tailscale 服务器，设备列表可能不是最新的");
		expect(warning.text()).toContain("dial tcp: connection refused");
		expect(page.findAll(".device").length).toBe(3);

		const warningPosition = page.html().indexOf("devices__warning");
		const gridPosition = page.html().indexOf("devices__grid");

		expect(warningPosition).toBeLessThan(gridPosition);
	});

	it("devicesError 为空时不显示警告", async () => {
		const { page } = await mountDevices();

		expect(page.find(".devices__warning").exists()).toBe(false);
	});

	it("服务不可用时显示 serviceMessage", async () => {
		deskStatus.isServiceAvailable = false;
		deskStatus.serviceMessage = "本机服务未响应";

		const { page } = await mountDevices();

		expect(page.find(".devices__service").text()).toContain("本机服务未响应");
	});

	it("服务可用时不显示服务提示", async () => {
		const { page } = await mountDevices();

		expect(page.find(".devices__service").exists()).toBe(false);
	});

	it("本机卡片固定在设备卡片之前并标本机", async () => {
		const { page } = await mountDevices();
		const html = page.html();

		expect(page.find(".local").exists()).toBe(true);
		expect(page.find(".local").text()).toContain("本机");
		expect(html.indexOf("class=\"ch-card local")).toBeLessThan(html.indexOf("devices__grid"));
	});
});

describe("设备页本机卡片", () => {
	it("名称与 tailnet IP 来自 deskData.localMachine", async () => {
		const { page } = await mountDevices();

		expect(page.find("[data-testid=\"local-name\"]").text()).toBe("Lin 的 MacBook Pro");
		expect(page.find(".local__ips").text()).toContain("100.101.12.8");
	});

	it("关闭允许被远程控制开关调用 setRemoteControlAllowed 并提示", async () => {
		const infoSpy = vi.spyOn(toast, "info");
		const { page } = await mountDevices();
		const switchButton = page.find("[data-testid=\"allow-remote\"]");

		expect(switchButton.attributes("aria-checked")).toBe("true");

		await switchButton.trigger("click");
		await flushPromises();

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: false,
		});
		expect(prototypeState.isAllowRemote).toBe(false);
		expect(switchButton.attributes("aria-checked")).toBe("false");
		expect(infoSpy).toHaveBeenCalledTimes(1);
	});

	it("保存失败时回滚开关并提示失败原因", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.setRemoteControlAllowed.mockRejectedValue(new Error("服务未响应"));

		const { page } = await mountDevices();
		const switchButton = page.find("[data-testid=\"allow-remote\"]");

		await switchButton.trigger("click");
		await flushPromises();

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(prototypeState.isAllowRemote).toBe(true);
		expect(deskStatus.isRemoteControlAllowed).toBe(true);
		expect(switchButton.attributes("aria-checked")).toBe("true");
		expect(errorSpy).toHaveBeenCalledWith("设置失败：服务未响应");
	});
});
