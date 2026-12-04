<!--
命令搜索的搜索框与命令列表，内联与弹层两种模式共用
创建日期：2026-10-14
修改日期：2026-12-04
-->
<template>
	<div
		:class="['ch-command', {
			'is-floating': isFloating,
		}]"
	>
		<label
			class="ch-command__search"
		>
			<span
				class="ch-command__search-icon"
				style="display: flex"
				v-html="ICONS.search"
			>
			</span>

			<input
				ref="inputRef"
				v-model="query"
				class="ch-command__input"
				type="text"
				role="combobox"
				autocomplete="off"
				spellcheck="false"
				aria-expanded="true"
				:aria-controls="listboxId"
				:aria-activedescendant="activeItemId ? `${baseId}-${activeItemId}` : undefined"
				:placeholder="placeholder"
				@keydown="handleKeydown"
			>
		</label>

		<div
			ref="listRef"
			class="ch-command__list"
		>
			<div
				:id="listboxId"
				ref="innerRef"
				class="ch-command__inner"
				role="listbox"
			>
				<div
					ref="indicatorRef"
					class="ch-command__active"
					aria-hidden="true"
				>
				</div>

				<div
					v-for="group in groups"
					:key="group.name"
					class="ch-command__group"
					role="group"
					:aria-label="group.name || undefined"
				>
					<div
						v-if="group.name"
						class="ch-command__group-title"
					>
						{{ group.name }}
					</div>

					<div
						v-for="item in group.items"
						:id="`${baseId}-${item.id}`"
						:key="item.id"
						:class="['ch-command__item', {
							'is-active': item.id === activeItemId,
						}]"
						role="option"
						:aria-selected="item.id === activeItemId"
						@pointermove="hoverItem(item)"
						@mousedown.prevent
						@click="emit('select', item)"
					>
						<span
							v-if="item.icon"
							class="ch-command__icon"
							style="display: flex"
							v-html="getIconSvg(item.icon)"
						>
						</span>

						<span
							class="ch-command__label"
						>
							<template
								v-for="(part, partIndex) in splitHighlight(item.title, query)"
								:key="partIndex"
							>
								<mark
									v-if="part.isMatch"
									class="ch-hl"
								>
									{{ part.text }}
								</mark>

								<template
									v-else
								>
									{{ part.text }}
								</template>
							</template>
						</span>

						<kbd
							v-if="item.shortcut"
							class="ch-command__shortcut"
						>
							{{ item.shortcut }}
						</kbd>
					</div>
				</div>

				<div
					v-if="!visibleItems.length"
					class="ch-command__empty"
				>
					{{ emptyText }}
				</div>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUpdated, ref } from "vue";

import { ICONS } from "@/utils/icons";
import { splitHighlight } from "@/utils/option";
import { createUid } from "@/utils/uid";

import type { CommandItem } from "@/types";
import type { IconName } from "@/utils/icons";

interface CommandPanelProps {
	items: CommandItem[];
	placeholder: string;
	emptyText: string;
	isFloating?: boolean;
}

interface CommandGroup {
	name: string;
	items: CommandItem[];
}

const props = withDefaults(defineProps<CommandPanelProps>(), {
	isFloating: false,
});

const emit = defineEmits<{
	select: [item: CommandItem];
}>();

const baseId = createUid("ch-command");
const listboxId = `${baseId}-list`;
const query = ref("");
const activeId = ref<string | null>(null);
const inputRef = ref<HTMLInputElement | null>(null);
const listRef = ref<HTMLElement | null>(null);
const innerRef = ref<HTMLElement | null>(null);
const indicatorRef = ref<HTMLElement | null>(null);
let shouldRevealActive = false;

const groups = computed(() => groupCommands(props.items, query.value));

const visibleItems = computed(() => {
	const result: CommandItem[] = [];

	for (const group of groups.value) {
		for (const item of group.items) {
			result.push(item);
		}
	}

	return result;
});

const activeItem = computed(() => visibleItems.value.find((item) => item.id === activeId.value) || visibleItems.value[0] || null);

const activeItemId = computed(() => (activeItem.value ? activeItem.value.id : null));

/**
 * 判断命令标题或关键词是否包含关键字，忽略大小写
 * @param item 命令
 * @param keywordText 关键字
 */
