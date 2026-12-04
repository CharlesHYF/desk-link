<!--
按来源类型筛选的检索片段卡片列表
创建日期：2026-10-14
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-ctx"
	>
		<div
			class="ch-ctx__head"
		>
			<div
				class="ch-ctx__heading"
			>
				<span
					class="ch-ctx__title"
				>
					{{ title }}
				</span>

				<span
					class="ch-ctx__total"
				>
					{{ total ?? items.length }}
				</span>
			</div>

			<div
				v-if="hasFilters"
				class="ch-ctx__filters"
				role="group"
				aria-label="按来源类型筛选"
			>
				<button
					v-for="filter in filters"
					:key="filter.key"
					type="button"
					:class="['ch-ctx__filter', {
						'is-active': filter.key === activeFilterKey,
					}]"
					:aria-pressed="filter.key === activeFilterKey"
					@click="changeFilter(filter.key)"
				>
					{{ filter.label }}

					<span
						class="ch-ctx__filter-count"
					>
						{{ filter.count }}
					</span>
				</button>
			</div>
		</div>

		<div
			v-if="!items.length"
			class="ch-ctx__empty"
		>
			暂无片段
		</div>

		<div
			v-else
			ref="listRef"
			class="ch-ctx__list"
		>
			<article
				v-for="item in items"
				:key="item.id"
				class="ch-ctx__card"
				:data-id="item.id"
				:hidden="isCardHidden(item)"
			>
				<header
					class="ch-ctx__card-head"
				>
					<span
						class="ch-ctx__card-icon"
						style="display: flex"
						v-html="LINES_ICON"
					>
					</span>

					<span
						class="ch-ctx__card-title"
					>
						{{ item.title }}
					</span>

					<span
						class="ch-ctx__chars"
					>
						{{ `${formatCharacters(getChunkCharacters(item))} 字符` }}
					</span>
				</header>

				<div
					class="ch-ctx__card-body"
				>
					<p
						:class="['ch-ctx__content', {
							'is-clamped': !expandedIds.has(item.id),
						}]"
					>
						{{ item.content }}
					</p>

					<button
						v-if="expandedIds.has(item.id) || overflowIds.has(item.id)"
						type="button"
						class="ch-ctx__more"
						:aria-expanded="expandedIds.has(item.id)"
						@click="toggleExpanded(item.id)"
					>
						{{ expandedIds.has(item.id) ? "收起" : "展开" }}
					</button>

					<button
						type="button"
						class="ch-ctx__source"
						:title="`打开 ${item.source.name}`"
						@click="emit('open-source', item)"
					>
						<span
							:class="getBadgeClassName(item.source.type)"
						>
							{{ getSourceTypeKey(item.source.type).toUpperCase() }}
						</span>

						<span
							class="ch-ctx__source-name"
						>
							{{ item.source.name }}
						</span>

						<span
							class="ch-ctx__source-link"
							style="display: flex"
							v-html="EXTERNAL_ICON"
						>
						</span>
					</button>
				</div>
			</article>

			<div
				ref="ghostRef"
				class="ch-ctx__ghosts"
			>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useInView } from "@/composables/useMotion";
import { getMotionSpeed } from "@/utils/dom";

import type { ContextChunk } from "@/types";

interface ContextCardsProps {
	items?: ContextChunk[];
	title?: string;
	total?: number;
}

interface ContextFilter {
	key: string;
	label: string;
	count: number;
}

interface CardSnapshot {
	rect: DOMRect;
	element: HTMLElement;
}

interface ListSnapshot {
	listRect: DOMRect;
	cards: Map<string, CardSnapshot>;
}

defineOptions({
	name: "ChContextCards",
});

const ALL_FILTER_KEY = "all";

const ALL_FILTER_LABEL = "全部";

const KNOWN_SOURCE_TYPES = new Set(["pdf", "csv", "doc"]);

const FLIP_MS = 460;

const FADE_MS = 280;

const FADE_SCALE = 0.96;

const REVEAL_MS = 420;

const REVEAL_STAGGER_MS = 70;

const REVEAL_OFFSET_PX = 8;

const OVERFLOW_TOLERANCE_PX = 1;

const MOTION_EASING = "cubic-bezier(0.32, 0.72, 0, 1)";

const LINES_ICON = "<svg viewBox=\"0 0 16 16\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.6\" stroke-linecap=\"round\"><path d=\"M3 4.5h10M3 8h10M3 11.5h6\"/></svg>";

const EXTERNAL_ICON = "<svg viewBox=\"0 0 16 16\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.6\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"M6 4h6v6M12 4l-7.5 7.5\"/></svg>";

const props = withDefaults(defineProps<ContextCardsProps>(), {
	items: () => [],
	title: "All chunks",
	total: undefined,
});

const emit = defineEmits<{
	"open-source": [item: ContextChunk];
}>();

