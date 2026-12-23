/**
 * 设置页侧栏导航与原型状态的单元测试：确认网络唤醒与防窥入口已移除
 * 创建日期：2026-12-08
 * 修改日期：2026-12-08
 */
import { describe, expect, it } from "vitest";

import { SETTINGS_NAV_GROUPS } from "@/constants";
import { prototypeState } from "@/store";

/**
 * 收集设置页侧栏全部入口的值
 */
function collectNavValues(): string[] {
	const navValues: string[] = [];

	for (const group of SETTINGS_NAV_GROUPS) {
		for (const child of group.children) {
			navValues.push(child.value);
		}
	}

	return navValues;
}

describe("设置页侧栏入口", () => {
	it("不再包含网络唤醒与防窥入口，保留其余入口", () => {
		const navValues = collectNavValues();

		expect(navValues).not.toContain("wake");
		expect(navValues).not.toContain("privacy");
		expect(navValues).toEqual([
			"general",
			"network",
			"host",
			"quality",
			"clipboard",
			"update",
			"diagnostics",
			"about",
		]);
	});

	it("原型状态不再包含防窥开关", () => {
		expect(Object.keys(prototypeState)).not.toContain("isPrivacyOn");
	});
});
