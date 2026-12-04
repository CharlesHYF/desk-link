/**
 * 审批卡片组件的数据类型
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

export interface ApprovalOption {
	value: string;
	label: string;
}

export interface ApprovalQuestion {
	id: string;
	title: string;
	options: ApprovalOption[];
	allowCustom?: boolean;
	customPlaceholder?: string;
}

/**
 * 单题答案：选择选项时 value 为选项值，自定义回答时 custom 为输入文字
 */
export interface ApprovalAnswer {
	id: string;
	value: string | null;
	custom: string;
	skipped: boolean;
}
