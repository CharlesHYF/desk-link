/**
 * 设备 ID 连接页的单元测试：设备 ID 输入、验证码弹窗、各类失败提示、证书变化确认与等待进度
 * 创建日期：2026-12-07
 * 修改日期：2026-12-12
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI } from "@/components";
import { deskStatus } from "@/store";
import ConnectCode from "@/views/ConnectCode/index.vue";

import type { VueWrapper } from "@vue/test-utils";

const fakeSource = vi.hoisted(() => ({
	connectByDeviceCode: vi.fn(),
	push: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {
		connectByDeviceCode: fakeSource.connectByDeviceCode,
	},
	installerDataSource: {},
	connectCodeDataSource: {},
}));

vi.mock("vue-router", () => ({
	useRouter: () => ({
		push: fakeSource.push,
	}),
}));

const DEVICE_SELECTOR = "[data-testid=\"device-input\"] input";

const OPEN_SELECTOR = "[data-action=\"open-code-dialog\"]";

const CODE_SELECTOR = "[data-testid=\"code-input\"] input";

const SUBMIT_SELECTOR = "[data-action=\"submit-code\"]";

const DEVICE_CODE = "541995352";

const TAILSCALE_HINT = "没有登录 Tailscale 时，只能按设备 ID 找到同一局域网内的电脑。跨网络连接请两边都登录同一个 Tailscale 账号。";

const LOCK_RULE_HINT = "同一来源连续输错 5 次锁定 5 分钟并刷新验证码，累计输错 10 次锁定 30 分钟；1 小时内全部来源累计输错 20 次，对方会暂停验证码连接。";

let wrapper: VueWrapper | null = null;

/**
 * 挂载设备 ID 连接页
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
 * 读取挂载到 body 的验证码弹窗
 */
function findDialog(): HTMLElement | null {
	return document.body.querySelector<HTMLElement>(".ch-modal");
}

/**
 * 在弹窗里填写验证码并点击连接
 * @param code 验证码或固定密码
 */
async function submitDialogCode(code: string): Promise<void> {
	const input = document.body.querySelector<HTMLInputElement>(CODE_SELECTOR);

	if (input === null) {
		throw new Error("验证码弹窗没有打开");
	}

	input.value = code;
	input.dispatchEvent(new Event("input"));
	await flushPromises();
	document.body.querySelector<HTMLButtonElement>(SUBMIT_SELECTOR)?.click();
	await flushPromises();
}

/**
 * 填写设备 ID 打开弹窗，再填写验证码并点击连接
 * @param page 已挂载的页面
 * @param deviceCode 设备 ID，允许带空格
 * @param code 验证码或固定密码
 */
async function connectWith(page: VueWrapper, deviceCode: string, code: string): Promise<void> {
	await page.find(DEVICE_SELECTOR).setValue(deviceCode);
	await page.find("form").trigger("submit");
	await flushPromises();
	await submitDialogCode(code);
}

/**
 * 模拟本次连接以指定原因失败
 * @param reason 失败原因
 * @param message 失败文案
 */
async function failConnect(reason: string, message: string): Promise<void> {
	deskStatus.connect.reason = reason;
	deskStatus.connect.message = message;
	deskStatus.connect.status = "failed";
	await flushPromises();
}

beforeEach(() => {
	vi.useFakeTimers();
	fakeSource.connectByDeviceCode.mockReset().mockResolvedValue(undefined);
	fakeSource.push.mockReset();
	deskStatus.connect.status = "idle";
	deskStatus.connect.deviceId = "";
	deskStatus.connect.message = "";
	deskStatus.connect.reason = "";
	deskStatus.connect.peerCertificateFingerprint = "";
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.useRealTimers();
});

describe("设备 ID 输入", () => {
	it("允许带空格，输满 9 位数字才能点击连接", async () => {
		const page = mountPage();
		const button = page.find(OPEN_SELECTOR);
		const cases = [
			{
				value: "",
				isEnabled: false,
			},

			{
				value: "541 995 35",
				isEnabled: false,
			},

			{
				value: "041 995 352",
				isEnabled: false,
			},

			{
				value: "541 99A 352",
				isEnabled: false,
			},

			{
				value: "5419953521",
				isEnabled: false,
			},

			{
				value: " 541 995 352 ",
				isEnabled: true,
			},

			{
				value: "541995352",
				isEnabled: true,
			},
		];

		for (const inputCase of cases) {
			await page.find(DEVICE_SELECTOR).setValue(inputCase.value);

			expect(button.attributes("disabled") === undefined, inputCase.value).toBe(inputCase.isEnabled);
		}
	});

	it("设备 ID 不足 9 位时提交表单不打开验证码弹窗", async () => {
		const page = mountPage();

		await page.find(DEVICE_SELECTOR).setValue("541 995");
		await page.find("form").trigger("submit");
		await flushPromises();

		expect(findDialog()).toBeNull();
		expect(fakeSource.connectByDeviceCode).not.toHaveBeenCalled();
	});
});

