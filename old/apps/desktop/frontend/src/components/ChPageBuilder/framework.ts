/**
 * 适配页面设计器的表单编辑与预览组件
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
import { h } from "vue";
import ChFormDesigner from "@/components/ChFormDesigner/index.vue";
import ChFormRenderer from "@/components/ChFormRenderer/index.vue";
import ChPageRenderer from "@/components/ChPageRenderer/index.vue";
import type { LowcodeFormSchema } from "@/types";
export function FormEditor(props: {
	value: LowcodeFormSchema;
	height: number;
	onChange: (schema: LowcodeFormSchema) => void;
}) {
	return h(ChFormDesigner, {
		modelValue: props.value,
		height: props.height,
		onChange: props.onChange,
	});
}
export const FormPreview = ChFormRenderer;
export const PagePreview = ChPageRenderer;
