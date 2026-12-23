/**
 * 差异表格组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

export type DiffTableChange = "removed" | "added" | "modified" | "none";

export interface DiffTableTag {
	text: string;
	// 标签前色点的颜色
	color?: string;
}

export type DiffTableCellValue = string | DiffTableTag;

export interface DiffTableColumn {
	key: string;
	title: string;
	// 标签列的值为带色点的标签
	type?: "tag";
}

export interface DiffTableRow {
	id: string;
	change: DiffTableChange;
	// 当前值，按列 key 读取
	cells: Record<string, DiffTableCellValue>;
	// 修改行的旧值，只需写被修改的列
	before?: Record<string, DiffTableCellValue>;
}
