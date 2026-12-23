/**
 * 上下文卡片组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

export interface ContextSource {
	name: string;
	type: string;
}

export interface ContextChunk {
	id: string;
	title: string;
	content: string;
	source: ContextSource;
	characters?: number;
}
