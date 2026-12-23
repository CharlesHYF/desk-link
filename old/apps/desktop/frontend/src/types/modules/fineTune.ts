/**
 * 属性微调卡片组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

export type FineTuneLayout = "row" | "column" | "grid";

export type FineTuneNumberField = "width" | "height" | "radius" | "opacity";

export interface FineTuneValue {
	layout: FineTuneLayout;
	width: number;
	height: number;
	radius: number;
	opacity: number;
	type: string;
}

export interface FineTuneTypeOption {
	value: string;
	label: string;
}
