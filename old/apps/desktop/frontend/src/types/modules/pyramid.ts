/**
 * 金字塔图组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramNodeStyle } from "@/types/modules/diagram";

export interface PyramidLevel {
	id: string;
	label: string;
	description?: string;
	color?: string;
	style?: DiagramNodeStyle;
}
