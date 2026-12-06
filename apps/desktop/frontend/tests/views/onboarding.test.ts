/**
 * 首次启动引导页的单元测试：登录步骤、系统权限步骤、被控开关与完成标记
 * 创建日期：2026-12-06
 * 修改日期：2026-12-06
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { ChUI, toast } from "@/components";
import ChSwitch from "@/components/ChSwitch/index.vue";
import DeskBrandLogo from "@/components/DeskBrandLogo/index.vue";
import {
	deskData,
	deskStatus,
	openPermissionSettings,
	prototypeState,
	reopenLoginPage,
	setRemoteControlAllowed,
	startLogin,
} from "@/store";
import OnboardingView from "@/views/Onboarding/index.vue";

import type { VueWrapper } from "@vue/test-utils";
import type { Router } from "vue-router";

vi.mock("@/store", async () => {
	const { reactive } = await import("vue");

	return {
		deskData: reactive({
			account: {
				email: "owner@example.com",
				tailnetName: "example.ts.net",
			},
			localMachine: {
				os: "macos",
			},
		}),
		deskStatus: reactive({
			nodeState: "needs-login",
			isLoginPending: false,
			loginError: "",
			isServiceAvailable: true,
			serviceMessage: "",
			isRemoteControlAllowed: false,
		}),
		prototypeState: reactive({
			connectCode: "123456",
		}),
		startLogin: vi.fn(),
		reopenLoginPage: vi.fn(),
		openPermissionSettings: vi.fn(),
		setRemoteControlAllowed: vi.fn(),
	};
});

const COMPLETED_KEY = "desklink.onboarding.completed";

let wrapper: VueWrapper | null = null;

let router: Router | null = null;

/**
 * 挂载引导页并用空组件代替跳转目标页面
 */
