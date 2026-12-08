/**
 * 设置状态的单元测试：读取、保存成功与失败回滚、选择文件接收目录
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { toast } from "@/components";
import { chooseFileReceiveDir, loadSettings, saveSettings, settingsState } from "@/store";

import type { SettingsRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	getSettings: vi.fn(),
	saveSettings: vi.fn(),
	chooseFileReceiveDir: vi.fn(),
}));

vi.mock("@/services", () => ({
	settingsDataSource: fakeSource,
	deskDataSource: {},
	connectCodeDataSource: {},
	connectionRecordDataSource: {},
	installerDataSource: {},
	deskSetupSource: {},
	updateDataSource: {},
	qualityDataSource: {},
}));

const STORED_SETTINGS: SettingsRespVO = {
	isOpenWindowAtLogin: false,
	isCloseToTray: true,
	language: "zh-CN",
	isPrivacyAutoOn: false,
	fileReceiveDir: "/Users/demo/Downloads/DeskLink",
};

beforeEach(() => {
	fakeSource.getSettings.mockReset().mockResolvedValue(STORED_SETTINGS);
	fakeSource.saveSettings.mockReset().mockImplementation(async (request: SettingsRespVO) => request);
	fakeSource.chooseFileReceiveDir.mockReset().mockResolvedValue("");
	settingsState.settings = {
		...STORED_SETTINGS,
	};
	settingsState.isLoaded = false;
	settingsState.errorMessage = "";
});

afterEach(() => {
	vi.restoreAllMocks();
});

describe("loadSettings", () => {
	it("读取后写入界面状态并标记已读取", async () => {
		fakeSource.getSettings.mockResolvedValue({
			...STORED_SETTINGS,
			isCloseToTray: false,
		});

		await loadSettings();

		expect(settingsState.settings.isCloseToTray).toBe(false);
		expect(settingsState.isLoaded).toBe(true);
		expect(settingsState.errorMessage).toBe("");
	});

	it("读取失败时记录原因并保留原值", async () => {
		fakeSource.getSettings.mockRejectedValue(new Error("设置文件损坏"));

		await loadSettings();

		expect(settingsState.errorMessage).toBe("设置文件损坏");
		expect(settingsState.isLoaded).toBe(false);
		expect(settingsState.settings.fileReceiveDir).toBe(STORED_SETTINGS.fileReceiveDir);
	});
});

describe("saveSettings", () => {
	it("把改动合并为全量请求保存，并以服务返回值为准", async () => {
		fakeSource.saveSettings.mockImplementation(async (request: SettingsRespVO) => ({
			...request,
			fileReceiveDir: "/Users/demo/Downloads/DeskLink",
		}));

		const isSaved = await saveSettings({
			isOpenWindowAtLogin: true,
		});

		expect(isSaved).toBe(true);
		expect(fakeSource.saveSettings).toHaveBeenCalledWith({
			...STORED_SETTINGS,
			isOpenWindowAtLogin: true,
		});
		expect(settingsState.settings.isOpenWindowAtLogin).toBe(true);
	});

	it("保存期间界面先显示新值", async () => {
		let resolveSave: (value: SettingsRespVO) => void = () => undefined;

		fakeSource.saveSettings.mockImplementation(() => new Promise<SettingsRespVO>((resolve) => {
			resolveSave = resolve;
		}));

		const pending = saveSettings({
			isPrivacyAutoOn: true,
		});

		expect(settingsState.settings.isPrivacyAutoOn).toBe(true);

		resolveSave({
			...STORED_SETTINGS,
			isPrivacyAutoOn: true,
		});
		await pending;
	});

	it("保存失败时回滚界面值并提示错误原文", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.saveSettings.mockRejectedValue(new Error("不支持的界面语言，1.0 仅支持 zh-CN"));

		const isSaved = await saveSettings({
			isCloseToTray: false,
		});

		expect(isSaved).toBe(false);
		expect(settingsState.settings).toEqual(STORED_SETTINGS);
		expect(errorSpy).toHaveBeenCalledWith("不支持的界面语言，1.0 仅支持 zh-CN");
	});
});

describe("chooseFileReceiveDir", () => {
	it("选择目录后保存为新的文件接收目录", async () => {
		fakeSource.chooseFileReceiveDir.mockResolvedValue("/Users/demo/Documents/接收");

		await chooseFileReceiveDir();

		expect(fakeSource.saveSettings).toHaveBeenCalledWith({
			...STORED_SETTINGS,
			fileReceiveDir: "/Users/demo/Documents/接收",
		});
		expect(settingsState.settings.fileReceiveDir).toBe("/Users/demo/Documents/接收");
	});

	it("用户取消时不保存也不提示", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		await chooseFileReceiveDir();

		expect(fakeSource.saveSettings).not.toHaveBeenCalled();
		expect(errorSpy).not.toHaveBeenCalled();
		expect(settingsState.settings.fileReceiveDir).toBe(STORED_SETTINGS.fileReceiveDir);
	});

	it("目录选择框失败时提示错误原文且不保存", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.chooseFileReceiveDir.mockRejectedValue(new Error("目录选择框不可用"));

		await chooseFileReceiveDir();

		expect(errorSpy).toHaveBeenCalledWith("目录选择框不可用");
		expect(fakeSource.saveSettings).not.toHaveBeenCalled();
	});
});
