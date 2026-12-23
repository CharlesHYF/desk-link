<!--
按表示法展示陈氏节点画布或鸟足表格画布
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<Crowsfoot
		v-if="notation === 'crowsfoot'"
		ref="diagramRef"
		v-bind="props"
		@change="emit('change', $event)"
		@select="emit('select', $event)"
	/>

	<ChenView
		v-else
		ref="diagramRef"
		v-bind="props"
		@change="emit('change', $event)"
		@select="emit('select', $event)"
	/>
</template>

<script setup lang="ts">
import { ref } from "vue";

import ChenView from "./ChenView.vue";
import Crowsfoot from "./Crowsfoot.vue";

import type { DiagramExportHandle, DiagramExportOptions } from "@/utils/diagram";
import type { ErDiagramData } from "@/types/modules/erDiagram";
import type { DiagramDirection, DiagramLook } from "@/types/modules/diagram";

interface ErDiagramProps {
	data?: ErDiagramData;
	notation?: "chen" | "crowsfoot";
	direction?: DiagramDirection;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

const props = defineProps<ErDiagramProps>();
const emit = defineEmits<{
	change: [next: ErDiagramData];
	select: [ids: string[]];
}>();

const diagramRef = ref<DiagramExportHandle | null>(null);

defineExpose({
	exportPng: (options: DiagramExportOptions = {}): Promise<Blob> => {
		if (!diagramRef.value) {
			return Promise.reject(new Error("暂无可导出内容"));
		}

		return diagramRef.value.exportPng(options);
	},
});
</script>
