/**
 * 桌面窗口外壳的单元测试：各布局的窗口框、被控横幅断开、本机状态轮询、启动检查与提示条窗口
 * 创建日期：2026-12-06
 * 修改日期：2026-12-10
 */
import { flushPromises, mount } from "@vue/test-utils";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI } from "@/components";
import DeskBrandLogo from "@/components/DeskBrandLogo/index.vue";
import { toast } from "@/components";
import {
	endActiveSession,
	loadDeployStatus,
	prototypeState,
	recheckPermissionsAfterSettings,
	refreshPermissionStatus,
	setupState,
	startLocalStatusPolling,
	startRuntimeRecoveryWatch,
	startUpdateWatch,
	startWatchConnectRequests,
	stopLocalStatusPolling,
} from "@/store";
import ConnectRequestDialog from "@/views/Shell/components/ConnectRequestDialog/index.vue";
import PermissionGuideDialog from "@/views/Shell/components/PermissionGuideDialog/index.vue";
import ReauthDialog from "@/views/Shell/components/ReauthDialog/index.vue";
import ServiceUpdateDialog from "@/views/Shell/components/ServiceUpdateDialog/index.vue";
import UpdateDialog from "@/views/Shell/components/UpdateDialog/index.vue";
import ShellView from "@/views/Shell/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { RouteRecordRaw } from "vue-router";

vi.mock("@/store", async () => {
	const actualStore = await vi.importActual<typeof import("@/store")>("@/store");

	return {
		...actualStore,
		endActiveSession: vi.fn(),
		loadDeployStatus: vi.fn(),
		recheckPermissionsAfterSettings: vi.fn(),
		refreshPermissionStatus: vi.fn(),
		startLocalStatusPolling: vi.fn(),
		startRuntimeRecoveryWatch: vi.fn(() => () => undefined),
		startUpdateWatch: vi.fn(() => () => undefined),
		startWatchConnectRequests: vi.fn(() => () => undefined),
		stopLocalStatusPolling: vi.fn(),
	};
});

vi.mock("@/components", async () => {
	const actualComponents = await vi.importActual<typeof import("@/components")>("@/components");

	return {
		...actualComponents,
		toast: {
			success: vi.fn(),
			error: vi.fn(),
			info: vi.fn(),
			warning: vi.fn(),
		},
	};
});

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

	routes.push({
		path: "/banner",
		name: "banner",
		component: emptyPage,
		meta: {
			layout: "banner",
			title: "被控提示",
		},
	});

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

