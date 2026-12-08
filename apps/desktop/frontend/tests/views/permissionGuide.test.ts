/**
 * 权限缺失时打开被控开关的权限引导回归测试：开关、缺少权限标签、自动授权与暂不授权
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI, toast } from "@/components";
import DeskBrandLogo from "@/components/DeskBrandLogo/index.vue";
import { PERMISSION_POLL_MS } from "@/constants";
import { deskDataSource, deskSetupSource } from "@/services";
import { closePermissionGuide, deskStatus, prototypeState, setupState } from "@/store";
import LocalMachineCard from "@/views/Devices/components/LocalMachineCard/index.vue";
import ShellView from "@/views/Shell/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { PermissionState, PermissionStatusRespVO } from "@/types";

vi.mock("@/store", async () => {
	const actualStore = await vi.importActual<typeof import("@/store")>("@/store");

	return {
		...actualStore,
		loadDeployStatus: vi.fn(),
		startLocalStatusPolling: vi.fn(),
		stopLocalStatusPolling: vi.fn(),
		startUpdateWatch: vi.fn(() => () => undefined),
		startWatchConnectRequests: vi.fn(() => () => undefined),
	};
});

const SWITCH_SELECTOR = "[data-testid=\"allow-remote\"]";

const GUIDE_SELECTOR = "[data-testid=\"permission-guide\"]";

const MISSING_TAG_SELECTOR = "[data-testid=\"host-permission-missing\"]";

const DISMISS_SELECTOR = "[data-action=\"dismiss-permission-guide\"]";

let wrapper: VueWrapper | null = null;

/**
 * 组装测试用的权限状态
 * @param screenRecording 屏幕录制状态
 * @param accessibility 辅助功能状态
 */
function buildPermissionStatus(screenRecording: PermissionState, accessibility: PermissionState): PermissionStatusRespVO {
	return {
		screenRecording,
		accessibility,
		isReauthRequired: false,
		settingsEntryName: "DeskLink",
	};
}

/**
 * 让后台权限检测返回指定状态
 * @param screenRecording 屏幕录制状态
 * @param accessibility 辅助功能状态
 */
function mockPermissionStatus(screenRecording: PermissionState, accessibility: PermissionState): void {
	vi.spyOn(deskSetupSource, "getPermissionStatus").mockResolvedValue(buildPermissionStatus(screenRecording, accessibility));
}

/**
 * 在窗口外壳中挂载本机卡片，权限引导弹窗由外壳承载
 */
async function mountShellWithCard(): Promise<VueWrapper> {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/devices",
				name: "devices",
				component: LocalMachineCard,
				meta: {
					layout: "main",
					title: "设备",
				},
			},
		],
	});

	await router.push("/devices");
	await router.isReady();

	wrapper = mount(ShellView, {
		attachTo: document.body,
		global: {
			components: {
				DeskBrandLogo,
			},
			plugins: [
				ChUI,
				router,
			],
		},
	});

	await flushPromises();

	return wrapper;
}

/**
 * 点击本机卡片上的允许被控开关
 */
async function clickAllowSwitch(): Promise<void> {
	await wrapper?.find(SWITCH_SELECTOR).trigger("click");
	await flushPromises();
}

/**
 * 读取已打开的权限引导弹窗，没有打开时返回空
 */
function findGuide(): Element | null {
	return document.body.querySelector(GUIDE_SELECTOR);
}

beforeEach(() => {
	prototypeState.isAllowRemote = false;
	prototypeState.connectCode = "123456";
	deskStatus.isRemoteControlAllowed = false;
	setupState.permissionStatus = buildPermissionStatus("missing", "missing");
	setupState.permissionError = "";
	vi.spyOn(deskDataSource, "setRemoteControlAllowed").mockResolvedValue(undefined);
});

afterEach(() => {
	closePermissionGuide();
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.useRealTimers();
	vi.restoreAllMocks();
});

