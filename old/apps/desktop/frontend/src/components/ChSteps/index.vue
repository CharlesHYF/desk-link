<!--
步骤条，展示已完成、进行中与未开始的步骤
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-steps"
	>
		<div
			v-for="(step, stepIndex) in items"
			:key="stepIndex"
			class="ch-step"
			:class="{
				'is-done': stepIndex < current,
				'is-active': stepIndex === current,
			}"
		>
			<div
				class="ch-step__head"
			>
				<span
					class="ch-step__dot"
				>
					<span
						v-if="stepIndex < current"
						class="ch-step__check"
						v-html="ICONS.check"
					>
					</span>

					<template
						v-else
					>
						{{ stepIndex + 1 }}
					</template>
				</span>

				<span
					class="ch-step__line"
				>
				</span>
			</div>

			<div
				class="ch-step__title"
			>
				{{ step.title }}
			</div>

			<div
				v-if="step.desc"
				class="ch-step__desc"
			>
				{{ step.desc }}
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { ICONS } from "@/utils/icons";

import type { StepItem } from "@/types";

interface StepsProps {
	items?: StepItem[];
	current?: number;
}

withDefaults(defineProps<StepsProps>(), {
	items: () => [],
	current: 0,
});
</script>
