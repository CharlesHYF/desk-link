/**
 * 证书指纹整理函数的单元测试
 * 创建日期：2026-12-07
 * 修改日期：2026-12-07
 */
import { describe, expect, it } from "vitest";

import { formatFingerprint, normalizeFingerprint } from "@/utils/fingerprint";

describe("fingerprint", () => {
	it("规范化时去掉冒号、短横线与空白并转大写", () => {
		expect(normalizeFingerprint("ab:cd-ef 01")).toBe("ABCDEF01");
	});

	it("格式化为每 4 位一组", () => {
		expect(formatFingerprint("abcdef0123456789")).toBe("ABCD EF01 2345 6789");
	});

	it("空文本返回空串", () => {
		expect(formatFingerprint("")).toBe("");
	});
});
