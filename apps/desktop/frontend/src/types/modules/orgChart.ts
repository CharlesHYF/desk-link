/**
 * 组织结构图组件的数据类型：根节点带可递归的上下级关系
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramNodeStyle, DiagramPoint } from "@/types/modules/diagram";

export interface OrgChartNode {
	id: string;
	name: string;
	title?: string;
	avatar?: string;
	department?: string;
	color?: string;
	children?: OrgChartNode[];
	collapsed?: boolean;
	position?: DiagramPoint;
	style?: DiagramNodeStyle;
}

export type OrgChartData = OrgChartNode;
