/**
 * 首次启动引导、启动检查弹窗与本机卡片权限提示的单元测试
 * 创建日期：2026-12-04
 * 修改日期：2026-12-13
 */
import { flushPromises, mount } from "@vue/test-utils";

import { buildPermissionStatus } from "../permissions";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI, toast } from "@/components";
import ChSwitch from "@/components/ChSwitch/index.vue";
import DeskBrandLogo from "@/components/DeskBrandLogo/index.vue";
import DeskPermissionList from "@/components/DeskPermissionList/index.vue";
import { PERMISSION_POLL_MS } from "@/constants";
import { deskDataSource, deskSetupSource } from "@/services";
import {
	closePermissionGuide,
	deskData,
	deskStatus,
	loadDeskData,
	permissionGuideState,
	prototypeState,
	reopenLoginPage,
	setRemoteControlAllowed,
	setupState,
	startLogin,
} from "@/store";
import LocalMachineCard from "@/views/Devices/components/LocalMachineCard/index.vue";
import OnboardingView from "@/views/Onboarding/index.vue";
import ShellView from "@/views/Shell/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { Router } from "vue-router";
import type { DeployState } from "@/types";

vi.mock("@/store", async (importOriginal) => {
	const original = await importOriginal<typeof import("@/store")>();

	return {
		...original,
		startLogin: vi.fn(),
		reopenLoginPage: vi.fn(),
		setRemoteControlAllowed: vi.fn(),
	};
});

const STUB_COMPONENT = {
	template: "<div></div>",
};

const COMPLETED_KEY = "desklink.onboarding.completed";

const ALLOW_SWITCH_SELECTOR = "[data-testid=\"onboard-allow\"]";

const GUIDE_SELECTOR = "[data-testid=\"permission-guide\"]";

let lastRouter: Router | null = null;

/**
 * 设置当前部署状态
 * @param state 部署状态
 * @param message 后端返回的说明
 */
function setDeployState(state: DeployState, message = ""): void {
	setupState.deployStatus = {
		state,
		appVersion: "1.0.0",
		serviceVersion: "1.0.0",
		message,
	};
}

/**
 * 创建带引导页与设备页桩的内存路由
 */
function createTestRouter() {
	return createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/onboarding",
				name: "onboarding",
				component: OnboardingView,
				meta: {
					layout: "bare",
					title: "首次启动",
				},
			},

			{
				path: "/connect-code",
				name: "connect-code",
				component: STUB_COMPONENT,
				meta: {
					layout: "main",
					title: "设备 ID 连接",
				},
			},

			{
				path: "/devices",
				name: "devices",
				component: STUB_COMPONENT,
				meta: {
					layout: "main",
					title: "设备",
				},
			},
		],
	});
}

/**
 * 挂载引导页并等待首次渲染
 * @param query 路由查询参数
 */
async function mountOnboarding(query: Record<string, string> = {}): Promise<VueWrapper> {
	const router = createTestRouter();

	lastRouter = router;
	await router.push({
		name: "onboarding",
		query,
	});
	await router.isReady();

	const wrapper = mount(OnboardingView, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
				router,
			],
			components: {
				DeskBrandLogo,
				DeskPermissionList,
			},
		},
	});

	await flushPromises();

	return wrapper;
}

/**
 * 读取步骤条上的步骤标题
 * @param wrapper 引导页包装器
 */
function readStepTitles(wrapper: VueWrapper): string[] {
	const titles: string[] = [];
	const stepNodes = wrapper.findAll(".onboard__steps .ch-step__title");

	for (const stepNode of stepNodes) {
		titles.push(stepNode.text());
	}

	return titles;
}

/**
 * 点击带 data-action 的按钮并等待异步更新
 * @param wrapper 包装器
 * @param action data-action 取值
 */
async function clickAction(wrapper: VueWrapper, action: string): Promise<void> {
	await wrapper.find(`[data-action="${action}"]`).trigger("click");
	await flushPromises();
}

/**
 * 挂载引导页并经部署步骤进入系统权限步骤
 */
async function mountAtPermissionStep(): Promise<VueWrapper> {
	setDeployState("ready", "后台服务运行正常");

	const wrapper = await mountOnboarding({
		step: "deploy",
	});

	await clickAction(wrapper, "deploy");

	return wrapper;
}

/**
 * 挂载引导页并经权限步骤的下一步进入登录步骤
 */
async function mountAtLoginStep(): Promise<VueWrapper> {
	const wrapper = await mountAtPermissionStep();

	await clickAction(wrapper, "next");

	return wrapper;
}

/**
 * 在登录步骤把节点状态置为已登录，引导页自动进入允许被控步骤
 */
async function finishLoginStep(): Promise<void> {
	deskStatus.nodeState = "running";
	await flushPromises();
}

/**
 * 按 App.vue 的结构挂载 Shell 并进入引导页的允许被控步骤
 */
async function mountOnboardingInShell(): Promise<VueWrapper> {
	setDeployState("ready", "后台服务运行正常");

	const router = createTestRouter();

	lastRouter = router;
	await router.push({
		name: "onboarding",
		query: {
			step: "deploy",
		},
	});
	await router.isReady();

	const wrapper = mount(ShellView, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
				router,
			],
			components: {
				DeskBrandLogo,
				DeskPermissionList,
			},
		},
	});

	await flushPromises();
	await clickAction(wrapper, "deploy");
	await clickAction(wrapper, "next");
	await finishLoginStep();

	return wrapper;
}

