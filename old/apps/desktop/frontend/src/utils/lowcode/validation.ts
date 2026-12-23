/**
 * 校验表单规则与常用正则
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { isEmptyValue } from "./visibility";

import type { LowcodeRule } from "@/types";
export const LOWCODE_PATTERNS: Record<string, string> = {
	phone: "^1[3-9][0-9]{9}$",
	email: "^[^\\s@]+@[^\\s@]+\\.[^\\s@]+$",
	idCard: "^(?:[0-9]{15}|[0-9]{17}[0-9Xx])$",
	url: "^https?://[^\\s.]+\\.[^\\s]+$",
};
export function getRulePattern(rule: LowcodeRule): string {
	return LOWCODE_PATTERNS[rule.preset || ""] || rule.pattern || "";
}
export function isInvalidPattern(rule: LowcodeRule): boolean {
	try {
		new RegExp(getRulePattern(rule));

		return false;
	} catch {
		return true;
	}
}
export function validateRules(value: unknown, rules: LowcodeRule[] = []): string {
	for (const rule of rules) {
		let isValid = true;
		if (rule.type === "required") {
			isValid = !isEmptyValue(value);
		} else if (!isEmptyValue(value)) {
			if (rule.type === "length" || rule.type === "range") {
				const measured = rule.type === "length" ? String(value).length : Number(value);
				isValid =
					Number.isFinite(measured) &&
					(rule.min === undefined || measured >= rule.min) &&
					(rule.max === undefined || measured <= rule.max);
			} else if (rule.type === "pattern" && !isInvalidPattern(rule)) {
				isValid = new RegExp(getRulePattern(rule)).test(String(value));
			}
		}
		if (!isValid) {
			return rule.message || "请检查字段内容";
		}
	}

	return "";
}
