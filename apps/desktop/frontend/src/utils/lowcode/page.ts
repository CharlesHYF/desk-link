/**
 * 管理页面物料、结构校验与变量求值
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import { cloneSchema, createFormSchema } from "./schema";
import { createNodeId, deduplicateIds } from "./id";
import { createMaterialRegistry } from "./registry";
import { evaluateCondition } from "./visibility";
import { importFormSchema } from "./import";
import type {
	LowcodeMaterial,
	LowcodePageSchema,
	LowcodePageNode,
	LowcodeValues,
	LowcodeProperty,
} from "@/types";
const MAX_PAGE_NODES = 10000;
const MAX_PAGE_DEPTH = 100;
const MAX_GRID_COLUMNS = 4;
const DEFINITIONS: Array<[string, string, string, Record<string, unknown>]> = [
	[
		"container",

		"容器",

		"布局",

		{
			direction: "column",
			gap: 16,
			padding: 16,
			align: "stretch",
		},
	],

	[
		"grid",

		"栅格",

		"布局",

		{
			columns: 2,
			ratios: "1,1",
			gap: 16,
		},
	],

	[
		"card",

		"卡片",

		"布局",

		{
			title: "卡片标题",
			subtitle: "副标题",
		},
	],

	[
		"tabs",

		"标签页",

		"布局",

		{
			count: 2,
		},
	],

	[
		"heading",

		"标题",

		"基础",

		{
			text: "",
			level: 2,
		},
	],

	[
		"text",

		"文本",

		"基础",

		{
			text: "",
		},
	],

	[
		"button",

		"按钮",

		"基础",

		{
			text: "按钮",
			variant: "primary",
			size: "md",
			action: "none",
			variable: "",
			actionValue: "",
		},
	],

	[
		"image",

		"图片",

		"基础",

		{
			src: "",
			alt: "活动图片",
			ratio: "16/9",
			radius: 12,
		},
	],

	[
		"tag",

		"标签",

		"基础",

		{
			text: "标签",
			variant: "primary",
		},
	],

	[
		"badge",

		"徽标",

		"基础",

		{
			text: "通知",
			value: 3,
		},
	],

	[
		"avatar",

		"头像",

		"基础",

		{
			name: "Charles",
			src: "",
			size: 40,
		},
	],

	[
		"divider",

		"分割线",

		"基础",

		{},
	],

	[
		"spacer",

		"间距",

		"基础",

		{
			height: 24,
		},
	],

	[
		"statistic",

		"统计数值",

		"数据展示",

		{
			title: "报名人数",
			value: 128,
			prefix: "",
			suffix: "人",
			delta: "+12%",
			isUp: true,
		},
	],

	[
		"table",

		"表格",

		"数据展示",

		{
			columns: [
				{
					key: "name",
					label: "名称",
				},
			],
			rows: [
				{
					id: "1",
					name: "CH UI",
				},
			],
		},
	],

	[
		"progress",

		"进度条",

		"数据展示",

		{
			value: 65,
			type: "line",
		},
	],

	[
		"descriptions",

		"描述列表",

		"数据展示",

		{
			items: [
				[
				"活动",

				"CH UI 开发者日",
			],
			],
			columns: 1,
		},
	],

	[
		"alert",

		"提示条",

		"反馈",

		{
			type: "info",
			title: "报名提示",
			content: "请填写报名信息",
		},
	],

	[
		"empty",

		"空状态",

		"反馈",

		{
			title: "暂无内容",
			description: "添加内容后显示",
		},
	],

	[
		"form",

		"表单区块",

		"表单",

		{
			schema: createFormSchema(),
		},
	],
];
const LABELS: Record<string, string> = {
	direction: "排列方向",
	gap: "间距",
	padding: "内边距",
	align: "对齐",
	columns: "列数",
	ratios: "列宽比例",
	title: "标题",
	subtitle: "副标题",
	count: "标签数量",
	text: "文字",
	level: "标题级别",
	variant: "风格",
	size: "尺寸",
	action: "点击动作",
	variable: "动作变量",
	actionValue: "动作值",
	src: "图片地址",
	alt: "替代文字",
	ratio: "宽高比",
	radius: "圆角",
	value: "数值",
	name: "名称",
	height: "高度",
	prefix: "前缀",
	suffix: "后缀",
	delta: "涨跌",
	isUp: "上涨",
	rows: "数据 JSON",
	items: "内容 JSON",
	type: "类型",
	content: "内容",
	description: "描述",
	schema: "表单 JSON",
};
export const PAGE_MATERIALS: LowcodeMaterial[] = [];
for (const [type, name, group, defaultProps] of DEFINITIONS) {
	const properties: LowcodeProperty[] = [];
	for (const [key, value] of Object.entries(defaultProps)) {
		properties.push({
			key,
			label: LABELS[key] || key,
			kind:
				typeof value === "number"
					? "number"
					: typeof value === "boolean"
						? "boolean"
						: typeof value === "object"
							? "json"
							: "text",
		});
	}
	PAGE_MATERIALS.push({
		type,
		name,
		group,
		icon: "plus",
		defaultProps,
		properties,
		isContainer: [
			"container",

			"card",

			"grid",

			"tabs",
		].includes(type),
		render(host, node, context) {
			return context.mountControl(host, node as never, context.value, context.onChange);
		},
	});
}
export const pageMaterialRegistry = createMaterialRegistry(PAGE_MATERIALS);
export function createPageSchema(): LowcodePageSchema {
	return {
		version: 1,
		variables: [],
		root: {
			id: "root",
			type: "container",
			props: {},
			children: []
		},
	};
}
export function canContainPageNode(parent: LowcodePageNode, type: string): boolean {
	if ([
		"grid-column",

		"tab-pane"
	].includes(type)) {
		return (
			(parent.type === "grid" && type === "grid-column") ||
			(parent.type === "tabs" && type === "tab-pane")
		);
	}

	return [
		"container",

		"card",

		"grid-column",

		"tab-pane"
	].includes(parent.type);
}
export function createPageNode(type: string, nodes: LowcodePageNode[]): LowcodePageNode {
	const material = pageMaterialRegistry.getMaterial(type);
	const node: LowcodePageNode = {
		id: createNodeId(nodes, "page"),
		type,
		props: cloneSchema(material?.defaultProps || {}),
	};
	if (material?.isContainer || [
		"grid-column",

		"tab-pane"
	].includes(type)) {
		node.children = [];
	}
	if (type === "grid" || type === "tabs") {
		for (let index = 0; index < 2; index += 1) {
			node.children!.push({
				id: createNodeId([
					...nodes,

					node
				], "page"),
				type: type === "grid" ? "grid-column" : "tab-pane",
				props: {
					title: `第 ${index + 1} ${type === "grid" ? "列" : "页"}`
				},
				children: [],
			});
		}
	}

	return node;
}
export function resizePageSlots(
	node: LowcodePageNode,
	count: number,
	nodes: LowcodePageNode[],
): void {
	const maximum = node.type === "grid" ? MAX_GRID_COLUMNS : 20;
	const length = Math.max(1, Math.min(maximum, Math.floor(count) || 1));
	node.children ||= [];
	while (node.children.length < length) {
		node.children.push({
			id: createNodeId(nodes, "page"),
			type: node.type === "grid" ? "grid-column" : "tab-pane",
			props: {
				title: `第 ${node.children.length + 1} ${node.type === "grid" ? "列" : "页"}`
			},
			children: [],
		});
	}
	while (node.children.length > length) {
		const removed = node.children.pop()!;
		node.children[length - 1].children!.push(...(removed.children || []));
	}
	node.props[node.type === "grid" ? "columns" : "count"] = length;
}
export function getPageVariables(schema: LowcodePageSchema): LowcodeValues {
	const values: LowcodeValues = {};
	for (const variable of schema.variables) {
		values[variable.name] = cloneSchema(variable.value);
	}

	return values;
}
export function interpolatePageText(text: unknown, values: LowcodeValues): string {
	return String(text ?? "").replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (_match, name: string) =>
		Object.hasOwn(values, name) ? String(values[name] ?? "") : "",
	);
}
export function isPageNodeVisible(node: LowcodePageNode, values: LowcodeValues): boolean {
	const condition = node.visibleWhen;
	if (condition?.operator === "gt" || condition?.operator === "lt") {
		const current = values[condition.variable];
		if (
			typeof current !== "number" ||
			typeof condition.value !== "number" ||
			!Number.isFinite(current) ||
			!Number.isFinite(condition.value)
		) {
			return false;
		}

		return condition.operator === "gt" ? current > condition.value : current < condition.value;
	}

	return (
		!node.visibleWhen ||
		evaluateCondition(
			{
				field: node.visibleWhen.variable,
				operator: node.visibleWhen.operator as Parameters<typeof evaluateCondition>[0]["operator"],
				value: node.visibleWhen.value,
			},
			values,
		)
	);
}
export function importPageSchema(text: string): {
	schema: LowcodePageSchema | null;
	message: string;
} {
	try {
		const schema = JSON.parse(text) as LowcodePageSchema;
		if (
			!schema ||
			schema.version !== 1 ||
			!Array.isArray(schema.variables) ||
			schema.root?.type !== "container" ||
			!Array.isArray(schema.root.children)
		) {
			throw new Error("页面版本或根节点无效");
		}
		const names = new Set<string>();
		for (const variable of schema.variables) {
			if (
				!variable ||
				typeof variable.name !== "string" ||
				!variable.name.trim() ||
				!Object.hasOwn(variable, "value") ||
				names.has(variable.name)
			) {
				throw new Error("变量名称无效或重复");
			}
			names.add(variable.name);
		}
		let count = 0;
		function validateNode(node: LowcodePageNode, depth: number): void {
			count += 1;
			if (count > MAX_PAGE_NODES || depth > MAX_PAGE_DEPTH) {
				throw new Error("页面节点过多或嵌套过深");
			}
			if (
				!node ||
				typeof node.id !== "string" ||
				!node.id ||
				typeof node.type !== "string" ||
				!node.props ||
				typeof node.props !== "object" ||
				Array.isArray(node.props)
			) {
				throw new Error("节点结构无效");
			}
			if (
				node.visibleWhen &&
				(typeof node.visibleWhen.variable !== "string" ||
					![
						"eq",

						"ne",

						"contains",

						"empty",

						"notEmpty",

						"gt",

						"lt",
					].includes(
						node.visibleWhen.operator,
					))
			) {
				throw new Error("显示条件无效");
			}
			if (node.type === "form" && !importFormSchema(JSON.stringify(node.props.schema)).schema) {
				throw new Error("表单结构无效");
			}
			if (node.children !== undefined) {
				if (![
					"container",

					"card",

					"grid",

					"tabs",

					"grid-column",

					"tab-pane",
				].includes(node.type)) {
					throw new Error("此物料不允许子节点");
				}
				if (!Array.isArray(node.children)) {
					throw new Error("子节点结构无效");
				}
				for (const child of node.children) {
					if (!canContainPageNode(node, child.type)) {
						throw new Error("子节点放置位置无效");
					}
					validateNode(child, depth + 1);
				}
			}
		}
		validateNode(schema.root, 0);
		const fixed = deduplicateIds([
			schema.root
		]);

		return {
			schema,
			message: fixed ? `已修复 ${fixed} 个重复 id` : "导入成功",
		};
	} catch (error) {
		return {
			schema: null,
			message: error instanceof Error ? error.message : "JSON 无效",
		};
	}
}
export function readPageDraft(key: string, fallback: LowcodePageSchema): LowcodePageSchema {
	try {
		const text = localStorage.getItem(key);

		return (text && importPageSchema(text).schema) || cloneSchema(fallback);
	} catch {
		return cloneSchema(fallback);
	}
}
export function savePageDraft(key: string, schema: LowcodePageSchema): void {
	try {
		localStorage.setItem(key, JSON.stringify(schema));
	} catch {
		return;
	}
}
