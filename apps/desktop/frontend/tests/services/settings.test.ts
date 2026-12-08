/**
 * 设置数据源的单元测试：Wails 调用的服务名与参数、环境选择与浏览器模拟实现
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { SettingsSaveReqVO } from "@/types";

const wailsRuntime = vi.hoisted(() => ({
	callByName: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
	Call: {
		ByName: wailsRuntime.callByName,
	},
}));

const SERVICE_PREFIX = "github.com/CharlesHYF/desk-link/apps/desktop/internal/settings.SettingsService";

const SAVE_REQUEST: SettingsSaveReqVO = {
	isOpenWindowAtLogin: true,
	isCloseToTray: false,
	language: "zh-CN",
	isPrivacyAutoOn: true,
	fileReceiveDir: "/Users/demo/Downloads/DeskLink",
};

type WailsWindow = {
	_wails?: { environment?: { OS: string } };
};

/**
 * 重置模块缓存后重新加载数据源入口、真实实现与模拟实现
 */
async function loadModules() {
	vi.resetModules();

	const services = await import("@/services");
	const settingsModule = await import("@/services/modules/settings");
	const mockModule = await import("@/services/modules/mock");

	return {
		settingsDataSource: services.settingsDataSource,
		wailsDataSource: settingsModule.wailsSettingsDataSource,
		mockDataSource: mockModule.mockSettingsDataSource,
	};
}

beforeEach(() => {
	wailsRuntime.callByName.mockReset();
});

afterEach(() => {
	delete (window as unknown as WailsWindow)._wails;
});

describe("Wails 设置数据源", () => {
	it("getSettings 调用 GetSettings", async () => {
		wailsRuntime.callByName.mockResolvedValue(SAVE_REQUEST);
		const { wailsDataSource } = await loadModules();

		expect(await wailsDataSource.getSettings()).toEqual(SAVE_REQUEST);
		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.GetSettings`);
	});

	it("saveSettings 把全量设置作为唯一参数调用 SaveSettings", async () => {
		wailsRuntime.callByName.mockResolvedValue(SAVE_REQUEST);
		const { wailsDataSource } = await loadModules();

		await wailsDataSource.saveSettings(SAVE_REQUEST);

		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.SaveSettings`, SAVE_REQUEST);
	});

	it("chooseFileReceiveDir 调用 ChooseFileReceiveDir，取消时返回空串", async () => {
		wailsRuntime.callByName.mockResolvedValue("");
		const { wailsDataSource } = await loadModules();

		expect(await wailsDataSource.chooseFileReceiveDir()).toBe("");
		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.ChooseFileReceiveDir`);
	});

	it("服务返回的错误原样抛出", async () => {
		wailsRuntime.callByName.mockRejectedValue(new Error("不支持的界面语言，1.0 仅支持 zh-CN"));
		const { wailsDataSource } = await loadModules();

		await expect(wailsDataSource.saveSettings(SAVE_REQUEST)).rejects.toThrow("不支持的界面语言，1.0 仅支持 zh-CN");
	});
});

describe("设置数据源入口", () => {
	it("Wails 窗口内调用真实服务", async () => {
		(window as unknown as WailsWindow)._wails = {
			environment: {
				OS: "darwin",
			},
		};
		wailsRuntime.callByName.mockResolvedValue(SAVE_REQUEST);
		const { settingsDataSource } = await loadModules();

		await settingsDataSource.getSettings();

		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.GetSettings`);
	});

	it("浏览器开发模式使用模拟实现，不调用 Wails", async () => {
		const { settingsDataSource } = await loadModules();

		const settings = await settingsDataSource.getSettings();

		expect(settings.language).toBe("zh-CN");
		expect(wailsRuntime.callByName).not.toHaveBeenCalled();
	});
});

describe("设置模拟实现", () => {
	it("保存后读取到最新值，选择目录返回非空路径", async () => {
		const { mockDataSource } = await loadModules();

		const saved = await mockDataSource.saveSettings(SAVE_REQUEST);
		const loaded = await mockDataSource.getSettings();

		expect(saved).toEqual(SAVE_REQUEST);
		expect(loaded).toEqual(SAVE_REQUEST);
		expect(await mockDataSource.chooseFileReceiveDir()).not.toBe("");
	});
});
