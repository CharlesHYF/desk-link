/**
 * 界面入口的单元测试：安装器与卸载器窗口不读取桌面应用数据
 * 创建日期：2026-12-10
 * 修改日期：2026-12-10
 */
import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const loadDeskData = vi.fn(async () => undefined);

vi.mock("@/store", async () => {
	const actualStore = await vi.importActual<typeof import("@/store")>("@/store");

	return {
		...actualStore,
		loadDeskData,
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
	window.location.hash = hash;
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
		window.location.hash = "";
	});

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
