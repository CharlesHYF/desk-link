<!--
拖拽排序容器，支持列表与网格、跨容器分组、拖拽把手、让位动画与落位动画
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		ref="rootRef"
		class="ch-sortable"
		:class="{
			'is-grid': layout === 'grid',
			'has-handle': handle,
		}"
		@pointerdown="startPointer"
	>
		<div
			v-for="(item, itemIndex) in localItems"
			:key="keyOf(item, itemIndex)"
			class="ch-sortable__item"
			:class="{
				'is-placeholder': draggingKey === keyOf(item, itemIndex),
			}"
			:data-sort-key="keyOf(item, itemIndex)"
		>
			<slot
				name="item"
				:item="item"
				:index="itemIndex"
			>
				{{ item }}
			</slot>
		</div>
	</div>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { getMotionSpeed, getScrollHost } from "@/utils/dom";
import { captureItemRects, findContainerAt, findInsertIndex, playFlip, registerContainer } from "@/utils/sortable";
import { createUid } from "@/utils/uid";

import type { SortPayload } from "@/types";
import type { SortableContainer } from "@/utils/sortable";

interface SortableProps {
	modelValue?: unknown[];
	group?: string;
	layout?: "list" | "grid";
	handle?: boolean;
	disabled?: boolean;
	itemKey?: string;
}

interface DragSession {
	key: string;
	item: unknown;
	startX: number;
	startY: number;
	startRect: DOMRect | null;
	oldIndex: number;
	isActive: boolean;
	ghost: HTMLElement | null;
	current: SortableContainer;
}

const DRAG_THRESHOLD = 5;

const EDGE_SIZE = 60;

const EDGE_SCROLL_STEP = 12;

const DROP_ANIMATION_MS = 260;

const IGNORED_TARGETS = "button, a, input, textarea, select";

const props = withDefaults(defineProps<SortableProps>(), {
	modelValue: () => [],
	group: "",
	layout: "list",
	itemKey: "id",
});

const emit = defineEmits<{
	"update:modelValue": [items: unknown[]];
	sort: [payload: SortPayload];
}>();

const rootRef = ref<HTMLElement | null>(null);
const localItems = ref<unknown[]>([...props.modelValue]);
const draggingKey = ref<string | null>(null);
const fallbackGroup = createUid("sortable");
let session: DragSession | null = null;
let unregister: () => void = () => undefined;
let containerApi: SortableContainer | null = null;

watch(() => props.modelValue, (items) => {
	localItems.value = [...items];
});

onMounted(() => {
	if (!rootRef.value) {
		return;
	}

	containerApi = {
		element: rootRef.value,
		group: props.group || fallbackGroup,
		isGrid: () => props.layout === "grid",
		isDisabled: () => props.disabled,
		getItems: () => localItems.value,
		setItems: (items: unknown[]) => {
			localItems.value = items;
			emit("update:modelValue", items);
		},
		keyOf,
		setDraggingKey: (key: string | null) => {
			draggingKey.value = key;
		},
	};
	unregister = registerContainer(containerApi);
});

onBeforeUnmount(() => {
	unregister();
	stopListening();

	if (session && session.ghost) {
		session.ghost.remove();
	}
});

/**
 * 计算条目的稳定键，对象取 itemKey 字段，基础类型取自身
 * @param item 条目
 * @param itemIndex 条目序号
 */
function keyOf(item: unknown, itemIndex: number): string {
	if (item !== null && typeof item === "object") {
		const record = item as Record<string, unknown>;
		const value = record[props.itemKey];

		return value === undefined ? String(itemIndex) : String(value);
	}

	return String(item);
}

/**
 * 按下指针时记录拖拽起点，忽略把手之外与可交互控件上的按下
 * @param event 指针事件
 */
