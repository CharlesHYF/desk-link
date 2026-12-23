<!--
标签页与分段控件，带滑动指示条和按方向切换的面板动画
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<div
		class="ch-tabs"
		:class="[
			`ch-tabs--${variant}`,
			{
				'is-block': block,
			},
		]"
	>
		<div
			ref="navRef"
			class="ch-tabs__nav"
			role="tablist"
			@keydown="handleKeydown"
		>
			<span
				class="ch-tabs__ink"
				:class="{
					'is-ready': ink.isReady,
				}"
				:style="{
					width: `${ink.width}px`,
					transform: `translateX(${ink.offset}px)`,
				}"
			>
			</span>

			<button
				v-for="(tab, tabIndex) in tabs"
				:key="String(tab.value)"
				:ref="(element) => setTabElement(element, tabIndex)"
				type="button"
				role="tab"
				class="ch-tab"
				:class="{
					'is-active': tab.value === innerValue,
					'is-disabled': tab.disabled,
				}"
				:aria-selected="tab.value === innerValue"
				:tabindex="tab.value === innerValue ? 0 : -1"
				:disabled="tab.disabled"
				@click="selectTab(tab, tabIndex)"
			>
				{{ tab.label }}
			</button>

			<span
				v-if="isPending"
				:key="pendingKey"
				class="ch-pending"
				:style="{
					animationDuration: `${rateMs}ms`,
				}"
			>
			</span>
		</div>

		<div
			v-if="$slots.default"
			class="ch-tabs__panel"
		>
			<Transition
				:name="`ch-tab-${direction}`"
				mode="out-in"
			>
				<div
					:key="String(innerValue)"
				>
					<slot
						:active="innerValue"
					>
					</slot>
				</div>
			</Transition>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";

import { useInnerValue, useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS } from "@/constants";
import { normalizeOptions } from "@/utils/option";

import type { ComponentPublicInstance } from "vue";
import type { OptionItem, OptionSource, OptionValue, RateLimitMode } from "@/types";

interface TabsProps {
	modelValue?: OptionValue;
	items?: OptionSource[];
	variant?: "line" | "pill";
	block?: boolean;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const HALF = 0.5;

const props = withDefaults(defineProps<TabsProps>(), {
	modelValue: undefined,
	items: () => [],
	variant: "line",
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	"update:modelValue": [value: OptionValue];
	change: [value: OptionValue];
	trigger: [value: OptionValue];
}>();

const { run, isPending, pendingKey } = useRateLimit(props);
const tabs = computed<OptionItem[]>(() => normalizeOptions(props.items));
const firstValue = tabs.value.length ? tabs.value[0].value : "";
const innerValue = useInnerValue(() => props.modelValue, firstValue, isPending);
const navRef = ref<HTMLElement | null>(null);
const tabElements: Array<HTMLElement | null> = [];
const direction = ref<"next" | "prev">("next");
const ink = reactive({
	offset: 0,
	width: 0,
	isReady: false,
});
let resizeObserver: ResizeObserver | null = null;

watch([innerValue, tabs], () => {
	void nextTick(measureInk);
});

onMounted(() => {
	void nextTick(measureInk);

	if (typeof ResizeObserver !== "undefined" && navRef.value) {
		resizeObserver = new ResizeObserver(measureInk);
		resizeObserver.observe(navRef.value);
	}

	if (document.fonts) {
		void document.fonts.ready.then(measureInk);
	}
});

onBeforeUnmount(() => {
	if (resizeObserver) {
		resizeObserver.disconnect();
	}
});

/**
 * 记录标签按钮元素用于测量指示条
 * @param element 按钮元素
 * @param tabIndex 标签序号
 */
function setTabElement(element: Element | ComponentPublicInstance | null, tabIndex: number): void {
	tabElements[tabIndex] = element instanceof HTMLElement ? element : null;
}

/**
 * 测量当前标签位置并移动指示条，标签溢出时滚动到可见区域
 */
function measureInk(): void {
	const activeIndex = tabs.value.findIndex((tab) => tab.value === innerValue.value);
	const element = tabElements[activeIndex];

	if (!element) {
		return;
	}

	ink.offset = element.offsetLeft;
	ink.width = element.offsetWidth;
	const nav = navRef.value;

	if (nav && nav.scrollWidth > nav.clientWidth) {
		nav.scrollTo({
			left: element.offsetLeft - (nav.clientWidth - element.offsetWidth) * HALF,
			behavior: ink.isReady ? "smooth" : "auto",
		});
	}

	if (!ink.isReady) {
		requestAnimationFrame(() => {
			requestAnimationFrame(() => {
				ink.isReady = true;
			});
		});
	}
}

/**
 * 切换标签，立即更新界面并按限流策略派发事件
 * @param tab 目标标签
 * @param tabIndex 目标序号
 */
function selectTab(tab: OptionItem, tabIndex: number): void {
	if (tab.disabled || tab.value === innerValue.value) {
		return;
	}

	const currentIndex = tabs.value.findIndex((item) => item.value === innerValue.value);
	direction.value = tabIndex > currentIndex ? "next" : "prev";
	innerValue.value = tab.value;
	emit("trigger", tab.value);
	run(() => {
		emit("update:modelValue", tab.value);
		emit("change", tab.value);
	});
}

/**
 * 方向键、Home、End 在可用标签之间切换
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	const enabledIndexes: number[] = [];

	for (const [tabIndex, tab] of tabs.value.entries()) {
		if (!tab.disabled) {
			enabledIndexes.push(tabIndex);
		}
	}

	if (!enabledIndexes.length) {
		return;
	}

	const currentPosition = enabledIndexes.findIndex((tabIndex) => tabs.value[tabIndex].value === innerValue.value);
	let nextPosition: number | null = null;

	if (event.key === "ArrowRight" || event.key === "ArrowDown") {
		nextPosition = (currentPosition + 1) % enabledIndexes.length;
	} else if (event.key === "ArrowLeft" || event.key === "ArrowUp") {
		nextPosition = (currentPosition - 1 + enabledIndexes.length) % enabledIndexes.length;
	} else if (event.key === "Home") {
		nextPosition = 0;
	} else if (event.key === "End") {
		nextPosition = enabledIndexes.length - 1;
	}

	if (nextPosition === null) {
		return;
	}

	event.preventDefault();
	const targetIndex = enabledIndexes[nextPosition];
	selectTab(tabs.value[targetIndex], targetIndex);
	const element = tabElements[targetIndex];

	if (element) {
		element.focus();
	}
}
</script>
