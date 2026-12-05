/**
 * 安装器数据源的单元测试：环境选择、Wails 服务调用与事件订阅、按需加载运行时、浏览器模拟实现
 * 创建日期：2026-12-04
 * 修改日期：2026-12-05
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { InstallFinishedRespVO, InstallProgressRespVO, UninstallFinishedRespVO } from "@/types";

const wailsRuntime = vi.hoisted(() => ({
	loadCount: 0,
	callByName: vi.fn(),
	eventsOn: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
	Call: {
		ByName: wailsRuntime.callByName,
	},
	Events: {
		On: wailsRuntime.eventsOn,
	},
}));

const SERVICE_PREFIX = "github.com/CharlesHYF/desk-link/apps/installer/internal/app.InstallerService";

type WailsWindow = {
	_wails?: { environment?: { OS: string } };
	chrome?: { webview?: { postMessage: () => void } };
};

/**
 * 重置模块缓存后重新加载数据源入口与两个实现
 */
async function loadModules() {
	vi.resetModules();

	const services = await import("@/services");
	const installerModule = await import("@/services/modules/installer");
	const mockModule = await import("@/services/modules/mock");

	return {
		installerDataSource: services.installerDataSource,
		wailsDataSource: installerModule.wailsInstallerDataSource,
		mockDataSource: mockModule.mockInstallerDataSource,
	};
}

beforeEach(() => {
	wailsRuntime.callByName.mockReset();
	wailsRuntime.eventsOn.mockReset();
});

afterEach(() => {
	delete (window as unknown as WailsWindow)._wails;
	delete (window as unknown as WailsWindow).chrome;
	vi.useRealTimers();
});

describe("安装器数据源选择", () => {
	it("非 Wails 环境使用模拟实现，不调用 Wails 运行时", async () => {
		const { installerDataSource } = await loadModules();

		const info = await installerDataSource.getInstallInfo();

		expect(info.defaultInstallDir).toBe("C:\\Program Files\\DeskLink");
		expect(wailsRuntime.callByName).not.toHaveBeenCalled();
	});

	it("environment 已注入时调用真实服务", async () => {
		(window as unknown as WailsWindow)._wails = {
			environment: {
				OS: "windows",
			},
		};
		wailsRuntime.callByName.mockResolvedValue({
			productVersion: "1.0.0",
		});

		const { installerDataSource } = await loadModules();

		const info = await installerDataSource.getInstallInfo();

		expect(info.productVersion).toBe("1.0.0");
		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.GetInstallInfo`);
	});

	it("Wails 窗口在模块加载之后才注入 environment，调用等待注入完成再走真实服务", async () => {
		const hostWindow = window as unknown as WailsWindow;

		hostWindow.chrome = {
			webview: {
				postMessage: vi.fn(),
			},
		};
		wailsRuntime.callByName.mockResolvedValue({
			productVersion: "1.0.0",
		});

		const { installerDataSource } = await loadModules();
		const pendingInfo = installerDataSource.getInstallInfo();

		await Promise.resolve();

		expect(wailsRuntime.callByName).not.toHaveBeenCalled();

		hostWindow._wails = {
			environment: {
				OS: "windows",
			},
		};
		window.dispatchEvent(new Event("wails:runtime-config-ready"));

		const info = await pendingInfo;

		expect(info.productVersion).toBe("1.0.0");
		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.GetInstallInfo`);
	});

	it("Wails 窗口注入前订阅的事件在注入后订阅真实事件，注入前取消的订阅不再订阅", async () => {
		const hostWindow = window as unknown as WailsWindow;

		hostWindow.chrome = {
			webview: {
				postMessage: vi.fn(),
			},
		};
		wailsRuntime.eventsOn.mockReturnValue(vi.fn());

		const { installerDataSource } = await loadModules();

		installerDataSource.onInstallFinished(vi.fn());

		const cancelProgress = installerDataSource.onInstallProgress(vi.fn());

		cancelProgress();

		hostWindow._wails = {
			environment: {
				OS: "windows",
			},
		};
		window.dispatchEvent(new Event("wails:runtime-config-ready"));

		await vi.waitFor(() => {
			expect(wailsRuntime.eventsOn).toHaveBeenCalledTimes(1);
		});

		expect(wailsRuntime.eventsOn.mock.calls[0][0]).toBe("installer:finished");
	});
});