function startPointer(event: PointerEvent): void {
	const root = rootRef.value;

	if (event.button > 0 || props.disabled || !root || !containerApi) {
		return;
	}

	const target = event.target as HTMLElement;
	const itemElement = target.closest<HTMLElement>("[data-sort-key]");

	if (!itemElement || itemElement.parentElement !== root) {
		return;
	}

	const isOnHandle = Boolean(target.closest("[data-handle]"));

	if (props.handle && !isOnHandle) {
		return;
	}

	if (target.closest(IGNORED_TARGETS) && !isOnHandle) {
		return;
	}

	const key = itemElement.dataset.sortKey ?? "";
	const oldIndex = findIndexByKey(containerApi, key);
	session = {
		key,
		item: localItems.value[oldIndex],
		startX: event.clientX,
		startY: event.clientY,
		startRect: null,
		oldIndex,
		isActive: false,
		ghost: null,
		current: containerApi,
	};
	window.addEventListener("pointermove", movePointer, {
		passive: false,
	});
	window.addEventListener("pointerup", endPointer);
	window.addEventListener("pointercancel", endPointer);
}

/**
 * 查找键对应的条目序号
 * @param container 容器
 * @param key 条目键
 */
function findIndexByKey(container: SortableContainer, key: string): number {
	const items = container.getItems();

	for (const [itemIndex, item] of items.entries()) {
		if (container.keyOf(item, itemIndex) === key) {
			return itemIndex;
		}
	}

	return -1;
}

/**
 * 在容器的直接子元素中查找指定键的条目元素
 * @param container 容器元素
 * @param key 条目键
 */
function findItemElement(container: HTMLElement, key: string): HTMLElement | null {
	for (const child of Array.from(container.children)) {
		const node = child as HTMLElement;

		if (node.dataset.sortKey === key) {
			return node;
		}
	}

	return null;
}

/**
 * 移动距离超过阈值后创建跟随指针的拖拽影像
 * @param event 指针事件
 */
function activateDrag(event: PointerEvent): void {
	if (!session || !rootRef.value) {
		return;
	}

	const element = findItemElement(rootRef.value, session.key);

	if (!element) {
		return;
	}

	const rect = element.getBoundingClientRect();
	const ghost = element.cloneNode(true) as HTMLElement;
	ghost.classList.add("ch-sortable__ghost");
	ghost.style.width = `${rect.width}px`;
	ghost.style.height = `${rect.height}px`;
	ghost.style.left = `${rect.left}px`;
	ghost.style.top = `${rect.top}px`;
	document.body.appendChild(ghost);
	requestAnimationFrame(() => {
		ghost.classList.add("is-lift");
	});
	session.ghost = ghost;
	session.startRect = rect;
	session.isActive = true;
	draggingKey.value = session.key;
	document.body.classList.add("ch-dragging");
	event.preventDefault();
}

/**
 * 拖拽中移动影像、计算插入位置并调整条目顺序
 * @param event 指针事件
 */
function movePointer(event: PointerEvent): void {
	if (!session) {
		return;
	}

	const deltaX = event.clientX - session.startX;
	const deltaY = event.clientY - session.startY;

	if (!session.isActive) {
		if (Math.abs(deltaX) + Math.abs(deltaY) < DRAG_THRESHOLD) {
			return;
		}

		activateDrag(event);
	}

	if (!session.isActive || !session.ghost) {
		return;
	}

	event.preventDefault();
	session.ghost.style.transform = `translate(${deltaX}px, ${deltaY}px)`;
	const group = containerApi ? containerApi.group : fallbackGroup;
	const target = findContainerAt(event.clientX, event.clientY, group);
	markOverContainer(target);

	if (target) {
		moveItemTo(target, event.clientX, event.clientY);
	}

	scrollNearEdge(event.clientY);
}

/**
 * 高亮指针所在的容器
 * @param target 当前容器
 */
function markOverContainer(target: SortableContainer | null): void {
	for (const element of Array.from(document.querySelectorAll(".ch-sortable.is-over"))) {
		if (!target || element !== target.element) {
			element.classList.remove("is-over");
		}
	}

	if (target) {
		target.element.classList.add("is-over");
	}
}