describe("验证码弹窗", () => {
	it("输满设备 ID 后弹窗输入验证码，提交去掉空格的设备 ID", async () => {
		const page = mountPage();

		await page.find(DEVICE_SELECTOR).setValue("541 995 352");
		await page.find("form").trigger("submit");
		await flushPromises();

		expect(findDialog()?.textContent).toContain("请输入 541 995 352 上显示的验证码");

		await submitDialogCode("PC4WKYFT");

		expect(fakeSource.connectByDeviceCode).toHaveBeenCalledTimes(1);
		expect(fakeSource.connectByDeviceCode).toHaveBeenCalledWith({
			deviceCode: DEVICE_CODE,
			credential: "PC4WKYFT",
			peerFingerprint: "",
		});
	});

	it("验证码为空时在弹窗内提示且不发起连接", async () => {
		const page = mountPage();

		await connectWith(page, DEVICE_CODE, "   ");

		expect(findDialog()?.textContent).toContain("请输入验证码或固定密码");
		expect(fakeSource.connectByDeviceCode).not.toHaveBeenCalled();
	});

	it("连接成功后关闭弹窗并进入以设备 ID 为标识的串流页", async () => {
		const page = mountPage();

		await connectWith(page, "541 995 352", "PC4WKYFT");

		deskStatus.connect.status = "success";
		await flushPromises();
		await vi.advanceTimersByTimeAsync(1000);

		expect(findDialog()).toBeNull();
		expect(fakeSource.push).toHaveBeenCalledTimes(1);
		expect(fakeSource.push).toHaveBeenCalledWith(`/stream/${DEVICE_CODE}`);
	});

	it("验证码错误与已过期时弹窗保持打开并显示各自的提示", async () => {
		const page = mountPage();
		const messages = [
			"验证码错误，还可以再试 4 次",
			"验证码已过期，请向对方索取新的验证码",
		];

		await connectWith(page, DEVICE_CODE, "ZZZZZZZZ");

		for (const message of messages) {
			await failConnect("credential-rejected", message);

			expect(findDialog()?.textContent).toContain(message);
			expect(page.find("[data-testid=\"connect-error\"]").exists()).toBe(false);

			await submitDialogCode("YYYYYYYY");
		}

		expect(fakeSource.push).not.toHaveBeenCalled();
	});

	it("连接请求进行中在弹窗内显示等待进度，不显示验证码，请求返回后清除", async () => {
		let finishRequest: () => void = () => undefined;
		fakeSource.connectByDeviceCode.mockImplementation(() => new Promise<void>((resolve) => {
			finishRequest = resolve;
		}));
		const page = mountPage();

		await connectWith(page, DEVICE_CODE, "PC4WKYFT");

		const readProgress = (): string => document.body.querySelector("[data-testid=\"connect-progress\"]")?.textContent ?? "";

		expect(readProgress()).toContain("正在连接对方电脑");
		expect(readProgress()).toContain("约 20 秒后提示");

		await vi.advanceTimersByTimeAsync(7000);

		expect(readProgress()).toContain("已等待 7 秒");
		expect(readProgress()).not.toContain("PC4WKYFT");

		finishRequest();
		await failConnect("credential-rejected", "验证码错误，还可以再试 4 次");

		expect(document.body.querySelector("[data-testid=\"connect-progress\"]")).toBeNull();
	});
});