async function mountOnboarding(): Promise<VueWrapper> {
	const emptyPage = {
		template: "<div></div>",
	};

	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/onboarding",
				component: OnboardingView,
			},

			{
				path: "/connect-code",
				component: emptyPage,
			},

			{
				path: "/devices",
				component: emptyPage,
			},
		],
	});
	await router.push("/onboarding");
	await router.isReady();

	wrapper = mount(OnboardingView, {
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

/**
 * 点击指定 data-action 的按钮并等待更新
 * @param page 页面包装器
 * @param action data-action 取值
 */
async function clickAction(page: VueWrapper, action: string): Promise<void> {
	await page.find(`[data-action="${action}"]`).trigger("click");
	await flushPromises();
}

/**
 * 点击开始设置进入登录步骤
 * @param page 页面包装器
 */
async function enterLoginStep(page: VueWrapper): Promise<void> {
	await clickAction(page, "next");
}

beforeEach(() => {
	localStorage.clear();
	deskData.localMachine.os = "macos";
	deskStatus.nodeState = "needs-login";
	deskStatus.isLoginPending = false;
	deskStatus.loginError = "";
	deskStatus.isServiceAvailable = true;
	deskStatus.serviceMessage = "";
	deskStatus.isRemoteControlAllowed = false;
	vi.mocked(startLogin).mockReset();
	vi.mocked(reopenLoginPage).mockReset();
	vi.mocked(openPermissionSettings).mockReset();
	vi.mocked(setRemoteControlAllowed).mockReset();
	vi.mocked(startLogin).mockResolvedValue();
	vi.mocked(reopenLoginPage).mockResolvedValue();
	vi.mocked(openPermissionSettings).mockResolvedValue();
	vi.mocked(setRemoteControlAllowed).mockResolvedValue();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	router = null;
	vi.restoreAllMocks();
});

describe("引导页登录步骤", () => {
	it("点击登录调用 startLogin 并显示等待浏览器与重新打开登录页", async () => {
		vi.mocked(startLogin).mockImplementation(async () => {
			deskStatus.isLoginPending = true;
		});

		const page = await mountOnboarding();

		await enterLoginStep(page);
		expect(page.find('[data-action="login"]').text()).toBe("登录 Tailscale");

		await clickAction(page, "login");

		expect(startLogin).toHaveBeenCalledTimes(1);
		expect(page.text()).toContain("请在浏览器中完成登录");
		expect(page.find('[data-action="reopen-login"]').text()).toBe("重新打开登录页");

		await clickAction(page, "reopen-login");

		expect(reopenLoginPage).toHaveBeenCalledTimes(1);
	});

	it("登录请求发出后即使状态尚未推送也进入等待", async () => {
		const page = await mountOnboarding();

		await enterLoginStep(page);
		await clickAction(page, "login");

		expect(page.text()).toContain("请在浏览器中完成登录");
	});

	it("nodeState 变为 running 时自动进入权限步骤", async () => {
		const page = await mountOnboarding();

		await enterLoginStep(page);
		await clickAction(page, "login");
		deskStatus.nodeState = "running";
		await flushPromises();

		expect(page.text()).toContain("系统权限");
		expect(page.text()).toContain("屏幕录制");
	});

	it("已登录再回到登录步骤时显示账号并由用户点继续", async () => {
		const page = await mountOnboarding();

		await enterLoginStep(page);
		deskStatus.nodeState = "running";
		await flushPromises();
		await page.findAll("button").find((button) => button.text() === "上一步")?.trigger("click");
		await flushPromises();

		expect(page.text()).toContain("已登录 owner@example.com");
		expect(page.text()).toContain("example.ts.net");
	});

	it("登录出错时显示 loginError 并允许重试", async () => {
		const page = await mountOnboarding();

		await enterLoginStep(page);
		deskStatus.loginError = "连接 Tailscale 控制面失败";
		await flushPromises();

		expect(page.find('[data-testid="login-error"]').text()).toBe("连接 Tailscale 控制面失败");

		await clickAction(page, "retry-login");

		expect(startLogin).toHaveBeenCalledTimes(1);
	});

	it("startLogin 抛出异常时显示异常消息并允许重试", async () => {
		vi.mocked(startLogin).mockRejectedValueOnce(new Error("服务未响应"));

		const page = await mountOnboarding();

		await enterLoginStep(page);
		await clickAction(page, "login");

		expect(page.find('[data-testid="login-error"]').text()).toBe("服务未响应");

		await clickAction(page, "retry-login");

		expect(startLogin).toHaveBeenCalledTimes(2);
		expect(page.find('[data-testid="login-error"]').exists()).toBe(false);
		expect(page.text()).toContain("请在浏览器中完成登录");
	});

	it("节点需要设备批准时显示等待管理员批准", async () => {
		const page = await mountOnboarding();

		await enterLoginStep(page);
		deskStatus.nodeState = "needs-machine-auth";
		await flushPromises();

		expect(page.text()).toContain("等待 tailnet 管理员批准本设备");
	});

	it("后台服务不可用时登录按钮置灰并显示服务提示", async () => {
		deskStatus.isServiceAvailable = false;
		deskStatus.serviceMessage = "无法连接 desk-link 服务";

		const page = await mountOnboarding();

		await enterLoginStep(page);

		expect(page.find('[data-action="login"]').attributes("disabled")).toBeDefined();
		expect(page.find('[data-testid="service-message"]').text()).toBe("无法连接 desk-link 服务");
	});

	it("不登录用连接码连接时跳转 /connect-code 并写入完成标记", async () => {
		const page = await mountOnboarding();

		await enterLoginStep(page);

		expect(page.find('[data-action="skip-login"]').text()).toBe("不登录，用连接码连接");

		await clickAction(page, "skip-login");

		expect(router?.currentRoute.value.path).toBe("/connect-code");
		expect(localStorage.getItem(COMPLETED_KEY)).not.toBeNull();
	});
});

describe("引导页系统权限步骤", () => {
	/**
	 * 登录完成后停在权限步骤
	 * @param page 页面包装器
	 */
	async function enterPermissionStep(page: VueWrapper): Promise<void> {
		await enterLoginStep(page);
		deskStatus.nodeState = "running";
		await flushPromises();
	}

	it("不显示已授权，提示无法自动检测并说明要勾选 DeskLink", async () => {
		const page = await mountOnboarding();

		await enterPermissionStep(page);

		expect(page.text()).not.toContain("已授权");
		expect(page.text()).toContain("无法自动检测，请在系统设置中确认");
		expect(page.text()).toContain("DeskLink");
	});

	it("去授权按正确的权限类型调用 openPermissionSettings", async () => {
		const page = await mountOnboarding();

		await enterPermissionStep(page);
		await clickAction(page, "grant-screen-recording");
		await clickAction(page, "grant-accessibility");

		expect(openPermissionSettings).toHaveBeenNthCalledWith(1, "screen-recording");
		expect(openPermissionSettings).toHaveBeenNthCalledWith(2, "accessibility");
		expect(page.text()).not.toContain("已授权");
	});

	it("打开系统设置失败时 toast 提示", async () => {
		vi.mocked(openPermissionSettings).mockRejectedValueOnce(new Error("无法打开"));

		const errorSpy = vi.spyOn(toast, "error").mockReturnValue(() => {});
		const page = await mountOnboarding();

		await enterPermissionStep(page);
		await clickAction(page, "grant-accessibility");

		expect(errorSpy).toHaveBeenCalledWith("无法打开系统设置：无法打开");
	});

	it("暂不授权进入被控步骤并写入完成标记", async () => {
		const page = await mountOnboarding();

		await enterPermissionStep(page);
		await clickAction(page, "skip-permission");

		expect(page.text()).toContain("允许本机被远程控制？");
		expect(localStorage.getItem(COMPLETED_KEY)).not.toBeNull();
	});

	it("Windows 跳过系统权限步骤", async () => {
		deskData.localMachine.os = "windows";

		const page = await mountOnboarding();

		await enterPermissionStep(page);

		expect(page.text()).toContain("允许本机被远程控制？");
		expect(page.text()).not.toContain("屏幕录制");

		const backButton = page.findAll("button").find((button) => button.text() === "上一步");

		await backButton?.trigger("click");
		await flushPromises();

		expect(page.text()).toContain("已登录 owner@example.com");
	});
});

describe("引导页被控设置与完成", () => {
	/**
	 * 登录完成后进入被控步骤
	 * @param page 页面包装器
	 */
	async function enterHostStep(page: VueWrapper): Promise<void> {
		await enterLoginStep(page);
		deskStatus.nodeState = "running";
		await flushPromises();
		await clickAction(page, "skip-permission");
	}

	it("开关调用 setRemoteControlAllowed", async () => {
		const page = await mountOnboarding();

		await enterHostStep(page);
		page.findComponent(ChSwitch).vm.$emit("update:modelValue", true);
		await flushPromises();

		expect(setRemoteControlAllowed).toHaveBeenCalledWith(true);
	});

	it("开关设置失败时 toast 提示且状态保持原值", async () => {
		vi.mocked(setRemoteControlAllowed).mockRejectedValueOnce(new Error("服务未响应"));

		const errorSpy = vi.spyOn(toast, "error").mockReturnValue(() => {});
		const page = await mountOnboarding();

		await enterHostStep(page);
		page.findComponent(ChSwitch).vm.$emit("update:modelValue", true);
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("设置失败，已恢复原状态：服务未响应");
		expect(deskStatus.isRemoteControlAllowed).toBe(false);
	});

	it("完成页汇总不出现已授权并进入设备列表", async () => {
		const page = await mountOnboarding();

		await enterHostStep(page);
		await clickAction(page, "next");

		expect(page.text()).toContain("设置完成");
		expect(page.text()).toContain("owner@example.com");
		expect(page.text()).not.toContain("已授权");
		expect(prototypeState.connectCode).toBe("123456");

		localStorage.clear();
		await clickAction(page, "finish");

		expect(router?.currentRoute.value.path).toBe("/devices");
		expect(localStorage.getItem(COMPLETED_KEY)).not.toBeNull();
	});
});
