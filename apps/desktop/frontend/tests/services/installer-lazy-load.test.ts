/**
 * 安装器数据源按需加载 Wails 运行时的回归测试
 * 创建日期：2026-12-05
 * 修改日期：2026-12-05
 */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const wailsRuntime = vi.hoisted(() => ({
	loadCount: 0,
	callByName: vi.fn(),
	eventsOn: vi.fn(),
}));

/**
 * 重新注册运行时桩，使每个用例的加载次数从零开始统计
 */
function registerWailsRuntimeStub(): void {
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
}

type WailsWindow = { _wails?: { environment?: { OS: string } } };

beforeEach(() => {
	vi.resetModules();
	registerWailsRuntimeStub();
	wailsRuntime.loadCount = 0;
	wailsRuntime.callByName.mockReset();
	wailsRuntime.eventsOn.mockReset();
});

afterEach(() => {
	delete (window as unknown as WailsWindow)._wails;
});

describe("安装器数据源按需加载 Wails 运行时", () => {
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
