<!--
思维导图的单个节点：中心主题、一级分支框、文字下划线节点、折叠按钮与选中框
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
				class="ch-mm-node-hit"
				x="0"
				y="0"
				:width="box.width"
				:height="box.height"
				fill="transparent"
				pointer-events="all"
			></rect>

			<rect
				v-if="isSelected"
				class="ch-diagram__selection"
				:x="-SELECTION_PADDING"
				:y="-SELECTION_PADDING"
				:width="box.width + SELECTION_PADDING * 2"
				:height="box.height + SELECTION_PADDING * 2"
				:rx="SELECTION_RADIUS"
			></rect>

			<path
				v-if="!isLeaf"
				class="ch-diagram__shape-fill"
				:d="drawing.fill"
			></path>

			<path
				v-if="drawing.hachure"
				class="ch-diagram__shape-hachure"
				:d="drawing.hachure"
			></path>

			<path
				v-if="!isLeaf"
				class="ch-diagram__shape-stroke"
				:d="drawing.stroke"
			></path>

			<text
				class="ch-diagram__text"
				text-anchor="middle"
			>
				<tspan
					v-for="(line, index) in block.lines"
					:key="index"
					:x="centerX"
					:y="textTop + lineHeight * (index + 0.5)"
				>
					{{ line }}
				</tspan>
			</text>

			<path
				v-if="isLeaf"
				class="ch-mm-underline"
				:d="underlinePath"
			></path>
		</g>

		<g
			v-if="node.hasChildren"
			class="ch-mm-collapse"
			data-diagram-ui
			:transform="`translate(${collapseX} ${collapseY})`"
			@click="emit('toggle', node.id)"
		>
			<circle
				class="ch-mm-collapse-hit"
				:r="COLLAPSE_HIT"
			></circle>

			<circle
				class="ch-mm-collapse-ring"
				:r="COLLAPSE_RADIUS"
			></circle>

			<path
				class="ch-mm-collapse-icon"
				:d="collapseIcon"
			></path>

			<text
				v-if="node.collapsed"
				class="ch-mm-collapse-count"
				:x="COLLAPSE_RADIUS + 5"
				y="0"
			>
				{{ node.hiddenCount }}
			</text>
		</g>
	</g>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { buildStrokeClassNames, drawShape, getSketchFillStyle, hashSeed } from "@/utils/diagram";
import { buildNodeVars, COLLAPSE_HIT, COLLAPSE_OFFSET, COLLAPSE_RADIUS, getTextOptions, RADIUS, SELECTION_PADDING, SELECTION_RADIUS, UNDERLINE_GAP } from "@/components/ChMindMap/mindMap";

import type { DiagramBox, DiagramLook, DiagramTextBlock } from "@/types";
import type { FlatNode } from "@/components/ChMindMap/mindMap";

interface MindMapNodeProps {
	node: FlatNode;
	box: DiagramBox;
	block: DiagramTextBlock;
	look: DiagramLook;
	seed: number;
	isSelected: boolean;
}

const props = defineProps<MindMapNodeProps>();

const emit = defineEmits<{
	toggle: [id: string];
}>();

const HALF = 2;

const isCenter = computed(() => props.node.depth === 0);

const isBranch = computed(() => props.node.depth === 1);

const isLeaf = computed(() => props.node.depth >= 2);

const lineHeight = computed(() => getTextOptions(props.node).lineHeight);

const fillStyle = computed(() => (isCenter.value ? "solid" : getSketchFillStyle(props.node.style, isBranch.value)));

const drawing = computed(() => drawShape("round-rect", props.box.width, props.box.height, props.look, hashSeed(props.seed, props.node.id), {
	fillStyle: fillStyle.value,
	radius: RADIUS,
}));

const classNames = computed(() => [
	"ch-diagram__node",
	{ "is-center": isCenter.value },
	{ "is-branch": isBranch.value },
	{ "is-leaf": isLeaf.value },
	buildStrokeClassNames(props.node.style.strokeWidth, props.node.style.strokeStyle),
	{ "is-selected": props.isSelected },
]);

const styleVars = computed(() => buildNodeVars(props.node, props.look));

const centerX = computed(() => props.box.width / HALF);

const textTop = computed(() => (props.box.height - props.block.lines.length * lineHeight.value) / HALF);

const underlinePath = computed(() => `M${centerX.value - props.block.width / HALF} ${textTop.value + props.block.lines.length * lineHeight.value + UNDERLINE_GAP} H${centerX.value + props.block.width / HALF}`);

const collapseX = computed(() => (props.node.side === "left" ? -COLLAPSE_OFFSET : props.box.width + COLLAPSE_OFFSET));

const collapseY = computed(() => props.box.height / HALF);

const collapseIcon = computed(() => (props.node.collapsed ? "M-4 0 H4 M0 -4 V4" : "M-4 0 H4"));
</script>
