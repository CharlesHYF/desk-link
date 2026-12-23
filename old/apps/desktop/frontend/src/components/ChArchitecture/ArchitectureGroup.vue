<!--
架构图的分组：浅底圆角虚线框与标题
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="['ch-architecture__group', { 'is-selected': isSelected }]"
		:data-node-id="group.id"
		:data-text-id="group.id"
		:transform="`translate(${box.x} ${box.y})`"
	>
		<g
			class="ch-architecture__group-body"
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
				class="ch-architecture__group-fill"
				:d="drawing.fill"
			></path>

			<path
				class="ch-architecture__group-stroke"
				:d="drawing.stroke"
			></path>

			<text
				class="ch-architecture__group-title"
				:x="GROUP_PADDING"
				:y="GROUP_PADDING + GROUP_TITLE_HEIGHT / HALF"
			>
				{{ group.title }}
			</text>
		</g>
	</g>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { drawShape, hashSeed } from "@/utils/diagram";

import type { ArchitectureGroup as ArchitectureGroupItem, DiagramBox, DiagramLook } from "@/types";

interface ArchitectureGroupProps {
	group: ArchitectureGroupItem;
	box: DiagramBox;
	look: DiagramLook;
	seed: number;
	isSelected: boolean;
}

const GROUP_PADDING = 16;

const GROUP_TITLE_HEIGHT = 24;

const SELECTION_PADDING = 5;

const SELECTION_RADIUS = 8;

const HALF = 2;

const props = defineProps<ArchitectureGroupProps>();

const drawing = computed(() => drawShape("round-rect", props.box.width, props.box.height, props.look, hashSeed(props.seed, props.group.id), {}));
</script>
