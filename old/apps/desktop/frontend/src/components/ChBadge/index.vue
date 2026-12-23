<!--
徽标，显示数字、文字或圆点，数字变化时带滚动动画
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<span
		class="ch-badge"
	>
		<slot>
		</slot>

		<Transition
			name="ch-badge"
		>
			<sup
				v-if="isVisible"
				class="ch-badge__sup"
				:class="{
					'is-dot': dot,
					'is-pulse': pulse,
				}"
			>
				<Transition
					v-if="!dot"
					name="ch-badge-num"
					mode="out-in"
				>
					<span
						:key="displayValue"
					>
						{{ displayValue }}
					</span>
				</Transition>
			</sup>
		</Transition>
	</span>
</template>

<script setup lang="ts">
import { computed } from "vue";

interface BadgeProps {
	value?: number | string;
	max?: number;
	dot?: boolean;
	pulse?: boolean;
	hidden?: boolean;
}

const props = withDefaults(defineProps<BadgeProps>(), {
	value: undefined,
	max: 99,
});

const displayValue = computed(() => {
	if (typeof props.value === "number" && props.value > props.max) {
		return `${props.max}+`;
	}

	return String(props.value ?? "");
});

const isVisible = computed(() => {
	if (props.hidden) {
		return false;
	}

	if (props.dot) {
		return true;
	}

	return props.value !== undefined && props.value !== 0 && props.value !== "";
});
</script>
