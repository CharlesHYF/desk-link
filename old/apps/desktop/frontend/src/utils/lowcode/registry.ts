/**
 * 定义表单物料与页面可复用的物料注册表
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { createNodeId, createFieldName } from "./id";

import type { LowcodeMaterial, LowcodeField } from "@/types";
export const LOWCODE_MATERIALS: LowcodeMaterial[] = [];
const FIELD_DEFINITIONS = [
	["input", "单行文本", "文本"],

	["textarea", "多行文本", "文本"],

	["number", "数字", "文本"],

	["password", "密码", "文本"],

	["select", "下拉选择", "选择"],

	["multi-select", "多选下拉", "选择"],

	["radio", "单选组", "选择"],

	["checkbox", "复选框组", "选择"],

	["switch", "开关", "选择"],

	["date", "日期", "高级"],

	["date-range", "日期范围", "高级"],

	["time", "时间", "高级"],

	["rating", "评分", "高级"],

	["slider", "滑块", "高级"],

	["upload", "上传", "高级"],

	["text", "说明文字", "布局"],

	["divider", "分割线", "布局"],

	["heading", "分组标题", "布局"],
];
for (const [type, name, group] of FIELD_DEFINITIONS) {
	LOWCODE_MATERIALS.push({
		type,
		name,
		group,
		icon: "plus",
		defaultProps: {},
		properties: [
			{
				key: "placeholder",
				label: "占位提示",
				kind: "text",
			},
		],
		isContainer: false,
		render(host, node, context) {
			return context.mountControl(host, node as LowcodeField, context.value, context.onChange);
		},
	});
}
export function createMaterialRegistry(materials: LowcodeMaterial[]) {
	const entries = new Map<string, LowcodeMaterial>();
	for (const material of materials) {
		entries.set(material.type, material);
	}

	return {
		getMaterial(type: string): LowcodeMaterial | undefined {
			return entries.get(type);
		},
		getMaterials(): LowcodeMaterial[] {
			return [...entries.values()];
		},
	};
}
export const formMaterialRegistry = createMaterialRegistry(LOWCODE_MATERIALS);
export function createField(type: string, fields: LowcodeField[]): LowcodeField {
	const material = formMaterialRegistry.getMaterial(type);
	const props: Record<string, unknown> = {
		...material?.defaultProps,
	};
	if (["select", "multi-select", "radio", "checkbox"].includes(type)) {
		props.options = [
			{
				label: "选项一",
				value: "option_1",
			},

			{
				label: "选项二",
				value: "option_2",
			},
		];
	}

	return {
		id: createNodeId(fields, "field"),
		type,
		name: createFieldName(fields),
		label: material?.name || type,
		props,
		span: 1,
		rules: [],
	};
}
export function isDisplayField(type: string): boolean {
	return ["text", "divider", "heading"].includes(type);
}