const filterKey = ref(ALL_FILTER_KEY);
const expandedIds = ref(new Set<string>());
const overflowIds = ref(new Set<string>());
const listRef = ref<HTMLElement | null>(null);
const ghostRef = ref<HTMLElement | null>(null);

const filters = computed(() => buildSourceFilters(props.items));

const activeFilterKey = computed(() => {
	const isValid = filters.value.some((filter) => filter.key === filterKey.value);

	return isValid ? filterKey.value : ALL_FILTER_KEY;
});

const hasFilters = computed(() => filters.value.length > 2);

/**
 * 获取来源类型的筛选键，统一为小写
 * @param type 来源类型
 */
function getSourceTypeKey(type: string): string {
	return String(type || "").trim().toLowerCase();
}

/**
 * 获取来源类型徽标的颜色类名，未知类型使用灰色
 * @param type 来源类型
 */
function getBadgeClassName(type: string): string {
	const key = getSourceTypeKey(type);

	if (KNOWN_SOURCE_TYPES.has(key)) {
		return `ch-ctx__badge is-${key}`;
	}

	return "ch-ctx__badge";
}

/**
 * 按千分位格式化字符数
 * @param count 字符数
 */
function formatCharacters(count: number): string {
	return Math.max(0, Math.round(count)).toLocaleString("en-US");
}

/**
 * 获取片段字符数，未提供时按正文长度计算
 * @param item 片段
 */
function getChunkCharacters(item: ContextChunk): number {
	if (typeof item.characters === "number") {
		return item.characters;
	}

	return item.content.length;
}

/**
 * 按数据中出现的来源类型组装筛选标签，首项为全部
 * @param items 片段列表
 */
function buildSourceFilters(items: ContextChunk[]): ContextFilter[] {
	const result: ContextFilter[] = [
		{
			key: ALL_FILTER_KEY,
			label: ALL_FILTER_LABEL,
			count: items.length,
		},
	];
	const filterByKey = new Map<string, ContextFilter>();

	for (const item of items) {
		const key = getSourceTypeKey(item.source.type);
		const existing = filterByKey.get(key);

		if (existing) {
			existing.count += 1;
			continue;
		}

		const filter: ContextFilter = {
			key,
			label: key.toUpperCase(),
			count: 1,
		};

		filterByKey.set(key, filter);
		result.push(filter);
	}

	return result;
}

/**
 * 判断片段是否被当前筛选隐藏
 * @param item 片段
 */
function isCardHidden(item: ContextChunk): boolean {
	return activeFilterKey.value !== ALL_FILTER_KEY && getSourceTypeKey(item.source.type) !== activeFilterKey.value;
}

/**
 * 读取列表中可见卡片的位置，用于筛选或展开后的 FLIP 动画
 * @param list 列表元素
 */
function readListSnapshot(list: HTMLElement): ListSnapshot {
	const cards = new Map<string, CardSnapshot>();

	for (const card of list.querySelectorAll<HTMLElement>(".ch-ctx__card")) {
		if (card.hidden) {
			continue;
		}

		cards.set(card.dataset.id || "", {
			rect: card.getBoundingClientRect(),
			element: card,
		});
	}

	return {
		listRect: list.getBoundingClientRect(),
		cards,
	};
}

/**
 * 取消卡片上进行中的动画，从当前视觉位置重新计算
 * @param card 卡片元素
 */
function cancelCardAnimations(card: HTMLElement): void {
	if (typeof card.getAnimations !== "function") {
		return;
	}

	for (const animation of card.getAnimations()) {
		animation.cancel();
	}
}

/**
 * 在原位置复制被筛掉的卡片并淡出，结束后移除副本
 * @param ghostLayer 副本容器
 * @param snapshot 卡片位置记录
 * @param listRect 列表位置
 * @param speed 动效速度
 */
function playLeavingGhost(ghostLayer: HTMLElement, snapshot: CardSnapshot, listRect: DOMRect, speed: number): void {
	const ghost = snapshot.element.cloneNode(true) as HTMLElement;

	ghost.hidden = false;
	ghost.removeAttribute("data-id");
	ghost.classList.add("is-ghost");
	ghost.setAttribute("aria-hidden", "true");
	ghost.inert = true;
	ghost.style.left = `${snapshot.rect.left - listRect.left}px`;
	ghost.style.top = `${snapshot.rect.top - listRect.top}px`;
	ghost.style.width = `${snapshot.rect.width}px`;
	ghost.style.height = `${snapshot.rect.height}px`;
	ghostLayer.appendChild(ghost);

	if (typeof ghost.animate !== "function") {
		ghost.remove();

		return;
	}

	const animation = ghost.animate([
		{
			opacity: 1,
			transform: "none",
		},

		{
			opacity: 0,
			transform: `scale(${FADE_SCALE})`,
		},
	], {
		duration: FADE_MS * speed,
		easing: MOTION_EASING,
		fill: "forwards",
	});

	animation.onfinish = () => {
		ghost.remove();
	};
}

