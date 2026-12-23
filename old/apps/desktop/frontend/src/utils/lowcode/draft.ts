/**
 * 读取与保存浏览器中的表单草稿
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { importFormSchema } from "./import";
import { cloneSchema } from "./schema";

import type { LowcodeFormSchema } from "@/types";
export function readFormDraft(key: string, fallback: LowcodeFormSchema): LowcodeFormSchema {
	try {
		const saved = localStorage.getItem(key);
		if (saved) {
			const result = importFormSchema(saved);
			if (result.schema) {
				return result.schema;
			}
		}
	} catch {
		return cloneSchema(fallback);
	}

	return cloneSchema(fallback);
}
export function saveFormDraft(key: string, schema: LowcodeFormSchema): void {
	try {
		localStorage.setItem(key, JSON.stringify(schema));
	} catch {
		return;
	}
}
