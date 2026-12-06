/**
 * 首次启动引导、启动检查弹窗与本机卡片权限提示的单元测试
 * 创建日期：2026-12-04
 * 修改日期：2026-12-06
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI } from "@/components";
import DeskBrandLogo from "@/components/DeskBrandLogo/index.vue";
import { PERMISSION_POLL_MS } from "@/constants";
import { deskSetupSource } from "@/services";
import { deskData, loadDeskData, setupState } from "@/store";
import LocalMachineCard from "@/views/Devices/components/LocalMachineCard/index.vue";
import OnboardingView from "@/views/Onboarding/index.vue";
import ShellView from "@/views/Shell/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { DeployState, PermissionState, PermissionStatusRespVO } from "@/types";

const STUB_COMPONENT = {
	template: "<div></div>",
};

/**
 * 组装测试用的权限状态
 * @param screenRecording 屏幕录制状态
 * @param accessibility 辅助功能状态
 * @param isReauthRequired 是否需要重新授权
 */
function buildPermissionStatus(screenRecording: PermissionState, accessibility: PermissionState, isReauthRequired = false): PermissionStatusRespVO {
	return {
		screenRecording,
		accessibility,
		isReauthRequired,
		settingsEntryName: "DeskLink",
	};
}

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

beforeEach(async () => {
	await loadDeskData();
	setDeployState("not-deployed", "后台服务尚未部署");
	setupState.permissionStatus = buildPermissionStatus("missing", "missing");
	setupState.isDeploying = false;
	setupState.deployError = "";
	setupState.permissionError = "";
	setupState.isServiceUpdateOpen = false;
	setupState.isReauthOpen = false;
	vi.spyOn(deskSetupSource, "getPermissionStatus").mockResolvedValue(buildPermissionStatus("missing", "missing"));
	vi.spyOn(deskSetupSource, "getDeployStatus").mockImplementation(async () => setupState.deployStatus);
});

afterEach(() => {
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

		finishDeploy();
		await flushPromises();
		wrapper.unmount();
	});

	it("取消授权后显示重试提示并留在部署步骤", async () => {
		vi.spyOn(deskSetupSource, "deploy").mockRejectedValue(new Error("已取消管理员授权"));

		const wrapper = await mountOnboarding({
			step: "deploy",
		});

		await clickAction(wrapper, "deploy");

		expect(wrapper.find('[data-testid="deploy-error"]').text()).toContain("已取消管理员授权，点继续重试");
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
	/**
	 * 挂载引导页并进入系统权限步骤
	 */
	async function mountAtPermissionStep(): Promise<VueWrapper> {
		setDeployState("ready", "后台服务运行正常");

		const wrapper = await mountOnboarding({
			step: "deploy",
		});

		await clickAction(wrapper, "deploy");

		return wrapper;
	}

	it("每项权限显示未授权与要勾选的条目名称", async () => {
		const wrapper = await mountAtPermissionStep();

		expect(wrapper.find('[data-testid="status-screen"]').text()).toBe("未授权");
		expect(wrapper.find('[data-testid="status-accessibility"]').text()).toBe("未授权");
		expect(wrapper.find('[data-testid="entry-hint-screen"]').text()).toContain("DeskLink");

		wrapper.unmount();
	});

	it("点去授权按权限类型打开系统设置", async () => {
		const openSpy = vi.spyOn(deskSetupSource, "openPermissionSettings").mockResolvedValue(undefined);
		const wrapper = await mountAtPermissionStep();

		await clickAction(wrapper, "grant-screen");
		await clickAction(wrapper, "grant-accessibility");

		expect(openSpy).toHaveBeenNthCalledWith(1, {
			kind: "screen-recording",
		});
		expect(openSpy).toHaveBeenNthCalledWith(2, {
			kind: "accessibility",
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
		expect(wrapper.find('[data-action="grant-accessibility"]').attributes("disabled")).toBeUndefined();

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

	it("isReauthRequired 为 true 时显示重新授权弹窗并写明移除旧条目", async () => {
		setDeployState("ready", "后台服务运行正常");
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("missing", "missing", true));

		const { wrapper } = await mountShell("/devices");

		expect(setupState.isReauthOpen).toBe(true);
		expect(document.body.textContent).toContain("更新后需要重新授权");
		expect(document.body.textContent).toContain("移除");
		expect(document.body.textContent).toContain("旧条目不移除时勾选无效");

		wrapper.unmount();
	});

	it("重新授权弹窗的去授权打开屏幕录制设置，稍后记录已知晓并关闭", async () => {
		setDeployState("ready", "后台服务运行正常");
		vi.mocked(deskSetupSource.getPermissionStatus).mockResolvedValue(buildPermissionStatus("missing", "missing", true));

		const openSpy = vi.spyOn(deskSetupSource, "openPermissionSettings").mockResolvedValue(undefined);
		const acknowledgeSpy = vi.spyOn(deskSetupSource, "acknowledgeReauth").mockResolvedValue(undefined);
		const { wrapper } = await mountShell("/devices");

		document.body.querySelector('[data-action="reauth-go"]')?.dispatchEvent(new Event("click"));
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

describe("LocalMachineCard", () => {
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
});