describe("连接失败提示", () => {
	it("设备 ID 不存在、对方离线、未开启远程协助与版本不兼容时关闭弹窗并在页面提示", async () => {
		const failureCases = [
			{
				reason: "device-not-found",
				message: "设备 ID 541 995 352 不存在，请核对后重新输入；如果确认无误，请让对方打开 DeskLink 并与你连到同一局域网",
			},

			{
				reason: "peer-offline",
				message: "541 995 352 已离线",
			},

			{
				reason: "remote-control-disabled",
				message: "541 995 352 没有开启'允许被远程控制'",
			},

			{
				reason: "incompatible-version",
				message: "对方的 DeskLink 版本过旧，请让对方升级到最新版本后再连接",
			},
		];

		for (const failureCase of failureCases) {
			const page = mountPage();

			await connectWith(page, DEVICE_CODE, "PC4WKYFT");
			await failConnect(failureCase.reason, failureCase.message);

			expect(findDialog(), failureCase.reason).toBeNull();
			expect(page.find("[data-testid=\"connect-error\"]").text()).toContain(failureCase.message);
			expect(page.find("[data-testid=\"connect-error\"]").text()).toContain("无法连接到 541 995 352");
			expect(fakeSource.push).not.toHaveBeenCalled();

			page.unmount();
			wrapper = null;
			document.body.innerHTML = "";
			deskStatus.connect.status = "idle";
		}
	});

	it("发起连接本身失败时关闭弹窗并显示失败文案", async () => {
		fakeSource.connectByDeviceCode.mockRejectedValue(new Error("已有连接正在进行"));
		const page = mountPage();

		await connectWith(page, DEVICE_CODE, "PC4WKYFT");

		expect(findDialog()).toBeNull();
		expect(page.text()).toContain("已有连接正在进行");
	});

	it("忽略其他设备的连接结果", async () => {
		const page = mountPage();

		await connectWith(page, DEVICE_CODE, "PC4WKYFT");

		deskStatus.connect.deviceId = "100000000";
		await failConnect("peer-offline", "其他设备已离线");

		expect(findDialog()).not.toBeNull();
		expect(page.text()).not.toContain("其他设备已离线");
	});
});

describe("证书变化确认", () => {
	const fingerprint = "3FA9C27D18E45B60A1D2F7094C8E5B3A6D7F10E2948BC5A7D3160F2E8B49C0D1";

	it("对方证书与上次不同时关闭弹窗并警告，用户确认后带着新指纹重新提交", async () => {
		const page = mountPage();

		await connectWith(page, DEVICE_CODE, "PC4WKYFT");

		deskStatus.connect.peerCertificateFingerprint = fingerprint;
		await failConnect("certificate-unverified", "对方电脑的证书与上次连接时不同");

		const panel = page.find("[data-testid=\"fingerprint-panel\"]");

		expect(findDialog()).toBeNull();
		expect(panel.text()).toContain("与上次连接时不同");
		expect(panel.text()).toContain("验证码还没有发送");
		expect(fakeSource.connectByDeviceCode).toHaveBeenCalledTimes(1);

		await page.find("[data-action=\"confirm-fingerprint\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.connectByDeviceCode).toHaveBeenCalledTimes(2);
		expect(fakeSource.connectByDeviceCode).toHaveBeenLastCalledWith({
			deviceCode: DEVICE_CODE,
			credential: "PC4WKYFT",
			peerFingerprint: fingerprint,
		});
	});

	it("用户取消证书变化警告后再次连接不带新指纹", async () => {
		const page = mountPage();

		await connectWith(page, DEVICE_CODE, "PC4WKYFT");

		deskStatus.connect.peerCertificateFingerprint = fingerprint;
		await failConnect("certificate-unverified", "对方电脑的证书与上次连接时不同");

		await page.find("[data-action=\"reject-fingerprint\"]").trigger("click");
		await flushPromises();

		expect(page.find("[data-testid=\"fingerprint-panel\"]").exists()).toBe(false);

		await page.find("form").trigger("submit");
		await flushPromises();
		await submitDialogCode("PC4WKYFT");

		expect(fakeSource.connectByDeviceCode).toHaveBeenLastCalledWith({
			deviceCode: DEVICE_CODE,
			credential: "PC4WKYFT",
			peerFingerprint: "",
		});
	});
});

describe("常驻提示", () => {
	it("表单下方常驻显示 Tailscale 提示与锁定规则", () => {
		const page = mountPage();

		expect(page.find("[data-testid=\"tailscale-hint\"]").text()).toBe(TAILSCALE_HINT);
		expect(page.find("[data-testid=\"lock-rule-hint\"]").text()).toBe(LOCK_RULE_HINT);
	});

	it("连接失败时常驻提示仍然显示", async () => {
		const page = mountPage();

		await connectWith(page, DEVICE_CODE, "PC4WKYFT");
		await failConnect("peer-offline", "541 995 352 已离线");

		expect(page.find("[data-testid=\"tailscale-hint\"]").exists()).toBe(true);
		expect(page.find("[data-testid=\"lock-rule-hint\"]").exists()).toBe(true);
	});
});
