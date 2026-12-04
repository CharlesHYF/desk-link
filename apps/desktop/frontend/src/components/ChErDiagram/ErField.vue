<!--
实体关系图的单个字段行：键标记、字段名、类型与左右连接点
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="classNames"
		:data-node-id="field.id"
		:data-text-id="field.id"
		:transform="`translate(${box.x} ${box.y})`"
		:style="styleVars"
		@mouseenter="emitHover(field.id)"
		@mouseleave="emitHover(null)"
	>
		<rect
			class="ch-erdiagram__field-bg"
			:width="box.width"
			:height="box.height"
		></rect>

		<g
			v-if="field.key"
			:class="`ch-erdiagram__key is-${field.key.toLowerCase()}`"
			:transform="`translate(${keyBadgeX} ${(box.height - KEY_BADGE_HEIGHT) / HALF})`"
		>
			<rect
				:width="KEY_BADGE_WIDTH"
				:height="KEY_BADGE_HEIGHT"
				rx="4"
			></rect>

			<text
				:x="KEY_BADGE_WIDTH / HALF"
				:y="KEY_BADGE_HEIGHT / HALF"
			>
				{{ field.key }}
			</text>
		</g>

		<text
			class="ch-diagram__text ch-erdiagram__field-name"
			text-anchor="start"
			:style="{ textAnchor: 'start' }"
		>
			<tspan
				v-for="(line, index) in nameBlock.lines"
				:key="index"
				:x="nameX"
				:y="box.height / HALF"
			>
				{{ line }}
			</tspan>
		</text>

		<text
			class="ch-erdiagram__field-type"
			text-anchor="end"
			:x="typeX"
			:y="box.height / HALF"
		>
			{{ typeText }}
		</text>

		<g
			v-if="isEditable"
			class="ch-diagram__ports"
		>
			<circle
				class="ch-diagram__port"
				data-port="left"
				:cx="0"
				:cy="box.height / HALF"
				:r="PORT_RADIUS"
			></circle>

			<circle
				class="ch-diagram__port"
				data-port="right"
				:cx="box.width"
				:cy="box.height / HALF"
				:r="PORT_RADIUS"
			></circle>
		</g>

		<rect
			v-if="isHighlighted && !isSelected"
			class="ch-erdiagram__field-ring"
			x="-2"
			y="-2"
			:width="box.width + 4"
			:height="box.height + 4"
			rx="4"
		></rect>
	</g>
</template>

<script setup lang="ts">
import { computed } from "vue";

import {
	getFieldFontSize,
	HALF,
	KEY_BADGE_HEIGHT,
	KEY_BADGE_WIDTH,
	KEY_GAP,
	PORT_RADIUS,
	ROW_PAD_X,
} from "@/components/ChErDiagram/erUtils";

import type {
	DiagramBox,
	DiagramLook,
	DiagramNodeStyle,
	DiagramTextBlock,
	ErDiagramField,
} from "@/types";

interface ErFieldProps {
	field: ErDiagramField;
	box: DiagramBox;
	nameBlock: DiagramTextBlock;
	style: DiagramNodeStyle;
	look: DiagramLook;
	isSelected: boolean;
	isEditable: boolean;
	isHighlighted: boolean;
}

const props = defineProps<ErFieldProps>();

const emit = defineEmits<{
	hover: [fieldId: string | null];
}>();

const typeText = computed(() => `${props.field.type}${props.field.nullable ? "?" : ""}`);

const keyBadgeX = ROW_PAD_X;

const nameX = computed(() => ROW_PAD_X + (props.field.key ? KEY_BADGE_WIDTH + KEY_GAP : 0));

const typeX = computed(() => props.box.width - ROW_PAD_X);

const classNames = computed(() => {
	const names = ["ch-diagram__node", "ch-erdiagram__field"];

	if (props.isSelected) {
		names.push("is-selected");
	}

	if (props.isHighlighted) {
		names.push("is-highlighted");
	}

	return names;
});

const styleVars = computed(() => ({
	"--dg-field-font-size": `${getFieldFontSize(props.style || {}, props.look)}px`,
}));

/**
 * 派发悬停字段
 * @param fieldId 字段 id
 */
function emitHover(fieldId: string | null): void {
	emit("hover", fieldId);
}
</script>
