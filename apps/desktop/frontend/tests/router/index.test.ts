/**
 * 路由表与引导守卫的单元测试：连接记录与提示条路由、未完成引导且未登录时从根路径与设备列表重定向到引导页
 * 创建日期：2026-12-06
 * 修改日期：2026-12-08
 */
import { beforeEach, describe, expect, it, vi } from "vitest";

import { MAIN_NAV_GROUPS } from "@/constants";
import { router } from "@/router";
import { deskStatus } from "@/store";

vi.mock("@/services", () => ({
	deskDataSource: {},
	installerDataSource: {},
}));

vi.mock("@/views/Onboarding/index.vue", () => ({
	default: {
		template: "<div></div>",
	},
}));

vi.mock("@/views/Devices/index.vue", () => ({
	default: {
		template: "<div></div>",
	},
}));

vi.mock("@/views/Installer/index.vue", () => ({
	default: {
		template: "<div></div>",
	},
}));

vi.mock("@/views/Uninstaller/index.vue", () => ({
	default: {
		template: "<div></div>",
	},
}));

vi.mock("@/views/ConnectCode/index.vue", () => ({
	default: {
		template: "<div></div>",
	},
}));

vi.mock("@/views/Records/index.vue", () => ({
	default: {
		template: "<div></div>",
	},
}));

vi.mock("@/views/ControlBanner/index.vue", () => ({
	default: {
		template: "<div></div>",
	},
}));

const COMPLETED_KEY = "desklink.onboarding.completed";

/**
 * 从中性页面出发导航到目标路径，返回最终路径
 * @param path 目标路径
 */
async function navigateTo(path: string): Promise<string> {
	await router.replace("/connect-code");
	await router.push(path);

	return router.currentRoute.value.path;
}

beforeEach(() => {
	localStorage.clear();
	deskStatus.nodeState = "needs-login";
});

describe("路由引导守卫", () => {
	it("未完成引导且未登录访问 / 重定向到 /onboarding", async () => {
		expect(await navigateTo("/")).toBe("/onboarding");
	});

	it("未完成引导且未登录访问 /devices 重定向到 /onboarding", async () => {
		expect(await navigateTo("/devices")).toBe("/onboarding");
	});

	it("节点已运行时 / 进入 /devices", async () => {
		deskStatus.nodeState = "running";

		expect(await navigateTo("/")).toBe("/devices");
	});

	it("已写入完成标记时 / 进入 /devices", async () => {
		localStorage.setItem(COMPLETED_KEY, "1");

		expect(await navigateTo("/")).toBe("/devices");
	});

	it("/installer 与 /uninstaller 不重定向", async () => {
		expect(await navigateTo("/installer")).toBe("/installer");
		expect(await navigateTo("/uninstaller")).toBe("/uninstaller");
	});

	it("/onboarding 与 /connect-code 不重定向", async () => {
		expect(await navigateTo("/onboarding")).toBe("/onboarding");
		expect(await navigateTo("/connect-code")).toBe("/connect-code");
	});

	it("本地存储不可用时不重定向，避免循环跳转引导页", async () => {
		const getItemSpy = vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
			throw new Error("denied");
		});

		expect(await navigateTo("/devices")).toBe("/devices");
		getItemSpy.mockRestore();
	});
});

describe("连接记录与提示条路由", () => {
	it("/records 使用主界面布局且不受引导守卫影响", async () => {
		expect(await navigateTo("/records")).toBe("/records");
		expect(router.currentRoute.value.name).toBe("records");
		expect(router.currentRoute.value.meta.layout).toBe("main");
		expect(router.currentRoute.value.meta.title).toBe("连接记录");
	});

	it("/control-banner 使用提示条布局且不受引导守卫影响", async () => {
		expect(await navigateTo("/control-banner")).toBe("/control-banner");
		expect(router.currentRoute.value.name).toBe("control-banner");
		expect(router.currentRoute.value.meta.layout).toBe("banner");
	});

	it("侧边导航包含连接记录项，且路由名与导航值一致", () => {
		const navValues: string[] = [];

		for (const group of MAIN_NAV_GROUPS) {
			for (const item of group.children) {
				navValues.push(item.value);
			}
		}

		expect(navValues).toContain("records");
		expect(router.hasRoute("records")).toBe(true);
	});
});
