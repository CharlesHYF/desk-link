<!--
安装或卸载任务的进度列表，逐项执行并可在指定任务失败
创建日期：2026-12-04
修改日期：2026-12-04
-->
<template>
	<div
		class="tasks"
	>
		<ChProgress
			:value="overallPercent"
			:status="progressStatus"
		/>

		<TransitionGroup
			name="desk-list"
			tag="ol"
			class="tasks__list"
			appear
		>
			<li
				v-for="(task, index) in tasks"
				:key="task.id"
				class="tasks__item"
				:class="`is-${taskStatus(index)}`"
				:style="{
					transitionDelay: `${index * 40}ms`,
				}"
			>
				<span
					class="tasks__mark"
				>
					<Transition
						name="desk-swap"
						mode="out-in"
					>
						<ChSpinner
							v-if="taskStatus(index) === 'running'"
							key="running"
							:size="14"
						/>

						<span
							v-else
							:key="taskStatus(index)"
							class="tasks__icon"
							v-html="STATUS_ICON[taskStatus(index)]"
						>
						</span>
					</Transition>
				</span>

				<div
					class="tasks__text"
				>
					<span>
						{{ task.title }}
					</span>

					<span
						class="desk-faint desk-mono"
					>
						{{ task.detail }}
					</span>
				</div>
			</li>
		</TransitionGroup>
	</div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from "vue";

import { INSTALL_TICK_MS } from "@/constants";
import { ICONS } from "@/utils/icons";

import type { InstallTask } from "@/types";

type TaskStatus = "pending" | "running" | "done" | "failed";

interface TaskProgressProps {
	tasks: InstallTask[];
	runKey: number;
	failTaskId?: string;
}

const STATUS_ICON: Record<TaskStatus, string> = {
	pending: "",
	running: "",
	done: ICONS.check,
	failed: ICONS.x,
};

const TICKS_PER_TASK = 8;

const props = withDefaults(defineProps<TaskProgressProps>(), {
	failTaskId: "",
});

const emit = defineEmits<{
	done: [];
	failed: [task: InstallTask];
}>();

const tick = ref(0);

const failedIndex = ref(-1);

let timer: ReturnType<typeof setInterval> | null = null;

const activeIndex = computed(() => Math.floor(tick.value / TICKS_PER_TASK));

const overallPercent = computed(() => Math.min(100, Math.round(tick.value / (props.tasks.length * TICKS_PER_TASK) * 100)));

const progressStatus = computed(() => {
	if (failedIndex.value >= 0) {
		return "danger";
	}

	return overallPercent.value >= 100 ? "success" : "";
});

watch(() => props.runKey, start, {
	immediate: true,
});

onUnmounted(stop);

/**
 * 停止计时器
 */
function stop(): void {
	if (timer) {
		clearInterval(timer);
		timer = null;
	}
}

/**
 * 从头开始执行任务
 */
function start(): void {
	stop();
	tick.value = 0;
	failedIndex.value = -1;
	timer = setInterval(() => {
		const current = props.tasks[activeIndex.value];

		if (current && current.id === props.failTaskId && tick.value % TICKS_PER_TASK === TICKS_PER_TASK - 2) {
			failedIndex.value = activeIndex.value;
			stop();
			emit("failed", current);

			return;
		}

		tick.value++;

		if (activeIndex.value >= props.tasks.length) {
			stop();
			emit("done");
		}
	}, INSTALL_TICK_MS);
}

/**
 * 计算单个任务的状态
 * @param index 任务下标
 */
function taskStatus(index: number): TaskStatus {
	if (index === failedIndex.value) {
		return "failed";
	}

	if (index < activeIndex.value) {
		return "done";
	}

	if (index === activeIndex.value && failedIndex.value < 0) {
		return "running";
	}

	return "pending";
}
</script>

<style scoped>
.tasks {
	display: grid;
	gap: 14px;
}

.tasks__list {
	display: grid;
	gap: 6px;
	margin: 0;
	padding: 0;
	list-style: none;
}

.tasks__item {
	display: flex;
	align-items: center;
	gap: 10px;
	transition: opacity var(--desk-d) var(--desk-ease);
}

.tasks__item.is-pending {
	opacity: 0.45;
}

.tasks__mark {
	display: flex;
	align-items: center;
	justify-content: center;
	width: 20px;
	height: 20px;
	border: 1.5px solid var(--ch-border-strong);
	border-radius: 50%;
	transition:
		background var(--desk-d) var(--desk-ease),
		border-color var(--desk-d) var(--desk-ease);
}

.tasks__item.is-done .tasks__mark {
	border-color: var(--ch-success);
	background: var(--ch-success);
	color: var(--ch-on-primary);
}

.tasks__item.is-failed .tasks__mark {
	border-color: var(--ch-danger);
	background: var(--ch-danger);
	color: var(--ch-on-primary);
}

.tasks__icon {
	display: flex;
}

.tasks__icon :deep(svg) {
	width: 11px;
	height: 11px;
}

.tasks__text {
	display: grid;
	gap: 1px;
	font-size: 13px;
}
</style>
