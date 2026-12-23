<!--
在点阵画布上展示可自由拖动的工作流节点与连线，条件行可拖动排序并通过下拉修改字段与值
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-workflow', { 'is-in': isShown, 'is-moving': dragPosition !== null }]"
		:style="{
			height: `${canvasHeight}px`,
		}"
		@pointermove="movePointer"
		@pointerup="endPointer"
		@pointercancel="endPointer"
		@pointerleave="endPointer"
		@click.capture="suppressDraggedClick"
	>
		<svg
			class="ch-workflow__edges"
			aria-hidden="true"
		>
			<path
				v-for="(edge, edgeIndex) in edges"
				:key="edge.key"
				class="ch-workflow__edge"
				:d="edge.path"
				:style="{
					'--flow-order': String(currentNodes.length + edgeIndex),
				}"
			></path>
		</svg>

		<div
			class="ch-workflow__nodes"
		>
			<div
				v-for="(node, nodeIndex) in currentNodes"
				:key="node.id"
				:class="['ch-workflow__node', node.type === 'trigger' ? 'is-trigger' : 'is-condition', { 'is-dragging': dragPosition?.nodeId === node.id, 'is-dropping': droppingNodeId === node.id }]"
				:data-id="node.id"
				:style="{
					'--flow-order': String(nodeIndex),
					'--flow-x': `${displayPositions[node.id].x}px`,
					'--flow-y': `${displayPositions[node.id].y}px`,
				}"
				@pointerdown="startNodeDrag($event, node.id)"
			>
				<span
					class="ch-workflow__label"
				>
					{{ node.label }}
				</span>

				<div
					class="ch-workflow__card"
				>
					<div
						v-if="node.type === 'trigger'"
						class="ch-workflow__step"
					>
						<span
							class="ch-workflow__icon"
							v-html="getTriggerIcon(node)"
						></span>

						<span
							class="ch-workflow__text"
						>
							<span
								class="ch-workflow__title"
							>
								{{ node.title }}
							</span>

							<span
								v-if="node.description"
								class="ch-workflow__desc"
							>
								{{ node.description }}
							</span>
						</span>
					</div>

					<div
						v-else
						class="ch-workflow__rows"
					>
						<div
							v-for="(row, rowIndex) in node.rows || []"
							:key="row.id"
							class="ch-workflow__row"
							:data-id="row.id"
						>
							<button
								v-if="(node.rows || []).length > 1"
								type="button"
								class="ch-workflow__handle"
								aria-label="拖动调整条件顺序"
								@pointerdown="startRowDrag($event, node.id, rowIndex)"
								@keydown="moveRowByKey($event, node, rowIndex)"
								v-html="HANDLE_SVG"
							></button>

							<span
								class="ch-workflow__joiner"
							>
								{{ getJoinerText(row, rowIndex) }}
							</span>

							<div
								class="ch-workflow__terms"
							>
								<span
									class="ch-workflow__subject"
								>
									<span
										class="ch-workflow__subject-icon"
										v-html="ICONS[SUBJECT_ICON]"
									></span>

									{{ row.subject }}
								</span>

								<button
									type="button"
									:class="['ch-workflow__chip', { 'is-open': isMenuOpen(node.id, row.id, 'field') }]"
									aria-haspopup="listbox"
									:aria-expanded="isMenuOpen(node.id, row.id, 'field')"
									@click="toggleMenu(node.id, row.id, 'field', $event)"
								>
									<span
										class="ch-workflow__chip-text"
									>
										{{ row.field }}
									</span>

									<span
										class="ch-workflow__chev"
										v-html="ICONS.chev"
									></span>
								</button>

								<span
									class="ch-workflow__operator"
								>
									{{ row.operator }}
								</span>

								<button
									type="button"
									:class="['ch-workflow__chip', 'is-value', { 'is-open': isMenuOpen(node.id, row.id, 'value') }]"
									aria-haspopup="listbox"
									:aria-expanded="isMenuOpen(node.id, row.id, 'value')"
									@click="toggleMenu(node.id, row.id, 'value', $event)"
								>
									<span
										class="ch-workflow__dot"
										:style="row.valueColor ? { '--flow-dot': row.valueColor } : undefined"
									></span>

									<span
										class="ch-workflow__chip-text"
									>
										{{ row.value }}
									</span>

									<span
										class="ch-workflow__chev"
										v-html="ICONS.chev"
									></span>
								</button>
							</div>
						</div>
					</div>
				</div>
			</div>
		</div>

		<Teleport
			to="body"
		>
			<div
				v-if="menu && menuRow"
				ref="menuRef"
				class="ch-workflow__menu"
				:style="menuStyle"
				role="listbox"
			>
				<button
					v-for="option in menuOptions"
					:key="option.label"
					type="button"
					role="option"
					:aria-selected="option.label === menuValue"
					:class="['ch-workflow__option', { 'is-selected': option.label === menuValue }]"
					@click="pickOption(option)"
				>
					<span
						class="ch-workflow__option-label"
					>
						{{ option.label }}
					</span>

					<span
						v-if="option.hint"
						class="ch-workflow__option-hint"
					>
						{{ option.hint }}
					</span>

					<span
						class="ch-workflow__check"
						v-html="ICONS.check"
					></span>
				</button>
			</div>
		</Teleport>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, onUpdated, ref, watch } from "vue";

