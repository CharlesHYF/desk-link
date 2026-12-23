/**
 * 表格与折叠面板组件使用的类型定义
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */
import type { InjectionKey } from "vue";

export type CollapseName = string | number;

export interface CollapseContext {
	isOpen: (name: CollapseName) => boolean;
	toggle: (name: CollapseName) => void;
}

export type SortOrder = "asc" | "desc" | null;

export interface SortState {
	key: string | null;
	order: SortOrder;
}

export type DisplayTagType = "default" | "primary" | "success" | "warning" | "danger";

export interface DisplayTag {
	id: number;
	label: string;
	type: DisplayTagType;
}

export interface DisplayFaq {
	name: string;
	title: string;
	content: string;
}

export const COLLAPSE_CONTEXT_KEY: InjectionKey<CollapseContext> = Symbol("ch-collapse");
