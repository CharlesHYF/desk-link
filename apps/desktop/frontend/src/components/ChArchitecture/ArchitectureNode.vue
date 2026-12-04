<!--
架构图的单个节点：图标、名称、说明与连接点，样式变量来自节点 style 字段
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

			<g
				class="ch-architecture__icon"
				:transform="`translate(${iconX} ${iconY}) scale(${ICON_SCALE})`"
			>
				<path
					v-for="d in iconPaths"
					:key="d"
					:d="d"
				></path>
			</g>

			<text
				class="ch-diagram__text ch-architecture__name"
				:text-anchor="anchor"
			>
				<tspan
					v-for="(line, index) in nameBlock.lines"
					:key="index"
					:x="nameX"
					:y="nameTop + lineHeight * (index + 1 / HALF)"
				>
					{{ line }}
				</tspan>
			</text>

			<text
				v-if="descBlock"
				class="ch-architecture__desc"
				:text-anchor="anchor"
			>
				<tspan
					v-for="(line, index) in descBlock.lines"
					:key="index"
					:x="nameX"
					:y="descTop + descLineHeight * (index + 1 / HALF)"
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

import { buildNodeStyleVars, buildStrokeClassNames, drawShape, getSidePoint, getSketchFillStyle, hashSeed } from "@/utils/diagram";

import type { ArchitectureNode as ArchitectureNodeItem, DiagramBox, DiagramLook, DiagramPoint, DiagramSide, DiagramTextBlock } from "@/types";

interface ArchitectureNodeProps {
	node: ArchitectureNodeItem;
	box: DiagramBox;
	nameBlock: DiagramTextBlock;
	descBlock: DiagramTextBlock | null;
	iconPaths: string[];
	lineHeight: number;
	order: number;
	look: DiagramLook;
	seed: number;
	isSelected: boolean;
	isEditable: boolean;
}

const PORT_SIDES: DiagramSide[] = ["top", "right", "bottom", "left"];

const NODE_PADDING_X = 14;

const NODE_PADDING_Y = 12;

const ICON_SIZE = 22;

const ICON_GAP = 8;

const DESC_GAP = 4;

const ICON_SCALE = ICON_SIZE / 24;

const PORT_RADIUS = 4.5;

const SELECTION_PADDING = 5;

const SELECTION_RADIUS = 8;

const HALF = 2;

const props = defineProps<ArchitectureNodeProps>();

const kind = "round-rect";

const fillStyle = computed(() => getSketchFillStyle(props.node.style || {}, false));

const drawing = computed(() => drawShape(kind, props.box.width, props.box.height, props.look, hashSeed(props.seed, props.node.id), {
	fillStyle: fillStyle.value,
}));

const align = computed(() => props.node.style?.textAlign || "center");

const iconX = computed(() => (props.box.width - ICON_SIZE) / HALF);

const iconY = computed(() => NODE_PADDING_Y);

const nameTop = computed(() => NODE_PADDING_Y + ICON_SIZE + ICON_GAP);

const nameHeight = computed(() => props.nameBlock.lines.length * props.lineHeight);

const descTop = computed(() => nameTop.value + nameHeight.value + DESC_GAP);

const descLineHeight = computed(() => (props.descBlock ? props.descBlock.height / props.descBlock.lines.length : 0));

const nameX = computed(() => {
	if (align.value === "left") {
		return NODE_PADDING_X;
	}

	if (align.value === "right") {
		return props.box.width - NODE_PADDING_X;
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

const ports = computed(() => {
	const localBox = {
		x: 0,
		y: 0,
		width: props.box.width,
		height: props.box.height,
	};
	const result: Array<{ side: DiagramSide; point: DiagramPoint }> = [];

	if (!props.isEditable) {
		return result;
	}

	for (const side of PORT_SIDES) {
		result.push({
			side,
			point: getSidePoint(localBox, kind, side, 0),
		});
	}

	return result;
});

const classNames = computed(() => {
	const names = ["ch-diagram__node", buildStrokeClassNames(props.node.style?.strokeWidth, props.node.style?.strokeStyle)];

	if (props.isSelected) {
		names.push("is-selected");
	}

	return names;
});

const styleVars = computed(() => ({
	"--dg-order": String(props.order),
	...buildNodeStyleVars(props.node.style || {}, props.look),
}));
</script>
