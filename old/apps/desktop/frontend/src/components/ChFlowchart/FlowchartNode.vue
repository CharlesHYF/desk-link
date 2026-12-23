<!--
流程图的单个节点：形状底、排线、描边、文字与连接点，样式变量来自节点 style 字段
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="classNames"
		:data-node-id="node.id"
		:data-text-id="node.id"
		:transform="`translate(${box.x} ${box.y})`"
		:style="styleVars"
	>
		<g
			class="ch-diagram__node-body"
		>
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
				v-if="drawing.hachure"
				class="ch-diagram__shape-hachure"
				:d="drawing.hachure"
			></path>

			<path
				class="ch-diagram__shape-stroke"
				:d="drawing.stroke"
			></path>

			<text
				class="ch-diagram__text"
				:text-anchor="anchor"
			>
				<tspan
					v-for="(line, index) in block.lines"
					:key="index"
					:x="textX"
					:y="textTop + lineHeight * (index + 1 / HALF)"
				>
					{{ line }}
				</tspan>
			</text>

			<g
				v-if="ports.length"
				class="ch-diagram__ports"
			>
				<circle
					v-for="port in ports"
					:key="port.side"
					class="ch-diagram__port"
					:data-port="port.side"
					:cx="port.point.x"
					:cy="port.point.y"
					:r="PORT_RADIUS"
				></circle>
			</g>
		</g>
	</g>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { buildNodeStyleVars, buildStrokeClassNames, drawShape, getShapeContentBox, getSidePoint, getSketchFillStyle, hashSeed } from "@/utils/diagram";

import type { DiagramBox, DiagramLook, DiagramPoint, DiagramShapeKind, DiagramSide, DiagramTextBlock, FlowchartNode as FlowchartNodeItem, FlowchartShape, FlowchartTone } from "@/types";

interface FlowchartNodeProps {
	node: FlowchartNodeItem;
	box: DiagramBox;
	block: DiagramTextBlock;
	lineHeight: number;
	rank: number;
	look: DiagramLook;
	seed: number;
	isSelected: boolean;
	isEditable: boolean;
}

const SHAPE_KINDS: Record<FlowchartShape, DiagramShapeKind> = {
	start: "pill",
	end: "pill",
	process: "round-rect",
	decision: "diamond",
	io: "parallelogram",
	subprocess: "framed-rect",
	database: "cylinder",
	document: "wave-rect",
};

const PORT_SIDES: DiagramSide[] = ["top", "right", "bottom", "left"];

const PORT_RADIUS = 4.5;

const SELECTION_PADDING = 5;

const SELECTION_RADIUS = 8;

const PADDING_X = 16;

const TONES: FlowchartTone[] = ["default", "primary", "success", "warning", "danger"];

const HALF = 2;

const props = defineProps<FlowchartNodeProps>();

const kind = computed<DiagramShapeKind>(() => SHAPE_KINDS[props.node.shape]);

const tone = computed<FlowchartTone>(() => (props.node.tone && TONES.includes(props.node.tone) ? props.node.tone : "default"));

const fillStyle = computed(() => getSketchFillStyle(props.node.style || {}, tone.value !== "default"));

const drawing = computed(() => drawShape(kind.value, props.box.width, props.box.height, props.look, hashSeed(props.seed, props.node.id), {
	fillStyle: fillStyle.value,
}));

const content = computed(() => getShapeContentBox(kind.value, props.box.width, props.box.height));

const textTop = computed(() => content.value.y + (content.value.height - props.block.lines.length * props.lineHeight) / HALF);

const align = computed(() => props.node.style?.textAlign || "center");

const textX = computed(() => {
	if (align.value === "left") {
		return content.value.x + PADDING_X;
	}

	if (align.value === "right") {
		return content.value.x + content.value.width - PADDING_X;
	}

	return content.value.x + content.value.width / HALF;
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

const ports = computed(() => {
	const result: Array<{ side: DiagramSide; point: DiagramPoint }> = [];

	if (!props.isEditable) {
		return result;
	}

	const localBox = {
		x: 0,
		y: 0,
		width: props.box.width,
		height: props.box.height,
	};

	for (const side of PORT_SIDES) {
		result.push({
			side,
			point: getSidePoint(localBox, kind.value, side, 0),
		});
	}

	return result;
});

const classNames = computed(() => {
	const names = ["ch-diagram__node", `is-${props.node.shape}`, `is-tone-${tone.value}`, buildStrokeClassNames(props.node.style?.strokeWidth, props.node.style?.strokeStyle)];

	if (props.isSelected) {
		names.push("is-selected");
	}

	return names;
});

const styleVars = computed(() => ({
	"--dg-order": String(props.rank),
	...buildNodeStyleVars(props.node.style || {}, props.look),
}));
</script>
