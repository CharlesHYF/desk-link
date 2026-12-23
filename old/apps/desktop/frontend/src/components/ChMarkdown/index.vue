<!--
Markdown 渲染组件，先转义再解析，可安全展示用户内容与流式输出
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		ref="rootRef"
		class="ch-md"
		:class="{
			'is-streaming': streaming,
		}"
		v-html="renderedHtml"
	>
	</div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import { useCopyButtons } from "@/composables/useCopyButtons";
import { renderMarkdown } from "@/utils/markdown";

interface MarkdownProps {
	content?: string;
	streaming?: boolean;
}

const props = withDefaults(defineProps<MarkdownProps>(), {
	content: "",
});

const rootRef = ref<HTMLElement | null>(null);

const renderedHtml = computed(() => renderMarkdown(props.content));

useCopyButtons(rootRef);
</script>
