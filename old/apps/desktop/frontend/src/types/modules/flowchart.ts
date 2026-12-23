/**
 * 流程图组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

import type { DiagramArrow, DiagramEdgeStyle, DiagramNodeStyle, DiagramPoint, DiagramSide } from "@/types/modules/diagram";

/**
 * 节点形状：开始与结束为胶囊形，处理为矩形，判断为菱形，输入输出为平行四边形，子流程两侧带竖线，数据存储为圆柱，文档底边为波浪线
 */
export type FlowchartShape = "start" | "end" | "process" | "decision" | "io" | "subprocess" | "database" | "document";

export type FlowchartTone = "default" | "primary" | "success" | "warning" | "danger";

export interface FlowchartNode {
	id: string;
	shape: FlowchartShape;
	text: string;
	position?: DiagramPoint;
	tone?: FlowchartTone;
	style?: DiagramNodeStyle;
}

export interface FlowchartEdge {
	id: string;
	from: string;
	to: string;
	fromPort?: DiagramSide;
	toPort?: DiagramSide;
	controlPoints?: DiagramPoint[];
	waypoints?: DiagramPoint[];
	labelOffset?: number;
	label?: string;
	style?: DiagramEdgeStyle;
	/**
	 * 已作废：由 style.strokeStyle 替代，仍兼容读取
	 */
	dashed?: boolean;
	/**
	 * 已作废：由 style.startArrow 与 style.endArrow 替代，仍兼容读取
	 */
	arrow?: DiagramArrow;
}

export interface FlowchartData {
	nodes: FlowchartNode[];
	edges: FlowchartEdge[];
}
