<!--
AI 对话消息，区分用户与助手，超长内容可折叠，含代码围栏时按 Markdown 渲染
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-msg"
		:class="`ch-msg--${from}`"
	>
		<div
			class="ch-msg__avatar"
		>
			<ChAvatar
				v-if="from === 'user'"
				:name="name || '我'"
				:src="avatar"
				:size="AVATAR_SIZE"
			/>

			<span
				v-else
				class="ch-msg__bot"
				v-html="ICONS.spark"
			>
			</span>
		</div>

		<div
			class="ch-msg__main"
		>
			<template
				v-if="text"
			>
				<div
					ref="bubbleRef"
					class="ch-msg__bubble"
					:class="{
						'is-clamp': isClamped,
						'is-expanded': isExpanded,
						'has-md': hasCode,
					}"
					:style="bubbleStyle"
				>
					<ChMarkdown
						v-if="hasCode"
						:content="text"
					/>

					<template
						v-else
					>
						{{ text }}
					</template>
				</div>

				<button
					v-if="isClamped"
					type="button"
					class="ch-msg__more"
					@click="toggleExpand"
				>
					{{ isExpanded ? "收起" : "展开全部" }}
				</button>
			</template>

			<div
				v-for="snippet in snippets"
				:key="snippet.uid"
				class="ch-msg__snip"
			>
				<ChCodeBlock
					v-if="snippet.kind === 'code'"
					:code="snippet.text"
					:lang="snippet.lang || ''"
				/>

				<pre
					v-else
					class="ch-prompt__text"
				>{{ snippet.text }}</pre>
			</div>

			<slot>
			</slot>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";

import ChAvatar from "@/components/ChAvatar/index.vue";
import ChCodeBlock from "@/components/ChCodeBlock/index.vue";
import ChMarkdown from "@/components/ChMarkdown/index.vue";
import { ICONS } from "@/utils/icons";

import type { AiSnippet } from "@/types";

interface MessageProps {
	from?: "user" | "assistant";
	name?: string;
	avatar?: string;
	text?: string;
	snippets?: AiSnippet[];
	clampLines?: number;
}

const AVATAR_SIZE = 32;

const CLAMP_CHARS = 360;

const CLAMPED_HEIGHT = 180;

const FALLBACK_FULL_HEIGHT = 2000;

const props = withDefaults(defineProps<MessageProps>(), {
	from: "assistant",
	name: "",
	avatar: "",
	text: "",
	snippets: () => [],
	clampLines: 8,
});

const bubbleRef = ref<HTMLElement | null>(null);
const isExpanded = ref(false);
const fullHeight = ref(0);

const isClamped = computed(() => {
	if (!props.text) {
		return false;
	}

	return props.text.split("\n").length > props.clampLines || props.text.length > CLAMP_CHARS;
});

const hasCode = computed(() => props.text.includes("```"));

const bubbleStyle = computed(() => {
	if (!isClamped.value) {
		return undefined;
	}

	const height = isExpanded.value ? fullHeight.value : CLAMPED_HEIGHT;

	return {
		maxHeight: `${height}px`,
	};
});

/**
 * 展开或收起超长消息，展开前测量完整高度用于过渡
 */
function toggleExpand(): void {
	fullHeight.value = bubbleRef.value ? bubbleRef.value.scrollHeight : FALLBACK_FULL_HEIGHT;
	isExpanded.value = !isExpanded.value;
}
</script>
