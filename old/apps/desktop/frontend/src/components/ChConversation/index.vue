<!--
AI 对话容器，内容增长时自动跟随到底部，离开底部时显示回到底部按钮
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-convo"
	>
		<div
			ref="scrollRef"
			class="ch-convo__scroll"
			@scroll="trackScroll"
		>
			<div
				ref="contentRef"
				class="ch-convo__content"
			>
				<Transition
					name="ch-fade"
				>
					<div
						v-if="empty"
						class="ch-convo__empty"
					>
						<span
							v-html="ICONS.spark"
						>
						</span>

						<b>
							{{ emptyTitle }}
						</b>

						<span>
							{{ emptyText }}
						</span>
					</div>
				</Transition>

				<slot>
				</slot>
			</div>
		</div>

		<Transition
			name="ch-fade-scale"
		>
			<button
				v-if="!isAtBottom"
				type="button"
				class="ch-convo__down"
				aria-label="回到底部"
				@click="scrollToBottom(true)"
				v-html="ICONS.chev"
			>
			</button>
		</Transition>
	</div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";

import { ICONS } from "@/utils/icons";

interface ConversationProps {
	empty?: boolean;
	emptyTitle?: string;
	emptyText?: string;
}

const BOTTOM_THRESHOLD = 24;

const STICK_THRESHOLD = 80;

withDefaults(defineProps<ConversationProps>(), {
	emptyTitle: "开始新的对话",
	emptyText: "问我任何问题，或从下方建议开始",
});

const scrollRef = ref<HTMLElement | null>(null);
const contentRef = ref<HTMLElement | null>(null);
const isAtBottom = ref(true);
let shouldStick = true;
let resizeObserver: ResizeObserver | null = null;

onMounted(() => {
	scrollToBottom(false);

	if (typeof ResizeObserver !== "undefined" && contentRef.value) {
		resizeObserver = new ResizeObserver(followContent);
		resizeObserver.observe(contentRef.value);
	}
});

onBeforeUnmount(() => {
	if (resizeObserver) {
		resizeObserver.disconnect();
	}
});

/**
 * 内容尺寸变化时，若用户停留在底部附近则继续跟随
 */
function followContent(): void {
	if (shouldStick) {
		scrollToBottom(false);

		return;
	}

	trackScroll();
}

/**
 * 记录当前是否位于底部
 */
function trackScroll(): void {
	const scroller = scrollRef.value;

	if (!scroller) {
		return;
	}

	const distance = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight;
	isAtBottom.value = distance < BOTTOM_THRESHOLD;
	shouldStick = distance < STICK_THRESHOLD;
}

/**
 * 滚动到底部并恢复自动跟随
 * @param isSmooth 是否平滑滚动
 */
function scrollToBottom(isSmooth: boolean): void {
	const scroller = scrollRef.value;

	if (scroller) {
		scroller.scrollTo({
			top: scroller.scrollHeight,
			behavior: isSmooth ? "smooth" : "auto",
		});
	}

	shouldStick = true;
}
</script>
