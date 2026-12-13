/**
 * 设备 ID 规范化、分组显示与复制分享文案的单元测试
 * 创建日期：2026-12-12
 * 修改日期：2026-12-12
 */
import { describe, expect, it } from "vitest";

import { buildShareText, formatDeviceCode, isCompleteDeviceCode, normalizeDeviceCode } from "@/utils/deviceCode";

describe("设备 ID", () => {
	it("去掉全部空白后判断是否为首位不为 0 的 9 位数字", () => {
		expect(normalizeDeviceCode(" 541 995\t352 ")).toBe("541995352");
		expect(isCompleteDeviceCode("541 995 352")).toBe(true);
		expect(isCompleteDeviceCode("54199535")).toBe(false);
		expect(isCompleteDeviceCode("041995352")).toBe(false);
		expect(isCompleteDeviceCode("54199535a")).toBe(false);
	});

	it("按 3-3-3 分组显示，格式不对时原样返回", () => {
		expect(formatDeviceCode("541995352")).toBe("541 995 352");
		expect(formatDeviceCode("541 995352")).toBe("541 995 352");
		expect(formatDeviceCode("5419")).toBe("5419");
	});
});

describe("复制并分享文案", () => {
	it("包含临时验证码的验证方式带上验证码，仅使用固定密码时只有设备 ID", () => {
		expect(buildShareText("541995352", "PC4WKYFT", "temporary-code")).toBe("DeskLink 设备 ID：541 995 352，验证码：PC4WKYFT");
		expect(buildShareText("541995352", "PC4WKYFT", "any")).toBe("DeskLink 设备 ID：541 995 352，验证码：PC4WKYFT");
		expect(buildShareText("541995352", "PC4WKYFT", "fixed-password")).toBe("DeskLink 设备 ID：541 995 352");
	});
});
