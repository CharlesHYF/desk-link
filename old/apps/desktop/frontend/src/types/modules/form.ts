/**
 * 表单与防抖节流分区使用的类型定义
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

export interface PermissionItem {
	key: string;
	label: string;
	isOn: boolean;
}

export interface RateCounter {
	raw: number;
	fired: number;
}

export type ButtonVariant = "primary" | "secondary" | "soft" | "ghost" | "danger";

export type TreeSelectKey = string | number;

export type TreeSelectValue = TreeSelectKey | TreeSelectKey[] | null;

export type TreeSelectState = "selected" | "partial" | "none";

export interface TreeSelectOption {
	value: TreeSelectKey;
	label: string;
	disabled?: boolean;
	open?: boolean;
	children?: TreeSelectOption[];
}
