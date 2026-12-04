<!--
提供 Vue 表单渲染器组件
创建日期：2026-10-15
修改日期：2026-10-15
-->
<template>
	<div
		ref="host"
		class="ch-form-renderer"
	></div>
</template>
<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from "vue";
import { createFormRenderer } from "./renderer";
import { mountLowcodeControl } from "@/components/ChFormRenderer/adapter";
import type { LowcodeRendererOptions } from "@/types";
const props = defineProps<LowcodeRendererOptions>();
const emit = defineEmits<{
	submit: [values: Record<string, unknown>];
	reset: [];
	valuesChange: [values: Record<string, unknown>];
}>();
const host = ref<HTMLElement | null>(null);
let instance: ReturnType<typeof createFormRenderer> | null = null;
function getOptions(): LowcodeRendererOptions {
	return {
		...props,
		onSubmit(values) {
			emit("submit", values);
		},
		onReset() {
			emit("reset");
		},
		onValuesChange(values) {
			emit("valuesChange", values);
		},
	};
}
onMounted(() => {
	if (host.value) {
		instance = createFormRenderer(host.value, getOptions(), mountLowcodeControl);
	}
});
watch(
	() => props.schema,
	() => {
		instance?.update(getOptions());
	},
);
onBeforeUnmount(() => {
	instance?.destroy();
});
</script>
