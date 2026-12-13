/**
 * 设置页被控设置区的单元测试：允许被控开关与权限引导、固定密码、确认、接收目录、局域网连接与防窥模式
 * 创建日期：2026-12-07
 * 修改日期：2026-12-12
 */
import { flushPromises, mount } from "@vue/test-utils";

import { buildPermissionStatus } from "../permissions";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import { closePermissionGuide, deskStatus, permissionGuideState, prototypeState, settingsState, setupState } from "@/store";
import HostSection from "@/views/Settings/components/HostSection/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { SettingsRespVO } from "@/types";

const fakeSource = vi.hoisted(() => ({
	setRemoteControlAllowed: vi.fn(),
	setPrivacyModeEnabled: vi.fn(),
	getPermissionStatus: vi.fn(),
		updatePermissionCheck: vi.fn(),
	getSettings: vi.fn(),
	saveSettings: vi.fn(),
	chooseFileReceiveDir: vi.fn(),
	getConnectCodeInfo: vi.fn(),
	setFixedPassword: vi.fn(),
	clearFixedPassword: vi.fn(),
	setConfirmRequired: vi.fn(),
	setLanConnectAllowed: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		setRemoteControlAllowed: fakeSource.setRemoteControlAllowed,
		setPrivacyModeEnabled: fakeSource.setPrivacyModeEnabled,
	},
	deskSetupSource: {
		getPermissionStatus: fakeSource.getPermissionStatus,
	},
	settingsDataSource: {
		getSettings: fakeSource.getSettings,
		saveSettings: fakeSource.saveSettings,
		chooseFileReceiveDir: fakeSource.chooseFileReceiveDir,
	},
	connectCodeDataSource: {
		getConnectCodeInfo: fakeSource.getConnectCodeInfo,
		setFixedPassword: fakeSource.setFixedPassword,
		clearFixedPassword: fakeSource.clearFixedPassword,
		setConfirmRequired: fakeSource.setConfirmRequired,
	},
	connectionRecordDataSource: {
		setLanConnectAllowed: fakeSource.setLanConnectAllowed,
	},
	installerDataSource: {},
}));

const STORED_SETTINGS: SettingsRespVO = {
	isOpenWindowAtLogin: false,
	isCloseToTray: true,
	language: "zh-CN",
	fileReceiveDir: "/Users/demo/Downloads/DeskLink",
};

const READY_STATUS = buildPermissionStatus("not-required", "not-required");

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
	fakeSource.setPrivacyModeEnabled.mockReset().mockResolvedValue(undefined);
	fakeSource.getPermissionStatus.mockReset().mockResolvedValue(READY_STATUS);
	fakeSource.getSettings.mockReset().mockResolvedValue(STORED_SETTINGS);
	fakeSource.saveSettings.mockReset().mockImplementation(async (request: SettingsRespVO) => request);
	fakeSource.chooseFileReceiveDir.mockReset().mockResolvedValue("");
	fakeSource.getConnectCodeInfo.mockReset().mockResolvedValue({
		temporaryCode: "123456",
		hasFixedPassword: false,
		isConfirmRequired: true,
		isSuspended: false,
		lanIps: [],
		certificateFingerprint: "",
		isLanConnectAllowed: true,
	});
	fakeSource.setFixedPassword.mockReset().mockResolvedValue(undefined);
	fakeSource.clearFixedPassword.mockReset().mockResolvedValue(undefined);
	fakeSource.setConfirmRequired.mockReset().mockResolvedValue(undefined);
	fakeSource.setLanConnectAllowed.mockReset().mockResolvedValue(undefined);
	setupState.permissionStatus = READY_STATUS;
	settingsState.settings = {
		...STORED_SETTINGS,
	};
	prototypeState.isAllowRemote = true;
	prototypeState.hasFixedPassword = false;
	prototypeState.isConfirmRequired = true;
	deskStatus.isRemoteControlAllowed = true;
	deskStatus.isLanConnectAllowed = true;
	deskStatus.isPrivacyModeEnabled = false;
});

