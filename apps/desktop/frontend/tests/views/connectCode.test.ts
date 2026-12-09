/**
 * 连接码页面的单元测试：提交调用真实连接动作，按连接结果显示失败文案或进入串流页，指纹核对面板说明连接码尚未校验，连接中显示等待进度
 * 创建日期：2026-12-07
 * 修改日期：2026-12-09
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

const TAILSCALE_HINT = "没有登录 Tailscale 时，只能连接同一局域网内的电脑，或有公网 IP 且放行了端口的电脑。跨网络连接请两边都登录同一个 Tailscale 账号。";

const LOCK_RULE_HINT = "同一来源连续输错 5 次，会锁定 5 分钟；1 小时内累计输错 20 次，对方会暂停连接码连接并刷新临时码。";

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
	deskStatus.connect.reason = "";
	deskStatus.connect.peerCertificateFingerprint = "";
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
			peerFingerprint: "",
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
			peerFingerprint: "",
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
			peerFingerprint: "",
		});
	});

	it("对方证书指纹未核对时显示指纹并暂停，核对一致后带着指纹重新提交", async () => {
		const page = mountPage();
		const fingerprint = "3FA9C27D18E45B60A1D2F7094C8E5B3A6D7F10E2948BC5A7D3160F2E8B49C0D1";

		await submitCode(page, "192.168.1.41", "123456");

		deskStatus.connect.reason = "certificate-unverified";
		deskStatus.connect.peerCertificateFingerprint = fingerprint;
		deskStatus.connect.message = "尚未核对对方电脑的证书指纹，凭据没有发送";
		deskStatus.connect.status = "failed";
		await flushPromises();

		expect(page.find("[data-testid=\"peer-fingerprint\"]").text()).toBe("3FA9 C27D 18E4 5B60 A1D2 F709 4C8E 5B3A 6D7F 10E2 948B C5A7 D316 0F2E 8B49 C0D1");
		expect(page.text()).toContain("证书指纹");
		expect(fakeSource.push).not.toHaveBeenCalled();
		expect(fakeSource.connectByCode).toHaveBeenCalledTimes(1);

		await page.find("[data-action=\"confirm-fingerprint\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.connectByCode).toHaveBeenCalledTimes(2);
		expect(fakeSource.connectByCode).toHaveBeenLastCalledWith({
			address: "192.168.1.41",
			method: "code",
			credential: "123456",
			peerFingerprint: fingerprint,
		});
	});

	it("用户判定指纹不一致时取消，不会带指纹重新提交", async () => {
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");

		deskStatus.connect.reason = "certificate-unverified";
		deskStatus.connect.peerCertificateFingerprint = "3FA9C27D18E45B60A1D2F7094C8E5B3A6D7F10E2948BC5A7D3160F2E8B49C0D1";
		deskStatus.connect.status = "failed";
		await flushPromises();
		await page.find("[data-action=\"reject-fingerprint\"]").trigger("click");
		await flushPromises();

		expect(page.find("[data-testid=\"peer-fingerprint\"]").exists()).toBe(false);
		expect(fakeSource.connectByCode).toHaveBeenCalledTimes(1);

		await page.find("form").trigger("submit");
		await flushPromises();

		expect(fakeSource.connectByCode).toHaveBeenLastCalledWith({
			address: "192.168.1.41",
			method: "code",
			credential: "123456",
			peerFingerprint: "",
		});
	});
});

describe("连接码页面指纹核对文案", () => {
	const FINGERPRINT = "3FA9C27D18E45B60A1D2F7094C8E5B3A6D7F10E2948BC5A7D3160F2E8B49C0D1";

	it("指纹面板说明连接码尚未校验，核对指纹后才会提交，确认按钮写明提交连接码", async () => {
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");

		deskStatus.connect.reason = "certificate-unverified";
		deskStatus.connect.peerCertificateFingerprint = FINGERPRINT;
		deskStatus.connect.message = "尚未核对对方电脑的证书指纹，凭据没有发送";
		deskStatus.connect.status = "failed";
		await flushPromises();

		const panelText = page.find("[data-testid=\"fingerprint-panel\"]").text();

		expect(panelText).toContain("尚未校验连接码");
		expect(panelText).toContain("核对指纹后才会提交");
		expect(panelText).not.toContain("123456");
		expect(page.find("[data-action=\"confirm-fingerprint\"]").text()).toContain("提交连接码");
		expect(page.find("[data-action=\"confirm-fingerprint\"]").text()).not.toBe("指纹一致，继续连接");
	});

	it("指纹面板提示到对方首页展开连接详情核对证书指纹，并保留一致与不一致两个入口", async () => {
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");

		deskStatus.connect.reason = "certificate-unverified";
		deskStatus.connect.peerCertificateFingerprint = FINGERPRINT;
		deskStatus.connect.message = "尚未核对对方电脑的证书指纹，凭据没有发送";
		deskStatus.connect.status = "failed";
		await flushPromises();

		const panelText = page.find("[data-testid=\"fingerprint-panel\"]").text();

		expect(panelText).toContain('在对方电脑的 DeskLink 首页展开"连接详情"，找到"证书指纹"');
		expect(page.get("[data-action=\"confirm-fingerprint\"]").text()).toBe("指纹一致，提交连接码");
		expect(page.get("[data-action=\"reject-fingerprint\"]").text()).toBe("不一致，取消");
	});

	it("连接请求进行中显示等待进度，请求返回后清除", async () => {
		let finishRequest: () => void = () => undefined;
		fakeSource.connectByCode.mockImplementation(() => new Promise<void>((resolve) => {
			finishRequest = resolve;
		}));
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");

		const progress = page.find("[data-testid=\"connect-progress\"]");

		expect(progress.exists()).toBe(true);
		expect(progress.text()).toContain("正在连接对方电脑");
		expect(progress.text()).toContain("约 20 秒后提示");

		await vi.advanceTimersByTimeAsync(7000);

		expect(page.find("[data-testid=\"connect-progress\"]").text()).toContain("已等待 7 秒");
		expect(page.find("[data-testid=\"connect-progress\"]").text()).not.toContain("123456");

		finishRequest();
		deskStatus.connect.status = "failed";
		deskStatus.connect.message = "连接超时";
		await flushPromises();

		expect(page.find("[data-testid=\"connect-progress\"]").exists()).toBe(false);
	});

	it("连接请求返回前计时持续推进，返回后不再保留进度文案", async () => {
		fakeSource.connectByCode.mockImplementation(() => new Promise<void>(() => undefined));
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");
		await vi.advanceTimersByTimeAsync(19000);

		expect(page.find("[data-testid=\"connect-progress\"]").text()).toContain("已等待 19 秒");

		deskStatus.connect.status = "success";
		await flushPromises();

		expect(page.find("[data-testid=\"connect-progress\"]").exists()).toBe(false);
	});
});

describe("连接码页面常驻提示", () => {
	it("表单下方常驻显示 PRD 3.5 要求的 Tailscale 提示原文", () => {
		const page = mountPage();

		expect(page.find("[data-testid=\"tailscale-hint\"]").text()).toBe(TAILSCALE_HINT);
	});

	it("提示按实际限速规则书写：同一来源锁定 5 分钟，不再声称输错 5 次会刷新连接码", () => {
		const page = mountPage();

		expect(page.text()).not.toContain("连续输错 5 次，对方的连接码会自动刷新");
		expect(page.find("[data-testid=\"lock-rule-hint\"]").text()).toBe(LOCK_RULE_HINT);
	});

	it("连接失败时常驻提示仍然显示", async () => {
		const page = mountPage();

		await submitCode(page, "192.168.1.41", "123456");

		deskStatus.connect.status = "failed";
		await flushPromises();

		expect(page.find("[data-testid=\"tailscale-hint\"]").text()).toBe(TAILSCALE_HINT);
	});
});
