<!--
侧边栏，支持分组、子菜单、跟随指示条与折叠，折叠后悬停弹出子菜单
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<aside
		ref="rootRef"
		class="ch-sidebar"
		:class="{
			'is-collapsed': isCollapsed,
			'is-toggle-top': togglePosition === 'top',
		}"
		:style="{
			'--w': isCollapsed ? collapsedWidth : width,
		}"
	>
		<div
			v-if="$slots.header || togglePosition === 'top'"
			class="ch-sidebar__head"
		>
			<div
				class="ch-sidebar__brand"
			>
				<slot
					name="header"
					:collapsed="isCollapsed"
				>
				</slot>
			</div>

			<button
				v-if="togglePosition === 'top'"
				type="button"
				class="ch-icon-btn ch-sidebar__htoggle"
				:aria-label="isCollapsed ? '展开侧边栏' : toggleText"
				@mousedown.prevent
				@click="toggleCollapsed"
			>
				<span
					class="ch-sidebar__icon"
					v-html="ICONS.fold"
				>
				</span>
			</button>
		</div>

		<nav
			ref="navRef"
			class="ch-sidebar__nav"
		>
			<span
				class="ch-sidebar__bar"
				:class="{
					'is-ready': bar.isReady,
				}"
				:style="{
					height: `${bar.height}px`,
					transform: `translateY(${bar.offset}px)`,
					opacity: bar.isVisible ? 1 : 0,
				}"
			>
			</span>

			<div
				ref="listRef"
				class="ch-sidebar__list"
			>
				<template
					v-for="(section, sectionIndex) in sections"
					:key="sectionIndex"
				>
					<div
						v-if="section.title"
						class="ch-sidebar__group"
					>
						{{ section.title }}
					</div>

					<div
						v-for="item in section.items"
						:key="item.value"
						class="ch-sidebar__sub"
						:class="{
							'is-open': isItemOpen(item),
						}"
					>
						<button
							type="button"
							class="ch-sidebar__item"
							:data-key="item.value"
							:class="{
								'is-active': item.value === innerValue,
								'is-parent-active': hasActiveChild(item),
							}"
							:aria-expanded="item.children ? isItemOpen(item) : undefined"
							:aria-label="isCollapsed ? item.label : undefined"
							@click="selectItem(item)"
							@mouseenter="showFlyout(item, $event)"
							@mouseleave="hideFlyout"
						>
							<span
								class="ch-sidebar__icon"
								v-html="item.icon || ''"
							>
							</span>

							<span
								class="ch-sidebar__label"
							>
								{{ item.label }}
							</span>

							<span
								v-if="item.badge"
								class="ch-sidebar__badge"
							>
								{{ item.badge }}
							</span>

							<span
								v-if="item.children"
								class="ch-sidebar__arrow"
								v-html="ICONS.chev"
							>
							</span>
						</button>

						<div
							v-if="item.children"
							class="ch-sidebar__children"
						>
							<div
								class="ch-sidebar__children-in"
							>
								<button
									v-for="child in item.children"
									:key="child.value"
									type="button"
									class="ch-sidebar__item"
									:data-key="child.value"
									:class="{
										'is-active': child.value === innerValue,
									}"
									:tabindex="isItemOpen(item) && !isCollapsed ? 0 : -1"
									@click="selectItem(child)"
								>
									<span
										class="ch-sidebar__label"
									>
										{{ child.label }}
									</span>

									<span
										v-if="child.badge"
										class="ch-sidebar__badge"
									>
										{{ child.badge }}
									</span>
								</button>
							</div>
						</div>
					</div>
				</template>
			</div>
		</nav>

		<div
			v-if="$slots.footer || togglePosition !== 'top'"
			class="ch-sidebar__foot"
		>
			<slot
				name="footer"
				:collapsed="isCollapsed"
			>
			</slot>

			<button
				v-if="togglePosition !== 'top'"
				type="button"
				class="ch-sidebar__item ch-sidebar__toggle"
				:aria-label="isCollapsed ? '展开侧边栏' : toggleText"
				@mousedown.prevent
				@click="toggleCollapsed"
			>
				<span
					class="ch-sidebar__icon"
					v-html="ICONS.fold"
				>
				</span>

				<span
					class="ch-sidebar__label"
				>
					{{ toggleText }}
				</span>
			</button>
		</div>

		<Teleport
			to="body"
		>
			<Transition
				name="ch-fly"
			>
				<div
					v-if="flyout.isVisible && isCollapsed && flyout.item"
					class="ch-sidebar__fly"
					:style="{
						top: `${flyout.top}px`,
						left: `${flyout.left}px`,
					}"
					@mouseenter="keepFlyout"
					@mouseleave="hideFlyout"
				>
					<div
						class="ch-sidebar__fly-title"
					>
						{{ flyout.item.label }}
					</div>

					<button
						v-for="child in flyout.item.children || []"
						:key="child.value"
						type="button"
						class="ch-menu__item"
						:class="{
							'is-active-item': child.value === innerValue,
						}"
						@click="selectFlyoutItem(child)"
					>
						{{ child.label }}
					</button>
				</div>
			</Transition>
		</Teleport>
	</aside>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";