describe("Wails 环境下按服务方法名调用", () => {
	it("无参数的方法按方法名调用并返回结果", async () => {
		const { wailsDataSource } = await loadModules();

		wailsRuntime.callByName.mockResolvedValueOnce({
			productVersion: "1.0.0",
		});

		const info = await wailsDataSource.getInstallInfo();

		expect(wailsRuntime.callByName).toHaveBeenCalledWith(`${SERVICE_PREFIX}.GetInstallInfo`);
		expect(info.productVersion).toBe("1.0.0");

		wailsRuntime.callByName.mockResolvedValueOnce("C:\\Apps");

		expect(await wailsDataSource.browseInstallDir()).toBe("C:\\Apps");
		expect(wailsRuntime.callByName).toHaveBeenLastCalledWith(`${SERVICE_PREFIX}.BrowseInstallDir`);
	});

	it("带参数的方法把请求对象原样传给服务", async () => {
		const { wailsDataSource } = await loadModules();

		wailsRuntime.callByName.mockResolvedValue(undefined);

		await wailsDataSource.getLicenseText("product");
		await wailsDataSource.validateInstallDir({
			path: "D:\\Apps",
		});
		await wailsDataSource.install({
			installDir: "D:\\Apps\\DeskLink",
			createDesktopShortcut: true,
		});
		await wailsDataSource.uninstall({
			keepData: true,
		});
		await wailsDataSource.getUninstallInfo();
		await wailsDataSource.launchDesktop();
		await wailsDataSource.quit();

		expect(wailsRuntime.callByName.mock.calls).toEqual([
			[`${SERVICE_PREFIX}.GetLicenseText`, "product"],
			[`${SERVICE_PREFIX}.ValidateInstallDir`, {
				path: "D:\\Apps",
			}],
			[`${SERVICE_PREFIX}.Install`, {
				installDir: "D:\\Apps\\DeskLink",
				createDesktopShortcut: true,
			}],
			[`${SERVICE_PREFIX}.Uninstall`, {
				keepData: true,
			}],
			[`${SERVICE_PREFIX}.GetUninstallInfo`],
			[`${SERVICE_PREFIX}.LaunchDesktop`],
			[`${SERVICE_PREFIX}.Quit`],
		]);
	});

	it("服务返回错误时把错误抛给调用方", async () => {
		const { wailsDataSource } = await loadModules();

		wailsRuntime.callByName.mockRejectedValue(new Error("已有安装或卸载正在执行"));

		await expect(wailsDataSource.install({
			installDir: "",
			createDesktopShortcut: true,
		})).rejects.toThrow("已有安装或卸载正在执行");
	});
});

