/**
 * 本机卡片的单元测试：设备 ID 分组显示、验证码显示与隐藏、复制并分享文案、刷新验证码与验证方式切换
 * 创建日期：2026-12-12
 * 修改日期：2026-12-12
 */
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ChUI, toast } from "@/components";
import { prototypeState } from "@/store";
import LocalMachineCard from "@/views/Devices/components/LocalMachineCard/index.vue";

import type { VueWrapper } from "@vue/test-utils";

const fakeSource = vi.hoisted(() => ({
	refreshConnectCode: vi.fn(),
	setVerificationMode: vi.fn(),
	writeText: vi.fn(),
}));

vi.mock("@/services", () => ({
	deskDataSource: {},
	installerDataSource: {},
	connectCodeDataSource: {
		refreshConnectCode: fakeSource.refreshConnectCode,
		setVerificationMode: fakeSource.setVerificationMode,
	},
}));

let wrapper: VueWrapper | null = null;

/**
 * 挂载本机卡片
 */
function mountCard(): VueWrapper {
	wrapper = mount(LocalMachineCard, {
		attachTo: document.body,
		global: {
			plugins: [
				ChUI,
			],
		},
	});

	return wrapper;
}

/**
 * 读取验证码区域去掉空白后的文字
 * @param card 已挂载的本机卡片
 */
function readCodeText(card: VueWrapper): string {
	return card.find("[data-testid=\"connect-code\"]").text().replace(/\s+/g, "");
}

/**
 * 打开验证方式弹窗并返回各选项的单选框
 * @param card 已挂载的本机卡片
 */
async function openModeDialog(card: VueWrapper): Promise<HTMLInputElement[]> {
	await card.find("[data-action=\"verification-mode\"]").trigger("click");
	await flushPromises();

	return Array.from(document.body.querySelectorAll<HTMLInputElement>(".ch-modal input[type=\"radio\"]"));
}

