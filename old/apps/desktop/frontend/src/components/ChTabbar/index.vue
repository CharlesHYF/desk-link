<!--
移动端底部标签栏，图标弹跳并由胶囊指示跟随当前项
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<nav
		ref="rootRef"
		class="ch-tabbar"
		:class="{
			'is-fixed': fixed,
		}"
	>
		<span
			class="ch-tabbar__ink"
			:class="{
				'is-ready': ink.isReady,
			}"
			:style="{
				transform: `translateX(${ink.offset}px)`,
			}"
		>
		</span>

		<button
			v-for="(item, itemIndex) in items"
			:key="item.value"
			:ref="(element) => setItemElement(element, itemIndex)"
			type="button"
			class="ch-tabbar__item"
			:class="{
				'is-active': item.value === innerValue,
			}"
			:aria-current="item.value === innerValue ? 'page' : undefined"
			@click="selectItem(item)"
		>
			<span
				class="ch-tabbar__icon"
			>
				<span
					:key="item.value === innerValue ? 'on' : 'off'"
					class="ch-tabbar__glyph"
					v-html="item.icon || ''"
				>
				</span>

				<span
					v-if="item.badge"
					class="ch-tabbar__dot"
				>
					{{ item.badge }}
				</span>
			</span>

			<span>
				{{ item.label }}
			</span>
		</button>
	</nav>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";

import type { ComponentPublicInstance } from "vue";
import type { TabbarItem } from "@/types";

interface TabbarProps {
	modelValue?: string;
	items?: TabbarItem[];
	fixed?: boolean;
}

const HALF = 0.5;

const props = withDefaults(defineProps<TabbarProps>(), {
	modelValue: undefined,
	items: () => [],
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	select: [item: TabbarItem];
}>();

const rootRef = ref<HTMLElement | null>(null);
const innerValue = ref(props.modelValue ?? (props.items.length ? props.items[0].value : ""));
const itemElements: Array<HTMLElement | null> = [];
const ink = reactive({
	offset: 0,
	isReady: false,
});
let resizeObserver: ResizeObserver | null = null;

watch(() => props.modelValue, (value) => {
	if (value !== undefined) {
		innerValue.value = value;
	}
});

watch(innerValue, () => {
	void nextTick(measureInk);
});

onMounted(() => {
	void nextTick(measureInk);

	if (typeof ResizeObserver !== "undefined" && rootRef.value) {
		resizeObserver = new ResizeObserver(measureInk);
		resizeObserver.observe(rootRef.value);
	}
});

onBeforeUnmount(() => {
	if (resizeObserver) {
		resizeObserver.disconnect();
	}
});

/**
 * 记录标签按钮元素用于测量指示位置
 * @param element 按钮元素
 * @param itemIndex 标签序号
 */
function setItemElement(element: Element | ComponentPublicInstance | null, itemIndex: number): void {
	itemElements[itemIndex] = element instanceof HTMLElement ? element : null;
}

/**
 * 将胶囊指示移动到当前标签中心
 */
function measureInk(): void {
	const activeIndex = props.items.findIndex((item) => item.value === innerValue.value);
	const element = itemElements[activeIndex];

	if (!element) {
		return;
	}

	ink.offset = element.offsetLeft + element.offsetWidth * HALF;

	if (!ink.isReady) {
		requestAnimationFrame(() => {
			requestAnimationFrame(() => {
				ink.isReady = true;
			});
		});
	}
}

/**
 * 切换当前标签
 * @param item 目标标签
 */
function selectItem(item: TabbarItem): void {
	innerValue.value = item.value;
	emit("update:modelValue", item.value);
	emit("select", item);
}
</script>