beforeEach(async () => {
	await loadDeskData();
	setDeployState("not-deployed", "后台服务尚未部署");
	setupState.permissionStatus = buildPermissionStatus("missing", "missing");
	setupState.isDeploying = false;
	setupState.deployError = "";
	setupState.permissionError = "";
	setupState.isAwaitingPermissionGrant = false;
	setupState.isServiceUpdateOpen = false;
	setupState.isReauthOpen = false;
	vi.spyOn(deskSetupSource, "getPermissionStatus").mockResolvedValue(buildPermissionStatus("missing", "missing"));
	vi.spyOn(deskSetupSource, "getDeployStatus").mockImplementation(async () => setupState.deployStatus);
	localStorage.clear();
	deskData.account.email = "owner@example.com";
	deskData.account.tailnetName = "example.ts.net";
	prototypeState.connectCode = "123456";
	deskStatus.nodeState = "needs-login";
	deskStatus.isLoginPending = false;
	deskStatus.loginError = "";
	deskStatus.isServiceAvailable = true;
	deskStatus.serviceMessage = "";
	deskStatus.isRemoteControlAllowed = false;
	vi.mocked(startLogin).mockReset();
	vi.mocked(reopenLoginPage).mockReset();
	vi.mocked(setRemoteControlAllowed).mockReset();
	vi.mocked(startLogin).mockResolvedValue();
	vi.mocked(reopenLoginPage).mockResolvedValue();
	vi.mocked(setRemoteControlAllowed).mockResolvedValue();
});

afterEach(() => {
	closePermissionGuide();
	permissionGuideState.resetNonce = 0;
	vi.useRealTimers();
	vi.restoreAllMocks();
	document.body.innerHTML = "";
});

describe("引导步骤", () => {
	it("macOS 下步骤顺序为欢迎、部署、系统权限、登录、允许被控、完成", async () => {
		const wrapper = await mountOnboarding();

		expect(readStepTitles(wrapper)).toEqual([
			"欢迎",
			"部署",
			"系统权限",
			"登录",
			"允许被控",
			"完成",
		]);

		wrapper.unmount();
	});

	it("unsupported 时不显示部署步骤", async () => {
		setDeployState("unsupported");

		const wrapper = await mountOnboarding();

		expect(readStepTitles(wrapper)).toEqual([
			"欢迎",
			"系统权限",
			"登录",
			"允许被控",
			"完成",
		]);

		wrapper.unmount();
	});

	it("带 step=deploy 查询参数时直接定位到部署步骤", async () => {
		const wrapper = await mountOnboarding({
			step: "deploy",
		});

		expect(wrapper.text()).toContain("DeskLink Sunshine");
		expect(wrapper.text()).toContain("DeskLink 服务");

		wrapper.unmount();
	});
});

describe("部署步骤", () => {
	it("部署进行中继续按钮显示加载", async () => {
		let finishDeploy: () => void = () => undefined;
		vi.spyOn(deskSetupSource, "deploy").mockImplementation(() => {
			return new Promise((resolve) => {
				finishDeploy = () => {
					setDeployState("ready");
					resolve(setupState.deployStatus);
				};
			});
		});

		const wrapper = await mountOnboarding({
			step: "deploy",
		});

		await clickAction(wrapper, "deploy");

		expect(setupState.isDeploying).toBe(true);
		expect(wrapper.find('[data-action="deploy"]').classes().join(" ")).toContain("loading");
		expect(wrapper.find('[data-action="deploy-prev"]').attributes("disabled")).toBeDefined();
		expect(wrapper.get('[data-testid="deploy-progress"]').text()).toContain("正在部署后台服务");
		expect(wrapper.find('[data-testid="deploy-progress"] .ch-spinner').exists()).toBe(true);

		finishDeploy();
		await flushPromises();

		expect(setupState.isDeploying).toBe(false);
		expect(wrapper.find('[data-testid="deploy-progress"]').exists()).toBe(false);
		wrapper.unmount();
	});

	it("取消授权后显示重试提示并留在部署步骤", async () => {
		vi.spyOn(deskSetupSource, "deploy").mockRejectedValue(new Error("已取消管理员授权"));

		const wrapper = await mountOnboarding({
			step: "deploy",
		});

		await clickAction(wrapper, "deploy");

		expect(wrapper.find('[data-testid="deploy-error"]').text()).toContain("已取消管理员授权，点继续重试");
		expect(wrapper.find('[data-testid="deploy-progress"]').exists()).toBe(false);
		expect(wrapper.find('[data-action="deploy-prev"]').attributes("disabled")).toBeUndefined();
		expect(wrapper.text()).toContain("部署后台服务");

		wrapper.unmount();
	});

	it("其他部署失败显示失败原因", async () => {
		vi.spyOn(deskSetupSource, "deploy").mockRejectedValue(new Error("osascript 执行失败"));

		const wrapper = await mountOnboarding({
			step: "deploy",
		});

		await clickAction(wrapper, "deploy");

		expect(wrapper.find('[data-testid="deploy-error"]').text()).toContain("部署失败：osascript 执行失败");

		wrapper.unmount();
	});

	it("bundle-not-installed 显示后端文案并禁用继续", async () => {
		setDeployState("bundle-not-installed", "请先把 DeskLink 拖进'应用程序'再打开");

		const wrapper = await mountOnboarding({
			step: "deploy",
		});

		expect(wrapper.find('[data-testid="deploy-bundle-hint"]').text()).toContain("请先把 DeskLink 拖进'应用程序'再打开");
		expect(wrapper.find('[data-action="deploy"]').attributes("disabled")).toBeDefined();

		wrapper.unmount();
	});

	it("部署成功后自动进入系统权限步骤", async () => {
		vi.spyOn(deskSetupSource, "deploy").mockImplementation(async () => {
			setDeployState("ready");

			return setupState.deployStatus;
		});

		const wrapper = await mountOnboarding({
			step: "deploy",
		});

		await clickAction(wrapper, "deploy");

		expect(wrapper.text()).toContain("被远程控制时需要读取屏幕画面");

		wrapper.unmount();
	});

	it("已经是 ready 时继续不再触发部署", async () => {
		setDeployState("ready", "后台服务运行正常");

		const deploySpy = vi.spyOn(deskSetupSource, "deploy");
		const wrapper = await mountOnboarding({
			step: "deploy",
		});

		await clickAction(wrapper, "deploy");

		expect(deploySpy).not.toHaveBeenCalled();
		expect(wrapper.text()).toContain("被远程控制时需要读取屏幕画面");

		wrapper.unmount();
	});
});

