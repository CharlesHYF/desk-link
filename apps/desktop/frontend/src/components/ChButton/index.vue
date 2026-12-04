<!--
按钮组件，支持多种风格、尺寸、加载与成功反馈，可对点击事件限流
创建日期：2026-10-13
修改日期：2026-10-15
-->
<template>
	<button
		:type="nativeType"
		class="ch-btn"
		:class="buttonClasses"
		:disabled="disabled || loading"
		@pointerdown="addRipple"
		@click="handleClick"
	>
		<span class="ch-btn__fx">
			<span
				v-for="ripple in ripples"
				:key="ripple.id"
				class="ch-ripple"
				:style="{
					left: `${ripple.x}px`,
					top: `${ripple.y}px`,
					width: `${ripple.size}px`,
					height: `${ripple.size}px`,
				}"
				@animationend="removeRipple(ripple.id)"
			></span>
		</span>

		<Transition
			name="ch-fade-scale"
			mode="out-in"
		>
			<span
				v-if="loading"
				key="loading"
				class="ch-spinner"
			></span>

			<span
				v-else-if="success"
				key="success"
				class="ch-btn__ok"
				v-html="ICONS.check"
			></span>
		</Transition>

		<span class="ch-btn__label">
			<slot></slot>
		</span>

		<span
			v-if="isPending"
			:key="pendingKey"
			class="ch-pending"
			:style="{
				animationDuration: `${rateMs}ms`,
			}"
		></span>
	</button>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import "@/utils/tooltip";
import { useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS } from "@/constants";
import { getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { RateLimitMode } from "@/types";

interface ButtonProps {
	variant?: "primary" | "secondary" | "soft" | "ghost" | "danger";
	size?: "sm" | "md" | "lg";
	block?: boolean;
	loading?: boolean;
	disabled?: boolean;
	icon?: boolean;
	success?: boolean;
	nativeType?: "button" | "submit" | "reset";
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

interface Ripple {
	id: number;
	x: number;
	y: number;
	size: number;
}

const RIPPLE_SCALE = 2.2;

const props = withDefaults(defineProps<ButtonProps>(), {
	variant: "primary",
	size: "md",
	nativeType: "button",
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	click: [event: MouseEvent];
	trigger: [event: MouseEvent];
}>();

const { run, isPending, pendingKey } = useRateLimit(props, false);
const ripples = ref<Ripple[]>([]);
let rippleSequence = 0;

const buttonClasses = computed(() => {
	return [
		`ch-btn--${props.variant}`,
		`ch-btn--${props.size}`,
		{
			"is-block": props.block,
			"is-loading": props.loading,
			"is-icon": props.icon,
			"is-success": props.success,
		},
	];
});

/**
 * 在按下位置添加涟漪，关闭动效时跳过
 * @param event 指针事件
 */
function addRipple(event: PointerEvent): void {
	if (props.disabled || props.loading || !getMotionSpeed()) {
		return;
	}

	const target = event.currentTarget as HTMLElement;
	const rect = target.getBoundingClientRect();
	rippleSequence++;
	ripples.value.push({
		id: rippleSequence,
		x: event.clientX - rect.left,
		y: event.clientY - rect.top,
		size: Math.max(rect.width, rect.height) * RIPPLE_SCALE,
	});
}

/**
 * 动画结束后移除涟漪
 * @param rippleId 涟漪编号
 */
function removeRipple(rippleId: number): void {
	const remaining: Ripple[] = [];

	for (const ripple of ripples.value) {
		if (ripple.id !== rippleId) {
			remaining.push(ripple);
		}
	}

	ripples.value = remaining;
}

/**
 * 立即派发原始点击，再按限流策略派发 click
 * @param event 点击事件
 */
function handleClick(event: MouseEvent): void {
	emit("trigger", event);
	run(() => {
		emit("click", event);
	});
}
</script>
