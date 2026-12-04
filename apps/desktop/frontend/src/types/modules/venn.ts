/**
 * 韦恩图组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramStrokeStyle, DiagramStrokeWidth } from "@/types/modules/diagram";

/**
 * 集合样式：颜色为预设色名、transparent（仅背景）或 #rrggbb，填充样式只在手绘外观生效
 */
export interface VennSetStyle {
	fill?: string;
	stroke?: string;
	fillStyle?: "hachure" | "cross-hatch" | "solid";
	strokeWidth?: DiagramStrokeWidth;
	strokeStyle?: DiagramStrokeStyle;
}

export interface VennSet {
	id: string;
	label: string;
	color?: string;
	style?: VennSetStyle;
}

/**
 * 区域：sets 为区域所属集合 id，如 ["a", "b"] 表示 A 与 B 的交集
 */
export interface VennRegion {
	sets: string[];
	text: string;
}

export interface VennData {
	sets: VennSet[];
	regions: VennRegion[];
}
