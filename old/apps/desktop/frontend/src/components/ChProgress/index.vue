<!--
进度条与环形进度，支持状态色、不确定进度与数值补间
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		v-if="type === 'circle'"
		class="ch-progress ch-progress--circle"
		:class="statusClass"
		role="progressbar"
		:aria-valuenow="percent"
	>
		<svg
			:width="size"
			:height="size"
			:viewBox="`0 0 ${size} ${size}`"
			fill="none"
		>
			<circle
				class="ch-progress__ring-track"
				:cx="size * HALF"
				:cy="size * HALF"
				:r="radius"
				:stroke-width="strokeWidth"
			>
			</circle>

			<circle
				class="ch-progress__ring"
				:cx="size * HALF"
				:cy="size * HALF"
				:r="radius"
				:stroke-width="strokeWidth"
				:stroke-dasharray="circumference"
				:stroke-dashoffset="circumference * (1 - percent / FULL_PERCENT)"
			>
			</circle>
		</svg>

		<span
			v-if="showText"
			class="ch-progress__text"
		>
			{{ Math.round(animatedPercent) }}%
		</span>
	</div>

	<div
		v-else
		class="ch-progress"
		:class="[
			statusClass,
			{
				'is-indeterminate': indeterminate,
			},
		]"
		:style="{
			'--p': `${percent}%`,
		}"
		role="progressbar"
		:aria-valuenow="percent"
	>
		<div
			class="ch-progress__track"
		>
			<div
				class="ch-progress__bar"
			>
			</div>
		</div>

		<span
			v-if="showText && !indeterminate"
			class="ch-progress__text"
		>
			{{ Math.round(animatedPercent) }}%
		</span>
	</div>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { useTweenNumber } from "@/composables/useMotion";

interface ProgressProps {
	value?: number;
	type?: "line" | "circle";
	status?: "success" | "warning" | "danger" | "";
	indeterminate?: boolean;
	showText?: boolean;
	size?: number;
	strokeWidth?: number;
}

const FULL_PERCENT = 100;

const HALF = 0.5;

const props = withDefaults(defineProps<ProgressProps>(), {
	value: 0,
	type: "line",
	status: "",
	showText: true,
	size: 72,
	strokeWidth: 6,
});

const percent = computed(() => Math.min(FULL_PERCENT, Math.max(0, props.value)));

const animatedPercent = useTweenNumber(() => percent.value);

const radius = computed(() => (props.size - props.strokeWidth) * HALF);

const circumference = computed(() => Math.PI * radius.value * 2);

const statusClass = computed(() => (props.status ? `is-${props.status}` : ""));
</script>