afterEach(() => {
	closePermissionGuide();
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

describe("设置页被控开关与权限引导", () => {
	it("缺少权限时打开开关不调用后台，开关保持关闭并打开引导", async () => {
		const successSpy = vi.spyOn(toast, "success");

		prototypeState.isAllowRemote = false;
		deskStatus.isRemoteControlAllowed = false;
		fakeSource.getPermissionStatus.mockResolvedValue(buildPermissionStatus("missing", "missing"));

		const section = mountSection();

		await section.find(SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(fakeSource.setRemoteControlAllowed).not.toHaveBeenCalled();
		expect(successSpy).not.toHaveBeenCalledWith("已允许本机被远程控制");
		expect(permissionGuideState.isOpen).toBe(true);
		expect(permissionGuideState.pendingAllow).toBe(true);
		expect(section.find(SWITCH_SELECTOR).attributes("aria-checked")).toBe("false");
	});
});

describe("设置页被控其他设置项", () => {
	it("读取设置后显示文件接收目录，点更改经目录选择框保存新目录", async () => {
		fakeSource.chooseFileReceiveDir.mockResolvedValue("/Users/demo/Documents/接收");

		const section = mountSection();

		await flushPromises();

		expect(section.find("[data-testid=\"file-receive-dir\"]").text()).toBe(STORED_SETTINGS.fileReceiveDir);

		await section.find("[data-action=\"choose-receive-dir\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.saveSettings).toHaveBeenCalledWith({
			...STORED_SETTINGS,
			fileReceiveDir: "/Users/demo/Documents/接收",
		});
		expect(section.find("[data-testid=\"file-receive-dir\"]").text()).toBe("/Users/demo/Documents/接收");
	});

	it("用户取消目录选择时不保存", async () => {
		const section = mountSection();

		await flushPromises();
		await section.find("[data-action=\"choose-receive-dir\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.saveSettings).not.toHaveBeenCalled();
	});

	it("被控分区提供默认关闭的防窥模式开关，不提供自动开启防窥选项", async () => {
		const section = mountSection();

		await flushPromises();

		expect(section.find("[data-testid=\"host-privacy-auto-on\"]").exists()).toBe(false);
		expect(section.text()).toContain("防窥模式");
		expect(section.text()).toContain("被控时本机屏幕显示黑屏，远程画面不受影响");
		expect(section.find("[data-testid=\"host-privacy-mode\"]").attributes("aria-checked")).toBe("false");
	});

	it("防窥开关跟随本机服务返回的设置", async () => {
		deskStatus.isPrivacyModeEnabled = true;

		const section = mountSection();

		await flushPromises();

		expect(section.find("[data-testid=\"host-privacy-mode\"]").attributes("aria-checked")).toBe("true");
	});

	it("打开防窥开关调用 setPrivacyModeEnabled 并更新开关", async () => {
		const section = mountSection();

		await flushPromises();
		await section.find("[data-testid=\"host-privacy-mode\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.setPrivacyModeEnabled).toHaveBeenCalledWith(true);
		expect(deskStatus.isPrivacyModeEnabled).toBe(true);
		expect(section.find("[data-testid=\"host-privacy-mode\"]").attributes("aria-checked")).toBe("true");
	});

	it("防窥开关保存失败时回滚并提示失败原因", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.setPrivacyModeEnabled.mockRejectedValue(new Error("本机服务未启动"));

		const section = mountSection();

		await flushPromises();
		await section.find("[data-testid=\"host-privacy-mode\"]").trigger("click");
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("本机服务未启动");
		expect(deskStatus.isPrivacyModeEnabled).toBe(false);
		expect(section.find("[data-testid=\"host-privacy-mode\"]").attributes("aria-checked")).toBe("false");
	});

	it("局域网连接码开关调用 setLanConnectAllowed", async () => {
		const section = mountSection();

		await flushPromises();
		await section.find("[data-testid=\"lan-connect-allowed\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.setLanConnectAllowed).toHaveBeenCalledWith(false);
		expect(deskStatus.isLanConnectAllowed).toBe(false);
	});

	it("局域网开关保存失败时回滚并提示失败原因", async () => {
		const errorSpy = vi.spyOn(toast, "error");

		fakeSource.setLanConnectAllowed.mockRejectedValue(new Error("本机服务未启动"));

		const section = mountSection();

		await flushPromises();
		await section.find("[data-testid=\"lan-connect-allowed\"]").trigger("click");
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("本机服务未启动");
		expect(deskStatus.isLanConnectAllowed).toBe(true);
	});

	it("读取连接码状态后局域网开关与后台一致", async () => {
		fakeSource.getConnectCodeInfo.mockResolvedValue({
			temporaryCode: "123456",
			hasFixedPassword: false,
			isConfirmRequired: true,
			isSuspended: false,
			lanIps: [],
			certificateFingerprint: "",
			isLanConnectAllowed: false,
		});

		const section = mountSection();

		await flushPromises();

		expect(section.find("[data-testid=\"lan-connect-allowed\"]").attributes("aria-checked")).toBe("false");
	});

	it("临时码确认开关调用 setConfirmRequired", async () => {
		const section = mountSection();

		await flushPromises();
		await section.find("[data-testid=\"confirm-required\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.setConfirmRequired).toHaveBeenCalledWith(false);
	});

	it("固定密码清除按钮只在已设置时出现并调用清除", async () => {
		const successSpy = vi.spyOn(toast, "success");
		const section = mountSection();

		await flushPromises();

		expect(section.find("[data-action=\"clear-password\"]").exists()).toBe(false);

		prototypeState.hasFixedPassword = true;
		await flushPromises();
		await section.find("[data-action=\"clear-password\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.clearFixedPassword).toHaveBeenCalledTimes(1);
		expect(successSpy).toHaveBeenCalledWith("固定密码已清除");
		expect(prototypeState.hasFixedPassword).toBe(false);
	});

	it("设置固定密码校验强度与两次输入一致，通过后保存", async () => {
		const successSpy = vi.spyOn(toast, "success");
		const section = mountSection();

		await flushPromises();
		await section.find("[data-action=\"set-password\"]").trigger("click");
		await flushPromises();

		const inputs = document.body.querySelectorAll<HTMLInputElement>(".ch-modal input");

		expect(inputs).toHaveLength(2);

		inputs[0].value = "weak";
		inputs[0].dispatchEvent(new Event("input"));
		inputs[1].value = "weak";
		inputs[1].dispatchEvent(new Event("input"));
		document.body.querySelector<HTMLButtonElement>("[data-action=\"save-password\"]")?.click();
		await flushPromises();

		expect(fakeSource.setFixedPassword).not.toHaveBeenCalled();
		expect(document.body.textContent).toContain("8 到 64 位，需同时包含字母和数字");

		inputs[0].value = "Passw0rdOK";
		inputs[0].dispatchEvent(new Event("input"));
		inputs[1].value = "Passw0rdOK";
		inputs[1].dispatchEvent(new Event("input"));
		document.body.querySelector<HTMLButtonElement>("[data-action=\"save-password\"]")?.click();
		await flushPromises();

		expect(fakeSource.setFixedPassword).toHaveBeenCalledWith("Passw0rdOK");
		expect(successSpy).toHaveBeenCalledWith("固定密码已保存");
		expect(prototypeState.hasFixedPassword).toBe(true);
	});

	it("原有连接记录卡片已移出设置页", () => {
		const section = mountSection();

		expect(section.text()).not.toContain("连接记录");
		expect(section.find("[data-action=\"clear-records\"]").exists()).toBe(false);
	});
});
