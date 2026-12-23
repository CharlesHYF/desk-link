/**
 * 计算表单字段联动条件
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */

import type { LowcodeValues, LowcodeCondition, LowcodeVisibility } from "@/types";
export function isEmptyValue(value: unknown): boolean {
	return (
		value === undefined ||
		value === null ||
		value === "" ||
		value === false ||
		(Array.isArray(value) && value.length === 0)
	);
}
export function evaluateCondition(condition: LowcodeCondition, values: LowcodeValues): boolean {
	if (!Object.prototype.hasOwnProperty.call(values, condition.field)) {
		return false;
	}
	const current = values[condition.field];
	switch (condition.operator) {
		case "eq":
			return current === condition.value;
		case "ne":
			return current !== condition.value;
		case "contains":
			return Array.isArray(current)
				? current.includes(condition.value)
				: String(current ?? "").includes(String(condition.value ?? ""));
		case "empty":
			return isEmptyValue(current);
		case "notEmpty":
			return !isEmptyValue(current);
		default:
			return false;
	}
}
export function evaluateVisibility(
	visibility: LowcodeVisibility | undefined,
	values: LowcodeValues,
): boolean {
	if (!visibility || !visibility.conditions.length) {
		return true;
	}
	for (const condition of visibility.conditions) {
		const matches = evaluateCondition(condition, values);
		if (visibility.match === "any" && matches) {
			return true;
		}
		if (visibility.match === "all" && !matches) {
			return false;
		}
	}

	return visibility.match === "all";
}
