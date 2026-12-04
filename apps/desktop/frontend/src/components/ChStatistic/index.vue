<!--
统计数值，展示指标名、数值与涨跌幅
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-stat"
	>
		<span>
			{{ label }}
		</span>

		<b>
			{{ value }}
		</b>

		<small
			v-if="delta"
			:class="{
				'is-down': !isUp,
			}"
		>
			{{ delta }}
		</small>
	</div>
</template>

<script setup lang="ts">
interface StatisticProps {
	label?: string;
	value?: string | number;
	delta?: string;
	isUp?: boolean;
}

withDefaults(defineProps<StatisticProps>(), {
	label: "",
	value: "",
	delta: "",
	isUp: true,
});
</script>
