<!--
标签，支持多种语义色与关闭按钮
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<span
		class="ch-tag"
		:class="`ch-tag--${type}`"
	>
		<slot>
		</slot>

		<button
			v-if="closable"
			type="button"
			class="ch-tag__close"
			aria-label="移除"
			@click.stop="emit('close')"
			v-html="ICONS.x"
		>
		</button>
	</span>
</template>

<script setup lang="ts">
import { ICONS } from "@/utils/icons";

interface TagProps {
	type?: "default" | "primary" | "success" | "warning" | "danger";
	closable?: boolean;
}

withDefaults(defineProps<TagProps>(), {
	type: "default",
});

const emit = defineEmits<{
	close: [];
}>();
</script>
