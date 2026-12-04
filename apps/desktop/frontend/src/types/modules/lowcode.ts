/**
 * 定义低代码表单、物料与控件适配接口
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
export type LowcodeValues = Record<string, unknown>;
export interface LowcodeCondition {
	field: string;
	operator: "eq" | "ne" | "contains" | "empty" | "notEmpty";
	value?: unknown;
}
export interface LowcodeVisibility {
	match: "all" | "any";
	conditions: LowcodeCondition[];
}
export interface LowcodeRule {
	type: "required" | "length" | "range" | "pattern";
	min?: number;
	max?: number;
	pattern?: string;
	preset?: string;
	message?: string;
}
export interface LowcodeOption {
	label: string;
	value: string;
}
export interface LowcodeNode {
	id: string;
	type: string;
	props: Record<string, unknown>;
	children?: LowcodeNode[];
}
export interface LowcodeField extends LowcodeNode {
	name: string;
	label: string;
	span?: number;
	defaultValue?: unknown;
	help?: string;
	rules?: LowcodeRule[];
	visibleWhen?: LowcodeVisibility;
}
export interface LowcodeFormSchema {
	version: 1;
	settings: {
		labelPosition: "top" | "left";
		labelWidth?: number;
		size: "comfortable" | "compact";
		submitText: string;
		showReset: boolean;
	};
	fields: LowcodeField[];
}
export interface LowcodeProperty {
	key: string;
	label: string;
	kind: "text" | "number" | "boolean" | "options" | "json";
}
export interface LowcodeMaterial {
	type: string;
	name: string;
	icon: string;
	group: string;
	defaultProps: Record<string, unknown>;
	properties: LowcodeProperty[];
	isContainer: boolean;
	render: (
		host: HTMLElement,
		node: LowcodeNode,
		context: LowcodeRenderContext,
	) => LowcodeControlInstance;
}
export interface LowcodeControlInstance {
	update(value: unknown): void;
	destroy(): void;
}
export type LowcodeMountControl = (
	host: HTMLElement,
	field: LowcodeField,
	value: unknown,
	onChange: (value: unknown) => void,
) => LowcodeControlInstance;
export interface LowcodeRendererOptions {
	schema: LowcodeFormSchema;
	defaultValues?: LowcodeValues;
	onSubmit?: (values: LowcodeValues) => void;
	onReset?: () => void;
	onValuesChange?: (values: LowcodeValues) => void;
}
export interface LowcodeDesignerOptions {
	value?: LowcodeFormSchema;
	defaultValue?: LowcodeFormSchema;
	height?: number | string;
	onChange?: (schema: LowcodeFormSchema) => void;
	onSelect?: (id: string | null) => void;
}

export interface LowcodeRenderContext {
	value: unknown;
	onChange: (value: unknown) => void;
	mountControl: LowcodeMountControl;
}
