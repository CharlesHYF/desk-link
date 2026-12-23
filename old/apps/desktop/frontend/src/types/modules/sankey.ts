/**
 * 桑基图组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramEdgeStyle, DiagramNodeStyle } from "@/types/modules/diagram";

/**
 * 桑基图节点：y 为节点顶部相对图顶部的像素坐标
 */
export interface SankeyNode {
	id: string;
	label: string;
	color?: string;
	y?: number;
	style?: DiagramNodeStyle;
}

/**
 * 桑基图连线：value 为正数，颜色默认取来源节点色
 */
export interface SankeyLink {
	id: string;
	source: string;
	target: string;
	value: number;
	style?: DiagramEdgeStyle;
}

export interface SankeyData {
	nodes: SankeyNode[];
	links: SankeyLink[];
}
