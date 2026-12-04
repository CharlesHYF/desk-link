/**
 * 旅程图的阶段、步骤、评分与底部行数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */
import type { DiagramNodeStyle } from "@/types/modules/diagram";

export interface JourneyStage {
	id: string;
	label: string;
	color?: string;
	style?: DiagramNodeStyle;
}

export interface JourneyStep {
	id: string;
	stage: string;
	label: string;
	score: number;
	cells?: Record<string, string>;
	style?: DiagramNodeStyle;
}

export interface JourneyRow {
	id: string;
	label: string;
}

export interface JourneyData {
	stages: JourneyStage[];
	steps: JourneyStep[];
	rows?: JourneyRow[];
}