function matchCommand(item: CommandItem, keywordText: string): boolean {
	const keyword = keywordText.trim().toLowerCase();

	if (!keyword) {
		return true;
	}

	if (item.title.toLowerCase().includes(keyword)) {
		return true;
	}

	for (const word of item.keywords || []) {
		if (word.toLowerCase().includes(keyword)) {
			return true;
		}
	}

	return false;
}

/**
 * 过滤命令并按分组首次出现的顺序归组，未分组的命令归入无标题分组
 * @param items 命令列表
 * @param keywordText 关键字
 */
function groupCommands(items: CommandItem[], keywordText: string): CommandGroup[] {
	const result: CommandGroup[] = [];
	const groupByName = new Map<string, CommandGroup>();

	for (const item of items) {
		if (!matchCommand(item, keywordText)) {
			continue;
		}

		const name = item.group || "";
		let group = groupByName.get(name);

		if (!group) {
			group = {
				name,
				items: [],
			};
			groupByName.set(name, group);
			result.push(group);
		}

		group.items.push(item);
	}

	return result;
}

/**
 * 获取内置图标的 SVG 字符串
 * @param name 图标名
 */
function getIconSvg(name: string): string {
	return ICONS[name as IconName] || "";
}

/**
 * 滚动列表使高亮项完整可见
 * @param list 列表元素
 * @param item 高亮项
 */
function scrollItemIntoList(list: HTMLElement, item: HTMLElement): void {
	const top = item.offsetTop;
	const bottom = top + item.offsetHeight;

	if (top < list.scrollTop) {
		list.scrollTop = top;
	} else if (bottom > list.scrollTop + list.clientHeight) {
		list.scrollTop = bottom - list.clientHeight;
	}
}

/**
 * 移动高亮背景块到高亮项，从隐藏状态出现时不播放滑动
 * @param indicator 背景块
 * @param item 高亮项
 */
function placeIndicator(indicator: HTMLElement, item: HTMLElement | null): void {
	if (!item) {
		indicator.classList.remove("is-shown");

		return;
	}

	const isAppearing = !indicator.classList.contains("is-shown");

	if (isAppearing) {
		indicator.style.transition = "none";
	}

	indicator.style.height = `${item.offsetHeight}px`;
	indicator.style.transform = `translateY(${item.offsetTop}px)`;
	indicator.classList.add("is-shown");

	if (isAppearing) {
		void indicator.offsetWidth;
		indicator.style.transition = "";
	}
}

/**
 * 按内容同步列表高度与高亮背景块位置
 */
function syncLayout(): void {
	const list = listRef.value;
	const inner = innerRef.value;
	const indicator = indicatorRef.value;

	if (!list || !inner || !indicator) {
		return;
	}

	list.style.height = `${inner.offsetHeight}px`;

	const activeElement = inner.querySelector<HTMLElement>(".ch-command__item.is-active");

	placeIndicator(indicator, activeElement);

	if (activeElement && shouldRevealActive) {
		scrollItemIntoList(list, activeElement);
	}

	shouldRevealActive = false;
}

/**
 * 按方向移动高亮项，首尾循环
 * @param step 移动步数
 */
function moveActive(step: number): void {
	const list = visibleItems.value;

	if (!list.length) {
		return;
	}

	const index = list.findIndex((item) => item.id === activeItemId.value);
	const nextIndex = (index + step + list.length) % list.length;

	shouldRevealActive = true;
	activeId.value = list[nextIndex].id;
}

/**
 * 鼠标移动到命令上时高亮该命令
 * @param item 命令
 */
function hoverItem(item: CommandItem): void {
	if (item.id !== activeItemId.value) {
		activeId.value = item.id;
	}
}

/**
 * 处理方向键与回车
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	if (event.key === "ArrowDown") {
		event.preventDefault();
		moveActive(1);
	} else if (event.key === "ArrowUp") {
		event.preventDefault();
		moveActive(-1);
	} else if (event.key === "Enter" && activeItem.value && !event.isComposing) {
		event.preventDefault();
		emit("select", activeItem.value);
	}
}

/**
 * 聚焦搜索框
 */
function focusInput(): void {
	inputRef.value?.focus({
		preventScroll: true,
	});
}

onMounted(syncLayout);

onUpdated(syncLayout);

defineExpose({
	focusInput,
});
</script>
