<!--
甘特图的单条依赖线
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="classNames"
		:data-edge-id="dependency.id"
		:style="styleVars"
		@pointerdown="handleDown"
	>
		<path
			class="ch-diagram__edge-hit"
			data-part="hit"
			:d="drawing.hit"
		></path>

		<path
			:class="['ch-diagram__edge-line', isSolid ? 'is-draw' : '']"
			data-part="line"
			:d="drawing.line"
			:path-length="isSolid ? 1 : undefined"
		></path>

		<path
			class="ch-diagram__edge-head"
			data-part="head"
			:d="drawing.head"
		></path>

		<path
			class="ch-diagram__edge-head-fill"
			data-part="head-fill"
			:d="drawing.headFill"
		></path>
	</g>
</template>

<script setup lang="ts">
import type { DependencyDrawing } from "@/components/ChGantt/gantt-types";
import type { GanttDependency } from "@/types/modules/gantt";

const props = defineProps<{
	dependency: GanttDependency;
	drawing: DependencyDrawing;
	isSolid: boolean;
	classNames: string[];
	styleVars: Record<string, string | number>;
}>();

const emit = defineEmits<{
	depDown: [dependencyId: string, shiftKey: boolean];
}>();

/**
 * 触发依赖选择
 * @param event 指针事件
 */
function handleDown(event: PointerEvent): void {
	event.stopPropagation();

	if (event.button === 0) {
		emit("depDown", props.dependency.id, event.shiftKey);
	}
}
</script>
