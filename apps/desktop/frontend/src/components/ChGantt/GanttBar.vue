<!--
甘特图的单个任务条或里程碑，支持选择、拖动手柄与连接点
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="classNames"
		:data-node-id="view.task.id"
		:transform="`translate(${view.startX} ${yTranslate})`"
		:style="styleVars"
		@pointerdown="handleDown"
		@pointerenter="emit('hover', view.task.id)"
		@pointerleave="emit('hover', null)"
	>
		<g
			class="ch-diagram__node-body"
		>
			<rect
				v-if="isSelected"
				class="ch-diagram__selection"
				:x="selection.x"
				:y="selection.y"
				:width="selection.width"
				:height="selection.height"
				:rx="selection.rx"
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
				v-if="view.kind === 'milestone'"
				class="ch-diagram__text ch-gantt__milestone-name"
				:x="MILESTONE_SIZE + 6"
				:y="MILESTONE_SIZE / 2"
				text-anchor="start"
			>
				{{ view.name }}
			</text>

			<template
				v-else-if="view.kind === 'task'"
			>
				<rect
					v-if="progressWidth > 0"
					class="ch-gantt__bar-progress"
					x="0"
					y="0"
					:width="progressWidth"
					:height="TASK_BAR_HEIGHT"
					:rx="BAR_RADIUS"
				></rect>

				<text
					class="ch-diagram__text ch-gantt__bar-label"
					:x="width + 6"
					:y="TASK_BAR_HEIGHT / 2 - PROGRESS_LABEL_OFFSET"
					text-anchor="start"
				>
					{{ view.progress }}%
				</text>

				<g
					v-if="isEditable"
					class="ch-gantt__handles"
				>
					<rect
						class="ch-gantt__handle is-left"
						data-handle="start"
						x="-5"
						y="0"
						width="10"
						:height="TASK_BAR_HEIGHT"
						rx="2"
						@pointerdown.stop="emitDown('resize-start', $event)"
					></rect>

					<rect
						class="ch-gantt__handle is-right"
						data-handle="end"
						:x="width - 5"
						y="0"
						width="10"
						:height="TASK_BAR_HEIGHT"
						rx="2"
						@pointerdown.stop="emitDown('resize-end', $event)"
					></rect>

					<rect
						class="ch-gantt__handle is-progress"
						data-handle="progress"
						:x="progressWidth - 3"
						y="0"
						width="6"
						:height="TASK_BAR_HEIGHT"
						rx="2"
						@pointerdown.stop="emitDown('progress', $event)"
					></rect>

					<circle
						class="ch-gantt__port"
						data-port="end"
						:cx="width"
						:cy="TASK_BAR_HEIGHT / 2"
						r="5"
						@pointerdown.stop="emitDown('connect', $event)"
					></circle>
				</g>
			</template>
		</g>
	</g>
</template>

<script setup lang="ts">
import { computed } from "vue";

import type { GanttTaskView } from "@/components/ChGantt/gantt-types";

const props = defineProps<{
	view: GanttTaskView;
	drawing: {
		fill: string;
		stroke: string;
		hachure: string;
	};
	width: number;
	progressWidth: number;
	yTranslate: number;
	classNames: string[];
	styleVars: Record<string, string | number>;
	isSelected: boolean;
	isEditable: boolean;
}>();

const emit = defineEmits<{
	barDown: [taskId: string, mode: string, clientX: number, clientY: number];
	hover: [taskId: string | null];
}>();

const PROGRESS_LABEL_OFFSET = 10;

const TASK_BAR_HEIGHT = 18;

const MILESTONE_SIZE = 12;

const BAR_RADIUS = 5;

const HALF = 2;

const selection = computed(() => {
	if (props.view.kind === "milestone") {
		return {
			x: -5,
			y: -5,
			width: MILESTONE_SIZE + 10,
			height: MILESTONE_SIZE + 10,
			rx: 4,
		};
	}

	if (props.view.kind === "group") {
		return {
			x: -4,
			y: -6,
			width: props.width + 8,
			height: 20,
			rx: 4,
		};
	}

	return {
		x: -4,
		y: -4,
		width: props.width + 8,
		height: TASK_BAR_HEIGHT + 8,
		rx: BAR_RADIUS + HALF,
	};
});

/**
 * 触发任务条整体拖动
 * @param event 指针事件
 */
function handleDown(event: PointerEvent): void {
	if (event.button === 0) {
		emit("barDown", props.view.task.id, "move", event.clientX, event.clientY);
	}
}

/**
 * 触发拖动手柄或连接点
 * @param mode 拖动模式
 * @param event 指针事件
 */
function emitDown(mode: string, event: PointerEvent): void {
	if (event.button === 0) {
		emit("barDown", props.view.task.id, mode, event.clientX, event.clientY);
	}
}
</script>
