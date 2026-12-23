/**
 * 校验导入结构并保留当前表单的错误信息
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { cloneSchema } from "./schema";
import { deduplicateIds } from "./id";

import type { LowcodeFormSchema } from "@/types";
const MAX_IMPORT_FIELDS = 10000;
export function importFormSchema(source: string): {
	schema: LowcodeFormSchema | null;
	message: string;
} {
	let parsed: unknown;
	try {
		parsed = JSON.parse(source);
	} catch {
		return {
			schema: null,
			message: "JSON 解析失败",
		};
	}
	if (!parsed || typeof parsed !== "object") {
		return {
			schema: null,
			message: "表单必须是对象",
		};
	}
	const candidate = parsed as LowcodeFormSchema;
	if (candidate.version !== 1) {
		return {
			schema: null,
			message: "不支持的 version，仅支持 1",
		};
	}
	if (
		!Array.isArray(candidate.fields) ||
		candidate.fields.length > MAX_IMPORT_FIELDS ||
		!candidate.settings ||
		typeof candidate.settings !== "object"
	) {
		return {
			schema: null,
			message: "缺少有效的 fields 或 settings",
		};
	}
	if (
		!["top", "left"].includes(candidate.settings.labelPosition) ||
		!["comfortable", "compact"].includes(candidate.settings.size) ||
		typeof candidate.settings.submitText !== "string" ||
		typeof candidate.settings.showReset !== "boolean"
	) {
		return {
			schema: null,
			message: "表单设置格式错误",
		};
	}

	for (const field of candidate.fields) {
		if (
			!field ||
			typeof field !== "object" ||
			typeof field.id !== "string" ||
			typeof field.type !== "string" ||
			typeof field.name !== "string" ||
			typeof field.label !== "string" ||
			!field.props ||
			typeof field.props !== "object" ||
			Array.isArray(field.props)
		) {
			return {
				schema: null,
				message: "字段必须包含 id、type、name、label 与 props",
			};
		}
		if (field.children !== undefined) {
			return {
				schema: null,
				message: "表单字段不支持 children",
			};
		}
		if (field.span !== undefined && ![1, 1 / 2, 1 / 3, 2 / 3].includes(field.span)) {
			return {
				schema: null,
				message: "字段 span 不受支持",
			};
		}
		if (field.rules !== undefined) {
			if (!Array.isArray(field.rules)) {
				return {
					schema: null,
					message: "rules 必须是数组",
				};
			}
			for (const rule of field.rules) {
				if (!rule || !["required", "length", "range", "pattern"].includes(rule.type)) {
					return {
						schema: null,
						message: "未知校验规则",
					};
				}
			}
		}
		if (
			field.visibleWhen &&
			(!["all", "any"].includes(field.visibleWhen.match) ||
				!Array.isArray(field.visibleWhen.conditions))
		) {
			return {
				schema: null,
				message: "联动条件格式错误",
			};
		}
		if (field.visibleWhen) {
			for (const condition of field.visibleWhen.conditions) {
				if (
					!condition ||
					typeof condition.field !== "string" ||
					!["eq", "ne", "contains", "empty", "notEmpty"].includes(condition.operator)
				) {
					return {
						schema: null,
						message: "联动条件运算符错误",
					};
				}
			}
		}
		if (field.props.options !== undefined) {
			if (!Array.isArray(field.props.options)) {
				return {
					schema: null,
					message: "options 必须是数组",
				};
			}
			for (const option of field.props.options) {
				if (!option || typeof option.label !== "string" || typeof option.value !== "string") {
					return {
						schema: null,
						message: "选项必须包含文字与值",
					};
				}
			}
		}
	}
	const schema = cloneSchema(candidate);
	const count = deduplicateIds(schema.fields);

	return {
		schema,
		message: count ? `已重新生成 ${count} 个重复 id` : "导入成功",
	};
}
