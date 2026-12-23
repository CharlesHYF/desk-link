<!--
回到顶部与底部按钮，进度环显示页面或容器的滚动位置
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		ref="rootRef"
		class="ch-backtop"
		:class="{
			'is-inner': target !== 'window',
		}"
	>
		<Transition
			name="ch-fade-scale"
		>
			<button
				v-if="isTopVisible"
				type="button"
				class="ch-backtop__btn"
				aria-label="回到顶部"
				@click="scrollToTop"
			>
				<svg
					v-if="progress"
					class="ch-backtop__ring"
					viewBox="0 0 48 48"
				>
					<circle
						cx="24"
						cy="24"
						:r="RING_RADIUS"
						:stroke-dasharray="RING_CIRCUMFERENCE"
						:stroke-dashoffset="RING_CIRCUMFERENCE * (1 - scrollRatio)"
					>
					</circle>
				</svg>

				<span
					v-html="ICONS.arrowUp"
				>
				</span>
			</button>
		</Transition>

		<Transition
			name="ch-fade-scale"
		>
			<button
				v-if="isBottomVisible"
				type="button"
				class="ch-backtop__btn"
				aria-label="滚动到底部"
				@click="scrollToBottom"
			>
				<span
					v-html="ICONS.arrowDown"
				>
				</span>
			</button>
		</Transition>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

import { getScrollHost, getScrollInfo, scrollHostTo } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { ScrollHost } from "@/utils/dom";

interface BackTopProps {
	target?: string;
	visibilityHeight?: number;
	bottom?: boolean;
	progress?: boolean;
}

const RING_RADIUS = 22;

const RING_CIRCUMFERENCE = Math.PI * RING_RADIUS * 2;

const RECHECK_DELAY_MS = 400;

const props = withDefaults(defineProps<BackTopProps>(), {
	target: "window",
	visibilityHeight: 300,
	bottom: true,
	progress: true,
});

const rootRef = ref<HTMLElement | null>(null);
const scrollTop = ref(0);
const scrollMax = ref(0);
let scrollHost: ScrollHost | null = null;
let recheckTimer: ReturnType<typeof setTimeout> | null = null;

const scrollRatio = computed(() => {
	if (scrollMax.value <= 0) {
		return 0;
	}

	return Math.min(1, scrollTop.value / scrollMax.value);
});

const isTopVisible = computed(() => scrollTop.value > props.visibilityHeight);

const isBottomVisible = computed(() => props.bottom && scrollMax.value - scrollTop.value > props.visibilityHeight);

onMounted(() => {
	scrollHost = getScrollHost(rootRef.value, props.target);
	scrollHost.addEventListener("scroll", updateScroll, {
		passive: true,
	});
	window.addEventListener("resize", updateScroll);
	updateScroll();
	recheckTimer = setTimeout(updateScroll, RECHECK_DELAY_MS);
});

onBeforeUnmount(() => {
	if (scrollHost) {
		scrollHost.removeEventListener("scroll", updateScroll);
	}

	window.removeEventListener("resize", updateScroll);

	if (recheckTimer !== null) {
		clearTimeout(recheckTimer);
	}
});

/**
 * 读取滚动宿主的当前位置
 */
function updateScroll(): void {
	if (!scrollHost) {
		return;
	}

	const info = getScrollInfo(scrollHost);
	scrollTop.value = info.top;
	scrollMax.value = info.max;
}

/**
 * 平滑回到顶部
 */
function scrollToTop(): void {
	if (scrollHost) {
		scrollHostTo(scrollHost, 0);
	}
}

/**
 * 平滑滚动到底部
 */
function scrollToBottom(): void {
	if (scrollHost) {
		scrollHostTo(scrollHost, scrollMax.value);
	}
}
</script>
