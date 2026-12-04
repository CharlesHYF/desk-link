<!--
显示阶段旅程、情绪曲线与触点表格的 Vue 组件
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		class="ch-diagram ch-journey"
	></div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import { createJourney } from "@/components/ChJourney/journey";

import type { JourneyOptions } from "@/components/ChJourney/journey";
import type { JourneyData } from "@/types";

const props = defineProps<JourneyOptions>();
const emit = defineEmits<{
	change: [next: JourneyData];
	select: [ids: string[]];
}>();
const rootRef = ref<HTMLElement | null>(null);
let instance: ReturnType<typeof createJourney> | null = null;

onMounted(() => {
	if (rootRef.value) {
		instance = createJourney(rootRef.value, buildOptions());
	}
});

onBeforeUnmount(() => {
	instance?.destroy();
});

watch(
	() => [props.data, props.look, props.editable, props.seed, props.height],
	() => {
		instance?.update(buildOptions());
	},
);

/**
 * 组装旅程图参数并转发变更和选择事件
 */
function buildOptions(): JourneyOptions {
	return {
		...props,
		onChange: (next) => emit("change", next),
		onSelect: (ids) => emit("select", ids),
	};
}

defineExpose(useDiagramExport(rootRef, "旅程图"));
</script>
