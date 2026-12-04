/**
 * 思维导图组件的数据类型：根节点与可递归嵌套的子节点，附带分支侧、折叠与自由坐标
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramEdgeStyle, DiagramNodeStyle, DiagramPoint } from "@/types/modules/diagram";

export type MindMapLayout = "both" | "right";

export type MindMapSide = "left" | "right";

export interface MindMapNode {
	id: string;
	text: string;
	children?: MindMapNode[];
	collapsed?: boolean;
	position?: DiagramPoint;
	side?: MindMapSide;
	style?: DiagramNodeStyle;
	/**
	 * 到父节点的连线样式，仅对非根节点有效
	 */
	edgeStyle?: DiagramEdgeStyle;
}

export type MindMapData = MindMapNode;
