<!--
顶部导航，支持悬停跟随高亮、大菜单、透明转实色、居中菜单与窄屏汉堡菜单
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<header
		ref="rootRef"
		class="ch-navbar"
		:class="[
			`ch-navbar--${variant}`,
			{
				'is-open': isPanelOpen,
				'is-sticky': sticky,
				'is-compact': compact,
				'is-transparent': transparent,
				'is-scrolled': isScrolled || isPanelOpen || Boolean(megaItem),
				'is-mega': Boolean(megaItem),
				'is-center': center,
			},
		]"
	>
		<div
			class="ch-navbar__in"
		>
			<div
				class="ch-navbar__brand"
			>
				<slot
					name="brand"
				>
				</slot>
			</div>

			<nav
				ref="menuRef"
				class="ch-navbar__menu"
				@mouseleave="hover.isOn = false"
			>
				<span
					class="ch-navbar__hover"
					:class="{
						'is-on': hover.isOn,
						'is-ready': hover.isReady,
					}"
					:style="{
						width: `${hover.width}px`,
						transform: `translateX(${hover.offset}px)`,
					}"
				>
				</span>

				<span
					class="ch-navbar__ink"
					:class="{
						'is-ready': ink.isReady,
					}"
					:style="{
						width: `${ink.width}px`,
						transform: `translateX(${ink.offset}px)`,
					}"
				>
				</span>

				<div
					v-for="(item, itemIndex) in items"
					:key="item.value"
					:ref="(element) => setCellElement(element, itemIndex)"
					class="ch-navbar__cell"
					:class="{
						'is-sub-open': openSubIndex === itemIndex,
					}"
					@mouseenter="enterCell(itemIndex, item)"
					@mouseleave="leaveCell"
				>
					<a
						:href="item.href || '#'"
						class="ch-navbar__item"
						:class="{
							'is-active': itemIndex === activeTopIndex,
						}"
						:aria-current="itemIndex === activeTopIndex ? 'page' : undefined"
						:aria-expanded="item.children ? openSubIndex === itemIndex : undefined"
						@click.prevent="clickItem(item, itemIndex)"
					>
						<span>
							{{ item.label }}
						</span>

						<span
							v-if="item.badge"
							class="ch-navbar__badge"
						>
							{{ item.badge }}
						</span>

						<span
							v-if="item.children"
							class="ch-navbar__caret"
							v-html="ICONS.chev"
						>
						</span>
					</a>
				</div>
			</nav>

			<div
				class="ch-navbar__actions"
			>
				<slot
					name="actions"
				>
				</slot>
			</div>

			<button
				type="button"
				class="ch-navbar__burger"
				:class="{
					'is-open': isPanelOpen,
				}"
				:aria-expanded="isPanelOpen"
				aria-label="菜单"
				@click="isPanelOpen = !isPanelOpen"
			>
				<span>
				</span>

				<span>
				</span>

				<span>
				</span>
			</button>
		</div>

		<Transition
			name="ch-mega"
		>
			<div
				v-if="megaItem"
				class="ch-navbar__mega"
				@mouseenter="keepSubmenu"
				@mouseleave="leaveCell"
			>
				<div
					class="ch-navbar__mega-size"
					:style="megaHeight ? { height: `${megaHeight}px` } : undefined"
				>
					<Transition
						:name="`ch-mega-${megaDirection}`"
					>
						<div
							:key="openSubIndex"
							:ref="setMegaElement"
							class="ch-navbar__mega-in"
						>
							<div>
								<div
									class="ch-navbar__mega-title"
								>
									{{ megaItem.label }}
								</div>

								<div
									class="ch-navbar__mega-links"
									:style="{
										'--cols': megaColumns,
									}"
								>
									<a
										v-for="(child, childIndex) in megaItem.children"
										:key="child.value"
										:href="child.href || '#'"
										class="ch-navbar__subitem"
										:class="{
											'is-active': child.value === innerValue,
										}"
										:style="{
											animationDelay: `${childIndex * SUBITEM_STAGGER_MS}ms`,
										}"
										@click.prevent="selectItem(child)"
									>
										<span
											v-if="child.icon"
											class="ch-navbar__subicon"
											v-html="child.icon"
										>
										</span>

										<span>
											<b>
												{{ child.label }}
											</b>

											<small
												v-if="child.desc"
											>
												{{ child.desc }}
											</small>
										</span>
									</a>
								</div>
							</div>

							<a
								v-if="megaItem.featured"
								:href="megaItem.featured.href || '#'"
								class="ch-navbar__feat"
								@click.prevent
							>
								<span
									class="ch-navbar__feat-img"
								>
									<img
										:src="megaItem.featured.image"
										alt=""
									/>
								</span>

								<b>
									{{ megaItem.featured.title }}
								</b>

								<small>
									{{ megaItem.featured.desc }}
								</small>
							</a>
						</div>
					</Transition>
				</div>
			</div>
		</Transition>

		<Transition
			name="ch-navpanel"
		>
			<div
				v-if="isPanelOpen"
				class="ch-navbar__panel"
			>
				<template
					v-for="(item, itemIndex) in items"
					:key="item.value"
				>
					<a
						:href="item.href || '#'"
						class="ch-navbar__pitem"
						:class="{
							'is-active': itemIndex === activeTopIndex && !item.children,
						}"
						:style="{
							animationDelay: `${itemIndex * PANEL_STAGGER_MS}ms`,
						}"
						@click.prevent="selectPanelItem(item)"
					>
						<span>
							{{ item.label }}
						</span>

						<span
							v-if="item.badge"
							class="ch-navbar__badge"
						>
							{{ item.badge }}
						</span>
					</a>

					<div
						v-if="item.children"
						class="ch-navbar__psub"
					>
						<a
							v-for="(child, childIndex) in item.children"
							:key="child.value"
							:href="child.href || '#'"
							:class="{
								'is-active': child.value === innerValue,
							}"
							:style="{
								animationDelay: `${itemIndex * PANEL_STAGGER_MS + childIndex * PANEL_CHILD_STAGGER_MS}ms`,
							}"
							@click.prevent="selectItem(child)"
						>
							{{ child.label }}
						</a>
					</div>
				</template>

				<div
					v-if="$slots.actions"
					class="ch-navbar__pactions"
				>
					<slot
						name="actions"
					>
					</slot>
				</div>
			</div>
		</Transition>
	</header>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";