beforeEach(() => {
	fakeSource.refreshConnectCode.mockReset().mockResolvedValue("HX7KM2QR");
	fakeSource.setVerificationMode.mockReset().mockResolvedValue(undefined);
	fakeSource.writeText.mockReset().mockResolvedValue(undefined);
	Object.defineProperty(navigator, "clipboard", {
		configurable: true,
		value: {
			writeText: fakeSource.writeText,
		},
	});
	vi.spyOn(toast, "success").mockImplementation(() => () => undefined);
	vi.spyOn(toast, "error").mockImplementation(() => () => undefined);
	prototypeState.deviceCode = "541995352";
	prototypeState.connectCode = "PC4WKYFT";
	prototypeState.verificationMode = "temporary-code";
	prototypeState.hasFixedPassword = false;
	prototypeState.isAllowRemote = true;
	prototypeState.isConnectCodeSuspended = false;
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("设备 ID 与验证码显示", () => {
	it("设备 ID 按 3-3-3 分组显示，验证码默认明文显示", () => {
		const card = mountCard();

		expect(card.find("[data-testid=\"device-code\"]").text()).toBe("541 995 352");
		expect(readCodeText(card)).toBe("PC4WKYFT");
		expect(card.text()).toContain("每次远控结束后自动更换");
	});

	it("点击眼睛图标切换隐藏与显示验证码", async () => {
		const card = mountCard();
		const toggle = card.find("[data-action=\"toggle-code\"]");

		expect(toggle.attributes("aria-label")).toBe("隐藏验证码");

		await toggle.trigger("click");

		expect(readCodeText(card)).toBe("••••••••");
		expect(card.text()).not.toContain("PC4WKYFT");
		expect(card.find("[data-action=\"toggle-code\"]").attributes("aria-label")).toBe("显示验证码");

		await card.find("[data-action=\"toggle-code\"]").trigger("click");

		expect(readCodeText(card)).toBe("PC4WKYFT");
	});

	it("手动刷新后显示新的验证码", async () => {
		const card = mountCard();

		await card.find("[data-action=\"refresh-code\"]").trigger("click");
		await flushPromises();

		expect(fakeSource.refreshConnectCode).toHaveBeenCalledTimes(1);
		expect(readCodeText(card)).toBe("HX7KM2QR");
	});

	it("仅使用固定密码时不显示验证码，改为提示当前验证方式", () => {
		prototypeState.verificationMode = "fixed-password";
		prototypeState.hasFixedPassword = true;

		const card = mountCard();

		expect(card.find("[data-testid=\"connect-code\"]").exists()).toBe(false);
		expect(card.find("[data-testid=\"code-disabled\"]").text()).toBe("当前仅使用固定密码验证");
	});
});

describe("复制并分享", () => {
	it("包含临时验证码的验证方式复制设备 ID 与验证码", async () => {
		const cases = [
			"temporary-code",
			"any",
		] as const;

		for (const mode of cases) {
			prototypeState.verificationMode = mode;
			prototypeState.hasFixedPassword = mode === "any";

			const card = mountCard();

			await card.find("[data-action=\"copy-code\"]").trigger("click");

			expect(fakeSource.writeText).toHaveBeenLastCalledWith("DeskLink 设备 ID：541 995 352，验证码：PC4WKYFT");
			expect(toast.success).toHaveBeenLastCalledWith("已复制设备 ID 与验证码");

			card.unmount();
			wrapper = null;
		}
	});

	it("仅使用固定密码时只复制设备 ID", async () => {
		prototypeState.verificationMode = "fixed-password";
		prototypeState.hasFixedPassword = true;

		const card = mountCard();

		await card.find("[data-action=\"copy-code\"]").trigger("click");

		expect(fakeSource.writeText).toHaveBeenCalledWith("DeskLink 设备 ID：541 995 352");
		expect(toast.success).toHaveBeenCalledWith("已复制设备 ID");
	});
});

describe("验证方式", () => {
	it("默认显示仅使用临时验证码，没有固定密码时另外两项不可选", async () => {
		const card = mountCard();

		expect(card.find("[data-testid=\"verification-mode\"]").text()).toBe("仅使用临时验证码");

		const radios = await openModeDialog(card);

		expect(radios).toHaveLength(3);
		expect(radios[0].disabled).toBe(false);
		expect(radios[1].disabled).toBe(true);
		expect(radios[2].disabled).toBe(true);
		expect(document.body.querySelector(".ch-modal")?.textContent).toContain("需先设置固定密码");
	});

	it("设置固定密码后可以切换为仅使用固定密码或两者均可", async () => {
		prototypeState.hasFixedPassword = true;

		const card = mountCard();
		const cases = [
			{
				index: 1,
				mode: "fixed-password",
				label: "仅使用固定密码",
			},

			{
				index: 2,
				mode: "any",
				label: "临时验证码和固定密码均可",
			},
		];

		for (const modeCase of cases) {
			const radios = await openModeDialog(card);

			radios[modeCase.index].dispatchEvent(new Event("change"));
			await flushPromises();
			document.body.querySelector<HTMLButtonElement>("[data-action=\"save-mode\"]")?.click();
			await flushPromises();

			expect(fakeSource.setVerificationMode).toHaveBeenLastCalledWith(modeCase.mode);
			expect(card.find("[data-testid=\"verification-mode\"]").text()).toBe(modeCase.label);
		}
	});

	it("保存失败时提示原因并保留原验证方式", async () => {
		prototypeState.hasFixedPassword = true;
		fakeSource.setVerificationMode.mockRejectedValue(new Error("请先设置固定密码"));

		const card = mountCard();
		const radios = await openModeDialog(card);

		radios[1].dispatchEvent(new Event("change"));
		await flushPromises();
		document.body.querySelector<HTMLButtonElement>("[data-action=\"save-mode\"]")?.click();
		await flushPromises();

		expect(toast.error).toHaveBeenCalledWith("请先设置固定密码");
		expect(card.find("[data-testid=\"verification-mode\"]").text()).toBe("仅使用临时验证码");
	});
});
