/**
 * 路由引导守卫的单元测试：未完成引导且未登录时从根路径与设备列表重定向到引导页
 * 创建日期：2026-12-06
 * 修改日期：2026-12-06
 */
import { beforeEach, describe, expect, it, vi } from "vitest";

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
