/**
 * 工作流组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

export type WorkflowJoiner = "and" | "or";

/**
 * 节点左上角相对画布左上角的像素坐标
 */
export interface WorkflowPosition {
	x: number;
	y: number;
}

export interface WorkflowOption {
	label: string;
	hint?: string;
}

export interface WorkflowRow {
	id: string;
	joiner?: WorkflowJoiner;
	subject: string;
	field: string;
	fieldOptions: WorkflowOption[];
	operator: string;
	value: string;
	valueOptions: WorkflowOption[];
	valueColor?: string;
}

export interface WorkflowTriggerNode {
	id: string;
	type: "trigger";
	position?: WorkflowPosition;
	label: string;
	title: string;
	description?: string;
	icon?: string;
}

export interface WorkflowConditionNode {
	id: string;
	type: "condition";
	position?: WorkflowPosition;
	label: string;
	rows?: WorkflowRow[];
}

export type WorkflowNode = WorkflowTriggerNode | WorkflowConditionNode;