describe("系统权限步骤", () => {
	it("每项权限显示未授权与要勾选的条目名称", async () => {
		const wrapper = await mountAtPermissionStep();

		expect(wrapper.find('[data-testid="status-screen"]').text()).toBe("未授权");
		expect(wrapper.find('[data-testid="status-input"]').text()).toBe("未授权");
		expect(wrapper.find('[data-testid="entry-hint-screen"]').text()).toContain("Sunshine");

		wrapper.unmount();
	});

	it("点去授权按权限类型打开系统设置", async () => {
		const openSpy = vi.spyOn(deskSetupSource, "openPermissionSettings").mockResolvedValue(undefined);
		const wrapper = await mountAtPermissionStep();

		await clickAction(wrapper, "grant-screen");
		await clickAction(wrapper, "grant-input");

		expect(openSpy).toHaveBeenNthCalledWith(1, {
			kind: "screen-recording",
		});
		expect(openSpy).toHaveBeenNthCalledWith(2, {
			kind: "input",
		});

		wrapper.unmount();
	});

	it("窗口重新获得焦点时重新检测权限", async () => {
		const wrapper = await mountAtPermissionStep();
		const permissionSpy = vi.mocked(deskSetupSource.getPermissionStatus);
		const callsBeforeFocus = permissionSpy.mock.calls.length;

		window.dispatchEvent(new Event("focus"));
		await flushPromises();

		expect(permissionSpy.mock.calls.length).toBe(callsBeforeFocus + 1);

		wrapper.unmount();
	});

	it("去系统设置授权后回到窗口时重启 Sunshine 复查权限", async () => {
		vi.spyOn(deskSetupSource, "openPermissionSettings").mockResolvedValue(undefined);
		const restartSpy = vi.spyOn(deskSetupSource, "updatePermissionCheck").mockResolvedValue(undefined);
		const wrapper = await mountAtPermissionStep();

		await clickAction(wrapper, "grant-screen");
		window.dispatchEvent(new Event("focus"));
		await flushPromises();

		expect(restartSpy).toHaveBeenCalledWith({
			action: "restart",
		});

		wrapper.unmount();
	});

	it("仍有未授权项时提供已在系统设置授权、重新检查的按钮", async () => {
		const restartSpy = vi.spyOn(deskSetupSource, "updatePermissionCheck").mockResolvedValue(undefined);
		const wrapper = await mountAtPermissionStep();

		expect(wrapper.find('[data-action="restart-for-permissions"]').text()).toBe("已在系统设置授权，重新检查");

		await clickAction(wrapper, "restart-for-permissions");

		expect(restartSpy).toHaveBeenCalledWith({
			action: "restart",
		});

		wrapper.unmount();
	});

	it("仍有可申请的未授权项时直接提示删除系统设置里失效的 Sunshine 条目后重新添加", async () => {
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("missing", "missing"));
		const wrapper = await mountAtPermissionStep();

		const hint = wrapper.find('[data-testid="stale-grant-hint"]');

		expect(hint.exists()).toBe(true);
		expect(hint.text()).toContain("Sunshine");
		expect(hint.text()).toContain("删除");

		wrapper.unmount();
	});

	it("全部授权后不显示失效条目提示", async () => {
		vi.spyOn(deskSetupSource, "updatePermissionCheck").mockResolvedValue(undefined);
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("missing", "missing"));
		const wrapper = await mountAtPermissionStep();

		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("granted", "granted"));
		await clickAction(wrapper, "restart-for-permissions");

		expect(wrapper.find('[data-testid="stale-grant-hint"]').exists()).toBe(false);

		wrapper.unmount();
	});

	it("权限无需授权时不显示失效条目提示", async () => {
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("not-required", "not-required"));
		const wrapper = await mountAtPermissionStep();

		expect(wrapper.find('[data-testid="stale-grant-hint"]').exists()).toBe(false);

		wrapper.unmount();
	});

	it("页面从后台切回前台时重新检测权限，仍在后台时不检测", async () => {
		const wrapper = await mountAtPermissionStep();
		const permissionSpy = vi.mocked(deskSetupSource.getPermissionStatus);
		const callsBeforeChange = permissionSpy.mock.calls.length;

		vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
		document.dispatchEvent(new Event("visibilitychange"));
		await flushPromises();

		expect(permissionSpy.mock.calls.length).toBe(callsBeforeChange);

		vi.spyOn(document, "visibilityState", "get").mockReturnValue("visible");
		document.dispatchEvent(new Event("visibilitychange"));
		await flushPromises();

		expect(permissionSpy.mock.calls.length).toBe(callsBeforeChange + 1);

		wrapper.unmount();
	});

	it("停留在权限页期间每个轮询周期刷新一次，离开页面后清除计时器", async () => {
		vi.useFakeTimers();

		const wrapper = await mountAtPermissionStep();
		const permissionSpy = vi.mocked(deskSetupSource.getPermissionStatus);
		const callsOnEnter = permissionSpy.mock.calls.length;

		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS * 2);

		expect(permissionSpy.mock.calls.length).toBe(callsOnEnter + 2);

		await clickAction(wrapper, "next");

		const callsOnLeave = permissionSpy.mock.calls.length;

		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS * 5);

		expect(permissionSpy.mock.calls.length).toBe(callsOnLeave);
		expect(wrapper.text()).toContain("登录 Tailscale");

		wrapper.unmount();
	});

	it("卸载引导页后清除轮询计时器与窗口监听", async () => {
		vi.useFakeTimers();

		const wrapper = await mountAtPermissionStep();
		const permissionSpy = vi.mocked(deskSetupSource.getPermissionStatus);

		wrapper.unmount();

		const callsAfterUnmount = permissionSpy.mock.calls.length;

		window.dispatchEvent(new Event("focus"));
		await vi.advanceTimersByTimeAsync(PERMISSION_POLL_MS * 3);

		expect(permissionSpy.mock.calls.length).toBe(callsAfterUnmount);
	});

	it("两项都通过时显示可以被远程控制了，按钮变为继续", async () => {
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("granted", "granted"));

		const wrapper = await mountAtPermissionStep();

		expect(wrapper.find('[data-testid="permission-ready"]').text()).toContain("可以被远程控制了");
		expect(wrapper.find('[data-action="next"]').text()).toBe("继续");

		wrapper.unmount();
	});

	it("缺少权限时不显示可以被远程控制了，可以暂不授权跳过", async () => {
		const wrapper = await mountAtPermissionStep();

		expect(wrapper.find('[data-testid="permission-ready"]').exists()).toBe(false);
		expect(wrapper.find('[data-action="next"]').text()).toBe("暂不授权");

		await clickAction(wrapper, "next");

		expect(wrapper.text()).toContain("登录 Tailscale");

		wrapper.unmount();
	});

	it("授权完成后点去授权按钮禁用", async () => {
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("granted", "missing"));

		const wrapper = await mountAtPermissionStep();

		expect(wrapper.find('[data-action="grant-screen"]').attributes("disabled")).toBeDefined();
		expect(wrapper.find('[data-action="grant-input"]').attributes("disabled")).toBeUndefined();

		wrapper.unmount();
	});

	it("unsupported 时显示无需授权说明而不显示授权项", async () => {
		setDeployState("unsupported");
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("not-required", "not-required"));

		const wrapper = await mountOnboarding();

		await clickAction(wrapper, "next");

		expect(wrapper.text()).toContain("Windows 无需额外授权");
		expect(wrapper.find('[data-action="grant-screen"]').exists()).toBe(false);

		wrapper.unmount();
	});
});

