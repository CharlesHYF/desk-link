<!--
文章大纲，滚动时高亮当前章节、指示条跟随并显示阅读进度，点击平滑跳转
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<nav
		class="ch-toc"
		aria-label="文章大纲"
	>
		<div
			class="ch-toc__title"
		>
			{{ title }}
		</div>

		<div
			class="ch-toc__list"
		>
			<span
				class="ch-toc__bar"
				:class="{
					'is-ready': bar.isReady,
				}"
				:style="{
					height: `${bar.height}px`,
					transform: `translateY(${bar.offset}px)`,
				}"
			>
			</span>

			<a
				v-for="(entry, entryIndex) in entries"
				:key="entry.id"
				:ref="(element) => setItemElement(element, entryIndex)"
				:href="`#${entry.id}`"
				class="ch-toc__item"
				:class="[
					`is-${entry.level}`,
					{
						'is-active': entryIndex === activeIndex,
					},
				]"
				:style="{
					animationDelay: `${entryIndex * ITEM_STAGGER_MS}ms`,
				}"
				@click.prevent="scrollToEntry(entryIndex)"
			>
				{{ entry.text }}
			</a>
		</div>

		<div
			class="ch-toc__progress"
		>
			<span>
				<i
					:style="{
						transform: `scaleX(${progress / FULL_PERCENT})`,
					}"
				>
				</i>
			</span>

			<b>
				{{ progress }}%
			</b>
		</div>
	</nav>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, reactive, ref } from "vue";

import { getScrollHost, getScrollInfo, scrollHostTo } from "@/utils/dom";

import type { ComponentPublicInstance } from "vue";
import type { TocEntry } from "@/types";
import type { ScrollHost } from "@/utils/dom";

interface TocProps {
	target?: string;
	selector?: string;
	scroll?: string;
	offset?: number;
	title?: string;
}

const ITEM_STAGGER_MS = 30;

const FULL_PERCENT = 100;

const ACTIVE_TOLERANCE = 8;

const BOTTOM_TOLERANCE = 4;

const JUMP_EXTRA = 4;

const ID_RADIX = 36;

const props = withDefaults(defineProps<TocProps>(), {
	target: "",
	selector: "h2, h3",
	scroll: "parent",
	offset: 80,
	title: "目录",
});

const emit = defineEmits<{
	change: [entry: TocEntry];
}>();

const entries = ref<TocEntry[]>([]);
const activeIndex = ref(0);
const progress = ref(0);
const bar = reactive({
	offset: 0,
	height: 0,
	isReady: false,
});
const itemElements: Array<HTMLElement | null> = [];
let headings: HTMLElement[] = [];
let scrollHost: ScrollHost | null = null;

onMounted(() => {
	void nextTick(buildEntries);
});

onBeforeUnmount(() => {
	if (scrollHost) {
		scrollHost.removeEventListener("scroll", updateActive);
	}

	window.removeEventListener("resize", updateActive);
});

/**
 * 记录目录条目元素用于定位指示条
 * @param element 条目元素
 * @param entryIndex 条目序号
 */
function setItemElement(element: Element | ComponentPublicInstance | null, entryIndex: number): void {
	itemElements[entryIndex] = element instanceof HTMLElement ? element : null;
}

/**
 * 读取文章中的标题生成目录，并为缺少编号的标题补充编号
 */
function buildEntries(): void {
	if (!props.target) {
		return;
	}

	const root = document.querySelector<HTMLElement>(props.target);

	if (!root) {
		return;
	}

	headings = Array.from(root.querySelectorAll<HTMLElement>(props.selector));
	const nextEntries: TocEntry[] = [];

	for (const [headingIndex, heading] of headings.entries()) {
		if (!heading.id) {
			heading.id = `ch-toc-${headingIndex}-${Math.random().toString(ID_RADIX).slice(2)}`;
		}

		nextEntries.push({
			id: heading.id,
			text: heading.textContent || "",
			level: heading.tagName.toLowerCase(),
		});
	}

	entries.value = nextEntries;
	scrollHost = getScrollHost(root, props.scroll);
	scrollHost.addEventListener("scroll", updateActive, {
		passive: true,
	});
	window.addEventListener("resize", updateActive);
	void nextTick(updateActive);
}

/**
 * 计算标题相对滚动宿主顶部的距离
 * @param heading 标题元素
 */
function getHeadingTop(heading: HTMLElement): number {
	const top = heading.getBoundingClientRect().top;

	if (!scrollHost || scrollHost === window) {
		return top;
	}

	return top - (scrollHost as HTMLElement).getBoundingClientRect().top;
}

/**
 * 根据滚动位置更新当前章节、指示条与阅读进度
 */
function updateActive(): void {
	if (!scrollHost || !headings.length) {
		return;
	}

	let current = 0;

	for (const [headingIndex, heading] of headings.entries()) {
		if (getHeadingTop(heading) - props.offset <= ACTIVE_TOLERANCE) {
			current = headingIndex;
		}
	}

	const info = getScrollInfo(scrollHost);

	if (info.max - info.top < BOTTOM_TOLERANCE) {
		current = headings.length - 1;
	}

	progress.value = info.max > 0 ? Math.round(Math.min(1, info.top / info.max) * FULL_PERCENT) : 0;
	const element = itemElements[current];

	if (element) {
		bar.offset = element.offsetTop;
		bar.height = element.offsetHeight;
		bar.isReady = true;
	}

	if (current !== activeIndex.value) {
		activeIndex.value = current;
		emit("change", entries.value[current]);
	}
}

/**
 * 平滑滚动到指定章节
 * @param entryIndex 条目序号
 */
function scrollToEntry(entryIndex: number): void {
	const heading = headings[entryIndex];

	if (!heading || !scrollHost) {
		return;
	}

	const currentTop = scrollHost === window ? window.scrollY : (scrollHost as HTMLElement).scrollTop;
	scrollHostTo(scrollHost, currentTop + getHeadingTop(heading) - props.offset + JUMP_EXTRA);
}
</script>
