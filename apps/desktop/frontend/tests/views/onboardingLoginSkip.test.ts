/**
 * 引导页登录等待后跳过再重新进入的连续流程测试，使用真实 store 与路由
 * 创建日期：2026-12-09
 * 修改日期：2026-12-09
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI } from "@/components";
import DeskBrandLogo from "@/components/DeskBrandLogo/index.vue";
import DeskPermissionList from "@/components/DeskPermissionList/index.vue";
import { deskDataSource, deskSetupSource } from "@/services";
import {
	closePermissionGuide,
	deskData,
	deskStatus,
	loadDeskData,
	permissionGuideState,
	prototypeState,
	setupState,
} from "@/store";
import OnboardingView from "@/views/Onboarding/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { Router } from "vue-router";
import type { LocalStatusRespVO, NodeState, NodeStateRespVO, PermissionStatusRespVO } from "@/types";

const STUB_COMPONENT = {
	template: "<div></div>",
};

const WAITING_TEXT = "请在浏览器中完成登录";

const LOGIN_AUTH_URL = "https://login.example.com/a/stub-login-link";

const PERMISSION_MISSING_STATUS: PermissionStatusRespVO = {
	screenRecording: "missing",
	accessibility: "missing",
	isReauthRequired: false,
	settingsEntryName: "DeskLink",
};

let lastRouter: Router | null = null;

let nodeStateHandler: ((payload: NodeStateRespVO) => void) | null = null;

let localNodeState: NodeState = "needs-login";

/**
 * 组装测试用的本机状态，状态取自 localNodeState
 */
function buildLocalStatus(): LocalStatusRespVO {
	return {
		state: localNodeState,
		authUrl: localNodeState === "running" ? "" : LOGIN_AUTH_URL,
		hostname: "stub-host",
		dnsName: "stub-host.example.ts.net",
		tailscaleIps: [
			"100.64.0.1",
		],
		accountLoginName: localNodeState === "running" ? "owner@example.com" : "",
		tailnetName: "example.ts.net",
		deviceId: "stub-device",
		os: "macos",
		isRemoteControlAllowed: false,
		hasActiveSession: false,
		activeClientName: "",
	};
}

/**
 * 创建带引导页、连接码页与设备页桩的内存路由
 */
function createTestRouter(): Router {
	return createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/onboarding",
				name: "onboarding",
				component: OnboardingView,
			},

			{
				path: "/connect-code",
				name: "connect-code",
				component: STUB_COMPONENT,
			},

			{
				path: "/devices",
				name: "devices",
				component: STUB_COMPONENT,
			},
		],
	});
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
 * 路由跳转到指定页面并等待完成
 * @param path 目标路径
 */
async function visitPage(path: string): Promise<void> {
	await lastRouter?.push(path);
	await flushPromises();
}

/**
 * 经部署与系统权限步骤挂载引导页并停在登录步骤
 */
