/**
 * 连接码页面的单元测试：提交调用真实连接动作，按连接结果显示失败文案或进入串流页
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI } from "@/components";
import { deskStatus } from "@/store";
import ConnectCode from "@/views/ConnectCode/index.vue";

import type { VueWrapper } from "@vue/test-utils";

const fakeSource = vi.hoisted(() => ({
	connectByCode: vi.fn(),
	push: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		connectByCode: fakeSource.connectByCode,
	},
	installerDataSource: {},
	connectCodeDataSource: {},
}));

vi.mock("vue-router", () => ({
	useRouter: () => ({
		push: fakeSource.push,
	}),
}));

const IP_SELECTOR = "[data-testid=\"ip-input\"] input";

const CODE_SELECTOR = "[data-testid=\"code-input\"] input";

const SUBMIT_SELECTOR = "[data-action=\"submit-code\"]";

let wrapper: VueWrapper | null = null;

/**
 * 挂载连接码页面
 */
function mountPage(): VueWrapper {
	wrapper = mount(ConnectCode, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
			stubs: {
				DeskStatePane: {
					template: "<div><slot></slot></div>",
				},
			},
		},
	});

	return wrapper;
}

/**
 * 填写 IP 与连接码并点击连接
 * @param page 已挂载的页面
 * @param ip 对方 IP
 * @param code 连接码
 */
async function submitCode(page: VueWrapper, ip: string, code: string): Promise<void> {
	await page.find(IP_SELECTOR).setValue(ip);
	await page.find(CODE_SELECTOR).setValue(code);
	await page.find("form").trigger("submit");
	await flushPromises();
}

beforeEach(() => {
	vi.useFakeTimers();
	fakeSource.connectByCode.mockReset().mockResolvedValue(undefined);
	fakeSource.push.mockReset();
	deskStatus.connect.status = "idle";
	deskStatus.connect.deviceId = "";
	deskStatus.connect.message = "";
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.useRealTimers();
});

describe("连接码页面提交", () => {
	it("输入合法时调用真实连接动作并带上 IP 与连接码", async () => {
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");

		expect(fakeSource.connectByCode).toHaveBeenCalledTimes(1);
		expect(fakeSource.connectByCode).toHaveBeenCalledWith({
			address: "192.168.1.41",
			method: "code",
			credential: "123456",
		});
		expect(page.find(SUBMIT_SELECTOR).text()).toContain("连接中");
	});

	it("IP 或连接码不合法时不发起连接", async () => {
		const page = mountPage();

		await submitCode(page, "not-an-ip", "12");

		expect(fakeSource.connectByCode).not.toHaveBeenCalled();
		expect(page.text()).toContain("请输入正确的 IP 地址");
		expect(page.text()).toContain("连接码是 6 位数字");
	});

	it("IPv6 地址合法时调用真实连接动作", async () => {
		const page = mountPage();

		await submitCode(page, "fd00::1", "123456");

		expect(fakeSource.connectByCode).toHaveBeenCalledTimes(1);
		expect(fakeSource.connectByCode).toHaveBeenCalledWith({
			address: "fd00::1",
			method: "code",
			credential: "123456",
		});
		expect(page.text()).not.toContain("请输入正确的 IP 地址");
	});

	it("连接成功后进入以 IP 为设备 ID 的串流页而不是写死的设备", async () => {
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");

		deskStatus.connect.status = "success";
		await flushPromises();
		await vi.advanceTimersByTimeAsync(1000);

		expect(fakeSource.push).toHaveBeenCalledTimes(1);
		expect(fakeSource.push).toHaveBeenCalledWith("/stream/192.168.1.41");
	});

	it("连接失败时显示被控端返回的文案且不跳转", async () => {
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");

		deskStatus.connect.message = "连接码或密码不正确，还可以再试 4 次";
		deskStatus.connect.status = "failed";
		await flushPromises();
		await vi.advanceTimersByTimeAsync(1000);

		expect(page.text()).toContain("连接码或密码不正确，还可以再试 4 次");
		expect(fakeSource.push).not.toHaveBeenCalled();
		expect(page.find(SUBMIT_SELECTOR).text()).not.toContain("连接中");
	});

	it("发起连接本身失败时也显示失败文案", async () => {
		fakeSource.connectByCode.mockRejectedValue(new Error("已有连接正在进行"));
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");

		expect(page.text()).toContain("已有连接正在进行");
		expect(fakeSource.push).not.toHaveBeenCalled();
	});

	it("忽略其他设备的连接结果", async () => {
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");

		deskStatus.connect.deviceId = "other-device";
		deskStatus.connect.status = "success";
		await flushPromises();
		await vi.advanceTimersByTimeAsync(1000);

		expect(fakeSource.push).not.toHaveBeenCalled();
	});

	it("切换到固定密码后以 password 方式提交", async () => {
		const page = mountPage();

		await page.find(IP_SELECTOR).setValue("192.168.1.41");
		await page.findAll("[role=\"tab\"]")[1].trigger("click");
		await flushPromises();
		await page.find("input[type=\"password\"]").setValue("secret-pass1");
		await page.find("form").trigger("submit");
		await flushPromises();

		expect(fakeSource.connectByCode).toHaveBeenCalledWith({
			address: "192.168.1.41",
			method: "password",
			credential: "secret-pass1",
		});
	});
});