/**
 * 对比前后位置播放 FLIP：保留的卡片平滑移动，新出现的淡入，消失的淡出
 * @param list 列表元素
 * @param ghostLayer 副本容器
 * @param snapshot 变化前的位置记录
 */
function playListFlip(list: HTMLElement, ghostLayer: HTMLElement, snapshot: ListSnapshot): void {
	const speed = getMotionSpeed();

	if (speed <= 0) {
		return;
	}

	const visibleIds = new Set<string>();

	for (const card of list.querySelectorAll<HTMLElement>(".ch-ctx__card")) {
		if (card.hidden) {
			continue;
		}

		const id = card.dataset.id || "";
		const previous = snapshot.cards.get(id);

		visibleIds.add(id);

		if (typeof card.animate !== "function") {
			continue;
		}

		cancelCardAnimations(card);

		if (!previous) {
			card.animate([
				{
					opacity: 0,
					transform: `scale(${FADE_SCALE})`,
				},

				{
					opacity: 1,
					transform: "none",
				},
			], {
				duration: FADE_MS * speed,
				easing: MOTION_EASING,
			});
			continue;
		}

		const rect = card.getBoundingClientRect();
		const offsetX = previous.rect.left - rect.left;
		const offsetY = previous.rect.top - rect.top;

		if (!offsetX && !offsetY) {
			continue;
		}

		card.animate([
			{
				transform: `translate(${offsetX}px, ${offsetY}px)`,
			},

			{
				transform: "none",
			},
		], {
			duration: FLIP_MS * speed,
			easing: MOTION_EASING,
		});
	}

	for (const [id, previous] of snapshot.cards) {
		if (visibleIds.has(id)) {
			continue;
		}

		playLeavingGhost(ghostLayer, previous, snapshot.listRect, speed);
	}
}

/**
 * 片段卡片首次进入视口时依次浮现
 * @param list 列表元素
 */
function playListReveal(list: HTMLElement): void {
	const speed = getMotionSpeed();

	if (speed <= 0) {
		return;
	}

	let index = 0;

	for (const card of list.querySelectorAll<HTMLElement>(".ch-ctx__card")) {
		if (card.hidden || typeof card.animate !== "function") {
			continue;
		}

		card.animate([
			{
				opacity: 0,
				transform: `translateY(${REVEAL_OFFSET_PX}px)`,
			},

			{
				opacity: 1,
				transform: "none",
			},
		], {
			duration: REVEAL_MS * speed,
			delay: index * REVEAL_STAGGER_MS * speed,
			easing: MOTION_EASING,
			fill: "backwards",
		});
		index += 1;
	}
}

/**
 * 检查折叠正文是否超过三行，隐藏的卡片保留上一次结果
 */
function measureOverflow(): void {
	const list = listRef.value;

	if (!list) {
		return;
	}

	const next = new Set(overflowIds.value);
	let isChanged = false;

	for (const content of list.querySelectorAll<HTMLElement>(".ch-ctx__content.is-clamped")) {
		const card = content.closest<HTMLElement>(".ch-ctx__card");

		if (!card || card.hidden) {
			continue;
		}

		const id = card.dataset.id || "";
		const isOverflow = content.scrollHeight - content.clientHeight > OVERFLOW_TOLERANCE_PX;

		if (isOverflow === next.has(id)) {
			continue;
		}

		isChanged = true;

		if (isOverflow) {
			next.add(id);
		} else {
			next.delete(id);
		}
	}

	if (isChanged) {
		overflowIds.value = next;
	}
}

/**
 * 记录变化前的卡片位置，执行变更并在界面更新后播放 FLIP
 * @param mutate 变更函数
 */
async function runWithFlip(mutate: () => void): Promise<void> {
	const snapshot = listRef.value ? readListSnapshot(listRef.value) : null;

	mutate();
	await nextTick();

	if (snapshot && listRef.value && ghostRef.value) {
		playListFlip(listRef.value, ghostRef.value, snapshot);
	}
}

/**
 * 切换来源类型筛选
 * @param key 筛选键
 */
function changeFilter(key: string): void {
	if (key === activeFilterKey.value) {
		return;
	}

	void runWithFlip(() => {
		filterKey.value = key;
	});
}

/**
 * 展开或收起片段正文
 * @param id 片段 id
 */
function toggleExpanded(id: string): void {
	void runWithFlip(() => {
		const next = new Set(expandedIds.value);

		if (next.has(id)) {
			next.delete(id);
		} else {
			next.add(id);
		}

		expandedIds.value = next;
	});
}

watch([() => props.items, activeFilterKey], measureOverflow, {
	flush: "post",
});

useInView(listRef, () => {
	if (listRef.value) {
		playListReveal(listRef.value);
	}
});

onMounted(() => {
	measureOverflow();
	window.addEventListener("resize", measureOverflow);
});

onBeforeUnmount(() => {
	window.removeEventListener("resize", measureOverflow);
});
</script>
