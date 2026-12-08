/**
 * 本机卡片的单元测试：允许被控开关走权限引导、缺少权限标签可点击打开引导
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import { deskDataSource, deskSetupSource } from "@/services";
import {
	closePermissionGuide,
	deskStatus,
	permissionGuideState,
	prototypeState,
	setupState,
} from "@/store";
import LocalMachineCard from "@/views/Devices/components/LocalMachineCard/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { PermissionState, PermissionStatusRespVO } from "@/types";

const SWITCH_SELECTOR = "[data-testid=\"allow-remote\"]";

const MISSING_TAG_SELECTOR = "[data-testid=\"host-permission-missing\"]";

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
 * 设置当前权限状态，后台检测也返回同样的状态
 * @param screenRecording 屏幕录制状态
 * @param accessibility 辅助功能状态
 */
function setPermission(screenRecording: PermissionState, accessibility: PermissionState): void {
	setupState.permissionStatus = buildPermissionStatus(screenRecording, accessibility);
	vi.spyOn(deskSetupSource, "getPermissionStatus").mockResolvedValue(buildPermissionStatus(screenRecording, accessibility));
}

/**
 * 挂载本机卡片
 */
function mountCard(): VueWrapper {
	wrapper = mount(LocalMachineCard, {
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
	prototypeState.isAllowRemote = false;
	prototypeState.connectCode = "123456";
	deskStatus.isRemoteControlAllowed = false;
	vi.spyOn(deskDataSource, "setRemoteControlAllowed").mockResolvedValue(undefined);
});

afterEach(() => {
	closePermissionGuide();
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("允许被控开关", () => {
	it("缺少权限时打开开关不调用后台，只打开引导并记录待允许", async () => {
		const successSpy = vi.spyOn(toast, "success");

		setPermission("missing", "missing");
		mountCard();
		await wrapper?.find(SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(deskDataSource.setRemoteControlAllowed).not.toHaveBeenCalled();
		expect(successSpy).not.toHaveBeenCalledWith("已允许本机被远程控制");
		expect(permissionGuideState.isOpen).toBe(true);
		expect(permissionGuideState.pendingAllow).toBe(true);
		expect(wrapper?.find(SWITCH_SELECTOR).attributes("aria-checked")).toBe("false");
	});

	it("权限不需要时打开开关直接生效", async () => {
		const successSpy = vi.spyOn(toast, "success");

		setPermission("not-required", "not-required");
		mountCard();
		await wrapper?.find(SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(deskDataSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: true,
		});
		expect(successSpy).toHaveBeenCalledWith("已允许本机被远程控制");
		expect(permissionGuideState.isOpen).toBe(false);
		expect(wrapper?.find(SWITCH_SELECTOR).attributes("aria-checked")).toBe("true");
	});

	it("关闭开关直接生效并提示已关闭，不检测权限", async () => {
		const infoSpy = vi.spyOn(toast, "info");

		prototypeState.isAllowRemote = true;
		deskStatus.isRemoteControlAllowed = true;
		setPermission("missing", "missing");
		mountCard();
		await wrapper?.find(SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(deskDataSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: false,
		});
		expect(deskSetupSource.getPermissionStatus).not.toHaveBeenCalled();
		expect(infoSpy).toHaveBeenCalledWith("已关闭被控，其他设备将无法连接本机");
		expect(permissionGuideState.isOpen).toBe(false);
	});

	it("打开失败时回滚开关并提示失败原因", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		vi.mocked(deskDataSource.setRemoteControlAllowed).mockRejectedValue(new Error("后台不可用"));
		setPermission("not-required", "not-required");
		mountCard();
		await wrapper?.find(SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("设置失败：后台不可用");
		expect(prototypeState.isAllowRemote).toBe(false);
	});
});

describe("缺少权限标签", () => {
	it("缺少权限时显示为可聚焦的按钮，文案不变", () => {
		setPermission("granted", "missing");
		mountCard();

		const tag = wrapper?.find(MISSING_TAG_SELECTOR);

		expect(tag?.element.tagName).toBe("BUTTON");
		expect(tag?.attributes("type")).toBe("button");
		expect(tag?.attributes("tabindex")).toBeUndefined();
		expect(tag?.text()).toBe("缺少权限，不能被控制");
	});

	it("点击标签只打开引导，不记录待允许", async () => {
		setPermission("missing", "missing");
		mountCard();
		await wrapper?.find(MISSING_TAG_SELECTOR).trigger("click");
		await flushPromises();

		expect(permissionGuideState.isOpen).toBe(true);
		expect(permissionGuideState.pendingAllow).toBe(false);
		expect(deskDataSource.setRemoteControlAllowed).not.toHaveBeenCalled();
	});

	it("两项权限通过时不显示标签", () => {
		setPermission("granted", "granted");
		mountCard();

		expect(wrapper?.find(MISSING_TAG_SELECTOR).exists()).toBe(false);
	});
});
