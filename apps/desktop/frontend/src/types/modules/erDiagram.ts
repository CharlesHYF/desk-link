/**
 * 定义实体关系图两种表示法的实体、属性与联系数据
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */

import type { DiagramEdgeStyle, DiagramNodeStyle, DiagramPoint, DiagramSide } from "@/types/modules/diagram";

/**
 * 字段键标记：主键、外键、唯一键
 */
export type ErDiagramFieldKey = "PK" | "FK" | "UK";

/**
 * 关系基数：一、零或一、多、零或多、一或多
 */
export type ErDiagramCardinality = "one" | "zero-or-one" | "many" | "zero-or-many" | "one-or-many";

export interface ErDiagramField {
	id: string;
	name: string;
	type: string;
	key?: ErDiagramFieldKey;
	nullable?: boolean;
	multivalued?: boolean;
	derived?: boolean;
	position?: DiagramPoint;
	style?: DiagramNodeStyle;
	connection?: ErConnection;
}

export interface ErDiagramEntity {
	id: string;
	name: string;
	weak?: boolean;
	fields: ErDiagramField[];
	position?: DiagramPoint;
	style?: DiagramNodeStyle;
}

export interface ErDiagramRelation {
	id: string;
	from: string;
	to: string;
	fromPort?: DiagramSide;
	toPort?: DiagramSide;
	controlPoints?: DiagramPoint[];
	waypoints?: DiagramPoint[];
	labelOffset?: number;
	fromField?: string;
	toField?: string;
	fromCardinality?: ErDiagramCardinality;
	toCardinality?: ErDiagramCardinality;
	label?: string;
	identifying?: boolean;
	position?: DiagramPoint;
	fromConnection?: ErConnection;
	toConnection?: ErConnection;
	style?: DiagramEdgeStyle & DiagramNodeStyle;
}

export interface ErDiagramData {
	entities: ErDiagramEntity[];
	relations: ErDiagramRelation[];
}

export interface ErConnection {
	fromPort?: DiagramSide;
	toPort?: DiagramSide;
	controlPoints?: DiagramPoint[];
	waypoints?: DiagramPoint[];
	labelOffset?: number;
	style?: DiagramEdgeStyle;
}