async function mountAtLoginStep(): Promise<VueWrapper> {
	await visitPage("/onboarding?step=deploy");

	const wrapper = mount(OnboardingView, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
				lastRouter as Router,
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

	return wrapper;
}

/**
 * 点击登录后立即点击不登录，卸载引导页并回到设备页
 * @param wrapper 位于登录步骤的引导页
 */
async function loginThenSkipToDevices(wrapper: VueWrapper): Promise<void> {
	await clickAction(wrapper, "login");
	await clickAction(wrapper, "skip-login");
	wrapper.unmount();
	await visitPage("/devices");
}

beforeEach(async () => {
	lastRouter = createTestRouter();
	nodeStateHandler = null;
	localNodeState = "needs-login";
	vi.spyOn(deskDataSource, "onNodeState").mockImplementation((handler) => {
		nodeStateHandler = handler;

		return () => {
			nodeStateHandler = null;
		};
	});
	vi.spyOn(deskDataSource, "getLocalStatus").mockImplementation(async () => buildLocalStatus());
	vi.spyOn(deskDataSource, "listPeerLinks").mockResolvedValue([]);
	vi.spyOn(deskDataSource, "startLogin").mockResolvedValue();
	vi.spyOn(deskDataSource, "openLoginPage").mockResolvedValue();
	vi.spyOn(deskDataSource, "logout").mockResolvedValue();
	vi.spyOn(deskSetupSource, "getPermissionStatus").mockResolvedValue(PERMISSION_MISSING_STATUS);
	vi.spyOn(deskSetupSource, "getDeployStatus").mockImplementation(async () => setupState.deployStatus);
	await loadDeskData();
	setupState.deployStatus = {
		state: "ready",
		appVersion: "1.0.0",
		serviceVersion: "1.0.0",
		message: "后台服务运行正常",
	};
	setupState.permissionStatus = PERMISSION_MISSING_STATUS;
	setupState.isDeploying = false;
	setupState.deployError = "";
	setupState.permissionError = "";
	setupState.isServiceUpdateOpen = false;
	setupState.isReauthOpen = false;
	localStorage.clear();
	deskData.account.email = "";
	prototypeState.isSignedIn = false;
	deskStatus.nodeState = "needs-login";
	deskStatus.authUrl = LOGIN_AUTH_URL;
	deskStatus.isLoginPending = false;
	deskStatus.loginError = "";
	deskStatus.isServiceAvailable = true;
	deskStatus.serviceMessage = "";
});

afterEach(() => {
	closePermissionGuide();
	permissionGuideState.resetNonce = 0;
	vi.restoreAllMocks();
	document.body.innerHTML = "";
});

describe("登录等待后暂不登录再重新进入", () => {
	it("登录等待中暂不登录回首页后再进入引导，登录按钮可点击而不是继续等待", async () => {
		const firstWrapper = await mountAtLoginStep();

		await clickAction(firstWrapper, "login");

		expect(deskStatus.isLoginPending).toBe(true);
		expect(firstWrapper.text()).toContain(WAITING_TEXT);

		await clickAction(firstWrapper, "skip-login");

		expect(lastRouter?.currentRoute.value.path).toBe("/connect-code");
		expect(deskStatus.isLoginPending).toBe(false);

		firstWrapper.unmount();
		await visitPage("/devices");

		const secondWrapper = await mountAtLoginStep();

		expect(secondWrapper.find('[data-action="login"]').exists()).toBe(true);
		expect(secondWrapper.text()).not.toContain(WAITING_TEXT);

		await clickAction(secondWrapper, "login");

		expect(deskDataSource.startLogin).toHaveBeenCalledTimes(2);
		expect(secondWrapper.text()).toContain(WAITING_TEXT);
		expect(secondWrapper.find('[data-action="reopen-login"]').exists()).toBe(true);

		secondWrapper.unmount();
	});

	it("暂不登录不退出账号，不清除登录链接与节点状态", async () => {
		const wrapper = await mountAtLoginStep();

		await loginThenSkipToDevices(wrapper);

		expect(deskDataSource.logout).not.toHaveBeenCalled();
		expect(deskStatus.nodeState).toBe("needs-login");
		expect(deskStatus.authUrl).toBe(LOGIN_AUTH_URL);
	});

	it("重新进入后可重新打开仍有效的登录链接", async () => {
		const firstWrapper = await mountAtLoginStep();

		await loginThenSkipToDevices(firstWrapper);

		const secondWrapper = await mountAtLoginStep();

		await clickAction(secondWrapper, "login");
		await clickAction(secondWrapper, "reopen-login");

		expect(deskDataSource.openLoginPage).toHaveBeenCalledTimes(1);

		secondWrapper.unmount();
	});

	it("连续多轮登录、暂不登录、重新进入，每轮都回到可登录状态", async () => {
		for (let round = 1; round <= 3; round += 1) {
			const wrapper = await mountAtLoginStep();

			expect(wrapper.find('[data-action="login"]').exists()).toBe(true);

			await loginThenSkipToDevices(wrapper);

			expect(deskStatus.isLoginPending).toBe(false);
			expect(deskDataSource.startLogin).toHaveBeenCalledTimes(round);
		}
	});

	it("同一页面内重复点击暂不登录不会出错，等待状态保持已清除", async () => {
		const wrapper = await mountAtLoginStep();

		await clickAction(wrapper, "login");
		await clickAction(wrapper, "skip-login");
		await clickAction(wrapper, "skip-login");

		expect(deskStatus.isLoginPending).toBe(false);
		expect(deskStatus.loginError).toBe("");

		wrapper.unmount();
	});
});

describe("登录接口失败与暂不登录", () => {
	it("登录失败显示错误后暂不登录，再进入时不再显示旧错误并可重新发起", async () => {
		vi.spyOn(deskDataSource, "startLogin").mockRejectedValueOnce(new Error("服务未响应"));

		const firstWrapper = await mountAtLoginStep();

		await clickAction(firstWrapper, "login");

		expect(firstWrapper.find('[data-testid="login-error"]').text()).toBe("服务未响应");

		await clickAction(firstWrapper, "skip-login");

		expect(deskStatus.loginError).toBe("");

		firstWrapper.unmount();
		await visitPage("/devices");

		const secondWrapper = await mountAtLoginStep();

		expect(secondWrapper.find('[data-testid="login-error"]').exists()).toBe(false);
		expect(secondWrapper.find('[data-action="login"]').exists()).toBe(true);

		await clickAction(secondWrapper, "login");

		expect(secondWrapper.text()).toContain(WAITING_TEXT);

		secondWrapper.unmount();
	});

	it("登录请求尚未返回时暂不登录，请求随后失败不会在重新进入时留下错误", async () => {
		let rejectLogin: (reason: Error) => void = () => undefined;

		vi.spyOn(deskDataSource, "startLogin").mockImplementationOnce(() => new Promise<void>((_resolve, reject) => {
			rejectLogin = reject;
		}));

		const firstWrapper = await mountAtLoginStep();

		await clickAction(firstWrapper, "login");
		await clickAction(firstWrapper, "skip-login");
		firstWrapper.unmount();
		await visitPage("/devices");
		rejectLogin(new Error("连接超时"));
		await flushPromises();

		expect(deskStatus.isLoginPending).toBe(false);
		expect(deskStatus.loginError).toBe("");

		const secondWrapper = await mountAtLoginStep();

		expect(secondWrapper.find('[data-testid="login-error"]').exists()).toBe(false);
		expect(secondWrapper.find('[data-action="login"]').exists()).toBe(true);

		secondWrapper.unmount();
	});
});

describe("暂不登录后旧浏览器延迟登录成功", () => {
	it("暂不登录后收到 running 事件，状态同步为已登录并保持不再等待", async () => {
		const wrapper = await mountAtLoginStep();

		await loginThenSkipToDevices(wrapper);

		localNodeState = "running";
		nodeStateHandler?.({
			state: "running",
			authUrl: "",
			isLoginFinished: true,
			errorMessage: "",
		});
		await flushPromises();

		expect(deskStatus.nodeState).toBe("running");
		expect(deskStatus.isLoginPending).toBe(false);
		expect(deskStatus.loginError).toBe("");
		expect(prototypeState.isSignedIn).toBe(true);
		expect(deskData.account.email).toBe("owner@example.com");
		expect(deskDataSource.logout).not.toHaveBeenCalled();
	});

	it("延迟登录成功后重新进入引导，登录步骤显示已登录账号", async () => {
		const firstWrapper = await mountAtLoginStep();

		await loginThenSkipToDevices(firstWrapper);

		localNodeState = "running";
		nodeStateHandler?.({
			state: "running",
			authUrl: "",
			isLoginFinished: true,
			errorMessage: "",
		});
		await flushPromises();

		const secondWrapper = await mountAtLoginStep();

		expect(secondWrapper.text()).not.toContain(WAITING_TEXT);
		expect(secondWrapper.text()).toContain("已登录 owner@example.com");
		expect(secondWrapper.find('[data-action="login"]').exists()).toBe(false);
		expect(secondWrapper.find('[data-action="next"]').exists()).toBe(true);
		expect(deskStatus.nodeState).toBe("running");
		expect(deskData.account.email).toBe("owner@example.com");

		secondWrapper.unmount();
	});
});

describe("暂不登录后后台推送新的登录错误", () => {
	it("暂不登录后收到带错误信息的节点状态事件，错误按后台新事件保留且不再等待", async () => {
		const firstWrapper = await mountAtLoginStep();

		await loginThenSkipToDevices(firstWrapper);

		nodeStateHandler?.({
			state: "needs-login",
			authUrl: LOGIN_AUTH_URL,
			isLoginFinished: false,
			errorMessage: "后台登录失败",
		});
		await flushPromises();

		expect(deskStatus.isLoginPending).toBe(false);
		expect(deskStatus.loginError).toBe("后台登录失败");

		const secondWrapper = await mountAtLoginStep();

		expect(secondWrapper.find('[data-testid="login-error"]').text()).toBe("后台登录失败");
		expect(secondWrapper.text()).not.toContain(WAITING_TEXT);

		secondWrapper.unmount();
	});
});

describe("暂不登录后收到上一轮重新打开登录页的结果", () => {
	it("上一轮打开登录页失败时保持本轮等待", async () => {
		let rejectReopen: (reason: Error) => void = () => undefined;

		vi.mocked(deskDataSource.openLoginPage).mockImplementationOnce(() => new Promise<void>((_resolve, reject) => {
			rejectReopen = reject;
		}));

		const firstWrapper = await mountAtLoginStep();

		await clickAction(firstWrapper, "login");
		await clickAction(firstWrapper, "reopen-login");
		expect(deskDataSource.openLoginPage).toHaveBeenCalledTimes(1);
		await clickAction(firstWrapper, "skip-login");
		firstWrapper.unmount();
		await visitPage("/devices");

		const secondWrapper = await mountAtLoginStep();

		try {
			await clickAction(secondWrapper, "login");
			expect(secondWrapper.text()).toContain(WAITING_TEXT);

			rejectReopen(new Error("旧链接打开失败"));
			await flushPromises();

			expect(secondWrapper.find('[data-testid="login-error"]').exists()).toBe(false);
			expect(secondWrapper.text()).toContain(WAITING_TEXT);
			expect(deskStatus.loginError).toBe("");
		} finally {
			secondWrapper.unmount();
		}
	});

	it("上一轮打开登录页成功时保留本轮失败原因", async () => {
		let resolveReopen: () => void = () => undefined;

		vi.mocked(deskDataSource.openLoginPage).mockImplementationOnce(() => new Promise<void>((resolve) => {
			resolveReopen = resolve;
		}));

		const firstWrapper = await mountAtLoginStep();

		await clickAction(firstWrapper, "login");
		await clickAction(firstWrapper, "reopen-login");
		expect(deskDataSource.openLoginPage).toHaveBeenCalledTimes(1);
		await clickAction(firstWrapper, "skip-login");
		firstWrapper.unmount();
		await visitPage("/devices");

		const secondWrapper = await mountAtLoginStep();

		try {
			vi.mocked(deskDataSource.startLogin).mockRejectedValueOnce(new Error("本轮登录失败"));
			await clickAction(secondWrapper, "login");
			expect(secondWrapper.get('[data-testid="login-error"]').text()).toBe("本轮登录失败");

			resolveReopen();
			await flushPromises();

			expect(deskStatus.loginError).toBe("本轮登录失败");
			expect(secondWrapper.get('[data-testid="login-error"]').text()).toBe("本轮登录失败");
			expect(secondWrapper.text()).not.toContain(WAITING_TEXT);
		} finally {
			secondWrapper.unmount();
		}
	});
});