beforeEach(() => {
	vi.mocked(endActiveSession).mockReset().mockResolvedValue();
	vi.mocked(startLocalStatusPolling).mockReset();
	vi.mocked(startRuntimeRecoveryWatch).mockClear();
	vi.mocked(startWatchConnectRequests).mockClear();
	vi.mocked(stopLocalStatusPolling).mockReset();
	vi.mocked(loadDeployStatus).mockReset().mockResolvedValue();
	vi.mocked(refreshPermissionStatus).mockReset().mockResolvedValue();
	vi.mocked(recheckPermissionsAfterSettings).mockReset().mockResolvedValue();
	vi.mocked(toast.success).mockReset();
	vi.mocked(toast.error).mockReset();
});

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

	it("被控横幅断开按钮调用 store 的 endActiveSession 一次", async () => {
		prototypeState.isBeingControlled = true;
		prototypeState.controllerName = "家里 NUC";

		const shell = await mountShell("/main");

		await shell.find(".shell__banner button").trigger("click");
		await flushPromises();

		expect(endActiveSession).toHaveBeenCalledTimes(1);
		expect(toast.success).toHaveBeenCalledWith("已断开 家里 NUC 的远程控制");
	});

	it("断开失败时显示错误原因且不显示成功提示", async () => {
		prototypeState.isBeingControlled = true;
		prototypeState.controllerName = "家里 NUC";
		vi.mocked(endActiveSession).mockRejectedValue(new Error("服务未响应"));

		const shell = await mountShell("/main");

		await shell.find(".shell__banner button").trigger("click");
		await flushPromises();

		expect(toast.success).not.toHaveBeenCalled();
		expect(toast.error).toHaveBeenCalledTimes(1);
		expect(String(vi.mocked(toast.error).mock.calls[0][0])).toContain("服务未响应");
		expect(prototypeState.isBeingControlled).toBe(true);
	});

	it("断开调用进行中按钮禁用且不重复调用", async () => {
		prototypeState.isBeingControlled = true;
		prototypeState.controllerName = "家里 NUC";

		let resolveEnd: () => void = () => undefined;

		vi.mocked(endActiveSession).mockReturnValue(new Promise<void>((resolve) => {
			resolveEnd = resolve;
		}));

		const shell = await mountShell("/main");
		const disconnectButton = shell.find(".shell__banner button");

		await disconnectButton.trigger("click");
		await flushPromises();

		expect(disconnectButton.attributes("disabled")).toBeDefined();

		await disconnectButton.trigger("click");

		expect(endActiveSession).toHaveBeenCalledTimes(1);

		resolveEnd();
		await flushPromises();

		expect(disconnectButton.attributes("disabled")).toBeUndefined();
	});

	for (const layoutCase of LAYOUT_CASES) {
		if (layoutCase.layout === "installer") {
			continue;
		}

		it(`${layoutCase.layout} 布局挂载时启动本机状态轮询，卸载时停止`, async () => {
			const shell = await mountShell(layoutCase.path);

			expect(startLocalStatusPolling).toHaveBeenCalledTimes(1);
			expect(stopLocalStatusPolling).not.toHaveBeenCalled();

			shell.unmount();

			expect(stopLocalStatusPolling).toHaveBeenCalled();
		});
	}

	it("installer 布局不启动本机状态轮询并保持停止", async () => {
		const shell = await mountShell("/installer");

		expect(startLocalStatusPolling).not.toHaveBeenCalled();
		expect(stopLocalStatusPolling).toHaveBeenCalled();

		shell.unmount();
	});

	for (const layoutCase of LAYOUT_CASES) {
		if (layoutCase.layout === "installer") {
			continue;
		}

		it(`${layoutCase.layout} 布局挂载时执行启动检查，本机状态轮询同时生效`, async () => {
			const shell = await mountShell(layoutCase.path);

			expect(loadDeployStatus).toHaveBeenCalledTimes(1);
			expect(refreshPermissionStatus).toHaveBeenCalledTimes(1);
			expect(startLocalStatusPolling).toHaveBeenCalledTimes(1);

			shell.unmount();
		});
	}

	it("明确打开失败显示实际原因，恢复后清除提示", async () => {
		const shell = await mountShell("/main");
		expect(startRuntimeRecoveryWatch).toHaveBeenCalledOnce();

		try {
			setupState.runtimeRecoveryMessage = "本机激活入口拒绝连接";
			await flushPromises();
			expect(shell.text()).toContain("无法恢复后台服务");
			expect(shell.text()).toContain("本机激活入口拒绝连接");

			setupState.runtimeRecoveryMessage = "";
			await flushPromises();
			expect(shell.text()).not.toContain("本机激活入口拒绝连接");
		} finally {
			setupState.runtimeRecoveryMessage = "";
		}
	});

	it("已安装且已加载的后台尚未启动业务时不弹修复窗口", async () => {
		const previousStatus = setupState.deployStatus;
		const wasServiceUpdateOpen = setupState.isServiceUpdateOpen;

		try {
			setupState.isServiceUpdateOpen = false;
			setupState.deployStatus = {
				...previousStatus,
				state: "stopped",
				isServiceLoaded: true,
			};

			await mountShell("/main");

			expect(setupState.isServiceUpdateOpen).toBe(false);
		} finally {
			setupState.deployStatus = previousStatus;
			setupState.isServiceUpdateOpen = wasServiceUpdateOpen;
		}
	});

	it("installer 布局不订阅连接确认请求，也不启动更新监视", async () => {
		vi.mocked(startWatchConnectRequests).mockClear();
		vi.mocked(startUpdateWatch).mockClear();

		await mountShell("/installer");

		expect(startWatchConnectRequests).not.toHaveBeenCalled();
		expect(startUpdateWatch).not.toHaveBeenCalled();
	});

	it("installer 布局不执行启动检查", async () => {
		const shell = await mountShell("/installer");

		expect(loadDeployStatus).not.toHaveBeenCalled();
		expect(refreshPermissionStatus).not.toHaveBeenCalled();

		shell.unmount();
	});

	it("main 布局挂载全部对话框，包含权限引导", async () => {
		const shell = await mountShell("/main");

		expect(shell.findComponent(PermissionGuideDialog).exists()).toBe(true);
		expect(shell.findComponent(UpdateDialog).exists()).toBe(true);
		expect(shell.findComponent(ServiceUpdateDialog).exists()).toBe(true);
		expect(shell.findComponent(ReauthDialog).exists()).toBe(true);
		expect(shell.findComponent(ConnectRequestDialog).exists()).toBe(true);
		expect(startWatchConnectRequests).toHaveBeenCalledTimes(1);
	});

	it("重新授权弹框打开期间窗口获得焦点时，去过系统设置则先重启 Sunshine 复查", async () => {
		await mountShell("/main");
		setupState.isReauthOpen = true;

		window.dispatchEvent(new Event("focus"));
		await flushPromises();

		expect(recheckPermissionsAfterSettings).toHaveBeenCalledTimes(1);
		setupState.isReauthOpen = false;
	});

	it("提示条窗口只渲染页面内容，不渲染导航、横幅与任何对话框", async () => {
		prototypeState.isBeingControlled = true;

		const shell = await mountShell("/banner");

		expect(shell.find(".page-stub").exists()).toBe(true);
		expect(shell.find(".shell__nav").exists()).toBe(false);
		expect(shell.find(".shell__banner-wrap").exists()).toBe(false);
		expect(shell.find(".shell__window").classes()).toContain("shell__window--banner");
		expect(shell.findComponent(PermissionGuideDialog).exists()).toBe(false);
		expect(shell.findComponent(UpdateDialog).exists()).toBe(false);
		expect(shell.findComponent(ServiceUpdateDialog).exists()).toBe(false);
		expect(shell.findComponent(ReauthDialog).exists()).toBe(false);
		expect(shell.findComponent(ConnectRequestDialog).exists()).toBe(false);
	});

	it("提示条窗口不执行启动检查，不订阅确认请求，仍同步本机状态", async () => {
		const shell = await mountShell("/banner");

		expect(loadDeployStatus).not.toHaveBeenCalled();
		expect(refreshPermissionStatus).not.toHaveBeenCalled();
		expect(startWatchConnectRequests).not.toHaveBeenCalled();
		expect(startLocalStatusPolling).toHaveBeenCalledTimes(1);

		shell.unmount();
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
