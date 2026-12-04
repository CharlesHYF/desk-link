<!--
移动端顶栏，提供返回按钮，大标题随滚动收起为小标题
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<header
		ref="rootRef"
		class="ch-appbar"
		:class="{
			'is-scrolled': isScrolled,
			'is-large': large,
		}"
	>
		<div
			class="ch-appbar__bar"
		>
			<div
				class="ch-appbar__left"
			>
				<button
					v-if="back"
					type="button"
					class="ch-appbar__back"
					@click="emit('back')"
				>
					<span
						class="ch-appbar__back-icon"
						v-html="ICONS.back"
					>
					</span>

					<span>
						{{ typeof back === "string" ? back : "" }}
					</span>
				</button>

				<slot
					name="left"
				>
				</slot>
			</div>

			<div
				class="ch-appbar__title"
			>
				{{ title }}
			</div>

			<div
				class="ch-appbar__right"
			>
				<slot
					name="actions"
				>
				</slot>
			</div>
		</div>

		<div
			v-if="large"
			class="ch-appbar__large"
		>
			<div>
				<div>
					{{ title }}
				</div>
			</div>
		</div>
	</header>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";

import { getScrollHost, getScrollInfo } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { ScrollHost } from "@/utils/dom";

interface AppBarProps {
	title?: string;
	back?: boolean | string;
	large?: boolean;
	scrollTarget?: string;
}

const COLLAPSE_SCROLL_TOP = 36;

const EXPAND_SCROLL_TOP = 4;

const props = withDefaults(defineProps<AppBarProps>(), {
	title: "",
	back: false,
	scrollTarget: "parent",
});

const emit = defineEmits<{
	back: [];
}>();

const rootRef = ref<HTMLElement | null>(null);
const isScrolled = ref(false);
let scrollHost: ScrollHost | null = null;

onMounted(() => {
	scrollHost = getScrollHost(rootRef.value, props.scrollTarget);
	scrollHost.addEventListener("scroll", updateScrolled, {
		passive: true,
	});
	updateScrolled();
});

onBeforeUnmount(() => {
	if (scrollHost) {
		scrollHost.removeEventListener("scroll", updateScrolled);
	}
});

/**
 * 根据滚动距离切换大标题收起状态，上下阈值不同以避免抖动
 */
function updateScrolled(): void {
	if (!scrollHost) {
		return;
	}

	const top = getScrollInfo(scrollHost).top;

	if (!isScrolled.value && top > COLLAPSE_SCROLL_TOP) {
		isScrolled.value = true;

		return;
	}

	if (isScrolled.value && top < EXPAND_SCROLL_TOP) {
		isScrolled.value = false;
	}
}
</script>
