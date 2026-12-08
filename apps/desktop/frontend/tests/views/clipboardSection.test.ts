/**
 * 设置页剪贴板与文件设置区的单元测试：同步开关调用后台与失败回滚、接收目录显示与更改
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import { deskClipboard, prototypeState } from "@/store";
import ClipboardSection from "@/views/Settings/components/ClipboardSection/index.vue";

import type { VueWrapper } from "@vue/test-utils";

const fakeSource = vi.hoisted(() => ({
	setClipboardSyncEnabled: vi.fn(),
	getReceiveDirectory: vi.fn(),
	pickReceiveDirectory: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		setClipboardSyncEnabled: fakeSource.setClipboardSyncEnabled,
		getReceiveDirectory: fakeSource.getReceiveDirectory,
		pickReceiveDirectory: fakeSource.pickReceiveDirectory,
	},
	installerDataSource: {},
}));

const SWITCH_SELECTOR = "[data-testid=\"clipboard-sync-switch\"]";

let wrapper: VueWrapper | null = null;

/**
 * 挂载剪贴板设置区并等待接收目录读取完成
 */
async function mountSection(): Promise<VueWrapper> {
	wrapper = mount(ClipboardSection, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
		},
	});
	await flushPromises();

	return wrapper;
}

beforeEach(() => {
	fakeSource.setClipboardSyncEnabled.mockReset().mockResolvedValue(undefined);
	fakeSource.getReceiveDirectory.mockReset().mockResolvedValue("/Users/lin/Downloads/DeskLink");
	fakeSource.pickReceiveDirectory.mockReset().mockResolvedValue("/Users/lin/Desktop/收到的文件");
	deskClipboard.isEnabled = true;
	deskClipboard.isSupported = true;
	prototypeState.isClipboardSync = true;
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("同步开关", () => {
	it("描述为双向同步文字与 PNG 图片", async () => {
		const section = await mountSection();

		expect(section.text()).toContain("串流时双向同步复制的文字与 PNG 图片");
	});

	it("没有同时同步图片一行", async () => {
		const section = await mountSection();

		expect(section.text()).not.toContain("同时同步图片");
		expect(section.text()).not.toContain("20 MB");
	});

	it("切换开关调用 setClipboardSyncEnabled 并与串流面板共用同一状态", async () => {
		const infoSpy = vi.spyOn(toast, "info");
		const section = await mountSection();

		await section.find(SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(fakeSource.setClipboardSyncEnabled).toHaveBeenCalledWith(false);
		expect(prototypeState.isClipboardSync).toBe(false);
		expect(deskClipboard.isEnabled).toBe(false);
		expect(infoSpy).toHaveBeenCalledWith("已关闭剪贴板同步");
	});

	it("设置失败时回滚开关并提示原因", async () => {
		fakeSource.setClipboardSyncEnabled.mockRejectedValue(new Error("当前系统不支持剪贴板同步"));
		const errorSpy = vi.spyOn(toast, "error");
		const section = await mountSection();

		await section.find(SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(prototypeState.isClipboardSync).toBe(true);
		expect(deskClipboard.isEnabled).toBe(true);
		expect(errorSpy).toHaveBeenCalledWith("设置失败：当前系统不支持剪贴板同步");
	});

	it("当前系统不支持时开关禁用并说明原因", async () => {
		deskClipboard.isSupported = false;
		const section = await mountSection();

		expect(section.find(SWITCH_SELECTOR).attributes("disabled")).toBeDefined();
		expect(section.text()).toContain("当前系统不支持剪贴板同步");
	});
});

describe("接收目录", () => {
	it("显示 getReceiveDirectory 返回的目录", async () => {
		const section = await mountSection();

		expect(fakeSource.getReceiveDirectory).toHaveBeenCalledTimes(1);
		expect(section.text()).toContain("/Users/lin/Downloads/DeskLink");
	});

	it("目录未设置时显示尚未设置", async () => {
		fakeSource.getReceiveDirectory.mockResolvedValue("");
		const section = await mountSection();

		expect(section.text()).toContain("尚未设置");
	});

	it("点击更改调用 pickReceiveDirectory 后刷新为新目录", async () => {
		const section = await mountSection();

		fakeSource.getReceiveDirectory.mockResolvedValue("/Users/lin/Desktop/收到的文件");
		await section.find("[data-action=\"change-receive-directory\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.pickReceiveDirectory).toHaveBeenCalledTimes(1);
		expect(fakeSource.getReceiveDirectory).toHaveBeenCalledTimes(2);
		expect(section.text()).toContain("/Users/lin/Desktop/收到的文件");
		expect(section.text()).not.toContain("/Users/lin/Downloads/DeskLink");
	});

	it("刷新失败时显示选择结果", async () => {
		const section = await mountSection();

		fakeSource.getReceiveDirectory.mockRejectedValue(new Error("本机服务不可用"));
		await section.find("[data-action=\"change-receive-directory\"]").trigger("click");
		await flushPromises();

		expect(section.text()).toContain("/Users/lin/Desktop/收到的文件");
	});

	it("选择对话框失败时提示原因并保留原目录", async () => {
		fakeSource.pickReceiveDirectory.mockRejectedValue(new Error("没有可用的文件选择对话框"));
		const errorSpy = vi.spyOn(toast, "error");
		const section = await mountSection();

		await section.find("[data-action=\"change-receive-directory\"]").trigger("click");
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("更改接收目录失败：没有可用的文件选择对话框");
		expect(section.text()).toContain("/Users/lin/Downloads/DeskLink");
	});

	it("读取目录失败时提示原因", async () => {
		fakeSource.getReceiveDirectory.mockRejectedValue(new Error("本机服务未提供文件传输接口"));
		const errorSpy = vi.spyOn(toast, "error");

		await mountSection();

		expect(errorSpy).toHaveBeenCalledWith("读取接收目录失败：本机服务未提供文件传输接口");
	});
});