describe("Wails 环境下订阅事件", () => {
	it("订阅四个事件名，进度载荷转换为驼峰字段，返回取消订阅函数", async () => {
		const { wailsDataSource } = await loadModules();
		const unsubscribe = vi.fn();

		wailsRuntime.eventsOn.mockReturnValue(unsubscribe);

		const installProgress: InstallProgressRespVO[] = [];
		const installFinished: InstallFinishedRespVO[] = [];
		const uninstallProgress: InstallProgressRespVO[] = [];
		const uninstallFinished: UninstallFinishedRespVO[] = [];

		const cancelInstallProgress = wailsDataSource.onInstallProgress((payload) => installProgress.push(payload));
		wailsDataSource.onInstallFinished((payload) => installFinished.push(payload));
		wailsDataSource.onUninstallProgress((payload) => uninstallProgress.push(payload));
		wailsDataSource.onUninstallFinished((payload) => uninstallFinished.push(payload));

		await vi.waitFor(() => {
			expect(wailsRuntime.eventsOn).toHaveBeenCalledTimes(4);
		});

		const subscribedNames: string[] = [];

		for (const call of wailsRuntime.eventsOn.mock.calls) {
			subscribedNames.push(call[0]);
		}

		expect(subscribedNames).toEqual([
			"installer:progress",
			"installer:finished",
			"uninstaller:progress",
			"uninstaller:finished",
		]);

		const rawProgress = {
			data: {
				StepID: "copy-files",
				Title: "复制程序文件",
				State: "running",
				Percent: 35,
				Message: "",
			},
		};

		wailsRuntime.eventsOn.mock.calls[0][1](rawProgress);
		wailsRuntime.eventsOn.mock.calls[2][1](rawProgress);

		expect(installProgress).toEqual([
			{
				stepId: "copy-files",
				title: "复制程序文件",
				state: "running",
				percent: 35,
				message: "",
			},
		]);
		expect(uninstallProgress).toHaveLength(1);

		const finishedPayload = {
			isSuccess: false,
			reason: "磁盘空间不足",
			failedStepId: "check-space",
			logPath: "C:\\Temp\\setup.log",
		};

		wailsRuntime.eventsOn.mock.calls[1][1]({
			data: finishedPayload,
		});

		expect(installFinished).toEqual([finishedPayload]);

		const uninstallPayload = {
			isSuccess: true,
			reason: "",
			leftovers: [],
			keptDataDirs: [],
			rebootRequired: false,
			logPath: "C:\\Temp\\uninstall.log",
		};

		wailsRuntime.eventsOn.mock.calls[3][1]({
			data: uninstallPayload,
		});

		expect(uninstallFinished).toEqual([uninstallPayload]);

		cancelInstallProgress();

		expect(unsubscribe).toHaveBeenCalledTimes(1);
	});
});

describe("浏览器开发模式的模拟实现", () => {
	it("返回安装信息与许可文本，目录归一化并按盘符模拟空间不足", async () => {
		const { mockDataSource } = await loadModules();

		const info = await mockDataSource.getInstallInfo();

		expect(info.defaultInstallDir).toBe("C:\\Program Files\\DeskLink");
		expect(info.components.length).toBeGreaterThan(0);
		expect(await mockDataSource.getLicenseText("product")).toContain("GNU GENERAL PUBLIC LICENSE");

		const normalized = await mockDataSource.validateInstallDir({
			path: "D:\\Apps\\",
		});

		expect(normalized.normalizedPath).toBe("D:\\Apps\\DeskLink");
		expect(normalized.isEnough).toBe(true);

		const kept = await mockDataSource.validateInstallDir({
			path: "D:\\DeskLink-Beta",
		});

		expect(kept.normalizedPath).toBe("D:\\DeskLink-Beta");

		const tinyDisk = await mockDataSource.validateInstallDir({
			path: "Z:\\Apps",
		});

		expect(tinyDisk.isEnough).toBe(false);

		const emptyPath = await mockDataSource.validateInstallDir({
			path: "  ",
		});

		expect(emptyPath.errorMessage).not.toBe("");
	});

	it("安装按步骤推送进度，最后推送成功的结束事件", async () => {
		vi.useFakeTimers();

		const { mockDataSource } = await loadModules();
		const progressEvents: InstallProgressRespVO[] = [];
		const finishedEvents: InstallFinishedRespVO[] = [];

		mockDataSource.onInstallProgress((payload) => progressEvents.push(payload));
		mockDataSource.onInstallFinished((payload) => finishedEvents.push(payload));

		await mockDataSource.install({
			installDir: "D:\\Apps\\DeskLink",
			createDesktopShortcut: true,
		});
		await vi.runAllTimersAsync();

		expect(progressEvents.length).toBeGreaterThan(2);
		expect(progressEvents[progressEvents.length - 1].percent).toBe(100);
		expect(finishedEvents).toHaveLength(1);
		expect(finishedEvents[0].isSuccess).toBe(true);
	});

	it("路径含 fail 时模拟注册服务失败并带原因与日志路径", async () => {
		vi.useFakeTimers();

		const { mockDataSource } = await loadModules();
		const finishedEvents: InstallFinishedRespVO[] = [];

		mockDataSource.onInstallFinished((payload) => finishedEvents.push(payload));

		await mockDataSource.install({
			installDir: "D:\\fail\\DeskLink",
			createDesktopShortcut: false,
		});
		await vi.runAllTimersAsync();

		expect(finishedEvents[0].isSuccess).toBe(false);
		expect(finishedEvents[0].failedStepId).toBe("register-services");
		expect(finishedEvents[0].reason).not.toBe("");
		expect(finishedEvents[0].logPath).not.toBe("");
	});

	it("卸载保留数据时结束事件带数据目录，取消订阅后不再收到事件", async () => {
		vi.useFakeTimers();

		const { mockDataSource } = await loadModules();
		const finishedEvents: UninstallFinishedRespVO[] = [];
		const cancelled: UninstallFinishedRespVO[] = [];
		const cancel = mockDataSource.onUninstallFinished((payload) => cancelled.push(payload));

		mockDataSource.onUninstallFinished((payload) => finishedEvents.push(payload));
		cancel();

		await mockDataSource.uninstall({
			keepData: true,
		});
		await vi.runAllTimersAsync();

		expect(finishedEvents).toHaveLength(1);
		expect(finishedEvents[0].keptDataDirs.length).toBeGreaterThan(0);
		expect(cancelled).toHaveLength(0);
	});
});

