/**
 * 建议卡片组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

export type RecommendationConfidence = "high" | "medium" | "low";

export type RecommendationStatus = "pending" | "loading" | "accepted";

export type RecommendationAlternativeStatusType = "warning" | "muted";

export interface RecommendationTextSegment {
	type: "text";
	text: string;
}

/**
 * 实体标签片段，color 为首字母头像的底色
 */
export interface RecommendationEntitySegment {
	type: "entity";
	text: string;
	color?: string;
}

export interface RecommendationValueSegment {
	type: "value";
	text: string;
}

export type RecommendationSegment = RecommendationTextSegment | RecommendationEntitySegment | RecommendationValueSegment;

export interface RecommendationAlternative {
	id: string;
	title: string;
	status?: string;
	statusType?: RecommendationAlternativeStatusType;
}
