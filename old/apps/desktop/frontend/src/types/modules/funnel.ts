/**
 * 漏斗图组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramNodeStyle } from "@/types/modules/diagram";

/**
 * 段宽方式：proportional 按数值成比例，equal 等差收窄
 */
export type FunnelShape = "proportional" | "equal";

export interface FunnelStage {
	id: string;
	label: string;
	value: number;
	color?: string;
	style?: DiagramNodeStyle;
}
