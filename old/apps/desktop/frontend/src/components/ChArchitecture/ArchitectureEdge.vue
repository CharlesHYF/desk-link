<!--
架构图的单条连线：点击区域、线条、两端标记与标签，可流动
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="classNames"
		:data-edge-id="edge.id"
		:data-text-id="edge.id"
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

		<g
			v-if="label"
			class="ch-diagram__edge-label"
			data-part="label"
			:transform="`translate(${labelPoint.x} ${labelPoint.y})`"
		>
			<rect
				:x="-labelWidth / HALF"
				:y="-labelHeight / HALF"
				:width="labelWidth"
				:height="labelHeight"
				:rx="LABEL_RADIUS"
			></rect>

			<text
				class="ch-diagram__label-text"
			>
				<tspan
					v-for="(line, index) in label.lines"
					:key="index"
					:x="0"
					:y="-label.height / HALF + lineHeight * (index + 1 / HALF)"
				>
					{{ line }}
				</tspan>
			</text>
		</g>
	</g>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { buildEdgeStyleVars, buildStrokeClassNames } from "@/utils/diagram";

import type { ArchitectureEdge as ArchitectureEdgeItem, DiagramEdgeDrawing, DiagramPoint, DiagramTextBlock } from "@/types";

interface ArchitectureEdgeProps {
	edge: ArchitectureEdgeItem;
	drawing: DiagramEdgeDrawing;
	label: DiagramTextBlock | null;
	labelPoint: DiagramPoint;
	lineHeight: number;
	order: number;
	isSelected: boolean;
}

const LABEL_PADDING_X = 6;

const LABEL_PADDING_Y = 3;

const LABEL_RADIUS = 4;

const HALF = 2;

const props = defineProps<ArchitectureEdgeProps>();

const isSolid = computed(() => !props.edge.style?.strokeStyle || props.edge.style.strokeStyle === "solid");

const isAnimated = computed(() => Boolean(props.edge.animated));

const labelWidth = computed(() => (props.label ? props.label.width + LABEL_PADDING_X * HALF : 0));

const labelHeight = computed(() => (props.label ? props.label.height + LABEL_PADDING_Y * HALF : 0));

const classNames = computed(() => {
	const names = ["ch-diagram__edge", buildStrokeClassNames(props.edge.style?.strokeWidth, props.edge.style?.strokeStyle)];

	if (isAnimated.value) {
		names.push("is-animated");
	}

	if (props.isSelected) {
		names.push("is-selected");
	}

	return names;
});

const styleVars = computed(() => ({
	"--dg-order": String(props.order),
	...buildEdgeStyleVars(props.edge.style || {}),
}));
</script>