describe("Shell 启动检查", () => {
	/**
	 * 挂载 Shell 并等待启动检查完成
	 * @param initialPath 启动时所在路由
	 */
	async function mountShell(initialPath: string): Promise<{ wrapper: VueWrapper; router: ReturnType<typeof createTestRouter> }> {
		const router = createTestRouter();

		await router.push(initialPath);
		await router.isReady();

		const wrapper = mount(ShellView, {
			attachTo: document.body,
			global: {
				plugins: [
					ChUI,
					router,
				],
				components: {
					DeskBrandLogo,
					DeskPermissionList,
				},
			},
		});

		await flushPromises();

		return {
			wrapper,
			router,
		};
	}

	it("not-deployed 时跳转到引导并定位到部署步骤", async () => {
		setDeployState("not-deployed", "后台服务尚未部署");

		const { wrapper, router } = await mountShell("/devices");

		expect(router.currentRoute.value.name).toBe("onboarding");
		expect(router.currentRoute.value.query.step).toBe("deploy");

		wrapper.unmount();
	});

	it("bundle-not-installed 时跳转到引导部署步骤并显示拖进应用程序提示", async () => {
		setDeployState("bundle-not-installed", "请先把 DeskLink 拖进'应用程序'再打开");

		const { wrapper, router } = await mountShell("/devices");

		expect(router.currentRoute.value.name).toBe("onboarding");
		expect(router.currentRoute.value.query.step).toBe("deploy");
		expect(setupState.isServiceUpdateOpen).toBe(false);

		const bundleHint = wrapper.find('[data-testid="deploy-bundle-hint"]');

		expect(bundleHint.exists()).toBe(true);
		expect(bundleHint.text()).toContain("拖进");

		wrapper.unmount();
	});

	it("outdated 时显示后台服务需要更新弹窗，点更新触发部署并关闭", async () => {
		setDeployState("outdated", "后台服务需要更新");
		vi.spyOn(deskSetupSource, "deploy").mockImplementation(async () => {
			setDeployState("ready");

			return setupState.deployStatus;
		});

		const { wrapper } = await mountShell("/devices");

		expect(document.body.textContent).toContain("后台服务需要更新");

		const updateButton = document.body.querySelector('[data-action="service-update"]');

		updateButton?.dispatchEvent(new Event("click"));
		await flushPromises();

		expect(deskSetupSource.deploy).toHaveBeenCalledTimes(1);
		expect(setupState.isServiceUpdateOpen).toBe(false);

		wrapper.unmount();
	});

	it("覆盖安装后更新后台服务期间显示加载文案，稍后与关闭不可用，完成后加载状态结束", async () => {
		setDeployState("outdated", "后台服务需要更新");

		let finishDeploy: () => void = () => undefined;
		vi.spyOn(deskSetupSource, "deploy").mockImplementation(() => {
			return new Promise((resolve) => {
				finishDeploy = () => {
					setDeployState("ready");
					resolve(setupState.deployStatus);
				};
			});
		});

		const { wrapper } = await mountShell("/devices");

		document.body.querySelector('[data-action="service-update"]')?.dispatchEvent(new Event("click"));
		await flushPromises();

		const laterButton = document.body.querySelector('[data-action="service-update-later"]');

		expect(setupState.isDeploying).toBe(true);
		expect(document.body.querySelector('[data-testid="service-update-progress"]')?.textContent).toContain("正在更新后台服务");
		expect(document.body.querySelector('[data-testid="service-update-progress"] .ch-spinner')).not.toBeNull();
		expect(laterButton?.hasAttribute("disabled")).toBe(true);

		window.dispatchEvent(new KeyboardEvent("keydown", {
			key: "Escape",
		}));
		await flushPromises();

		expect(setupState.isServiceUpdateOpen).toBe(true);

		finishDeploy();
		await flushPromises();

		expect(setupState.isDeploying).toBe(false);
		expect(setupState.isServiceUpdateOpen).toBe(false);
		expect(document.body.querySelector('[data-testid="service-update-progress"]')).toBeNull();

		wrapper.unmount();
	});

	it("更新后台服务失败时结束加载状态并显示原因", async () => {
		setDeployState("outdated", "后台服务需要更新");
		vi.spyOn(deskSetupSource, "deploy").mockRejectedValue(new Error("已取消管理员授权"));

		const { wrapper } = await mountShell("/devices");

		document.body.querySelector('[data-action="service-update"]')?.dispatchEvent(new Event("click"));
		await flushPromises();

		expect(setupState.isDeploying).toBe(false);
		expect(setupState.isServiceUpdateOpen).toBe(true);
		expect(document.body.querySelector('[data-testid="service-update-progress"]')).toBeNull();
		expect(document.body.querySelector('[data-testid="service-update-error"]')?.textContent).toContain("已取消管理员授权");
		expect(document.body.querySelector('[data-action="service-update-later"]')?.hasAttribute("disabled")).toBe(false);

		wrapper.unmount();
	});

	it("stopped 时同样显示后台服务需要更新弹窗", async () => {
		setDeployState("stopped", "后台服务已部署但没有运行");

		const { wrapper } = await mountShell("/devices");

		expect(setupState.isServiceUpdateOpen).toBe(true);

		wrapper.unmount();
	});

	it("ready 且无需重新授权时不显示任何弹窗也不跳转", async () => {
		setDeployState("ready", "后台服务运行正常");

		const { wrapper, router } = await mountShell("/devices");

		expect(router.currentRoute.value.name).toBe("devices");
		expect(setupState.isServiceUpdateOpen).toBe(false);
		expect(setupState.isReauthOpen).toBe(false);

		wrapper.unmount();
	});

	it("isReauthRequired 为 true 时显示 Sunshine 分项重新授权提示", async () => {
		setDeployState("ready", "后台服务运行正常");
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("missing", "missing", true));

		const { wrapper } = await mountShell("/devices");

		expect(setupState.isReauthOpen).toBe(true);
		expect(document.body.textContent).toContain("更新后需要重新授权");
		expect(document.body.textContent).toContain("新的签名身份");
		expect(document.body.textContent).toContain("点\"-\"删除");
		expect(document.body.textContent).toContain("键鼠控制");
		expect(document.body.querySelector('[data-action="grant-input"]')).not.toBeNull();

		wrapper.unmount();
	});

	it("重新授权弹窗的去授权打开屏幕录制设置，稍后记录已知晓并关闭", async () => {
		setDeployState("ready", "后台服务运行正常");
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("missing", "missing", true));

		const openSpy = vi.spyOn(deskSetupSource, "openPermissionSettings").mockResolvedValue(undefined);
		const acknowledgeSpy = vi.spyOn(deskSetupSource, "acknowledgeReauth").mockResolvedValue(undefined);
		const { wrapper } = await mountShell("/devices");

		document.body.querySelector('[data-action="grant-screen"]')?.dispatchEvent(new Event("click"));
		await flushPromises();

		expect(openSpy).toHaveBeenCalledWith({
			kind: "screen-recording",
		});

		document.body.querySelector('[data-action="reauth-later"]')?.dispatchEvent(new Event("click"));
		await flushPromises();

		expect(acknowledgeSpy).toHaveBeenCalledTimes(1);
		expect(setupState.isReauthOpen).toBe(false);

		wrapper.unmount();
	});

	it("unsupported 时不显示部署与重新授权界面", async () => {
		setDeployState("unsupported");
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("not-required", "not-required", false));

		const { wrapper, router } = await mountShell("/devices");

		expect(router.currentRoute.value.name).toBe("devices");
		expect(setupState.isServiceUpdateOpen).toBe(false);
		expect(setupState.isReauthOpen).toBe(false);

		wrapper.unmount();
	});

	it("部署状态查询失败时保持当前页面且不弹窗", async () => {
		vi.mocked(deskSetupSource.getDeployStatus).mockRejectedValue(new Error("查询失败"));
		setDeployState("unsupported");

		const { wrapper, router } = await mountShell("/devices");

		expect(router.currentRoute.value.name).toBe("devices");
		expect(setupState.isServiceUpdateOpen).toBe(false);

		wrapper.unmount();
	});
});

