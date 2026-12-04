<!--
数字计数器，数字滚动切换，长按按钮连续增减，可对变更事件限流
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-stepper"
		:class="{
			'is-disabled': disabled,
		}"
		tabindex="0"
		role="spinbutton"
		:aria-valuenow="innerValue"
		:aria-valuemin="Number.isFinite(min) ? min : undefined"
		:aria-valuemax="Number.isFinite(max) ? max : undefined"
		@keydown="handleKeydown"
	>
		<button
			type="button"
			class="ch-stepper__btn"
			tabindex="-1"
			aria-label="减少"
			:disabled="disabled || innerValue <= min"
			@pointerdown.prevent="startPress(-1)"
			@pointerup="stopPress"
			@pointerleave="stopPress"
			@pointercancel="stopPress"
			v-html="ICONS.minus"
		>
		</button>

		<span
			class="ch-stepper__val"
		>
			<Transition
				:name="`ch-roll-${direction}`"
			>
				<span
					:key="innerValue"
				>
					{{ innerValue }}
				</span>
			</Transition>
		</span>

		<button
			type="button"
			class="ch-stepper__btn"
			tabindex="-1"
			aria-label="增加"
			:disabled="disabled || innerValue >= max"
			@pointerdown.prevent="startPress(1)"
			@pointerup="stopPress"
			@pointerleave="stopPress"
			@pointercancel="stopPress"
			v-html="ICONS.plus"
		>
		</button>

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
import { onBeforeUnmount, ref } from "vue";

import { useInnerValue, useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS } from "@/constants";
import { ICONS } from "@/utils/icons";

import type { RateLimitMode } from "@/types";

interface StepperProps {
	modelValue?: number;
	min?: number;
	max?: number;
	step?: number;
	disabled?: boolean;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const HOLD_DELAY_MS = 420;

const REPEAT_INTERVAL_MS = 80;

const VALUE_PRECISION = 6;

const props = withDefaults(defineProps<StepperProps>(), {
	modelValue: 0,
	min: Number.NEGATIVE_INFINITY,
	max: Number.POSITIVE_INFINITY,
	step: 1,
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	"update:modelValue": [value: number];
	change: [value: number];
	trigger: [value: number];
}>();

const { run, isPending, pendingKey } = useRateLimit(props);
const innerValue = useInnerValue(() => props.modelValue, 0, isPending);
const direction = ref<"up" | "down">("up");
let holdTimer: ReturnType<typeof setTimeout> | null = null;
let repeatTimer: ReturnType<typeof setInterval> | null = null;

onBeforeUnmount(() => {
	stopPress();
});

/**
 * 设置新值并限制在范围内，值未变化时返回 false
 * @param rawValue 目标值
 */
function updateValue(rawValue: number): boolean {
	const value = Math.min(props.max, Math.max(props.min, Number(rawValue.toFixed(VALUE_PRECISION))));

	if (value === innerValue.value) {
		return false;
	}

	direction.value = value > innerValue.value ? "up" : "down";
	innerValue.value = value;
	emit("trigger", value);
	run(() => {
		emit("update:modelValue", value);
		emit("change", value);
	});

	return true;
}

/**
 * 停止长按连续增减
 */
function stopPress(): void {
	if (holdTimer !== null) {
		clearTimeout(holdTimer);
		holdTimer = null;
	}

	if (repeatTimer !== null) {
		clearInterval(repeatTimer);
		repeatTimer = null;
	}
}

/**
 * 按下按钮立即增减一步，长按后连续增减
 * @param sign 方向，1 为增加，-1 为减少
 */
function startPress(sign: number): void {
	if (props.disabled) {
		return;
	}

	updateValue(innerValue.value + sign * props.step);
	stopPress();
	holdTimer = setTimeout(() => {
		repeatTimer = setInterval(() => {
			if (!updateValue(innerValue.value + sign * props.step)) {
				stopPress();
			}
		}, REPEAT_INTERVAL_MS);
	}, HOLD_DELAY_MS);
}

/**
 * 方向键增减数值
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	if (props.disabled) {
		return;
	}

	if (event.key === "ArrowUp" || event.key === "ArrowRight") {
		event.preventDefault();
		updateValue(innerValue.value + props.step);

		return;
	}

	if (event.key === "ArrowDown" || event.key === "ArrowLeft") {
		event.preventDefault();
		updateValue(innerValue.value - props.step);
	}
}
</script>