describe("权限缺失时打开被控开关", () => {
	it("不调用后台、不提示已允许，开关保持关闭并出现权限引导", async () => {
		const successSpy = vi.spyOn(toast, "success");

		mockPermissionStatus("missing", "missing");
		await mountShellWithCard();
		await clickAllowSwitch();

		expect(deskDataSource.setRemoteControlAllowed).not.toHaveBeenCalled();
		expect(successSpy).not.toHaveBeenCalledWith("已允许本机被远程控制");
		expect(findGuide()).not.toBeNull();
		expect(findGuide()?.textContent).toContain("在系统设置的列表中勾选\"DeskLink\"");
		expect(findGuide()?.textContent).toContain("去授权");
		expect(wrapper?.find(SWITCH_SELECTOR).attributes("aria-checked")).toBe("false");
	});

	it("引导中两项变为已授权后自动允许被控并关闭，无需刷新页面", async () => {
		const successSpy = vi.spyOn(toast, "success");

		mockPermissionStatus("missing", "missing");
		await mountShellWithCard();
		await clickAllowSwitch();

		expect(findGuide()).not.toBeNull();

		mockPermissionStatus("granted", "granted");
		window.dispatchEvent(new Event("focus"));
		await flushPromises();

		expect(deskDataSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(deskDataSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: true,
		});
		expect(successSpy).toHaveBeenCalledWith("可以被远程控制了");
		expect(successSpy).toHaveBeenCalledWith("已允许本机被远程控制");
		expect(findGuide()).toBeNull();
		expect(wrapper?.find(SWITCH_SELECTOR).attributes("aria-checked")).toBe("true");
	});

	it("引导打开期间按固定间隔轮询权限，授权后自动允许", async () => {
		vi.useFakeTimers();
		mockPermissionStatus("missing", "missing");
		await mountShellWithCard();
		await clickAllowSwitch();

		const permissionSpy = vi.mocked(deskSetupSource.getPermissionStatus);
		const callsBeforePoll = permissionSpy.mock.calls.length;

		permissionSpy.mockResolvedValue(buildPermissionStatus("granted", "granted"));
		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS);

		expect(permissionSpy.mock.calls.length).toBeGreaterThan(callsBeforePoll);
		expect(deskDataSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: true,
		});
		expect(findGuide()).toBeNull();
	});

	it("点暂不授权后关闭引导，开关保持关闭且不提示已允许", async () => {
		const successSpy = vi.spyOn(toast, "success");

		mockPermissionStatus("missing", "missing");
		await mountShellWithCard();
		await clickAllowSwitch();

		const dismissButton = document.body.querySelector<HTMLButtonElement>(DISMISS_SELECTOR);

		expect(dismissButton).not.toBeNull();

		dismissButton?.click();
		await flushPromises();

		mockPermissionStatus("granted", "granted");
		window.dispatchEvent(new Event("focus"));
		await flushPromises();

		expect(findGuide()).toBeNull();
		expect(deskDataSource.setRemoteControlAllowed).not.toHaveBeenCalled();
		expect(successSpy).not.toHaveBeenCalledWith("已允许本机被远程控制");
		expect(wrapper?.find(SWITCH_SELECTOR).attributes("aria-checked")).toBe("false");
	});

	it("点缺少权限标签打开同一引导，授权后只提示可以被控而不改开关", async () => {
		const successSpy = vi.spyOn(toast, "success");

		mockPermissionStatus("missing", "missing");
		await mountShellWithCard();
		await wrapper?.find(MISSING_TAG_SELECTOR).trigger("click");
		await flushPromises();

		expect(findGuide()).not.toBeNull();

		mockPermissionStatus("granted", "granted");
		window.dispatchEvent(new Event("focus"));
		await flushPromises();

		expect(successSpy).toHaveBeenCalledWith("可以被远程控制了");
		expect(deskDataSource.setRemoteControlAllowed).not.toHaveBeenCalled();
		expect(findGuide()).toBeNull();
	});

	it("缺少权限标签是可键盘操作的按钮", async () => {
		mockPermissionStatus("missing", "missing");
		await mountShellWithCard();

		const tag = wrapper?.find(MISSING_TAG_SELECTOR);

		expect(tag?.element.tagName).toBe("BUTTON");
		expect(tag?.attributes("type")).toBe("button");
	});
});

describe("权限不需要时打开被控开关", () => {
	it("Windows 直接生效并提示已允许，不出现引导", async () => {
		const successSpy = vi.spyOn(toast, "success");

		setupState.permissionStatus = buildPermissionStatus("not-required", "not-required");
		mockPermissionStatus("not-required", "not-required");
		await mountShellWithCard();
		await clickAllowSwitch();

		expect(deskDataSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: true,
		});
		expect(successSpy).toHaveBeenCalledWith("已允许本机被远程控制");
		expect(findGuide()).toBeNull();
	});

	it("权限已授权时直接生效", async () => {
		setupState.permissionStatus = buildPermissionStatus("granted", "granted");
		mockPermissionStatus("granted", "granted");
		await mountShellWithCard();
		await clickAllowSwitch();

		expect(deskDataSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(findGuide()).toBeNull();
	});
});