describe("系统权限步骤的真实检测", () => {
	it("缺少权限时不出现无法自动检测文案，每项显示未授权", async () => {
		const wrapper = await mountAtPermissionStep();

		expect(wrapper.text()).not.toContain("无法自动检测");
		expect(wrapper.text()).not.toContain("已授权");
		expect(wrapper.text()).toContain("未授权");

		wrapper.unmount();
	});

	it("打开系统设置失败时不抛异常，原因显示在权限页", async () => {
		vi.spyOn(deskSetupSource, "openPermissionSettings").mockRejectedValue(new Error("无法打开"));

		const wrapper = await mountAtPermissionStep();

		await clickAction(wrapper, "grant-input");

		expect(setupState.permissionError).toBe("无法打开");
		expect(wrapper.find('[data-testid="permission-error"]').text()).toContain("无法打开");

		wrapper.unmount();
	});
});

describe("引导页登录步骤", () => {
	it("点击登录调用 startLogin 并显示等待浏览器与重新打开登录页", async () => {
		vi.mocked(startLogin).mockImplementation(async () => {
			deskStatus.isLoginPending = true;
		});

		const wrapper = await mountAtLoginStep();

		expect(wrapper.find('[data-action="login"]').text()).toBe("登录 Tailscale");

		await clickAction(wrapper, "login");

		expect(startLogin).toHaveBeenCalledTimes(1);
		expect(wrapper.text()).toContain("请在浏览器中完成登录");
		expect(wrapper.find('[data-action="reopen-login"]').text()).toBe("重新打开登录页");

		await clickAction(wrapper, "reopen-login");

		expect(reopenLoginPage).toHaveBeenCalledTimes(1);

		wrapper.unmount();
	});

	it("点击登录后不会由定时器模拟登录成功", async () => {
		vi.useFakeTimers();

		const wrapper = await mountAtLoginStep();

		await clickAction(wrapper, "login");
		await vi.advanceTimersByTimeAsync(10000);

		expect(startLogin).toHaveBeenCalledTimes(1);
		expect(deskStatus.nodeState).toBe("needs-login");
		expect(wrapper.text()).toContain("请在浏览器中完成登录");
		expect(wrapper.text()).not.toContain("已登录");

		wrapper.unmount();
	});

	it("登录请求发出后即使状态尚未推送也进入等待", async () => {
		const wrapper = await mountAtLoginStep();

		await clickAction(wrapper, "login");

		expect(wrapper.text()).toContain("请在浏览器中完成登录");

		wrapper.unmount();
	});

	it("nodeState 变为 running 时自动进入允许被控步骤", async () => {
		const wrapper = await mountAtLoginStep();

		await clickAction(wrapper, "login");
		await finishLoginStep();

		expect(wrapper.text()).toContain("允许本机被远程控制？");

		wrapper.unmount();
	});

	it("已登录再回到登录步骤时显示账号并由用户点继续", async () => {
		const wrapper = await mountAtLoginStep();

		await finishLoginStep();

		const backButton = wrapper.findAll("button").find((button) => button.text() === "上一步");

		await backButton?.trigger("click");
		await flushPromises();

		expect(wrapper.text()).toContain("已登录 owner@example.com");
		expect(wrapper.text()).toContain("example.ts.net");

		wrapper.unmount();
	});

	it("登录出错时显示 loginError 并允许重试", async () => {
		const wrapper = await mountAtLoginStep();

		deskStatus.loginError = "连接 Tailscale 控制面失败";
		await flushPromises();

		expect(wrapper.find('[data-testid="login-error"]').text()).toBe("连接 Tailscale 控制面失败");

		await clickAction(wrapper, "retry-login");

		expect(startLogin).toHaveBeenCalledTimes(1);

		wrapper.unmount();
	});

	it("startLogin 抛出异常时显示异常消息并允许重试", async () => {
		vi.mocked(startLogin).mockRejectedValueOnce(new Error("服务未响应"));

		const wrapper = await mountAtLoginStep();

		await clickAction(wrapper, "login");

		expect(wrapper.find('[data-testid="login-error"]').text()).toBe("服务未响应");

		await clickAction(wrapper, "retry-login");

		expect(startLogin).toHaveBeenCalledTimes(2);
		expect(wrapper.find('[data-testid="login-error"]').exists()).toBe(false);
		expect(wrapper.text()).toContain("请在浏览器中完成登录");

		wrapper.unmount();
	});

	it("节点需要设备批准时显示等待管理员批准", async () => {
		const wrapper = await mountAtLoginStep();

		deskStatus.nodeState = "needs-machine-auth";
		await flushPromises();

		expect(wrapper.text()).toContain("等待 tailnet 管理员批准本设备");

		wrapper.unmount();
	});

	it("后台服务不可用时登录按钮置灰并显示服务提示", async () => {
		deskStatus.isServiceAvailable = false;
		deskStatus.serviceMessage = "无法连接 desk-link 服务";

		const wrapper = await mountAtLoginStep();

		expect(wrapper.find('[data-action="login"]').attributes("disabled")).toBeDefined();
		expect(wrapper.find('[data-testid="service-message"]').text()).toBe("无法连接 desk-link 服务");

		wrapper.unmount();
	});

	it("不登录用设备 ID 连接时跳转 /connect-code 并写入完成标记", async () => {
		const wrapper = await mountAtLoginStep();

		expect(wrapper.find('[data-action="skip-login"]').text()).toBe("不登录，用设备 ID 连接");

		await clickAction(wrapper, "skip-login");

		expect(lastRouter?.currentRoute.value.path).toBe("/connect-code");
		expect(localStorage.getItem(COMPLETED_KEY)).not.toBeNull();

		wrapper.unmount();
	});
});

