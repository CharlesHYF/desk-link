<!--
思维导图的单条分支连线：点击区域与平滑曲线，线宽随层级递减
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="classNames"
		:style="styleVars"
	>
		<path
			class="ch-diagram__edge-hit"
			data-part="hit"
			:d="drawing.hit"
		></path>

		<path
			:class="['ch-diagram__edge-line', { 'is-draw': isSolid }]"
			data-part="line"
			:d="drawing.line"
			:pathLength="isSolid ? 1 : undefined"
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
import { computed } from "vue";

import { buildStrokeClassNames } from "@/utils/diagram";
import { buildEdgeVars } from "@/components/ChMindMap/mindMap";

import type { DiagramEdgeDrawing, DiagramLook } from "@/types";
import type { FlatNode } from "@/components/ChMindMap/mindMap";

interface MindMapEdgeProps {
	node: FlatNode;
	drawing: DiagramEdgeDrawing;
	look: DiagramLook;
}

const props = defineProps<MindMapEdgeProps>();

const isSolid = computed(() => !props.node.edgeStyle.strokeStyle || props.node.edgeStyle.strokeStyle === "solid");

const classNames = computed(() => [
	"ch-diagram__edge",
	buildStrokeClassNames(props.node.edgeStyle.strokeWidth, props.node.edgeStyle.strokeStyle),
]);

const styleVars = computed(() => buildEdgeVars(props.node, props.look));
</script>