import { getScrollHost, getScrollInfo } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { ComponentPublicInstance } from "vue";
import type { NavItem } from "@/types";
import type { ScrollHost } from "@/utils/dom";

interface NavbarProps {
	modelValue?: string;
	items?: NavItem[];
	variant?: "line" | "pill";
	sticky?: boolean;
	compact?: boolean;
	transparent?: boolean;
	center?: boolean;
	scrollTarget?: string;
	scrollOffset?: number;
}

const SUBITEM_STAGGER_MS = 30;

const PANEL_STAGGER_MS = 40;

const PANEL_CHILD_STAGGER_MS = 25;

const SUBMENU_SWITCH_DELAY_MS = 80;

const SUBMENU_HIDE_DELAY_MS = 140;

const MEGA_RESET_DELAY_MS = 300;

const MEGA_SINGLE_COLUMN_LIMIT = 3;

const MEGA_DOUBLE_COLUMNS = 2;

const props = withDefaults(defineProps<NavbarProps>(), {
	modelValue: undefined,
	items: () => [],
	variant: "line",
	scrollTarget: "window",
	scrollOffset: 24,
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	select: [item: NavItem];
}>();

const innerValue = ref(props.modelValue ?? (props.items.length ? props.items[0].value : ""));
const isPanelOpen = ref(false);
const isScrolled = ref(false);
const openSubIndex = ref(-1);
const megaHeight = ref(0);
const megaDirection = ref<"next" | "prev">("next");
const rootRef = ref<HTMLElement | null>(null);
const menuRef = ref<HTMLElement | null>(null);
const cellElements: Array<HTMLElement | null> = [];
const ink = reactive({
	offset: 0,
	width: 0,
	isReady: false,
});
const hover = reactive({
	offset: 0,
	width: 0,
	isOn: false,
	isReady: false,
});
let submenuTimer: ReturnType<typeof setTimeout> | null = null;
let scrollHost: ScrollHost | null = null;
let resizeObserver: ResizeObserver | null = null;

const activeTopIndex = computed(() => {
	return props.items.findIndex((item) => {
		if (item.value === innerValue.value) {
			return true;
		}

		return Boolean(item.children && item.children.some((child) => child.value === innerValue.value));
	});
});

const megaItem = computed<NavItem | null>(() => {
	const item = props.items[openSubIndex.value];

	return item && item.children ? item : null;
});

const megaColumns = computed(() => {
	const item = megaItem.value;

	if (!item || !item.children) {
		return 1;
	}

	if (item.cols) {
		return item.cols;
	}

	return item.children.length > MEGA_SINGLE_COLUMN_LIMIT ? MEGA_DOUBLE_COLUMNS : 1;
});

watch(() => props.modelValue, (value) => {
	if (value !== undefined) {
		innerValue.value = value;
	}
});

watch([innerValue, () => props.items, () => props.compact, () => props.variant], () => {
	void nextTick(measureInk);
});

watch(openSubIndex, (current, previous) => {
	if (current > -1 && previous > -1) {
		megaDirection.value = current > previous ? "next" : "prev";
	}

	if (current < 0) {
		setTimeout(() => {
			if (openSubIndex.value < 0) {
				megaHeight.value = 0;
			}
		}, MEGA_RESET_DELAY_MS);
	}
});

onMounted(() => {
	void nextTick(measureInk);

	if (typeof ResizeObserver !== "undefined" && menuRef.value) {
		resizeObserver = new ResizeObserver(measureInk);
		resizeObserver.observe(menuRef.value);
	}

	if (document.fonts) {
		void document.fonts.ready.then(measureInk);
	}

	if (props.transparent) {
		scrollHost = getScrollHost(rootRef.value, props.scrollTarget);
		scrollHost.addEventListener("scroll", updateScrolled, {
			passive: true,
		});
		updateScrolled();
	}
});

onBeforeUnmount(() => {
	if (resizeObserver) {
		resizeObserver.disconnect();
	}

	clearSubmenuTimer();

	if (scrollHost) {
		scrollHost.removeEventListener("scroll", updateScrolled);
	}
});

/**
 * 记录顶层菜单单元格元素
 * @param element 单元格元素
 * @param itemIndex 菜单序号
 */
function setCellElement(element: Element | ComponentPublicInstance | null, itemIndex: number): void {
	cellElements[itemIndex] = element instanceof HTMLElement ? element : null;
}

/**
 * 记录大菜单内容元素并同步其高度用于高度过渡
 * @param element 大菜单内容元素
 */
function setMegaElement(element: Element | ComponentPublicInstance | null): void {
	if (element instanceof HTMLElement) {
		void nextTick(() => {
			megaHeight.value = element.offsetHeight;
		});
	}
}

/**
 * 测量当前顶层菜单位置并移动指示条
 */
function measureInk(): void {
	const element = cellElements[activeTopIndex.value];

	if (!element) {
		ink.width = 0;

		return;
	}

	ink.offset = element.offsetLeft;
	ink.width = element.offsetWidth;

	if (!ink.isReady) {
		requestAnimationFrame(() => {
			requestAnimationFrame(() => {
				ink.isReady = true;
			});
		});
	}
}

/**
 * 读取滚动距离决定透明导航是否变为实色
 */
function updateScrolled(): void {
	if (scrollHost) {
		isScrolled.value = getScrollInfo(scrollHost).top > props.scrollOffset;
	}
}

/**
 * 清除子菜单切换计时
 */
function clearSubmenuTimer(): void {
	if (submenuTimer !== null) {
		clearTimeout(submenuTimer);
		submenuTimer = null;
	}
}

/**
 * 指针进入顶层菜单时移动悬停高亮并按需展开大菜单
 * @param itemIndex 菜单序号
 * @param item 菜单项
 */
function enterCell(itemIndex: number, item: NavItem): void {
	const element = cellElements[itemIndex];

	if (element) {
		hover.offset = element.offsetLeft;
		hover.width = element.offsetWidth;

		if (!hover.isOn) {
			hover.isReady = false;
			requestAnimationFrame(() => {
				hover.isReady = true;
			});
		}

		hover.isOn = true;
	}

	clearSubmenuTimer();

	if (item.children) {
		openSubIndex.value = itemIndex;

		return;
	}

	submenuTimer = setTimeout(() => {
		openSubIndex.value = -1;
	}, SUBMENU_SWITCH_DELAY_MS);
}

/**
 * 指针离开菜单时延迟收起大菜单
 */
function leaveCell(): void {
	clearSubmenuTimer();
	submenuTimer = setTimeout(() => {
		openSubIndex.value = -1;
	}, SUBMENU_HIDE_DELAY_MS);
}

/**
 * 指针进入大菜单时保持展开
 */
function keepSubmenu(): void {
	clearSubmenuTimer();
}

/**
 * 选中菜单项并收起全部弹出内容
 * @param item 菜单项
 */
function selectItem(item: NavItem): void {
	innerValue.value = item.value;
	emit("update:modelValue", item.value);
	emit("select", item);
	isPanelOpen.value = false;
	openSubIndex.value = -1;
}

/**
 * 点击顶层菜单，有子菜单时切换大菜单
 * @param item 菜单项
 * @param itemIndex 菜单序号
 */
function clickItem(item: NavItem, itemIndex: number): void {
	if (item.children) {
		openSubIndex.value = openSubIndex.value === itemIndex ? -1 : itemIndex;

		return;
	}

	selectItem(item);
}

/**
 * 汉堡菜单中点击顶层项，只有叶子项会触发选择
 * @param item 菜单项
 */
function selectPanelItem(item: NavItem): void {
	if (!item.children) {
		selectItem(item);
	}
}
</script>
