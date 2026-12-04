<!--
实体关系图的单个实体：外框、标题栏与分隔线，字段行由 ErField 单独渲染
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="classNames"
		:data-node-id="entity.id"
		:data-text-id="entity.id"
		:transform="`translate(${box.x} ${box.y})`"
		:style="styleVars"
	>
		<g class="ch-diagram__node-body">
			<rect
				v-if="isSelected"
				class="ch-diagram__selection"
				:x="-SELECTION_PADDING"
				:y="-SELECTION_PADDING"
				:width="box.width + SELECTION_PADDING * HALF"
				:height="box.height + SELECTION_PADDING * HALF"
				:rx="SELECTION_RADIUS"
			></rect>

			<path
				class="ch-diagram__shape-fill"
				:d="drawing.fill"
			></path>

			<path
				class="ch-erdiagram__header-fill"
				:d="headerPath"
			></path>

			<path
				class="ch-diagram__shape-stroke"
				:d="drawing.stroke"
			></path>

			<path
				v-if="separators"
				class="ch-erdiagram__separator"
				:d="separators"
			></path>

			<text
				class="ch-diagram__text ch-erdiagram__title"
				:text-anchor="anchor"
				:style="{ textAnchor: anchor }"
			>
				<tspan
					v-for="(line, index) in measure.title.lines"
					:key="index"
					:x="titleX"
					:y="textTop + lineHeight * (index - (measure.title.lines.length - 1) / HALF)"
				>
					{{ line }}
				</tspan>
			</text>
		</g>
	</g>
</template>

<script setup lang="ts">
import { computed } from "vue";

import {
	buildNodeStyleVars,
	buildSketchLine,
	buildStrokeClassNames,
	createRandom,
	drawShape,
	hashSeed,
} from "@/utils/diagram";
import {
	buildHeaderFill,
	ENTITY_RADIUS,
	FIELD_ROW_HEIGHT,
	getFieldFontSize,
	getTitleOptions,
	HALF,
	HEADER_HEIGHT,
	ROW_PAD_X,
	SELECTION_PADDING,
	SELECTION_RADIUS,
} from "@/components/ChErDiagram/erUtils";

import type { DiagramBox, DiagramLook, DiagramTextBlock, ErDiagramEntity } from "@/types";

interface ErEntityProps {
	entity: ErDiagramEntity;
	box: DiagramBox;
	measure: {
		title: DiagramTextBlock;
		nameBlocks: Record<string, DiagramTextBlock>;
		typeWidths: Record<string, number>;
		width: number;
		height: number;
	};
	rank: number;
	look: DiagramLook;
	seed: number;
	isSelected: boolean;
}

const props = defineProps<ErEntityProps>();

const drawing = computed(() =>
	drawShape(
		"round-rect",
		props.box.width,
		props.box.height,
		props.look,
		hashSeed(props.seed, props.entity.id),
		{
			radius: ENTITY_RADIUS,
		},
	),
);

const titleOptions = computed(() => getTitleOptions(props.entity.style || {}));

const lineHeight = computed(() => titleOptions.value.lineHeight);

const textTop = computed(() => HEADER_HEIGHT / HALF);

const align = computed(() => (props.entity.style && props.entity.style.textAlign) || "center");

const titleX = computed(() => {
	if (align.value === "left") {
		return ROW_PAD_X;
	}

	if (align.value === "right") {
		return props.box.width - ROW_PAD_X;
	}

	return props.box.width / HALF;
});

const anchor = computed(() => {
	if (align.value === "left") {
		return "start";
	}

	if (align.value === "right") {
		return "end";
	}

	return "middle";
});

const headerPath = computed(
	() =>
		`M${ENTITY_RADIUS} 0H${props.box.width - ENTITY_RADIUS}Q${props.box.width} 0 ${props.box.width} ${ENTITY_RADIUS}V${HEADER_HEIGHT}H0V${ENTITY_RADIUS}Q0 0 ${ENTITY_RADIUS} 0Z`,
);

const separators = computed(() => {
	const random = createRandom(hashSeed(props.seed, `${props.entity.id}:head`));
	const parts: string[] = [];

	if (props.look === "sketch") {
		parts.push(
			buildSketchLine(
				{
					x: 1,
					y: HEADER_HEIGHT,
				},
				{
					x: props.box.width - 1,
					y: HEADER_HEIGHT,
				},
				random,
			),
		);

		for (let index = 1; index < props.entity.fields.length; index++) {
			parts.push(
				buildSketchLine(
					{
						x: 1,
						y: HEADER_HEIGHT + index * FIELD_ROW_HEIGHT,
					},
					{
						x: props.box.width - 1,
						y: HEADER_HEIGHT + index * FIELD_ROW_HEIGHT,
					},
					random,
				),
			);
		}
	} else {
		parts.push(`M1 ${HEADER_HEIGHT}H${props.box.width - 1}`);

		for (let index = 1; index < props.entity.fields.length; index++) {
			parts.push(`M1 ${HEADER_HEIGHT + index * FIELD_ROW_HEIGHT}H${props.box.width - 1}`);
		}
	}

	return parts.join("");
});

const classNames = computed(() => {
	const names = [
		"ch-diagram__node",
		"ch-erdiagram__entity",
		buildStrokeClassNames(
			(props.entity.style && props.entity.style.strokeWidth) || undefined,
			(props.entity.style && props.entity.style.strokeStyle) || undefined,
		),
	];

	if (props.isSelected) {
		names.push("is-selected");
	}

	return names;
});

const styleVars = computed(() => {
	const style = props.entity.style || {};
	const nodeVars = buildNodeStyleVars(style, props.look);
	const vars: Record<string, string | number> = {
		"--dg-order": props.rank,
		"--dg-font-size": nodeVars["--dg-font-size"],
		"--dg-field-font-size": `${getFieldFontSize(style, props.look)}px`,
	};

	if (nodeVars["--dg-node-stroke"]) {
		vars["--dg-node-stroke"] = nodeVars["--dg-node-stroke"];
	}

	const headerFill = buildHeaderFill(style, props.look);

	if (headerFill) {
		vars["--dg-header-fill"] = headerFill;
	}

	return vars;
});
</script>
