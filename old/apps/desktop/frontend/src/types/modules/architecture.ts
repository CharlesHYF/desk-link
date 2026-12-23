/**
 * 架构图组件的数据类型：分组、带图标的节点与连线
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

import type { DiagramEdgeStyle, DiagramNodeStyle, DiagramPoint, DiagramSide } from "./diagram";

export interface ArchitectureGroup {
	id: string;
	title: string;
	parent?: string;
	position?: DiagramPoint;
	size?: {
		width: number;
		height: number;
	};
}

export interface ArchitectureNode {
	id: string;
	name: string;
	icon: string;
	description?: string;
	group?: string;
	position?: DiagramPoint;
	style?: DiagramNodeStyle;
}

export interface ArchitectureEdge {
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
	 * 已作废：双向箭头由 style.startArrow 与 style.endArrow 替代，仍兼容读取
	 */
	bidirectional?: boolean;
	/**
	 * 虚线沿方向流动，表示数据流；动效关闭时静止
	 */
	animated?: boolean;
}

export interface ArchitectureData {
	groups: ArchitectureGroup[];
	nodes: ArchitectureNode[];
	edges: ArchitectureEdge[];
}
