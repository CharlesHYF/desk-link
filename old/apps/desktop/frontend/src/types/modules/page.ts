/**
 * 定义页面结构、变量与搭建器事件
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
import type { LowcodeNode, LowcodeCondition } from "./lowcode";
export interface LowcodePageNode extends LowcodeNode {
	children?: LowcodePageNode[];
	visibleWhen?: {
		variable: string;
		operator: LowcodeCondition["operator"] | "gt" | "lt";
		value?: unknown;
	};
}
export interface LowcodePageSchema {
	version: 1;
	variables: Array<{ name: string; value: unknown }>;
	root: LowcodePageNode;
}
export interface LowcodePageOptions {
	value?: LowcodePageSchema;
	defaultValue?: LowcodePageSchema;
	height?: number | string;
	onChange?: (schema: LowcodePageSchema) => void;
	onSelect?: (id: string | null) => void;
}
export interface LowcodePageRendererOptions {
	schema: LowcodePageSchema;
	onAction?: (action: { type: string; variable: string; value: unknown }) => void;
}
