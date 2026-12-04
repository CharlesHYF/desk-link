/**
 * 泳道图组件的数据类型：泳道、节点与连线
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

import type { DiagramArrow, DiagramEdgeStyle, DiagramNodeStyle, DiagramPoint, DiagramSide } from "@/types/modules/diagram";

/**
 * 节点形状与流程图一致：开始与结束为胶囊形，处理为矩形，判断为菱形，输入输出为平行四边形，子流程两侧带竖线，数据存储为圆柱，文档底边为波浪线
 */
export type SwimlaneShape = "start" | "end" | "process" | "decision" | "io" | "subprocess" | "database" | "document";

export type SwimlaneTone = "default" | "primary" | "success" | "warning" | "danger";

export interface SwimlaneLane {
	id: string;
	title: string;
}

export interface SwimlaneNode {
	id: string;
	shape: SwimlaneShape;
	text: string;
	lane: string;
	position?: DiagramPoint;
	tone?: SwimlaneTone;
	style?: DiagramNodeStyle;
}

export interface SwimlaneEdge {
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

export interface SwimlaneData {
	lanes: SwimlaneLane[];
	nodes: SwimlaneNode[];
	edges: SwimlaneEdge[];
}
