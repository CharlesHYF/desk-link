<!--
操作菜单，挂载到 body 并按可用空间向上或向下展开，支持键盘操作
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		ref="rootRef"
		class="ch-dropdown"
		@keydown="handleKeydown"
	>
		<span
			ref="triggerRef"
			class="ch-dropdown__trigger"
			@click="toggleMenu"
		>
			<slot
				:open="isOpen"
			>
			</slot>
		</span>

		<Teleport
			to="body"
		>
			<Transition
				name="ch-dropdown"
			>
				<div
					v-if="isOpen"
					ref="menuRef"
					class="ch-menu is-fixed"
					:class="{
						'is-end': align === 'end',
						'is-top': isUp,
					}"
					:style="floatingStyle"
					role="menu"
				>
					<template
						v-for="(item, itemIndex) in items"
						:key="itemIndex"
					>
						<div
							v-if="item.divider"
							class="ch-menu__sep"
						>
						</div>

						<button
							v-else
							type="button"
							role="menuitem"
							class="ch-menu__item"
							:class="{
								'is-danger': item.danger,
								'is-disabled': item.disabled,
								'is-hover': itemIndex === hoverIndex,
							}"
							:style="{
								animationDelay: `${itemIndex * ITEM_STAGGER_MS}ms`,
							}"
							@mouseenter="hoverIndex = itemIndex"
							@click="pickItem(item)"
						>
							{{ item.label }}

							<kbd
								v-if="item.kbd"
							>
								{{ item.kbd }}
							</kbd>
						</button>
					</template>
				</div>
			</Transition>
		</Teleport>
	</div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";

import { useFloating } from "@/composables/useFloating";
import { useRateLimit } from "@/composables/useRateLimit";
import { DEFAULT_RATE_MS } from "@/constants";

import type { MenuItem, RateLimitMode } from "@/types";

interface DropdownProps {
	items?: MenuItem[];
	align?: "start" | "end";
	up?: boolean;
	rateLimit?: RateLimitMode;
	rateMs?: number;
}

const ITEM_STAGGER_MS = 22;

const props = withDefaults(defineProps<DropdownProps>(), {
	items: () => [],
	align: "start",
	rateLimit: "none",
	rateMs: DEFAULT_RATE_MS,
});

const emit = defineEmits<{
	select: [item: MenuItem];
	trigger: [item: MenuItem];
}>();

const { run } = useRateLimit(props, false);
const isOpen = ref(false);
const hoverIndex = ref(-1);
const rootRef = ref<HTMLElement | null>(null);
const triggerRef = ref<HTMLElement | null>(null);
const menuRef = ref<HTMLElement | null>(null);
const { floatingStyle, isUp } = useFloating(triggerRef, menuRef, () => isOpen.value, {
	isAlignEnd: () => props.align === "end",
	isPreferUp: () => props.up,
});

onMounted(() => {
	document.addEventListener("pointerdown", closeOnOutside);
});

onBeforeUnmount(() => {
	document.removeEventListener("pointerdown", closeOnOutside);
});

/**
 * 收起菜单
 */
function closeMenu(): void {
	isOpen.value = false;
}

/**
 * 切换菜单展开状态
 */
function toggleMenu(): void {
	isOpen.value = !isOpen.value;
	hoverIndex.value = -1;
}

/**
 * 点击触发器与菜单之外的区域时收起
 * @param event 指针事件
 */
function closeOnOutside(event: PointerEvent): void {
	if (!isOpen.value) {
		return;
	}

	const target = event.target as Node;
	const isInsideRoot = Boolean(rootRef.value && rootRef.value.contains(target));
	const isInsideMenu = Boolean(menuRef.value && menuRef.value.contains(target));

	if (!isInsideRoot && !isInsideMenu) {
		closeMenu();
	}
}

/**
 * 选择菜单项并按限流策略派发 select
 * @param item 菜单项
 */
function pickItem(item: MenuItem | undefined): void {
	if (!item || item.disabled || item.divider) {
		return;
	}

	closeMenu();
	emit("trigger", item);
	run(() => {
		emit("select", item);
	});
}

/**
 * 方向键移动高亮、回车选择、Esc 收起
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	const actionIndexes: number[] = [];

	for (const [itemIndex, item] of props.items.entries()) {
		if (!item.divider && !item.disabled) {
			actionIndexes.push(itemIndex);
		}
	}

	if (!actionIndexes.length) {
		return;
	}

	const currentPosition = actionIndexes.indexOf(hoverIndex.value);

	if (event.key === "ArrowDown" || event.key === "ArrowUp") {
		event.preventDefault();
		isOpen.value = true;
		const step = event.key === "ArrowDown" ? 1 : -1;
		const nextPosition = (currentPosition + step + actionIndexes.length) % actionIndexes.length;
		hoverIndex.value = actionIndexes[nextPosition];

		return;
	}

	if (event.key === "Enter" && isOpen.value && currentPosition > -1) {
		event.preventDefault();
		pickItem(props.items[hoverIndex.value]);

		return;
	}

	if (event.key === "Escape") {
		closeMenu();
	}
}
</script>