describe("引导页被控设置与完成", () => {
	it("开关调用后台允许被控", async () => {
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("granted", "granted"));

		const backendSpy = vi.spyOn(deskDataSource, "setRemoteControlAllowed").mockResolvedValue();
		const wrapper = await mountAtLoginStep();

		await finishLoginStep();
		wrapper.findComponent(ChSwitch).vm.$emit("update:modelValue", true);
		await flushPromises();

		expect(backendSpy).toHaveBeenCalledWith({
			isAllowed: true,
		});

		wrapper.unmount();
	});

	it("开关设置失败时 toast 提示且状态保持原值", async () => {
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("granted", "granted"));
		vi.spyOn(deskDataSource, "setRemoteControlAllowed").mockRejectedValueOnce(new Error("服务未响应"));

		const errorSpy = vi.spyOn(toast, "error").mockReturnValue(() => {});
		const wrapper = await mountAtLoginStep();

		await finishLoginStep();
		wrapper.findComponent(ChSwitch).vm.$emit("update:modelValue", true);
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("设置失败：服务未响应");
		expect(deskStatus.isRemoteControlAllowed).toBe(false);

		wrapper.unmount();
	});

	it("完成页汇总不出现已授权并进入设备列表", async () => {
		const wrapper = await mountAtLoginStep();

		await finishLoginStep();
		await clickAction(wrapper, "next");

		expect(wrapper.text()).toContain("设置完成");
		expect(wrapper.text()).toContain("owner@example.com");
		expect(wrapper.text()).not.toContain("已授权");
		expect(prototypeState.connectCode).toBe("123456");

		localStorage.clear();
		await clickAction(wrapper, "finish");

		expect(lastRouter?.currentRoute.value.path).toBe("/devices");
		expect(localStorage.getItem(COMPLETED_KEY)).not.toBeNull();

		wrapper.unmount();
	});

	it("权限全部通过时完成页汇总系统权限为已全部授权", async () => {
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("granted", "granted"));

		const wrapper = await mountAtLoginStep();

		await finishLoginStep();
		await clickAction(wrapper, "next");

		expect(wrapper.text()).toContain("已全部授权");

		wrapper.unmount();
	});
});

