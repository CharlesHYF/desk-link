/**
 * 选中操作组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

export interface SelectionAction {
	id: string;
	label: string;
	icon?: string;
}

export interface SelectionActionPayload {
	text: string;
	action: SelectionAction | null;
	prompt: string;
}
