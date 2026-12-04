<!--
状态图的单个状态节点：普通状态带状态名、分隔线与动作，初始为实心圆点，终止为外环加实心圆点，选择为小菱形
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="classNames"
		:data-node-id="node.id"
		:data-text-id="node.kind === 'state' ? node.id : undefined"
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

			<template
				v-if="node.kind === 'state'"
			>
				<text
					class="ch-diagram__text"
					:text-anchor="anchor"
				>
					<tspan
						v-for="(line, index) in nameBlock.lines"
						:key="index"
						:x="textX"
						:y="nameTop + nameLineHeight * (index + 1 / HALF)"
					>
						{{ line }}
					</tspan>
				</text>

				<path
					v-if="divider"
					class="ch-diagram__state-divider"
					:d="divider"
				></path>

				<text
					v-if="actionLines.length"
					class="ch-diagram__state-action"
					:text-anchor="anchor"
				>
					<tspan
						v-for="(line, index) in actionLines"
						:key="index"
						:x="textX"
						:y="line.y"
					>
						{{ line.text }}
					</tspan>
				</text>
			</template>

			<g
				v-if="node.kind === 'final' && dotDrawing"
				class="ch-diagram__state-final-dot"
				:transform="`translate(${(box.width - FINAL_DOT_SIZE) / HALF} ${(box.height - FINAL_DOT_SIZE) / HALF})`"
			>
				<path
					class="ch-diagram__shape-fill"
					:d="dotDrawing.fill"
				></path>

				<path
					class="ch-diagram__shape-stroke"
					:d="dotDrawing.stroke"
				></path>
			</g>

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

import { buildNodeStyleVars, buildSketchLine, buildStrokeClassNames, createRandom, drawShape, getSidePoint, getSketchFillStyle, hashSeed } from "@/utils/diagram";

import type { DiagramBox, DiagramLook, DiagramPoint, DiagramShapeKind, DiagramSide, DiagramTextBlock, StateDiagramKind, StateDiagramNode as StateDiagramNodeItem } from "@/types";

interface StateDiagramNodeProps {
	node: StateDiagramNodeItem;
	box: DiagramBox;
	nameBlock: DiagramTextBlock;
	actionBlocks: DiagramTextBlock[];
	nameLineHeight: number;
	rank: number;
	look: DiagramLook;
	seed: number;
	isSelected: boolean;
	isEditable: boolean;
	isActive: boolean;
}

const SHAPE_KINDS: Record<StateDiagramKind, DiagramShapeKind> = {
	state: "round-rect",
	initial: "ellipse",
	final: "ellipse",
	choice: "diamond",
};

const PORT_SIDES: DiagramSide[] = ["top", "right", "bottom", "left"];

const ACTION_LINE_HEIGHT = 17;

const PADDING_X = 16;

const PADDING_Y = 10;

const DIVIDER_GAP = 8;

const FINAL_DOT_SIZE = 12;

const PORT_RADIUS = 4.5;

const SELECTION_PADDING = 5;

const SELECTION_RADIUS = 8;

const HALF = 2;

const props = defineProps<StateDiagramNodeProps>();

const kind = computed<DiagramShapeKind>(() => SHAPE_KINDS[props.node.kind]);

const fillStyle = computed(() => getSketchFillStyle(props.node.style || {}, false));

const drawing = computed(() => drawShape(kind.value, props.box.width, props.box.height, props.look, hashSeed(props.seed, props.node.id), {
	fillStyle: fillStyle.value,
}));

const dotDrawing = computed(() => (props.node.kind === "final" ? drawShape("ellipse", FINAL_DOT_SIZE, FINAL_DOT_SIZE, props.look, hashSeed(props.seed, `${props.node.id}:dot`), {
	fillStyle: "solid",
}) : null));

const align = computed(() => props.node.style?.textAlign || "center");

const textX = computed(() => {
	if (align.value === "center") {
		return props.box.width / HALF;
	}

	if (align.value === "right") {
		return props.box.width - PADDING_X;
	}

	return PADDING_X;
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

const nameTop = PADDING_Y;

const dividerY = computed(() => nameTop + props.nameBlock.height + DIVIDER_GAP);

const actionTop = computed(() => dividerY.value + DIVIDER_GAP);

const actionLines = computed(() => {
	const result: Array<{ text: string; y: number }> = [];
	let cursorY = actionTop.value;

	for (const block of props.actionBlocks) {
		for (let index = 0; index < block.lines.length; index++) {
			result.push({
				text: block.lines[index],
				y: cursorY + ACTION_LINE_HEIGHT * (index + 1 / HALF),
			});
		}

		cursorY += block.height;
	}

	return result;
});

const divider = computed(() => {
	if (props.node.kind !== "state" || props.actionBlocks.length === 0) {
		return "";
	}

	const from = {
		x: PADDING_X,
		y: dividerY.value,
	};
	const to = {
		x: props.box.width - PADDING_X,
		y: dividerY.value,
	};

	if (props.look === "sketch") {
		return buildSketchLine(from, to, createRandom(hashSeed(props.seed, `${props.node.id}:divider`)));
	}

	return `M${from.x} ${from.y}L${to.x} ${to.y}`;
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
	const names = ["ch-diagram__node", `is-${props.node.kind}`, "is-tone-default", buildStrokeClassNames(props.node.style?.strokeWidth, props.node.style?.strokeStyle)];

	if (props.isSelected) {
		names.push("is-selected");
	}

	if (props.isActive) {
		names.push("is-active");
	}

	return names;
});

const styleVars = computed(() => ({
	"--dg-order": String(props.rank),
	...buildNodeStyleVars(props.node.style || {}, props.look),
}));
</script>
