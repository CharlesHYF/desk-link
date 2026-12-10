/**
 * 界面入口的单元测试：安装器与卸载器窗口不读取桌面应用数据
 * 创建日期：2026-12-10
 * 修改日期：2026-12-10
 */
import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { App } from "vue";

const loadDeskData = vi.fn(async () => undefined);

const ONBOARDING_COMPLETED_KEY = "desklink.onboarding.completed";

// FIRST_IMPORT_TIMEOUT_MS 覆盖首次加载入口模块的转换耗时
const FIRST_IMPORT_TIMEOUT_MS = 20000;

vi.mock("@/store", async () => {
	const actualStore = await vi.importActual<typeof import("@/store")>("@/store");

	return {
		...actualStore,
		loadDeskData,
	};
});

const mountedApps: App[] = [];

vi.mock("vue", async () => {
	const actualVue = await vi.importActual<typeof import("vue")>("vue");

	return {
		...actualVue,
		createApp: (...args: Parameters<typeof actualVue.createApp>) => {
			const app = actualVue.createApp(...args);
			mountedApps.push(app);

			return app;
		},
	};
});

vi.mock("@/App.vue", () => ({
	default: {
		template: "<div class=\"app-stub\"></div>",
	},
}));

/**
 * 按指定 hash 地址加载入口模块并等待挂载完成
 * @param hash 窗口打开时的 hash 地址
 */
async function startAt(hash: string): Promise<void> {
	window.history.replaceState(null, "", hash);
	vi.resetModules();
	await import("@/main");
	await vi.waitFor(() => {
		expect(document.querySelector(".app-stub")).not.toBeNull();
	});
	await flushPromises();
}

describe("界面入口", () => {
	beforeEach(() => {
		document.body.innerHTML = "<div id=\"app\"></div>";
		loadDeskData.mockClear();
	});

	afterEach(() => {
		// 卸载应用以移除路由的地址监听，避免影响下一个用例
		for (const app of mountedApps) {
			app.unmount();
		}

		mountedApps.length = 0;
		window.history.replaceState(null, "", "#/");
	});

	it("首次路由判断前读取界面数据，引导页守卫能用到读取后的节点状态", async () => {
		window.localStorage.removeItem(ONBOARDING_COMPLETED_KEY);
		let hashWhenLoading = "";
		loadDeskData.mockImplementationOnce(async () => {
			hashWhenLoading = window.location.hash;
		});

		await startAt("#/devices");

		expect(hashWhenLoading).toBe("#/devices");
	}, FIRST_IMPORT_TIMEOUT_MS);

	it("安装器窗口不读取桌面应用数据", async () => {
		await startAt("#/installer");

		expect(loadDeskData).not.toHaveBeenCalled();
	});

	it("卸载器窗口不读取桌面应用数据", async () => {
		await startAt("#/uninstaller");

		expect(loadDeskData).not.toHaveBeenCalled();
	});

	it("桌面主窗口照常读取界面数据", async () => {
		await startAt("#/devices");

		expect(loadDeskData).toHaveBeenCalledTimes(1);
	});
});
