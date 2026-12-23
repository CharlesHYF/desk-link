/**
 * 设置页网络账号区的单元测试：账号展示、退出登录确认与失败提示、未登录时发起登录
 * 创建日期：2026-12-06
 * 修改日期：2026-12-06
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import { deskStatus, logout, startLogin } from "@/store";
import NetworkSection from "@/views/Settings/components/NetworkSection/index.vue";

import type { VueWrapper } from "@vue/test-utils";

vi.mock("@/store", async () => {
	const { reactive } = await import("vue");

	return {
		deskData: reactive({
			account: {
				email: "owner@example.com",
				tailnetName: "example.ts.net",
			},
			localMachine: {
				tailnetIp: "100.64.0.8",
			},
		}),
		deskStatus: reactive({
			nodeState: "running",
			loginError: "",
			isServiceAvailable: true,
		}),
		startLogin: vi.fn(),
		logout: vi.fn(),
	};
});

const SIGN_OUT_CONFIRM_TEXT = "退出后同账号设备将无法免码连接本机，正在进行的会话会断开";

let wrapper: VueWrapper | null = null;

/**
 * 挂载网络账号区，对话框挂载在 body 下
 */
function mountSection(): VueWrapper {
	wrapper = mount(NetworkSection, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
		},
	});

	return wrapper;
}

beforeEach(() => {
	deskStatus.nodeState = "running";
	deskStatus.loginError = "";
	deskStatus.isServiceAvailable = true;
	vi.mocked(startLogin).mockReset();
	vi.mocked(logout).mockReset();
	vi.mocked(startLogin).mockResolvedValue();
	vi.mocked(logout).mockResolvedValue();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("设置页账号区", () => {
	it("已登录显示邮箱与 tailnet 名称", () => {
		const section = mountSection();

		expect(section.text()).toContain("owner@example.com");
		expect(section.text()).toContain("example.ts.net");
	});

	it("退出登录确认文案与 PRD 一致，确认后调用 logout", async () => {
		const infoSpy = vi.spyOn(toast, "info").mockReturnValue(() => {});
		const section = mountSection();

		await section.find('[data-action="sign-out"]').trigger("click");
		await flushPromises();

		expect(document.body.textContent).toContain(SIGN_OUT_CONFIRM_TEXT);
		expect(logout).not.toHaveBeenCalled();

		const confirmButton = document.body.querySelector<HTMLButtonElement>('[data-action="confirm-sign-out"]');

		confirmButton?.click();
		await flushPromises();

		expect(logout).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledWith("已退出 Tailscale 登录");
		expect(document.body.textContent).not.toContain(SIGN_OUT_CONFIRM_TEXT);
	});

	it("退出登录失败时 toast 提示并保留确认框", async () => {
		vi.mocked(logout).mockRejectedValueOnce(new Error("服务未响应"));

		const errorSpy = vi.spyOn(toast, "error").mockReturnValue(() => {});
		const section = mountSection();

		await section.find('[data-action="sign-out"]').trigger("click");
		await flushPromises();
		document.body.querySelector<HTMLButtonElement>('[data-action="confirm-sign-out"]')?.click();
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("退出登录失败：服务未响应");
		expect(document.body.textContent).toContain(SIGN_OUT_CONFIRM_TEXT);
	});

	it("未登录时点击登录调用 startLogin 并提示在浏览器中完成登录", async () => {
		deskStatus.nodeState = "needs-login";

		const infoSpy = vi.spyOn(toast, "info").mockReturnValue(() => {});
		const section = mountSection();

		expect(section.text()).toContain("未登录");

		await section.find('[data-action="sign-in"]').trigger("click");
		await flushPromises();

		expect(startLogin).toHaveBeenCalledTimes(1);
		expect(infoSpy).toHaveBeenCalledWith("请在浏览器中完成登录");
	});

	it("发起登录失败时 toast 提示原因", async () => {
		deskStatus.nodeState = "needs-login";
		vi.mocked(startLogin).mockImplementation(async () => {
			deskStatus.loginError = "无法打开浏览器";
		});

		const errorSpy = vi.spyOn(toast, "error").mockReturnValue(() => {});
		const section = mountSection();

		await section.find('[data-action="sign-in"]').trigger("click");
		await flushPromises();

		expect(errorSpy).toHaveBeenCalledWith("登录失败：无法打开浏览器");
	});

	it("后台服务不可用时登录按钮置灰", () => {
		deskStatus.nodeState = "needs-login";
		deskStatus.isServiceAvailable = false;

		const section = mountSection();

		expect(section.find('[data-action="sign-in"]').attributes("disabled")).toBeDefined();
	});
});
