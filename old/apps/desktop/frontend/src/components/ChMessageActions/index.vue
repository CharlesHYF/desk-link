<!--
AI 消息操作栏，提供复制、重新生成与点赞点踩反馈
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-msg-actions"
	>
		<ChTooltip
			:content="isCopied ? '已复制' : '复制'"
		>
			<button
				type="button"
				:class="{
					'is-done': isCopied,
				}"
				aria-label="复制"
				@click="copyMessage"
			>
				<Transition
					name="ch-fade-scale"
					mode="out-in"
				>
					<span
						:key="isCopied ? 'copied' : 'idle'"
						class="ch-ai-icon"
						v-html="isCopied ? ICONS.check : ICONS.copy"
					>
					</span>
				</Transition>
			</button>
		</ChTooltip>

		<ChTooltip
			content="重新生成"
		>
			<button
				type="button"
				aria-label="重新生成"
				@click="emit('retry')"
				v-html="ICONS.retry"
			>
			</button>
		</ChTooltip>

		<ChTooltip
			content="有帮助"
		>
			<button
				type="button"
				:class="{
					'is-on': currentFeedback === 'up',
				}"
				:aria-pressed="currentFeedback === 'up'"
				aria-label="有帮助"
				@click="voteFeedback('up')"
				v-html="ICONS.up"
			>
			</button>
		</ChTooltip>

		<ChTooltip
			content="没帮助"
		>
			<button
				type="button"
				:class="{
					'is-on': currentFeedback === 'down',
				}"
				:aria-pressed="currentFeedback === 'down'"
				aria-label="没帮助"
				@click="voteFeedback('down')"
				v-html="ICONS.down"
			>
			</button>
		</ChTooltip>
	</div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from "vue";

import ChTooltip from "@/components/ChTooltip/index.vue";
import { copyText } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { AiFeedback } from "@/types";

interface MessageActionsProps {
	text?: string;
	feedback?: AiFeedback;
}

const COPIED_RESET_MS = 1500;

const props = withDefaults(defineProps<MessageActionsProps>(), {
	text: "",
	feedback: null,
});

const emit = defineEmits<{
	retry: [];
	feedback: [value: AiFeedback];
}>();

const isCopied = ref(false);
const currentFeedback = ref<AiFeedback>(props.feedback);
let copiedTimer: ReturnType<typeof setTimeout> | null = null;

watch(() => props.feedback, (value) => {
	currentFeedback.value = value;
});

onBeforeUnmount(() => {
	if (copiedTimer !== null) {
		clearTimeout(copiedTimer);
	}
});

/**
 * 复制消息文本并短暂显示已复制
 */
async function copyMessage(): Promise<void> {
	await copyText(props.text);
	isCopied.value = true;

	if (copiedTimer !== null) {
		clearTimeout(copiedTimer);
	}

	copiedTimer = setTimeout(() => {
		isCopied.value = false;
	}, COPIED_RESET_MS);
}

/**
 * 切换点赞或点踩，再次点击同一项时取消
 * @param value 反馈类型
 */
function voteFeedback(value: "up" | "down"): void {
	currentFeedback.value = currentFeedback.value === value ? null : value;
	emit("feedback", currentFeedback.value);
}
</script>
