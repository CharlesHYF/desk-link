/**
 * 状态图组件的数据类型：状态节点与带事件、条件、动作的转移
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

import type { DiagramEdgeStyle, DiagramNodeStyle, DiagramPoint, DiagramSide } from "@/types/modules/diagram";

/**
 * 状态类型：普通状态为圆角矩形，初始为实心圆点，终止为外环加实心圆点，选择为小菱形
 */
export type StateDiagramKind = "state" | "initial" | "final" | "choice";

export interface StateDiagramNode {
	id: string;
	kind: StateDiagramKind;
	name?: string;
	actions?: string[];
	position?: DiagramPoint;
	style?: DiagramNodeStyle;
}

export interface StateDiagramTransition {
	id: string;
	from: string;
	to: string;
	fromPort?: DiagramSide;
	toPort?: DiagramSide;
	controlPoints?: DiagramPoint[];
	waypoints?: DiagramPoint[];
	labelOffset?: number;
	event?: string;
	guard?: string;
	action?: string;
	style?: DiagramEdgeStyle;
}

export interface StateDiagramData {
	states: StateDiagramNode[];
	transitions: StateDiagramTransition[];
}
