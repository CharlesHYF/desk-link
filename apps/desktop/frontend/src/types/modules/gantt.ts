/**
 * 甘特图组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramEdgeStyle, DiagramNodeStyle } from "@/types/modules/diagram";

export type GanttScale = "day" | "week" | "month";

export type GanttTaskKind = "task" | "group" | "milestone";

/**
 * 任务：日期为 YYYY-MM-DD，里程碑只用 start，分组任务的起止日期由子任务计算
 */
export interface GanttTask {
	id: string;
	name: string;
	start: string;
	end?: string;
	progress?: number;
	owner?: string;
	parent?: string;
	kind?: GanttTaskKind;
	color?: string;
	style?: DiagramNodeStyle;
}

/**
 * 依赖：表示 to 在 from 完成后开始
 */
export interface GanttDependency {
	id: string;
	from: string;
	to: string;
	style?: DiagramEdgeStyle;
}

export interface GanttData {
	tasks: GanttTask[];
	dependencies: GanttDependency[];
}
