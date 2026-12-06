/**
 * 桌面窗口外壳的单元测试：三种布局都不渲染模拟窗口框
 * 创建日期：2026-12-06
 * 修改日期：2026-12-06
 */
import { flushPromises, mount } from "@vue/test-utils";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI } from "@/components";
import DeskBrandLogo from "@/components/DeskBrandLogo/index.vue";
import { prototypeState } from "@/store";
import ShellView from "@/views/Shell/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { RouteRecordRaw } from "vue-router";

const SIMULATED_FRAME_SELECTORS = [
	".shell__titlebar",
	".shell__lights",
	".shell__win-buttons",
	".shell__win-icon",
	".shell__title",
];

const LAYOUT_CASES = [
	{
		layout: "main",
		path: "/main",
	},

	{
		layout: "bare",
		path: "/bare",
	},

	{
		layout: "installer",
		path: "/installer",
	},
] as const;

let wrapper: VueWrapper | null = null;

/**
 * 按布局挂载外壳，路由页面用空组件代替
 * @param path 路由路径
 */
async function mountShell(path: string): Promise<VueWrapper> {
	const emptyPage = {
		template: "<div class=\"page-stub\"></div>",
	};
	const routes: RouteRecordRaw[] = [];

	for (const layoutCase of LAYOUT_CASES) {
		routes.push({
			path: layoutCase.path,
			name: layoutCase.layout,
			component: emptyPage,
			meta: {
				layout: layoutCase.layout,
				title: "测试页",
			},
		});
	}

	const router = createRouter({
		history: createMemoryHistory(),
		routes,
	});

	await router.push(path);
	await router.isReady();

	wrapper = mount(ShellView, {
		global: {
			components: {
				DeskBrandLogo,
			},
			plugins: [
				ChUI,
				router,
			],
		},
	});
	await flushPromises();

	return wrapper;
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	prototypeState.isBeingControlled = false;
});

describe("Shell 窗口外壳", () => {
	for (const layoutCase of LAYOUT_CASES) {
		it(`${layoutCase.layout} 布局不渲染模拟窗口框`, async () => {
			const shell = await mountShell(layoutCase.path);

			for (const selector of SIMULATED_FRAME_SELECTORS) {
				expect(shell.find(selector).exists(), selector).toBe(false);
			}

			expect(shell.find(".shell__window").classes()).toContain(`shell__window--${layoutCase.layout}`);
		});
	}

	it("main 布局保留侧边栏与内容区", async () => {
		const shell = await mountShell("/main");

		expect(shell.find(".shell__nav").exists()).toBe(true);
		expect(shell.find(".shell__content").exists()).toBe(true);
	});

	it("被控提示条在 main 与 bare 布局展开，installer 布局不展开", async () => {
		prototypeState.isBeingControlled = true;

		const mainShell = await mountShell("/main");

		expect(mainShell.find(".shell__banner-wrap").classes()).toContain("is-open");
		mainShell.unmount();

		const installerShell = await mountShell("/installer");

		expect(installerShell.find(".shell__banner-wrap").classes()).not.toContain("is-open");
	});

	it("样式在 overlay 之后把根节点滚动条槽位重置为 auto，界面铺满窗口内容区", () => {
		const styleDir = resolve(__dirname, "../../src/style");
		const indexCss = readFileSync(resolve(styleDir, "index.css"), "utf8");
		const deskAppCss = readFileSync(resolve(styleDir, "modules/desk-app.css"), "utf8");
		const rootRule = /(?:^|\n)html\s*\{([^}]*)\}/.exec(deskAppCss);

		expect(rootRule).not.toBeNull();
		expect(rootRule?.[1]).toMatch(/scrollbar-gutter:\s*auto/);
		expect(indexCss.indexOf("modules/desk-app.css")).toBeGreaterThan(indexCss.indexOf("modules/overlay.css"));
	});
});
