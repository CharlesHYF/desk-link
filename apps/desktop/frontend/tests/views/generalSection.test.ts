/**
 * 设置页通用设置区的单元测试：设置读取与保存、失败回滚、关闭窗口行为、本机设备名与语言选项
 * 创建日期：2026-12-08
 * 修改日期：2026-12-12
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import ChSelect from "@/components/ChSelect/index.vue";
import { deskData, settingsState } from "@/store";
import GeneralSection from "@/views/Settings/components/GeneralSection/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { SettingsRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	getSettings: vi.fn(),
	saveSettings: vi.fn(),
}));

vi.mock("@/services", () => ({
	settingsDataSource: {
		getSettings: fakeSource.getSettings,
		saveSettings: fakeSource.saveSettings,
	},
	deskDataSource: {},
	connectCodeDataSource: {},
	connectionRecordDataSource: {},
	installerDataSource: {},
	deskSetupSource: {},
	updateDataSource: {},
	qualityDataSource: {},
}));

const STORED_SETTINGS: SettingsRespVO = {
	isLaunchAtLogin: false,
	isCloseToTray: true,
	language: "zh-CN",
	fileReceiveDir: "/Users/demo/Downloads/DeskLink",
};

const LAUNCH_AT_LOGIN_SELECTOR = "[data-testid=\"launch-at-login\"]";

let wrapper: VueWrapper | null = null;

/**
 * 挂载通用设置区并等待设置读取完成
 */
async function mountSection(): Promise<VueWrapper> {
	wrapper = mount(GeneralSection, {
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
	fakeSource.getSettings.mockReset().mockResolvedValue(STORED_SETTINGS);
	fakeSource.saveSettings.mockReset().mockImplementation(async (request: SettingsRespVO) => request);
	settingsState.settings = {
		...STORED_SETTINGS,
	};
	deskData.localMachine.name = "Charles-MacBook";
	deskData.localMachine.os = "macos";
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("通用设置读取", () => {
	it("挂载时经设置服务读取，开关与关闭窗口行为反映读取到的值", async () => {
		fakeSource.getSettings.mockResolvedValue({
			...STORED_SETTINGS,
			isLaunchAtLogin: true,
			isCloseToTray: false,
		});

		const section = await mountSection();
		const radios = section.findAll("[data-testid=\"close-action\"] input[type=\"radio\"]");

		expect(fakeSource.getSettings).toHaveBeenCalledTimes(1);
		expect(section.find(LAUNCH_AT_LOGIN_SELECTOR).attributes("aria-checked")).toBe("true");
		expect((radios[0].element as HTMLInputElement).checked).toBe(false);
		expect((radios[1].element as HTMLInputElement).checked).toBe(true);
	});

	it("显示开机自动启动与关闭窗口时，不再有启动时最小化与 English 选项", async () => {
		const section = await mountSection();

		expect(section.text()).toContain("开机自动启动");
		expect(section.text()).toContain("登录系统后在后台启动，不打开窗口");
		expect(section.text()).not.toContain("开机时打开 DeskLink 窗口");
		expect(section.text()).toContain("关闭窗口时");
		expect(section.text()).not.toContain("启动时最小化到菜单栏");
		expect(section.text()).not.toContain("开机时启动 DeskLink");
	});

	it("本机设备名只读显示系统主机名", async () => {
		const section = await mountSection();
		const nameNode = section.find("[data-testid=\"local-device-name\"]");

		expect(nameNode.text()).toBe("Charles-MacBook");
		expect(section.find("input[type=\"text\"]").exists()).toBe(false);
	});

	it("语言只有简体中文一个选项", async () => {
		const section = await mountSection();
		const languageSelect = section.findComponent(ChSelect);

		expect(languageSelect.props("options")).toEqual([
			{
				label: "简体中文",
				value: "zh-CN",
			},
		]);
		expect(section.text()).toContain("简体中文");
		expect(section.text()).not.toContain("English");
	});

	it("关闭窗口选项按系统显示菜单栏或托盘", async () => {
		const macSection = await mountSection();

		expect(macSection.text()).toContain("最小化到菜单栏");

		macSection.unmount();
		deskData.localMachine.os = "windows";

		const windowsSection = await mountSection();

		expect(windowsSection.text()).toContain("最小化到托盘");
	});
});

describe("通用设置保存", () => {
	it("切换开机自动启动保存全量设置", async () => {
		const section = await mountSection();

		await section.find(LAUNCH_AT_LOGIN_SELECTOR).trigger("click");
		await flushPromises();

		expect(fakeSource.saveSettings).toHaveBeenCalledWith({
			...STORED_SETTINGS,
			isLaunchAtLogin: true,
		});
		expect(settingsState.settings.isLaunchAtLogin).toBe(true);
	});

	it("选择退出保存 isCloseToTray 为 false", async () => {
		const section = await mountSection();
		const radios = section.findAll("[data-testid=\"close-action\"] input[type=\"radio\"]");

		await radios[1].trigger("change");
		await flushPromises();

		expect(fakeSource.saveSettings).toHaveBeenCalledWith({
			...STORED_SETTINGS,
			isCloseToTray: false,
		});
	});

	it("选择简体中文保存语言", async () => {
		const section = await mountSection();

		section.findComponent(ChSelect).vm.$emit("change", "zh-CN");
		await flushPromises();

		expect(fakeSource.saveSettings).toHaveBeenCalledWith({
			...STORED_SETTINGS,
			language: "zh-CN",
		});
	});

	it("保存失败时回滚界面值并提示错误原文", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.saveSettings.mockRejectedValue(new Error("设置文件不可写"));

		const section = await mountSection();

		await section.find(LAUNCH_AT_LOGIN_SELECTOR).trigger("click");
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("设置文件不可写");
		expect(settingsState.settings.isLaunchAtLogin).toBe(false);
		expect(section.find(LAUNCH_AT_LOGIN_SELECTOR).attributes("aria-checked")).toBe("false");
	});
});
