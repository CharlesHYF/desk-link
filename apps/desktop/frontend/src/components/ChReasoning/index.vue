<!--
AI 推理过程折叠面板，流式输出时自动展开并计时，结束后自动收起
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-fold"
		:class="{
			'is-open': isOpen,
		}"
	>
		<button
			type="button"
			class="ch-fold__head"
			:aria-expanded="isOpen"
			@click="isOpen = !isOpen"
		>
			<span
				class="ch-ai-icon"
				v-html="ICONS.brain"
			>
			</span>

			<span
				:class="{
					'ch-shimmer': streaming,
				}"
			>
				{{ streaming ? "思考中…" : `已思考 ${Math.max(1, elapsedSeconds)} 秒` }}
			</span>

			<span
				class="ch-fold__chev"
				v-html="ICONS.chev"
			>
			</span>
		</button>

		<div
			class="ch-fold__body"
		>
			<div
				class="ch-fold__inner"
			>
				<div
					class="ch-fold__content"
				>
					<ChMarkdown
						v-if="content"
						:content="content"
						:streaming="streaming"
					/>

					<slot
						v-else
					>
					</slot>
				</div>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from "vue";

import ChMarkdown from "@/components/ChMarkdown/index.vue";
import { ICONS } from "@/utils/icons";

interface ReasoningProps {
	streaming?: boolean;
	content?: string;
	duration?: number;
	defaultOpen?: boolean;
	autoClose?: boolean;
}

const TICK_MS = 250;

const MS_PER_SECOND = 1000;

const AUTO_CLOSE_DELAY_MS = 900;

const props = withDefaults(defineProps<ReasoningProps>(), {
	content: "",
	duration: undefined,
	autoClose: true,
});

const isOpen = ref(props.defaultOpen || props.streaming);
const elapsedSeconds = ref(props.duration ?? 0);
let startedAt = 0;
let tickTimer: ReturnType<typeof setInterval> | null = null;
let closeTimer: ReturnType<typeof setTimeout> | null = null;

watch(() => props.streaming, (isStreaming, wasStreaming) => {
	if (isStreaming) {
		startStreaming();

		return;
	}

	stopTicking();

	if (wasStreaming && props.autoClose) {
		closeTimer = setTimeout(() => {
			isOpen.value = false;
		}, AUTO_CLOSE_DELAY_MS);
	}
}, {
	immediate: true,
});

watch(() => props.duration, (value) => {
	if (value !== undefined) {
		elapsedSeconds.value = value;
	}
});

onBeforeUnmount(() => {
	stopTicking();

	if (closeTimer !== null) {
		clearTimeout(closeTimer);
	}
});

/**
 * 进入流式状态：展开面板并在未指定时长时开始计时
 */
function startStreaming(): void {
	isOpen.value = true;

	if (closeTimer !== null) {
		clearTimeout(closeTimer);
		closeTimer = null;
	}

	if (props.duration !== undefined) {
		return;
	}

	elapsedSeconds.value = 0;
	startedAt = Date.now();
	stopTicking();
	tickTimer = setInterval(() => {
		elapsedSeconds.value = Math.round((Date.now() - startedAt) / MS_PER_SECOND);
	}, TICK_MS);
}

/**
 * 停止计时
 */
function stopTicking(): void {
	if (tickTimer !== null) {
		clearInterval(tickTimer);
		tickTimer = null;
	}
}
</script>