describe("安装器数据源按需加载 Wails 运行时", () => {
	beforeEach(() => {
		vi.resetModules();
		vi.doMock("@wailsio/runtime", () => {
			wailsRuntime.loadCount += 1;

			return {
				Call: {
					ByName: wailsRuntime.callByName,
				},
				Events: {
					On: wailsRuntime.eventsOn,
				},
			};
		});
		wailsRuntime.loadCount = 0;
	});

	it("非 Wails 环境导入数据源入口与适配器不加载运行时", async () => {
		delete (window as unknown as WailsWindow)._wails;

		const services = await import("@/services");
		const installerModule = await import("@/services/modules/installer");

		await services.installerDataSource.getInstallInfo();

		expect(installerModule.isWailsEnvironment()).toBe(false);
		expect(wailsRuntime.loadCount).toBe(0);
		expect(wailsRuntime.callByName).not.toHaveBeenCalled();
	});

	it("Wails 环境导入适配器时不加载运行时，首次调用才加载", async () => {
		(window as unknown as WailsWindow)._wails = {
			environment: {
				OS: "windows",
			},
		};
		wailsRuntime.callByName.mockResolvedValue("ok");

		const installerModule = await import("@/services/modules/installer");

		expect(wailsRuntime.loadCount).toBe(0);

		await installerModule.wailsInstallerDataSource.browseInstallDir();

		expect(wailsRuntime.loadCount).toBe(1);
		expect(wailsRuntime.callByName).toHaveBeenCalledTimes(1);
	});

	it("多次调用与订阅事件共用同一次运行时加载", async () => {
		wailsRuntime.callByName.mockResolvedValue("ok");
		wailsRuntime.eventsOn.mockReturnValue(vi.fn());

		const installerModule = await import("@/services/modules/installer");
		const dataSource = installerModule.wailsInstallerDataSource;

		await dataSource.browseInstallDir();
		await dataSource.getUninstallInfo();
		dataSource.onInstallProgress(vi.fn());
		dataSource.onUninstallFinished(vi.fn());

		await vi.waitFor(() => {
			expect(wailsRuntime.eventsOn).toHaveBeenCalledTimes(2);
		});

		expect(wailsRuntime.callByName).toHaveBeenCalledTimes(2);
		expect(wailsRuntime.loadCount).toBe(1);
	});
});
