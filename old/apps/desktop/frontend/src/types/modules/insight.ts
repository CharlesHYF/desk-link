/**
 * 洞察卡片组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

export type InsightTrend = "up" | "down";

export interface InsightTextSegment {
	type: "text";
	text: string;
}

export interface InsightMentionSegment {
	type: "mention";
	text: string;
	color: string;
}

export interface InsightDeltaSegment {
	type: "delta";
	text: string;
	trend: InsightTrend;
}

export type InsightSegment = InsightTextSegment | InsightMentionSegment | InsightDeltaSegment;

export interface InsightMetric {
	label: string;
	color: string;
	change: string;
	amount: string;
	trend: InsightTrend;
}

export interface InsightSeries {
	label: string;
	color: string;
	points: number[];
}

export interface InsightItem {
	id: string;
	summary: InsightSegment[];
	metrics: InsightMetric[];
	series: InsightSeries[];
	question?: string;
}
