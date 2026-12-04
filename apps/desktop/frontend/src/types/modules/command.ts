/**
 * 命令搜索组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

export interface CommandItem {
	id: string;
	title: string;
	group?: string;
	icon?: string;
	shortcut?: string;
	keywords?: string[];
}
