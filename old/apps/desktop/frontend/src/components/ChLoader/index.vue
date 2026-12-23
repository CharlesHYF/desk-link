<!--
AI 加载指示，三点跳动并可附带闪烁文案
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<span
		class="ch-loader"
		role="status"
	>
		<span
			class="ch-loader__dots"
		>
			<i>
			</i>

			<i>
			</i>

			<i>
			</i>
		</span>

		<span
			v-if="text"
			class="ch-shimmer"
		>
			{{ text }}
		</span>
	</span>
</template>

<script setup lang="ts">
interface LoaderProps {
	text?: string;
}

withDefaults(defineProps<LoaderProps>(), {
	text: "",
});
</script>
