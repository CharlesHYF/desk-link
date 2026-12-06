/**
 * 设置页被控设置区的单元测试：允许被控开关调用后台、成功提示与失败回滚
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import { deskStatus, prototypeState } from "@/store";
import HostSection from "@/views/Settings/components/HostSection/index.vue";

import type { VueWrapper } from "@vue/test-utils";

const fakeSource = vi.hoisted(() => ({
	setRemoteControlAllowed: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		setRemoteControlAllowed: fakeSource.setRemoteControlAllowed,
	},
	installerDataSource: {},
}));

const SWITCH_SELECTOR = "[data-testid=\"host-allow-remote\"]";

let wrapper: VueWrapper | null = null;

/**
 * 挂载被控设置区
 */
function mountSection(): VueWrapper {
	wrapper = mount(HostSection, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
			stubs: {
				DeskStatePane: {
					template: "<div><slot></slot></div>",
				},
			},
		},
	});

	return wrapper;
}

beforeEach(() => {
	fakeSource.setRemoteControlAllowed.mockReset().mockResolvedValue(undefined);
	prototypeState.isAllowRemote = true;
	deskStatus.isRemoteControlAllowed = true;
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("设置页被控开关", () => {
	it("关闭开关调用 setRemoteControlAllowed 并提示已关闭", async () => {
		const infoSpy = vi.spyOn(toast, "info");
		const section = mountSection();
		const switchButton = section.find(SWITCH_SELECTOR);

		expect(switchButton.attributes("aria-checked")).toBe("true");

		await switchButton.trigger("click");
		await flushPromises();

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: false,
		});
		expect(prototypeState.isAllowRemote).toBe(false);
		expect(deskStatus.isRemoteControlAllowed).toBe(false);
		expect(switchButton.attributes("aria-checked")).toBe("false");
		expect(infoSpy).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledWith("已关闭被控，其他设备将无法连接本机");
	});

	it("打开开关调用 setRemoteControlAllowed 并提示已允许", async () => {
		const successSpy = vi.spyOn(toast, "success");

		prototypeState.isAllowRemote = false;
		deskStatus.isRemoteControlAllowed = false;

		const section = mountSection();
		const switchButton = section.find(SWITCH_SELECTOR);

		expect(switchButton.attributes("aria-checked")).toBe("false");

		await switchButton.trigger("click");
		await flushPromises();

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledWith({
			isAllowed: true,
		});
		expect(prototypeState.isAllowRemote).toBe(true);
		expect(deskStatus.isRemoteControlAllowed).toBe(true);
		expect(switchButton.attributes("aria-checked")).toBe("true");
		expect(successSpy).toHaveBeenCalledTimes(1);
		expect(successSpy).toHaveBeenCalledWith("已允许本机被远程控制");
	});

	it("保存失败时回滚开关并提示失败原因", async () => {
		const errorSpy = vi.spyOn(toast, "error");
		const infoSpy = vi.spyOn(toast, "info");

		fakeSource.setRemoteControlAllowed.mockRejectedValue(new Error("后台不可用"));

		const section = mountSection();
		const switchButton = section.find(SWITCH_SELECTOR);

		await switchButton.trigger("click");
		await flushPromises();

		expect(fakeSource.setRemoteControlAllowed).toHaveBeenCalledTimes(1);
		expect(prototypeState.isAllowRemote).toBe(true);
		expect(deskStatus.isRemoteControlAllowed).toBe(true);
		expect(switchButton.attributes("aria-checked")).toBe("true");
		expect(errorSpy).toHaveBeenCalledWith("设置失败：后台不可用");
		expect(infoSpy).not.toHaveBeenCalled();
	});

	it("关闭被控成功后展开区收起", async () => {
		const section = mountSection();
		const expandArea = section.find(".desk-expand");

		expect(expandArea.classes()).toContain("is-open");

		await section.find(SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(expandArea.classes()).not.toContain("is-open");
	});
});
