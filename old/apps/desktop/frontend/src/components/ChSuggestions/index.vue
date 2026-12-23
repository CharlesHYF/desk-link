<!--
AI 建议问题列表，点击后派发选中的问题
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-suggest"
	>
		<button
			v-for="(item, itemIndex) in items"
			:key="item"
			type="button"
			:style="{
				animationDelay: `${itemIndex * ITEM_STAGGER_MS}ms`,
			}"
			@click="emit('select', item)"
		>
			{{ item }}
		</button>
	</div>
</template>

<script setup lang="ts">
interface SuggestionsProps {
	items?: string[];
}

const ITEM_STAGGER_MS = 45;

withDefaults(defineProps<SuggestionsProps>(), {
	items: () => [],
});

const emit = defineEmits<{
	select: [item: string];
}>();
</script>