describe("引导页允许被控开关经权限引导", () => {
	it("缺少权限时打开开关不调用后台，弹出权限引导且开关保持关闭", async () => {
		const backendSpy = vi.spyOn(deskDataSource, "setRemoteControlAllowed").mockResolvedValue();
		const wrapper = await mountOnboardingInShell();

		await wrapper.find(ALLOW_SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(setRemoteControlAllowed).not.toHaveBeenCalled();
		expect(backendSpy).not.toHaveBeenCalled();
		expect(permissionGuideState.isOpen).toBe(true);
		expect(permissionGuideState.pendingAllow).toBe(true);
		expect(document.body.querySelector(GUIDE_SELECTOR)).not.toBeNull();
		expect(wrapper.find(ALLOW_SWITCH_SELECTOR).attributes("aria-checked")).toBe("false");
		expect(deskStatus.isRemoteControlAllowed).toBe(false);

		wrapper.unmount();
	});

	it("只缺辅助功能权限时同样弹出权限引导", async () => {
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("granted", "missing"));

		const backendSpy = vi.spyOn(deskDataSource, "setRemoteControlAllowed").mockResolvedValue();
		const wrapper = await mountOnboardingInShell();

		await wrapper.find(ALLOW_SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(backendSpy).not.toHaveBeenCalled();
		expect(permissionGuideState.isOpen).toBe(true);
		expect(document.body.querySelector(GUIDE_SELECTOR)).not.toBeNull();

		wrapper.unmount();
	});

	it("引导页缺少权限打开开关后权限引导对话框在页面中只有 1 个", async () => {
		const wrapper = await mountOnboardingInShell();

		await wrapper.find(ALLOW_SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(permissionGuideState.isOpen).toBe(true);
		expect(document.body.querySelectorAll(GUIDE_SELECTOR).length).toBe(1);

		wrapper.unmount();
	});

	it("权限齐全时打开开关调用后台允许被控且不打开引导", async () => {
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("granted", "granted"));

		const backendSpy = vi.spyOn(deskDataSource, "setRemoteControlAllowed").mockResolvedValue();
		const wrapper = await mountAtLoginStep();

		await finishLoginStep();
		await wrapper.find(ALLOW_SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(backendSpy).toHaveBeenCalledTimes(1);
		expect(backendSpy).toHaveBeenCalledWith({
			isAllowed: true,
		});
		expect(permissionGuideState.isOpen).toBe(false);
		expect(document.body.querySelector(GUIDE_SELECTOR)).toBeNull();
		expect(wrapper.find(ALLOW_SWITCH_SELECTOR).attributes("aria-checked")).toBe("true");

		wrapper.unmount();
	});

	it("无需授权的平台打开开关直接允许被控且不打开引导", async () => {
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("not-required", "not-required"));

		const backendSpy = vi.spyOn(deskDataSource, "setRemoteControlAllowed").mockResolvedValue();
		const wrapper = await mountAtLoginStep();

		await finishLoginStep();
		await wrapper.find(ALLOW_SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(backendSpy).toHaveBeenCalledWith({
			isAllowed: true,
		});
		expect(permissionGuideState.isOpen).toBe(false);

		wrapper.unmount();
	});

	it("关闭开关直接调用后台关闭被控且不打开引导", async () => {
		const backendSpy = vi.spyOn(deskDataSource, "setRemoteControlAllowed").mockResolvedValue();

		deskStatus.isRemoteControlAllowed = true;

		const wrapper = await mountAtLoginStep();

		await finishLoginStep();
		await wrapper.find(ALLOW_SWITCH_SELECTOR).trigger("click");
		await flushPromises();

		expect(backendSpy).toHaveBeenCalledTimes(1);
		expect(backendSpy).toHaveBeenCalledWith({
			isAllowed: false,
		});
		expect(permissionGuideState.isOpen).toBe(false);
		expect(document.body.querySelector(GUIDE_SELECTOR)).toBeNull();

		wrapper.unmount();
	});
});

describe("LocalMachineCard", () => {
	const FINGERPRINT = "3FA9C27D18E45B60A1D2F7094C8E5B3A6D7F10E2948BC5A7D3160F2E8B49C0D1";

	/**
	 * 挂载本机卡片
	 */
	function mountCard(): VueWrapper {
		return mount(LocalMachineCard, {
			global: {
				plugins: [
					ChUI,
				],
			},
		});
	}

	it("缺少权限时显示缺少权限，不能被控制", () => {
		setupState.permissionStatus = buildPermissionStatus("granted", "missing");

		const wrapper = mountCard();

		expect(wrapper.find('[data-testid="host-permission-missing"]').text()).toBe("缺少权限，不能被控制");
		expect(deskData.localMachine.name).not.toBe("");

		wrapper.unmount();
	});

	it("两项权限通过时不显示提示", () => {
		setupState.permissionStatus = buildPermissionStatus("granted", "granted");

		const wrapper = mountCard();

		expect(wrapper.find('[data-testid="host-permission-missing"]').exists()).toBe(false);

		wrapper.unmount();
	});

	it("有证书指纹时也不显示连接详情与证书指纹", () => {
		deskData.localMachine.certificateFingerprint = FINGERPRINT;

		const wrapper = mountCard();

		expect(wrapper.find('[data-testid="local-details"]').exists()).toBe(false);
		expect(wrapper.find('[data-testid="local-fingerprint"]').exists()).toBe(false);
		expect(wrapper.text()).not.toContain("连接详情");
		expect(wrapper.text()).not.toContain("3FA9 C27D");

		wrapper.unmount();
	});

	it("本机卡片照常显示局域网 IP、Tailscale IP 与连接码", () => {
		deskData.localMachine.certificateFingerprint = FINGERPRINT;
		deskData.localMachine.tailnetIp = "100.64.0.1";
		prototypeState.isSignedIn = true;

		const wrapper = mountCard();

		expect(wrapper.text()).toContain(deskData.localMachine.lanIp);
		expect(wrapper.text()).toContain(deskData.localMachine.tailnetIp);
		expect(wrapper.find('[data-testid="connect-code"]').exists()).toBe(true);
		expect(wrapper.text()).toContain("局域网");
		expect(wrapper.text()).toContain("Tailscale");

		wrapper.unmount();
	});
});
