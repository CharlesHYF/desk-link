<!--
加载指示圆环
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<span
		class="ch-spinner"
		role="status"
		aria-label="加载中"
		:style="{
			width: `${size}px`,
			height: `${size}px`,
		}"
	>
	</span>
</template>

<script setup lang="ts">
interface SpinnerProps {
	size?: number;
}

withDefaults(defineProps<SpinnerProps>(), {
	size: 16,
});
</script>
