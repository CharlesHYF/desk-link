/**
 * 提示条页面的单元测试：显示控制端名称、监听被控会话事件、断开调用与整条可拖动
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { flushPromises, mount } from "@vue/test-utils";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import { deskStatus } from "@/store";
import ControlBannerView from "@/views/ControlBanner/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { ActiveSessionRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	handler: null as ((payload: ActiveSessionRespVO) => void) | null,
	unsubscribe: vi.fn(),
	onActiveSession: vi.fn(),
	endActiveSession: vi.fn(),
	getLocalStatus: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		onActiveSession: fakeSource.onActiveSession,
		endActiveSession: fakeSource.endActiveSession,
		getLocalStatus: fakeSource.getLocalStatus,
	},
	connectCodeDataSource: {},
	connectionRecordDataSource: {},
	installerDataSource: {},
	deskSetupSource: {},
	settingsDataSource: {},
	updateDataSource: {},
	qualityDataSource: {},
}));

const DISCONNECT_SELECTOR = "[data-action=\"disconnect-banner\"]";

let wrapper: VueWrapper | null = null;

/**
 * 挂载提示条页面
 */
function mountBanner(): VueWrapper {
	wrapper = mount(ControlBannerView, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
		},
	});

	return wrapper;
}

beforeEach(() => {
	fakeSource.handler = null;
	fakeSource.unsubscribe.mockReset();
	fakeSource.onActiveSession.mockReset().mockImplementation((handler: (payload: ActiveSessionRespVO) => void) => {
		fakeSource.handler = handler;

		return fakeSource.unsubscribe;
	});
	fakeSource.endActiveSession.mockReset().mockResolvedValue(undefined);
	fakeSource.getLocalStatus.mockReset().mockResolvedValue({
		state: "running",
		authUrl: "",
		hostname: "Mac",
		dnsName: "",
		tailscaleIps: [],
		accountLoginName: "",
		tailnetName: "",
		deviceId: "",
		os: "macos",
		isRemoteControlAllowed: true,
		hasActiveSession: false,
		activeClientName: "",
	});
	deskStatus.hasActiveSession = true;
	deskStatus.activeClientName = "办公室台式机";
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("提示条内容", () => {
	it("显示正在被控制端名称远程控制与断开", () => {
		const banner = mountBanner();
		const text = banner.find("[data-testid=\"banner-text\"]").text();

		expect(text).toBe("正在被 办公室台式机 远程控制");
		expect(banner.text()).toContain("断开");
	});

	it("订阅 desk:active-session，事件到达后控制端名称随之变化", async () => {
		const banner = mountBanner();

		expect(fakeSource.onActiveSession).toHaveBeenCalledTimes(1);

		fakeSource.handler?.({
			hasActiveSession: true,
			clientName: "Lin 的笔记本",
			sessionId: "s-2",
		});
		await flushPromises();

		expect(banner.find("[data-testid=\"banner-text\"]").text()).toBe("正在被 Lin 的笔记本 远程控制");
	});

	it("卸载时取消订阅", () => {
		const banner = mountBanner();

		banner.unmount();
		wrapper = null;

		expect(fakeSource.unsubscribe).toHaveBeenCalledTimes(1);
	});
});

describe("断开", () => {
	it("点断开调用 endActiveSession 一次，进行中按钮禁用不重复调用", async () => {
		let resolveEnd: () => void = () => undefined;

		fakeSource.endActiveSession.mockReturnValue(new Promise<void>((resolve) => {
			resolveEnd = resolve;
		}));

		const banner = mountBanner();
		const button = banner.find(DISCONNECT_SELECTOR);

		await button.trigger("click");
		await button.trigger("click");

		expect(fakeSource.endActiveSession).toHaveBeenCalledTimes(1);
		expect(button.attributes("disabled")).toBeDefined();

		resolveEnd();
		await flushPromises();

		expect(button.attributes("disabled")).toBeUndefined();
	});

	it("断开失败时提示错误原文", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.endActiveSession.mockRejectedValue(new Error("本机服务未运行"));

		const banner = mountBanner();

		await banner.find(DISCONNECT_SELECTOR).trigger("click");
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("本机服务未运行");
	});

	it("断开按钮是原生按钮，可键盘操作", () => {
		const banner = mountBanner();
		const button = banner.find(DISCONNECT_SELECTOR);

		expect(button.element.tagName).toBe("BUTTON");
		expect(button.attributes("type")).toBe("button");
	});
});

describe("拖动区域", () => {
	it("整条为可拖动区域，断开按钮为不可拖动", () => {
		const sourceText = readFileSync(resolve(__dirname, "../../src/views/ControlBanner/index.vue"), "utf8");
		const bannerRule = /\.banner\s*\{([^}]*)\}/.exec(sourceText);
		const buttonRule = /\.banner__disconnect\s*\{([^}]*)\}/.exec(sourceText);

		expect(bannerRule?.[1]).toMatch(/--wails-draggable:\s*drag/);
		expect(buttonRule?.[1]).toMatch(/--wails-draggable:\s*no-drag/);
	});
});