import { ICONS } from "@/utils/icons";

import type { NavItem, SideGroup } from "@/types";

interface SidebarProps {
	modelValue?: string;
	items?: SideGroup[];
	collapsed?: boolean;
	defaultOpen?: string[];
	accordion?: boolean;
	width?: string;
	collapsedWidth?: string;
	toggleText?: string;
	togglePosition?: "bottom" | "top";
}

interface SidebarSection {
	title: string;
	items: NavItem[];
}

interface FlyoutState {
	isVisible: boolean;
	top: number;
	left: number;
	item: NavItem | null;
}

const FLYOUT_GAP = 8;

const FLYOUT_OFFSET_TOP = 4;

const FLYOUT_HIDE_DELAY_MS = 140;

const props = withDefaults(defineProps<SidebarProps>(), {
	modelValue: "",
	items: () => [],
	defaultOpen: () => [],
	width: "248px",
	collapsedWidth: "68px",
	toggleText: "收起侧边栏",
	togglePosition: "bottom",
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	"update:collapsed": [value: boolean];
	select: [item: NavItem];
}>();

const innerValue = ref(props.modelValue);
const isCollapsed = ref(props.collapsed);
const openedValues = ref<string[]>([...props.defaultOpen]);
const rootRef = ref<HTMLElement | null>(null);
const navRef = ref<HTMLElement | null>(null);
const listRef = ref<HTMLElement | null>(null);
const bar = reactive({
	offset: 0,
	height: 0,
	isVisible: false,
	isReady: false,
});
const flyout = reactive<FlyoutState>({
	isVisible: false,
	top: 0,
	left: 0,
	item: null,
});
let resizeObserver: ResizeObserver | null = null;
let flyoutTimer: ReturnType<typeof setTimeout> | null = null;

const sections = computed<SidebarSection[]>(() => {
	const result: SidebarSection[] = [];

	for (const group of props.items) {
		result.push({
			title: group.group,
			items: group.children || [],
		});
	}

	return result;
});

const markedValue = computed(() => {
	const parent = findParent(innerValue.value);

	if (parent && (isCollapsed.value || !isItemOpen(parent))) {
		return parent.value;
	}

	return innerValue.value;
});

watch(() => props.modelValue, (value) => {
	innerValue.value = value;
});

watch(() => props.collapsed, (value) => {
	isCollapsed.value = value;
});

watch([markedValue, isCollapsed, openedValues], () => {
	void nextTick(measureBar);
});

openParentOf(innerValue.value);

onMounted(() => {
	void nextTick(measureBar);

	if (typeof ResizeObserver !== "undefined" && listRef.value) {
		resizeObserver = new ResizeObserver(measureBar);
		resizeObserver.observe(listRef.value);
	}
});

onBeforeUnmount(() => {
	if (resizeObserver) {
		resizeObserver.disconnect();
	}

	clearFlyoutTimer();
});

/**
 * 查找包含指定子项的父菜单
 * @param value 子项取值
 */
function findParent(value: string): NavItem | null {
	for (const section of sections.value) {
		for (const item of section.items) {
			if (item.children && item.children.some((child) => child.value === value)) {
				return item;
			}
		}
	}

	return null;
}

/**
 * 展开当前选中项所在的父菜单
 * @param value 选中项取值
 */
function openParentOf(value: string): void {
	const parent = findParent(value);

	if (parent && !openedValues.value.includes(parent.value)) {
		openedValues.value = [...openedValues.value, parent.value];
	}
}

/**
 * 判断子菜单是否展开
 * @param item 菜单项
 */
function isItemOpen(item: NavItem): boolean {
	return openedValues.value.includes(item.value);
}

/**
 * 判断菜单项是否包含当前选中的子项
 * @param item 菜单项
 */
function hasActiveChild(item: NavItem): boolean {
	return Boolean(item.children && item.children.some((child) => child.value === innerValue.value));
}

/**
 * 切换子菜单展开状态，手风琴模式下只保留一个
 * @param item 菜单项
 */
function toggleSubmenu(item: NavItem): void {
	if (isItemOpen(item)) {
		const remaining: string[] = [];

		for (const value of openedValues.value) {
			if (value !== item.value) {
				remaining.push(value);
			}
		}

		openedValues.value = remaining;

		return;
	}

	openedValues.value = props.accordion ? [item.value] : [...openedValues.value, item.value];
}

/**
 * 测量当前标记项位置并移动指示条
 */
function measureBar(): void {
	const nav = navRef.value;

	if (!nav) {
		return;
	}

	let marked: HTMLElement | null = null;

	for (const element of nav.querySelectorAll<HTMLElement>("[data-key]")) {
		if (element.dataset.key === markedValue.value) {
			marked = element;
		}
	}

	if (!marked) {
		bar.isVisible = false;

		return;
	}

	bar.offset = marked.offsetTop;
	bar.height = marked.offsetHeight;
	bar.isVisible = true;

	if (!bar.isReady) {
		requestAnimationFrame(() => {
			requestAnimationFrame(() => {
				bar.isReady = true;
			});
		});
	}
}

/**
 * 点击菜单项，父菜单切换展开，叶子项更新选中值
 * @param item 菜单项
 */
function selectItem(item: NavItem): void {
	if (item.children) {
		if (!isCollapsed.value) {
			toggleSubmenu(item);
		}

		return;
	}

	innerValue.value = item.value;
	emit("update:modelValue", item.value);
	emit("select", item);

	if (!isCollapsed.value) {
		openParentOf(item.value);
	}
}

/**
 * 切换侧边栏折叠状态
 */
function toggleCollapsed(): void {
	isCollapsed.value = !isCollapsed.value;
	emit("update:collapsed", isCollapsed.value);
	flyout.isVisible = false;
}

/**
 * 清除浮出菜单的隐藏计时
 */
function clearFlyoutTimer(): void {
	if (flyoutTimer !== null) {
		clearTimeout(flyoutTimer);
		flyoutTimer = null;
	}
}

/**
 * 折叠状态下悬停菜单项时在右侧弹出浮出菜单
 * @param item 菜单项
 * @param event 鼠标事件
 */
function showFlyout(item: NavItem, event: MouseEvent): void {
	if (!isCollapsed.value || !rootRef.value) {
		return;
	}

	clearFlyoutTimer();
	const itemRect = (event.currentTarget as HTMLElement).getBoundingClientRect();
	const sidebarRect = rootRef.value.getBoundingClientRect();
	flyout.item = item;
	flyout.top = itemRect.top - FLYOUT_OFFSET_TOP;
	flyout.left = sidebarRect.right + FLYOUT_GAP;
	flyout.isVisible = true;
}

/**
 * 延迟隐藏浮出菜单，便于指针移入菜单
 */
function hideFlyout(): void {
	clearFlyoutTimer();
	flyoutTimer = setTimeout(() => {
		flyout.isVisible = false;
	}, FLYOUT_HIDE_DELAY_MS);
}

/**
 * 指针移入浮出菜单时保持显示
 */
function keepFlyout(): void {
	clearFlyoutTimer();
}

/**
 * 在浮出菜单中选择子项
 * @param child 子项
 */
function selectFlyoutItem(child: NavItem): void {
	selectItem(child);
	flyout.isVisible = false;
}
</script>
