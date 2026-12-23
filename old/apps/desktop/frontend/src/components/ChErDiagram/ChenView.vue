<!--
在 Vue 生命周期中维护陈氏画布实例
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
	></div>
</template>

<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";

import { createChenErDiagram } from "./chen";

import type { ChenOptions } from "./chenModel";
import type { ErDiagramData } from "@/types/modules/erDiagram";

const props = defineProps<ChenOptions>();
const emit = defineEmits<{
	change: [next: ErDiagramData];
	select: [ids: string[]];
}>();
const rootRef = ref<HTMLElement | null>(null);
let instance: ReturnType<typeof createChenErDiagram> | null = null;

/**
 * 同步受控数据与外观，编辑事件返回父组件
 */
function getOptions(): ChenOptions {
	return {
		...props,
		onChange: (next) => emit("change", next),
		onSelect: (ids) => emit("select", ids),
	};
}

onMounted(() => {
	if (rootRef.value) {
		instance = createChenErDiagram(rootRef.value, getOptions());
	}
});
watch(
	() => [props.data, props.look, props.editable, props.direction, props.seed, props.height],
	() => {
		instance?.update(getOptions());
	},
);
onBeforeUnmount(() => {
	instance?.destroy();
});

defineExpose(useDiagramExport(rootRef, "实体关系图"));
</script>