/**
 * 将拖拽条目移动到目标容器的指针位置，并为让位的条目播放动画
 * @param target 目标容器
 * @param x 指针横坐标
 * @param y 指针纵坐标
 */
function moveItemTo(target: SortableContainer, x: number, y: number): void {
	if (!session) {
		return;
	}

	const otherRects: DOMRect[] = [];

	for (const child of Array.from(target.element.children)) {
		const node = child as HTMLElement;

		if (node.dataset.sortKey !== undefined && node.dataset.sortKey !== session.key) {
			otherRects.push(node.getBoundingClientRect());
		}
	}

	const insertIndex = findInsertIndex(otherRects, x, y, target.isGrid());
	const source = session.current;
	const sourceIndex = findIndexByKey(source, session.key);

	if (source === target && sourceIndex === insertIndex) {
		return;
	}

	const sourceBefore = captureItemRects(source.element);
	const targetBefore = source === target ? sourceBefore : captureItemRects(target.element);
	const sourceItems = [...source.getItems()];
	const [movedItem] = sourceItems.splice(sourceIndex, 1);

	if (source === target) {
		sourceItems.splice(insertIndex, 0, movedItem);
		source.setItems(sourceItems);
	} else {
		const targetItems = [...target.getItems()];
		targetItems.splice(insertIndex, 0, movedItem);
		source.setItems(sourceItems);
		target.setItems(targetItems);
		source.setDraggingKey(null);
		target.setDraggingKey(session.key);
		session.current = target;
	}

	if (!getMotionSpeed()) {
		return;
	}

	const skipKey = session.key;
	void nextTick(() => {
		playFlip(target.element, targetBefore, skipKey);

		if (source !== target) {
			playFlip(source.element, sourceBefore, skipKey);
		}
	});
}

/**
 * 指针靠近视口上下边缘时滚动页面或容器
 * @param pointerY 指针纵坐标
 */
function scrollNearEdge(pointerY: number): void {
	const host = getScrollHost(rootRef.value, "parent");

	if (pointerY < EDGE_SIZE) {
		host.scrollBy(0, -EDGE_SCROLL_STEP);

		return;
	}

	if (pointerY > window.innerHeight - EDGE_SIZE) {
		host.scrollBy(0, EDGE_SCROLL_STEP);
	}
}

/**
 * 移除拖拽期间的全局监听
 */
function stopListening(): void {
	window.removeEventListener("pointermove", movePointer);
	window.removeEventListener("pointerup", endPointer);
	window.removeEventListener("pointercancel", endPointer);
}

/**
 * 松开指针时让影像落到最终位置并派发排序结果
 */
function endPointer(): void {
	stopListening();
	const finished = session;
	session = null;

	if (!finished || !finished.isActive) {
		return;
	}

	markOverContainer(null);
	const finalContainer = finished.current;
	const placeholder = findItemElement(finalContainer.element, finished.key);
	const ghost = finished.ghost;

	if (ghost && placeholder && finished.startRect) {
		const rect = placeholder.getBoundingClientRect();
		ghost.classList.remove("is-lift");
		ghost.classList.add("is-drop");
		ghost.style.transform = `translate(${rect.left - finished.startRect.left}px, ${rect.top - finished.startRect.top}px)`;
	}

	setTimeout(() => {
		if (ghost) {
			ghost.remove();
		}

		finalContainer.setDraggingKey(null);
		draggingKey.value = null;
		document.body.classList.remove("ch-dragging");
	}, DROP_ANIMATION_MS * getMotionSpeed());
	const newIndex = findIndexByKey(finalContainer, finished.key);
	const isCrossGroup = finalContainer !== containerApi;

	if (isCrossGroup || newIndex !== finished.oldIndex) {
		emit("sort", {
			item: finished.item,
			oldIndex: finished.oldIndex,
			newIndex,
			isCrossGroup,
		});
	}
}
</script>
