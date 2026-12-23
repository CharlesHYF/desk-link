/**
 * 甘特图组件内部共享的布局与拖动类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramEdgeStyle, DiagramNodeStyle, DiagramPoint } from "@/types";
import type { GanttDependency, GanttScale, GanttTask, GanttTaskKind } from "@/types/modules/gantt";

/**
 * 规范化后的任务：日期已解析，分组范围由子任务计算
 */
export interface GanttTaskView {
	task: GanttTask;
	kind: GanttTaskKind;
	name: string;
	start: number | null;
	end: number | null;
	startValue: string;
	endValue: string;
	progress: number;
	owner: string;
	parent: string | null;
	depth: number;
	style: DiagramNodeStyle;
	color: string | null;
	days: number | null;
	hasConflict: boolean;
	rowIndex: number;
	startX: number;
	endX: number;
	centerY: number;
}

export interface AxisCell {
	left: number;
	width: number;
	label: string;
	isWeekend: boolean;
}

export interface AxisLayout {
	topCells: AxisCell[];
	bottomCells: AxisCell[];
}

export interface GanttLayout {
	rows: GanttTaskView[];
	viewById: Record<string, GanttTaskView>;
	axisStart: number;
	axisEnd: number;
	totalDays: number;
	timelineWidth: number;
	rowsHeight: number;
	scale: GanttScale;
	axis: AxisLayout;
}

export interface DragState {
	mode: "move" | "resize-start" | "resize-end" | "progress" | "connect" | "reorder";
	taskId: string;
	startClientX: number;
	startClientY: number;
	currentClientX: number;
	currentClientY: number;
}

export interface BarDrawing {
	fill: string;
	stroke: string;
	hachure: string;
}

export interface DependencyDrawing {
	line: string;
	head: string;
	headFill: string;
	hit: string;
}

/**
 * 依赖线的两个端点
 */
export interface DependencyEndpoints {
	from: DiagramPoint;
	to: DiagramPoint;
}

/**
 * 依赖线的样式与端点
 */
export interface DependencyRender {
	dependency: GanttDependency;
	from: DiagramPoint;
	to: DiagramPoint;
	style: DiagramEdgeStyle;
}
