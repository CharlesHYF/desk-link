/**
 * 象限图组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

export interface QuadrantAxis {
	low: string;
	high: string;
}

export interface QuadrantAxes {
	x: QuadrantAxis;
	y: QuadrantAxis;
}

import type { DiagramFontSize } from "@/types/modules/diagram";

/**
 * 数据点样式：fill 为预设色名或 #rrggbb，fontSize 控制名称字号
 */
export interface QuadrantPointStyle {
	fill?: string;
	fontSize?: DiagramFontSize;
}

/**
 * 数据点：x、y 取值 0~1，size 为 1~5 的圆点大小
 */
export interface QuadrantPoint {
	id: string;
	label: string;
	x: number;
	y: number;
	size?: number;
	color?: string;
	style?: QuadrantPointStyle;
}

/**
 * 象限图数据：quadrants 顺序为右上、左上、左下、右下
 */
export interface QuadrantData {
	axes: QuadrantAxes;
	quadrants: string[];
	points: QuadrantPoint[];
}
