<!--
滑块组件，拖动时实时派发 change，松手时派发不受限流影响的 commit
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-slider"
		:class="{
			'is-active': isActive,
			'is-disabled': disabled,
		}"
		:style="{
			'--pn': progress,
		}"
	>
		<div
			class="ch-slider__rail"
		>
			<div
				class="ch-slider__fill"
			>
			</div>
		</div>

		<input
			type="range"
			class="ch-slider__input"
			:min="min"
			:max="max"
			:step="step"
			:value="innerValue"
			:disabled="disabled"
			:aria-label="ariaLabel"
			@input="handleInput"
			@change="emitCommit"
			@pointerdown="isActive = true"
			@keydown="isActive = true"
			@keyup="isActive = false"
			@blur="isActive = false"
		/>

		<div
			class="ch-slider__thumb"
		>
			<span
				class="ch-slider__tip"
			>
				{{ innerValue }}
			</span>
		</div>

		<span
			v-if="isPending"
			:key="pendingKey"
			class="ch-pending"
			:style="{
				animationDuration: `${rateMs}ms`,
			}"
		>
		</span>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

import { useInnerValue, useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS } from "@/constants";

import type { RateLimitMode } from "@/types";

interface SliderProps {
	modelValue?: number;
	min?: number;
	max?: number;
	step?: number;
	disabled?: boolean;
	ariaLabel?: string;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const props = withDefaults(defineProps<SliderProps>(), {
	modelValue: 0,
	min: 0,
	max: 100,
	step: 1,
	ariaLabel: "滑块",
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	"update:modelValue": [value: number];
	change: [value: number];
	trigger: [value: number];
	commit: [value: number];
}>();

const { run, isPending, pendingKey } = useRateLimit(props);
const innerValue = useInnerValue(() => props.modelValue, 0, isPending);
const isActive = ref(false);

const progress = computed(() => {
	const span = props.max - props.min || 1;

	return Math.min(1, Math.max(0, (innerValue.value - props.min) / span));
});

onMounted(() => {
	window.addEventListener("pointerup", releaseThumb);
});

onBeforeUnmount(() => {
	window.removeEventListener("pointerup", releaseThumb);
});

/**
 * 指针抬起后取消按压态
 */
function releaseThumb(): void {
	isActive.value = false;
}

/**
 * 拖动时立即更新数值并按限流策略派发 change
 * @param event 输入事件
 */
function handleInput(event: Event): void {
	const value = Number((event.target as HTMLInputElement).value);
	innerValue.value = value;
	emit("trigger", value);
	run(() => {
		emit("update:modelValue", value);
		emit("change", value);
	});
}

/**
 * 松手提交最终值，不经过限流
 */
function emitCommit(): void {
	emit("commit", innerValue.value);
}
</script>
