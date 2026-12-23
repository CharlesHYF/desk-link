<!--
实体关系图的单条关系：命中区域、线条、两端基数标记与关系名
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="classNames"
		:data-edge-id="relation.id"
		:data-text-id="relation.id"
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
			class="ch-diagram__edge-head ch-erdiagram__marker"
			data-part="head"
			:d="drawing.head"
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

			<text class="ch-diagram__label-text">
				<tspan
					v-for="(line, index) in label.lines"
					:key="index"
					:x="0"
					:y="-label.height / HALF + LABEL_OPTIONS.lineHeight * (index + 1 / HALF)"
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
import { getLabelSize, HALF, LABEL_OPTIONS, LABEL_RADIUS } from "@/components/ChErDiagram/erUtils";

import type {
	DiagramEdgeDrawing,
	DiagramPoint,
	DiagramTextBlock,
	ErDiagramRelation,
} from "@/types";

interface ErRelationProps {
	relation: ErDiagramRelation;
	drawing: DiagramEdgeDrawing;
	label: DiagramTextBlock | null;
	labelPoint: DiagramPoint;
	order: number;
	isSelected: boolean;
	isHighlighted: boolean;
}

const props = defineProps<ErRelationProps>();

const effectiveStrokeStyle = computed(
	() =>
		(props.relation.style && props.relation.style.strokeStyle) ||
		(props.relation.identifying === false ? "dashed" : "solid"),
);

const isSolid = computed(() => effectiveStrokeStyle.value === "solid");

const labelWidth = computed(() => (props.label ? getLabelSize(props.label).width : 0));

const labelHeight = computed(() => (props.label ? getLabelSize(props.label).height : 0));

const classNames = computed(() => {
	const names = [
		"ch-diagram__edge",
		"ch-erdiagram__relation",
		buildStrokeClassNames(
			(props.relation.style && props.relation.style.strokeWidth) || undefined,
			effectiveStrokeStyle.value,
		),
	];

	if (props.isSelected) {
		names.push("is-selected");
	}

	if (props.isHighlighted) {
		names.push("is-highlighted");
	}

	return names;
});

const styleVars = computed(() => ({
	"--dg-order": String(props.order),
	...buildEdgeStyleVars(props.relation.style || {}),
}));
</script>