import { useInView } from "@/composables/useMotion";
import { useEscape } from "@/composables/useOverlay";
import { computeFloatingPosition, getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { WorkflowConditionNode, WorkflowNode, WorkflowOption, WorkflowPosition, WorkflowRow, WorkflowTriggerNode } from "@/types";
import type { IconName } from "@/utils/icons";

interface WorkflowProps {
	nodes?: WorkflowNode[];
}

type MenuKind = "field" | "value";

interface MenuState {
	nodeId: string;
	rowId: string;
	kind: MenuKind;
}

interface EdgeShape {
	key: string;
	path: string;
}

interface NodeBox {
	width: number;
	height: number;
	cardTop: number;
	cardHeight: number;
}

interface CanvasLayout {
	width: number;
	boxes: Record<string, NodeBox>;
}

interface NodeDrag {
	nodeId: string;
	pointerId: number;
	startX: number;
	startY: number;
	originX: number;
	originY: number;
	x: number;
	y: number;
	box: NodeBox;
	canvasWidth: number;
	canvasHeight: number;
	isMoved: boolean;
}

interface DragPosition {
	nodeId: string;
	x: number;
	y: number;
}

interface RowDrag {
	nodeId: string;
	pointerId: number;
	startY: number;
	rows: HTMLElement[];
	tops: number[];
	heights: number[];
	fromIndex: number;
	targetIndex: number;
	offset: number;
	isMoved: boolean;
}

const DEFAULT_TRIGGER_ICON: IconName = "spark";

const SUBJECT_ICON: IconName = "layers";

const HANDLE_SVG = `<svg viewBox="0 0 10 16" fill="currentColor"><circle cx="3" cy="3" r="1.1"/><circle cx="7.5" cy="3" r="1.1"/><circle cx="3" cy="8" r="1.1"/><circle cx="7.5" cy="8" r="1.1"/><circle cx="3" cy="13" r="1.1"/><circle cx="7.5" cy="13" r="1.1"/></svg>`;

const FIRST_JOINER_TEXT = "如果";

const JOINER_TEXTS = {
	and: "且",
	or: "或",
};

const EDGE_CURVE_RATIO = 0.55;

const EDGE_CURVE_MIN = 24;

const EDGE_CURVE_MAX = 84;

const DRAG_THRESHOLD = 3;

const DROP_MS = 260;

const DROP_EASING = "cubic-bezier(0.32, 0.72, 0, 1)";

const HALF = 2;

// 网格间距与样式中的点阵间距 --flow-grid 一致
const GRID_SIZE = 22;

const AUTO_GAP = GRID_SIZE * 2;

const AUTO_SHIFT = 12;

const NARROW_WIDTH = 460;

const CANVAS_MIN_HEIGHT = 352;

const CANVAS_BOTTOM_ROOM = GRID_SIZE * 2;

// 吸附过渡时长与样式中的 --ch-d-fast 一致
const NODE_DROP_MS = 180;

const INTERACTIVE_SELECTOR = "button, a, input, select, textarea";

const EMPTY_BOX: NodeBox = {
	width: 0,
	height: 0,
	cardTop: 0,
	cardHeight: 0,
};

defineOptions({
	name: "ChWorkflow",
});

const props = withDefaults(defineProps<WorkflowProps>(), {
	nodes: () => [],
});

const emit = defineEmits<{
	change: [nodes: WorkflowNode[]];
}>();

const currentNodes = ref<WorkflowNode[]>(props.nodes);
const isShown = ref(false);
const layout = ref<CanvasLayout>({
	width: 0,
	boxes: {},
});
const dragPosition = ref<DragPosition | null>(null);
const droppingNodeId = ref<string | null>(null);
const menu = ref<MenuState | null>(null);
const menuStyle = ref<Record<string, string>>({});
const rootRef = ref<HTMLDivElement | null>(null);
const menuRef = ref<HTMLDivElement | null>(null);
let menuTrigger: HTMLElement | null = null;
let rowDrag: RowDrag | null = null;
let resizeObserver: ResizeObserver | null = null;
let nodeDrag: NodeDrag | null = null;
let isClickSuppressed = false;
let dropTimer: number | undefined;

const positions = computed<Record<string, WorkflowPosition>>(() => buildPositions(currentNodes.value, layout.value));

const canvasHeight = computed<number>(() => getCanvasHeight(currentNodes.value, positions.value, layout.value));

const displayPositions = computed<Record<string, WorkflowPosition>>(() => {
	const drag = dragPosition.value;
	const result: Record<string, WorkflowPosition> = {
		...positions.value,
	};

	if (drag && result[drag.nodeId]) {
		result[drag.nodeId] = {
			x: drag.x,
			y: drag.y,
		};
	}

	return result;
});

const edges = computed<EdgeShape[]>(() => buildEdges(currentNodes.value, displayPositions.value, layout.value));

const menuRow = computed<WorkflowRow | null>(() => {
	const state = menu.value;
	let matchedRow: WorkflowRow | null = null;

	if (!state) {
		return null;
	}

	for (const node of currentNodes.value) {
		if (node.id !== state.nodeId || node.type !== "condition") {
			continue;
		}

		for (const row of node.rows || []) {
			if (row.id === state.rowId) {
				matchedRow = row;
			}
		}
	}

	return matchedRow;
});

const menuOptions = computed<WorkflowOption[]>(() => {
	if (!menu.value || !menuRow.value) {
		return [];
	}

	return menu.value.kind === "field" ? menuRow.value.fieldOptions : menuRow.value.valueOptions;
});

const menuValue = computed<string>(() => {
	if (!menu.value || !menuRow.value) {
		return "";
	}

	return menu.value.kind === "field" ? menuRow.value.field : menuRow.value.value;
});

watch(() => props.nodes, (nodes) => {
	currentNodes.value = nodes;
});

watch(() => currentNodes.value.length, () => {
	void nextTick(observeCards);
});

watch(menu, (state, previous) => {
	if (state && !previous) {
		document.addEventListener("pointerdown", closeOnOutside);
		window.addEventListener("scroll", closeOnScroll, true);
		window.addEventListener("resize", closeMenu);
	}

	if (!state) {
		removeMenuListeners();
	}

	if (state) {
		void nextTick(placeMenu);
	}
});

useInView(rootRef, () => {
	isShown.value = true;
});

useEscape(() => menu.value !== null, () => {
	closeMenu();
	menuTrigger?.focus();
});

onMounted(() => {
	updateLayout();
	observeCards();
});

onUpdated(updateLayout);

onBeforeUnmount(() => {
	window.clearTimeout(dropTimer);
	resizeObserver?.disconnect();
	removeMenuListeners();
});

/**
 * 读取触发器图标，未提供或名称未知时使用默认图标
 * @param node 触发器节点
 */
function getTriggerIcon(node: WorkflowTriggerNode): string {
	if (node.icon && node.icon in ICONS) {
		return ICONS[node.icon as IconName];
	}

	return ICONS[DEFAULT_TRIGGER_ICON];
}

/**
 * 读取条件行连接词文字，首行固定为如果
 * @param row 条件行
 * @param index 行序号
 */
function getJoinerText(row: WorkflowRow, index: number): string {
	if (index === 0) {
		return FIRST_JOINER_TEXT;
	}

	return JOINER_TEXTS[row.joiner || "and"];
}

/**
 * 组装替换了指定条件行的新节点数组，不修改原数组
 * @param nodes 节点数组
 * @param nodeId 条件节点 id
 * @param rowId 条件行 id
 * @param patch 需要替换的字段
 */
function buildNodesWithRow(nodes: WorkflowNode[], nodeId: string, rowId: string, patch: Partial<WorkflowRow>): WorkflowNode[] {
	const nextNodes: WorkflowNode[] = [];

	for (const node of nodes) {
		if (node.id !== nodeId || node.type !== "condition") {
			nextNodes.push(node);
			continue;
		}

		const nextRows: WorkflowRow[] = [];

		for (const row of node.rows || []) {
			nextRows.push(row.id === rowId ? {
				...row,
				...patch,
			} : row);
		}

		nextNodes.push({
			...node,
			rows: nextRows,
		});
	}

	return nextNodes;
}

/**
 * 组装把条件行从一个位置移到另一个位置后的新节点数组，不修改原数组
 * @param nodes 节点数组
 * @param nodeId 条件节点 id
 * @param fromIndex 原位置
 * @param toIndex 新位置
 */
function buildNodesWithMovedRow(nodes: WorkflowNode[], nodeId: string, fromIndex: number, toIndex: number): WorkflowNode[] {
	const nextNodes: WorkflowNode[] = [];

	for (const node of nodes) {
		if (node.id !== nodeId || node.type !== "condition") {
			nextNodes.push(node);
			continue;
		}

		const nextRows = (node.rows || []).slice();
		const [moved] = nextRows.splice(fromIndex, 1);
		nextRows.splice(toIndex, 0, moved);

		nextNodes.push({
			...node,
			rows: nextRows,
		});
	}

	return nextNodes;
}

/**
 * 组装写入了指定节点位置的新节点数组，不修改原数组
 * @param nodes 节点数组
 * @param nodeId 节点 id
 * @param position 新位置
 */
function buildNodesWithPosition(nodes: WorkflowNode[], nodeId: string, position: WorkflowPosition): WorkflowNode[] {
	const nextNodes: WorkflowNode[] = [];

	for (const node of nodes) {
		nextNodes.push(node.id === nodeId ? {
			...node,
			position,
		} : node);
	}

	return nextNodes;
}

/**
 * 读取画布宽度与各节点、卡片的尺寸
 * @param root 画布元素
 */
function measureLayout(root: HTMLElement): CanvasLayout {
	const boxes: Record<string, NodeBox> = {};

	for (const element of root.querySelectorAll<HTMLElement>(".ch-workflow__node")) {
		const card = element.querySelector<HTMLElement>(".ch-workflow__card");

		boxes[element.dataset.id || ""] = {
			width: element.offsetWidth,
			height: element.offsetHeight,
			cardTop: card ? card.offsetTop : 0,
			cardHeight: card ? card.offsetHeight : 0,
		};
	}

	return {
		width: root.clientWidth,
		boxes,
	};
}

/**
 * 比较两次测量结果是否相同，避免测量后重复渲染
 * @param current 当前测量结果
 * @param next 新测量结果
 */
function isSameLayout(current: CanvasLayout, next: CanvasLayout): boolean {
	const currentIds = Object.keys(current.boxes);

	if (current.width !== next.width || currentIds.length !== Object.keys(next.boxes).length) {
		return false;
	}

	for (const id of currentIds) {
		const currentBox = current.boxes[id];
		const nextBox = next.boxes[id];

		if (!nextBox || currentBox.width !== nextBox.width || currentBox.height !== nextBox.height || currentBox.cardTop !== nextBox.cardTop || currentBox.cardHeight !== nextBox.cardHeight) {
			return false;
		}
	}

	return true;
}

/**
 * 计算未提供位置的节点自上而下排列时的位置，已提供位置的节点按画布宽度限制横坐标
 * @param nodes 节点数组
 * @param canvasLayout 画布测量结果
 */
function buildPositions(nodes: WorkflowNode[], canvasLayout: CanvasLayout): Record<string, WorkflowPosition> {
	const result: Record<string, WorkflowPosition> = {};
	const isNarrow = canvasLayout.width < NARROW_WIDTH;
	let autoY = GRID_SIZE;

	for (const [index, node] of nodes.entries()) {
		const box = canvasLayout.boxes[node.id] || EMPTY_BOX;
		let shift = 0;

		if (!isNarrow) {
			shift = index % HALF === 0 ? -AUTO_SHIFT : AUTO_SHIFT;
		}

		const autoPosition = {
			x: Math.round((canvasLayout.width - box.width) / HALF + shift),
			y: autoY,
		};
		const position = node.position || autoPosition;

		autoY = Math.ceil((autoY + box.height + AUTO_GAP) / GRID_SIZE) * GRID_SIZE;
		result[node.id] = {
			x: canvasLayout.width > 0 ? Math.min(Math.max(position.x, 0), Math.max(0, canvasLayout.width - box.width)) : position.x,
			y: Math.max(position.y, 0),
		};
	}

	return result;
}

/**
 * 计算画布高度，至少容纳所有节点并在底部留出空白
 * @param nodes 节点数组
 * @param nodePositions 节点位置
 * @param canvasLayout 画布测量结果
 */
function getCanvasHeight(nodes: WorkflowNode[], nodePositions: Record<string, WorkflowPosition>, canvasLayout: CanvasLayout): number {
	let bottom = 0;

	for (const node of nodes) {
		const box = canvasLayout.boxes[node.id] || EMPTY_BOX;

		bottom = Math.max(bottom, nodePositions[node.id].y + box.height);
	}

	return Math.max(CANVAS_MIN_HEIGHT, bottom + CANVAS_BOTTOM_ROOM);
}

/**
 * 把松手位置吸附到最近的网格点，并限制在画布范围内
 * @param x 松手横坐标
 * @param y 松手纵坐标
 * @param box 节点尺寸
 * @param canvasWidth 画布宽度
 * @param canvasHeightValue 画布高度
 */
function snapPosition(x: number, y: number, box: NodeBox, canvasWidth: number, canvasHeightValue: number): WorkflowPosition {
	const maxX = Math.max(GRID_SIZE, Math.floor((canvasWidth - box.width - GRID_SIZE) / GRID_SIZE) * GRID_SIZE);
	const maxY = Math.max(GRID_SIZE, Math.floor((canvasHeightValue - box.height - GRID_SIZE) / GRID_SIZE) * GRID_SIZE);

	return {
		x: Math.min(Math.max(Math.round(x / GRID_SIZE) * GRID_SIZE, GRID_SIZE), maxX),
		y: Math.min(Math.max(Math.round(y / GRID_SIZE) * GRID_SIZE, GRID_SIZE), maxY),
	};
}

/**
 * 按节点位置计算相邻节点之间的连线，从上一个卡片底部中点连到下一个卡片顶部中点
 * @param nodes 节点数组
 * @param nodePositions 节点位置
 * @param canvasLayout 画布测量结果
 */
function buildEdges(nodes: WorkflowNode[], nodePositions: Record<string, WorkflowPosition>, canvasLayout: CanvasLayout): EdgeShape[] {
	const nextEdges: EdgeShape[] = [];

	for (let index = 0; index < nodes.length - 1; index += 1) {
		const fromNode = nodes[index];
		const toNode = nodes[index + 1];
		const fromBox = canvasLayout.boxes[fromNode.id] || EMPTY_BOX;
		const toBox = canvasLayout.boxes[toNode.id] || EMPTY_BOX;
		const startX = nodePositions[fromNode.id].x + fromBox.width / HALF;
		const startY = nodePositions[fromNode.id].y + fromBox.cardTop + fromBox.cardHeight;
		const endX = nodePositions[toNode.id].x + toBox.width / HALF;
		const endY = nodePositions[toNode.id].y + toBox.cardTop;
		const curve = Math.min(Math.max(Math.abs(endY - startY) * EDGE_CURVE_RATIO, EDGE_CURVE_MIN), EDGE_CURVE_MAX);

		nextEdges.push({
			key: `${fromNode.id}-${toNode.id}`,
			path: `M ${startX} ${startY} C ${startX} ${startY + curve}, ${endX} ${endY - curve}, ${endX} ${endY}`,
		});
	}

	return nextEdges;
}

/**
 * 重新测量画布与节点尺寸，有变化时才更新
 */
function updateLayout(): void {
	if (!rootRef.value) {
		return;
	}

	const nextLayout = measureLayout(rootRef.value);

	if (!isSameLayout(layout.value, nextLayout)) {
		layout.value = nextLayout;
	}
}

/**
 * 观察画布与各节点尺寸，变化时重新测量
 */
function observeCards(): void {
	const root = rootRef.value;

	if (!root || typeof ResizeObserver === "undefined") {
		return;
	}

	resizeObserver?.disconnect();
	resizeObserver = new ResizeObserver(updateLayout);
	resizeObserver.observe(root);

	for (const element of root.querySelectorAll(".ch-workflow__node")) {
		resizeObserver.observe(element);
	}
}

/**
 * 计算拖动行中心经过其余行中点后应落入的位置
 * @param drag 拖动状态
 */
function getDropIndex(drag: RowDrag): number {
	const center = drag.tops[drag.fromIndex] + drag.offset + drag.heights[drag.fromIndex] / HALF;
	let target = drag.fromIndex;

	for (let index = 0; index < drag.rows.length; index += 1) {
		const middle = drag.tops[index] + drag.heights[index] / HALF;

		if (index < drag.fromIndex && center <= middle) {
			target = Math.min(target, index);
		}

		if (index > drag.fromIndex && center >= middle) {
			target = Math.max(target, index);
		}
	}

	return target;
}

/**
 * 按拖动位置平移被拖动行，并让落点区间内的其余行让位
 * @param drag 拖动状态
 */
function applyDragTransforms(drag: RowDrag): void {
	const lastIndex = drag.rows.length - 1;
	const gap = drag.rows.length > 1 ? drag.tops[1] - drag.tops[0] - drag.heights[0] : 0;
	const space = drag.heights[drag.fromIndex] + gap;

	for (let index = 0; index <= lastIndex; index += 1) {
		const row = drag.rows[index];

		if (index === drag.fromIndex) {
			row.style.transform = `translateY(${drag.offset}px)`;
			continue;
		}

		let shift = 0;

		if (drag.fromIndex < drag.targetIndex && index > drag.fromIndex && index <= drag.targetIndex) {
			shift = -space;
		} else if (drag.targetIndex < drag.fromIndex && index >= drag.targetIndex && index < drag.fromIndex) {
			shift = space;
		}

		row.style.transform = shift ? `translateY(${shift}px)` : "";
	}
}

/**
 * 播放被拖动行从松手位置回到所在位置的动画
 * @param row 条件行元素
 * @param distance 松手位置与所在位置的距离
 */
function playDropMotion(row: HTMLElement, distance: number): void {
	const speed = getMotionSpeed();

	if (!distance || speed <= 0 || typeof row.animate !== "function") {
		return;
	}

	row.animate([
		{
			transform: `translateY(${distance}px)`,
		},

		{
			transform: "translateY(0px)",
		},
	], {
		duration: DROP_MS * speed,
		easing: DROP_EASING,
	});
}

/**
 * 更新节点数据并派发变更事件
 * @param nextNodes 新节点数组
 */
function commitNodes(nextNodes: WorkflowNode[]): void {
	currentNodes.value = nextNodes;
	emit("change", nextNodes);
}

/**
 * 判断指定下拉是否展开
 * @param nodeId 条件节点 id
 * @param rowId 条件行 id
 * @param kind 下拉类型
 */
function isMenuOpen(nodeId: string, rowId: string, kind: MenuKind): boolean {
	const state = menu.value;

	return state !== null && state.nodeId === nodeId && state.rowId === rowId && state.kind === kind;
}

/**
 * 展开或收起字段、值下拉
 * @param nodeId 条件节点 id
 * @param rowId 条件行 id
 * @param kind 下拉类型
 * @param event 点击事件
 */
function toggleMenu(nodeId: string, rowId: string, kind: MenuKind, event: MouseEvent): void {
	if (isMenuOpen(nodeId, rowId, kind)) {
		closeMenu();

		return;
	}

	menuTrigger = event.currentTarget as HTMLElement;
	menuStyle.value = {};
	menu.value = {
		nodeId,
		rowId,
		kind,
	};
}

/**
 * 按触发器位置放置菜单并聚焦当前选项
 */
function placeMenu(): void {
	const menuElement = menuRef.value;

	if (!menuElement || !menuTrigger) {
		return;
	}

	const position = computeFloatingPosition(menuTrigger.getBoundingClientRect(), menuElement.offsetWidth, menuElement.offsetHeight);

	menuStyle.value = {
		top: `${position.top}px`,
		left: `${position.left}px`,
	};

	const selected = menuElement.querySelector<HTMLElement>(".ch-workflow__option.is-selected") || menuElement.querySelector<HTMLElement>(".ch-workflow__option");

	requestAnimationFrame(() => {
		selected?.focus({
			preventScroll: true,
		});
	});
}

/**
 * 关闭下拉菜单
 */
function closeMenu(): void {
	menu.value = null;
}

/**
 * 点击菜单与触发器之外的区域时关闭菜单
 * @param event 指针事件
 */
function closeOnOutside(event: PointerEvent): void {
	const target = event.target as Node | null;

	if (target && ((menuRef.value && menuRef.value.contains(target)) || (menuTrigger && menuTrigger.contains(target)))) {
		return;
	}

	closeMenu();
}

/**
 * 菜单外发生滚动时关闭菜单
 * @param event 滚动事件
 */
function closeOnScroll(event: Event): void {
	const target = event.target;

	if (menuRef.value && target instanceof Node && menuRef.value.contains(target)) {
		return;
	}

	closeMenu();
}

/**
 * 移除菜单展开期间的全局监听
 */
function removeMenuListeners(): void {
	document.removeEventListener("pointerdown", closeOnOutside);
	window.removeEventListener("scroll", closeOnScroll, true);
	window.removeEventListener("resize", closeMenu);
}

/**
 * 选择选项后更新该行并关闭菜单
 * @param option 选项
 */
function pickOption(option: WorkflowOption): void {
	const state = menu.value;

	if (!state) {
		return;
	}

	const patch: Partial<WorkflowRow> = state.kind === "field" ? {
		field: option.label,
	} : {
		value: option.label,
	};

	closeMenu();
	commitNodes(buildNodesWithRow(currentNodes.value, state.nodeId, state.rowId, patch));
	menuTrigger?.focus();
}

/**
 * 按下拖动手柄时记录各行位置
 * @param event 指针事件
 * @param nodeId 条件节点 id
 * @param rowIndex 行序号
 */
function startRowDrag(event: PointerEvent, nodeId: string, rowIndex: number): void {
	if (event.button !== 0) {
		return;
	}

	const list = (event.currentTarget as HTMLElement).closest(".ch-workflow__rows");

	if (!list) {
		return;
	}

	event.preventDefault();

	const rows = Array.from(list.querySelectorAll<HTMLElement>(".ch-workflow__row"));
	const tops: number[] = [];
	const heights: number[] = [];

	for (const row of rows) {
		tops.push(row.offsetTop);
		heights.push(row.offsetHeight);
	}

	closeMenu();
	rowDrag = {
		nodeId,
		pointerId: event.pointerId,
		startY: event.clientY,
		rows,
		tops,
		heights,
		fromIndex: rowIndex,
		targetIndex: rowIndex,
		offset: 0,
		isMoved: false,
	};
}

/**
 * 拖动中平移被拖动行并计算落点
 * @param event 指针事件
 */
function moveRowDrag(event: PointerEvent): void {
	const drag = rowDrag;

	if (!drag || drag.pointerId !== event.pointerId) {
		return;
	}

	const distance = event.clientY - drag.startY;

	if (!drag.isMoved && Math.abs(distance) < DRAG_THRESHOLD) {
		return;
	}

	if (!drag.isMoved) {
		drag.isMoved = true;
		drag.rows[drag.fromIndex].classList.add("is-dragging");
		rootRef.value?.classList.add("is-sorting");
	}

	const lastIndex = drag.rows.length - 1;
	const minOffset = drag.tops[0] - drag.tops[drag.fromIndex];
	const maxOffset = drag.tops[lastIndex] + drag.heights[lastIndex] - drag.tops[drag.fromIndex] - drag.heights[drag.fromIndex];

	drag.offset = Math.min(Math.max(distance, minOffset), maxOffset);
	drag.targetIndex = getDropIndex(drag);
	applyDragTransforms(drag);
}

/**
 * 松手或指针离开组件时结束拖动，落点变化时调整顺序
 * @param event 指针事件
 */
function endRowDrag(event: PointerEvent): void {
	const drag = rowDrag;

	if (!drag || drag.pointerId !== event.pointerId) {
		return;
	}

	rowDrag = null;

	if (!drag.isMoved) {
		return;
	}

	const dragged = drag.rows[drag.fromIndex];
	const visualTop = drag.tops[drag.fromIndex] + drag.offset;

	rootRef.value?.classList.remove("is-sorting");
	dragged.classList.remove("is-dragging");

	for (const row of drag.rows) {
		row.style.transition = "none";
		row.style.transform = "";
	}

	requestAnimationFrame(() => {
		for (const row of drag.rows) {
			row.style.transition = "";
		}
	});

	if (drag.targetIndex === drag.fromIndex) {
		playDropMotion(dragged, drag.offset);

		return;
	}

	commitNodes(buildNodesWithMovedRow(currentNodes.value, drag.nodeId, drag.fromIndex, drag.targetIndex));

	void nextTick(() => {
		playDropMotion(dragged, visualTop - dragged.offsetTop);
	});
}

/**
 * 在节点空白处或类型标签上按下时记录节点拖动起点，交互元素上按下时跳过
 * @param event 指针事件
 * @param nodeId 节点 id
 */
function startNodeDrag(event: PointerEvent, nodeId: string): void {
	const target = event.target as Element;

	if (event.button !== 0 || rowDrag || target.closest(INTERACTIVE_SELECTOR)) {
		return;
	}

	event.preventDefault();
	closeMenu();
	nodeDrag = {
		nodeId,
		pointerId: event.pointerId,
		startX: event.clientX,
		startY: event.clientY,
		originX: positions.value[nodeId].x,
		originY: positions.value[nodeId].y,
		x: positions.value[nodeId].x,
		y: positions.value[nodeId].y,
		box: layout.value.boxes[nodeId] || EMPTY_BOX,
		canvasWidth: layout.value.width,
		canvasHeight: canvasHeight.value,
		isMoved: false,
	};
}

/**
 * 节点拖动中跟随指针移动并限制在画布范围内
 * @param event 指针事件
 */
function moveNodeDrag(event: PointerEvent): void {
	const drag = nodeDrag;

	if (!drag || drag.pointerId !== event.pointerId) {
		return;
	}

	const distanceX = event.clientX - drag.startX;
	const distanceY = event.clientY - drag.startY;

	if (!drag.isMoved && Math.hypot(distanceX, distanceY) < DRAG_THRESHOLD) {
		return;
	}

	drag.isMoved = true;
	drag.x = Math.min(Math.max(drag.originX + distanceX, 0), Math.max(0, drag.canvasWidth - drag.box.width));
	drag.y = Math.min(Math.max(drag.originY + distanceY, 0), Math.max(0, drag.canvasHeight - drag.box.height));
	window.clearTimeout(dropTimer);
	droppingNodeId.value = null;
	dragPosition.value = {
		nodeId: drag.nodeId,
		x: drag.x,
		y: drag.y,
	};
}

/**
 * 松手或指针离开组件时结束节点拖动，吸附网格后派发变更事件
 * @param event 指针事件
 */
function endNodeDrag(event: PointerEvent): void {
	const drag = nodeDrag;

	if (!drag || drag.pointerId !== event.pointerId) {
		return;
	}

	nodeDrag = null;

	if (!drag.isMoved) {
		return;
	}

	const position = snapPosition(drag.x, drag.y, drag.box, drag.canvasWidth, drag.canvasHeight);

	isClickSuppressed = true;
	window.setTimeout(() => {
		isClickSuppressed = false;
	}, 0);
	dragPosition.value = null;
	droppingNodeId.value = drag.nodeId;
	window.clearTimeout(dropTimer);
	dropTimer = window.setTimeout(() => {
		droppingNodeId.value = null;
	}, NODE_DROP_MS * getMotionSpeed());
	commitNodes(buildNodesWithPosition(currentNodes.value, drag.nodeId, position));
}

/**
 * 指针移动时更新条件行拖动与节点拖动
 * @param event 指针事件
 */
function movePointer(event: PointerEvent): void {
	moveRowDrag(event);
	moveNodeDrag(event);
}

/**
 * 松手、取消或指针离开组件时结束条件行拖动与节点拖动
 * @param event 指针事件
 */
function endPointer(event: PointerEvent): void {
	endRowDrag(event);
	endNodeDrag(event);
}

/**
 * 节点拖动超过阈值后松手时跳过随后的点击
 * @param event 点击事件
 */
function suppressDraggedClick(event: MouseEvent): void {
	if (!isClickSuppressed) {
		return;
	}

	isClickSuppressed = false;
	event.preventDefault();
	event.stopPropagation();
}

/**
 * 拖动手柄上按上下方向键移动该行
 * @param event 键盘事件
 * @param node 条件节点
 * @param rowIndex 行序号
 */
function moveRowByKey(event: KeyboardEvent, node: WorkflowConditionNode, rowIndex: number): void {
	const rowCount = (node.rows || []).length;
	let targetIndex = rowIndex;

	if (event.key === "ArrowUp") {
		targetIndex = Math.max(0, rowIndex - 1);
	} else if (event.key === "ArrowDown") {
		targetIndex = Math.min(rowCount - 1, rowIndex + 1);
	} else {
		return;
	}

	event.preventDefault();

	if (targetIndex !== rowIndex) {
		commitNodes(buildNodesWithMovedRow(currentNodes.value, node.id, rowIndex, targetIndex));
	}
}
</script>
