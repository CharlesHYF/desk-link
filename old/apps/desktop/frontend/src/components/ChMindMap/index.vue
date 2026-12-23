<!--
用中心主题向左右两侧展开分支展示层级结构，支持折叠、键盘增删节点、自由节点与样式面板
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-mind-map', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{
			height: typeof height === 'number' ? `${height}px` : height,
		}"
		tabindex="0"
		role="group"
		aria-label="思维导图"
	>
		<svg
			class="ch-diagram__svg"
		>
			<g
				class="ch-diagram__world"
			>
				<g
					class="ch-diagram__edges"
				>
					<template
						v-for="node in normalized"
						:key="node.id"
					>
						<MindMapEdge
							v-if="node.parentId"
							:node="node"
							:drawing="drawings[node.id]"
							:look="currentLook"
						/>
					</template>
				</g>

				<g
					class="ch-diagram__nodes"
				>
					<MindMapNode
						v-for="node in normalized"
						:key="node.id"
						:node="node"
						:box="layoutBoxes[node.id]"
						:block="measures[node.id]"
						:look="currentLook"
						:seed="seed"
						:is-selected="selection.includes(node.id)"
						@toggle="toggleCollapse"
					/>
				</g>
			</g>
		</svg>

		<div
			v-if="!normalized.length"
			class="ch-diagram__empty"
		>
			暂无内容
		</div>

		<div
			v-if="editable"
			class="ch-diagram__toolbar"
			data-diagram-ui
			data-diagram-toolbar
			role="toolbar"
			aria-label="新增节点"
		>
			<button
				type="button"
				class="ch-diagram__tool"
				data-tree-add="child"
				title="添加子主题"
				aria-label="添加子主题"
				@click="addChild(selection[0] || data.id)"
			>
				添加子主题
			</button>

			<button
				type="button"
				class="ch-diagram__tool"
				data-tree-add="sibling"
				title="添加同级主题"
				aria-label="添加同级主题"
				:disabled="selection.length !== 1 || selection[0] === data.id"
				@click="addSibling(selection[0])"
			>
				添加同级主题
			</button>
		</div>

		<div
			class="ch-diagram__zoom"
			data-diagram-ui
			role="toolbar"
			aria-label="缩放"
		>
			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="out"
				title="缩小"
				aria-label="缩小"
				v-html="DIAGRAM_ICONS.zoomOut"
			>
			</button>

			<span
				class="ch-diagram__zoom-label"
				title="当前缩放"
				data-zoom-label
			>
			</span>

			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="in"
				title="放大"
				aria-label="放大"
				v-html="DIAGRAM_ICONS.zoomIn"
			>
			</button>

			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="fit"
				title="适应画布"
				aria-label="适应画布"
				v-html="DIAGRAM_ICONS.fit"
			>
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch, watchEffect } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import MindMapEdge from "@/components/ChMindMap/MindMapEdge.vue";
import MindMapNode from "@/components/ChMindMap/MindMapNode.vue";
import { useDiagram } from "@/composables/useDiagram";
import { buildTextBlock, createDiagramId, DIAGRAM_ICONS, getFontSizePx } from "@/utils/diagram";
import { applyDropAction, applyStyleToField, buildEdgeDrawing, computeDropAction, extractNode, findNode, flattenMindMap, getChildrenIds, getTextOptions, insertChildAt, isDescendant, layoutMindMap, measureNode, normalizeLayout, PLACEHOLDER_ID, setNodeField, walkTree } from "@/components/ChMindMap/mindMap";

import type { DiagramBox, DiagramEdgeDrawing, DiagramEdgeStyle, DiagramLook, DiagramPoint, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextBlock, MindMapData, MindMapLayout, MindMapNode as MindMapNodeItem } from "@/types";
import type { FlatNode } from "@/components/ChMindMap/mindMap";

interface MindMapProps {
	data?: MindMapData;
	layout?: MindMapLayout;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

const PLACEHOLDER_ROOT: MindMapNodeItem = {
	id: PLACEHOLDER_ID,
	text: "中心主题",
};

const EMPTY_DATA: MindMapData = {
	id: "",
	text: "",
};

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle", "fontSize"],
	edge: ["stroke", "strokeWidth", "strokeStyle", "startArrow", "endArrow"],
};

const DEFAULT_HEIGHT = 440;

const DEFAULT_SEED = 1;

const props = withDefaults(defineProps<MindMapProps>(), {
	data: undefined,
	layout: "both",
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	height: DEFAULT_HEIGHT,
});

const emit = defineEmits<{
	change: [data: MindMapData];
	select: [ids: string[]];
}>();

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const currentLayout = computed<MindMapLayout>(() => normalizeLayout(props.layout));

const pendingEditRef = ref<string | null>(null);

const dropTargetRef = ref<string | null>(null);

const geometryRef = shallowRef<{ nodes: FlatNode[]; boxes: Record<string, DiagramBox>; drawings: Record<string, DiagramEdgeDrawing> }>({
	nodes: [],
	boxes: {},
	drawings: {},
});

const { rootRef, data, selection, isShown, fontVersion, setSelection, commit, openEditor } = useDiagram<MindMapData>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: MindMapData) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getNodeBoxes: () => geometryRef.value.boxes,
	getElementIds: (next: MindMapData) => {
		const ids: string[] = [];

		for (const node of flattenMindMap(next, false, PLACEHOLDER_ROOT)) {
			ids.push(node.id);
		}

		return ids;
	},
	getAllIds: () => {
		const ids: string[] = [];

		for (const node of geometryRef.value.nodes) {
			ids.push(node.id);
		}

		return ids;
	},
	onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
		previewDropTarget(offsets);
	},
	buildMovedData,
	buildDeletedData,
	styleSchema: STYLE_SCHEMA,
	getStyleSelection,
	buildStyledData,
	onEditText: (id: string) => {
		editText(id);
	},
});

const normalized = computed<FlatNode[]>(() => flattenMindMap(data.value, props.editable, PLACEHOLDER_ROOT));

const measures = computed(() => {
	const result: Record<string, DiagramTextBlock> = {};

	void fontVersion.value;

	for (const node of normalized.value) {
		result[node.id] = buildTextBlock(node.text, getTextOptions(node));
	}

	return result;
});

const layoutBoxes = computed<Record<string, DiagramBox>>(() => {
	const sizes: Record<string, { width: number; height: number }> = {};

	for (const node of normalized.value) {
		sizes[node.id] = measureNode(node, measures.value[node.id]);
	}

	const positions = layoutMindMap(normalized.value, sizes, currentLayout.value);
	const boxes: Record<string, { x: number; y: number; width: number; height: number }> = {};

	for (const node of normalized.value) {
		boxes[node.id] = {
			x: positions[node.id] ? positions[node.id].x : 0,
			y: positions[node.id] ? positions[node.id].y : 0,
			width: sizes[node.id].width,
			height: sizes[node.id].height,
		};
	}

	return boxes;
});

const drawings = computed<Record<string, DiagramEdgeDrawing>>(() => {
	const result: Record<string, DiagramEdgeDrawing> = {};

	for (const node of normalized.value) {
		if (node.parentId) {
			result[node.id] = buildEdgeDrawing(node, layoutBoxes.value, currentLook.value, props.seed, currentLayout.value);
		}
	}

	return result;
});

watchEffect(() => {
	geometryRef.value = {
		nodes: normalized.value,
		boxes: layoutBoxes.value,
		drawings: drawings.value,
	};
});

/**
 * 拖动中计算落点并高亮目标节点
 * @param offsets 拖动位移
 */
function previewDropTarget(offsets: Record<string, DiagramPoint>): void {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	const id = Object.keys(offsets)[0];

	if (!id) {
		return;
	}

	const box = geometryRef.value.boxes[id];

	if (!box) {
		return;
	}

	const center = {
		x: box.x + offsets[id].x + box.width / 2,
		y: box.y + offsets[id].y + box.height / 2,
	};
	let targetId: string | null = null;

	for (const node of geometryRef.value.nodes) {
		if (node.id === id || isDescendant(geometryRef.value.nodes, id, node.id)) {
			continue;
		}

		const targetBox = geometryRef.value.boxes[node.id];

		if (!targetBox) {
			continue;
		}

		const isInside = center.x >= targetBox.x - 8 && center.x <= targetBox.x + targetBox.width + 8 && center.y >= targetBox.y - 8 && center.y <= targetBox.y + targetBox.height + 8;

		if (isInside) {
			targetId = node.id;
			break;
		}
	}

	if (dropTargetRef.value === targetId) {
		return;
	}

	if (dropTargetRef.value) {
		root.querySelector(`[data-node-id="${dropTargetRef.value}"]`)?.classList.remove("is-connect-target");
	}

	dropTargetRef.value = targetId;

	if (targetId) {
		root.querySelector(`[data-node-id="${targetId}"]`)?.classList.add("is-connect-target");
	}
}

/**
 * 拖动结束：计算落点并写入树
 * @param current 当前数据
 * @param positions 拖动后坐标
 */
function buildMovedData(current: MindMapData, positions: Record<string, DiagramPoint>): MindMapData | null {
	clearDropHighlight();
	const ids = Object.keys(positions);

	if (ids.length === 0) {
		return null;
	}

	if (ids.length === 1) {
		const action = computeDropAction(geometryRef.value.nodes, geometryRef.value.boxes, ids[0], positions[ids[0]]);

		return action ? applyDropAction(current, ids[0], action) : null;
	}

	let next: MindMapNodeItem | undefined = current;

	for (const id of ids) {
		next = setNodeField(next, id, {
			position: {
				x: Math.round(positions[id].x / 8) * 8,
				y: Math.round(positions[id].y / 8) * 8,
			},
		});
	}

	return next || null;
}

/**
 * 清除落点高亮
 */
function clearDropHighlight(): void {
	const root = rootRef.value;

	if (!root || !dropTargetRef.value) {
		return;
	}

	root.querySelector(`[data-node-id="${dropTargetRef.value}"]`)?.classList.remove("is-connect-target");
	dropTargetRef.value = null;
}

/**
 * 删除选中节点连同子树，中心主题不可删除
 * @param current 当前数据
 * @param ids 选中节点 id
 */
function buildDeletedData(current: MindMapData, ids: string[]): MindMapData | null {
	let next: MindMapNodeItem | undefined = current;
	let isChanged = false;

	for (const id of ids) {
		if (id === current.id) {
			continue;
		}

		const result = extractNode(next, id);

		if (result.removed) {
			next = result.tree;
			isChanged = true;
		}
	}

	return isChanged && next ? next : null;
}

/**
 * 读取样式面板需要的选中元素样式
 * @param current 当前数据
 * @param ids 选中节点 id
 */
function getStyleSelection(current: MindMapData, ids: string[]): DiagramStyleSelection {
	const result: DiagramStyleSelection = {
		nodes: [],
		edges: [],
	};

	for (const node of flattenMindMap(current, true, PLACEHOLDER_ROOT)) {
		if (!ids.includes(node.id)) {
			continue;
		}

		result.nodes.push({
			style: node.style,
		});

		if (node.parentId) {
			const edgeStyle: DiagramEdgeStyle = {
				...node.edgeStyle,
			};

			if (!edgeStyle.startArrow) {
				edgeStyle.startArrow = "none";
			}

			if (!edgeStyle.endArrow) {
				edgeStyle.endArrow = "none";
			}

			result.edges.push(edgeStyle);
		}
	}

	return result;
}

/**
 * 把样式面板的修改写入选中节点的 style 或 edgeStyle
 * @param current 当前数据
 * @param ids 选中节点 id
 * @param change 样式修改
 */
function buildStyledData(current: MindMapData, ids: string[], change: DiagramStyleChange): MindMapData | null {
	let isChanged = false;

	const applyChange = (node: MindMapNodeItem): MindMapNodeItem => {
		if (!ids.includes(node.id)) {
			return node;
		}

		isChanged = true;

		if (change.target === "node") {
			return applyStyleToField(node, change, "style");
		}

		return applyStyleToField(node, change, "edgeStyle");
	};

	const next = walkTree(current, applyChange);

	return isChanged && next ? next : null;
}

/**
 * 打开节点的原地文字编辑
 * @param id 节点 id
 */
function editText(id: string): void {
	const node = findNode(geometryRef.value.nodes, id);
	const box = geometryRef.value.boxes[id];

	if (!node || !box) {
		return;
	}

	openEditor({
		box: {
			x: box.x,
			y: box.y,
			width: box.width,
			height: box.height,
		},
		value: node.text,
		fontSize: getFontSizePx(node.style.fontSize, currentLook.value),
		isSketch: currentLook.value === "sketch",
		onCommit: (value: string) => {
			updateNodeText(id, value.trim());
		},
	});
}

/**
 * 提交节点文字，占位节点编辑后创建真实根节点
 * @param id 节点 id
 * @param text 新文字
 */
function updateNodeText(id: string, text: string): void {
	const node = findNode(geometryRef.value.nodes, id);

	if (!node || node.text === text) {
		return;
	}

	if (!data.value.id) {
		const rootId = createDiagramId("root");

		commit({
			id: rootId,
			text: text || "中心主题",
		});
		setSelection([rootId]);

		return;
	}

	const next = setNodeField(data.value, id, {
		text,
	});

	if (next) {
		commit(next);
	}
}

/**
 * 折叠或展开节点
 * @param id 节点 id
 */
function toggleCollapse(id: string): void {
	if (!id || !data.value.id) {
		return;
	}

	const node = findNode(geometryRef.value.nodes, id);

	if (!node || !node.hasChildren) {
		return;
	}

	const next = setNodeField(data.value, id, {
		collapsed: !node.collapsed,
	});

	if (next) {
		commit(next);
	}
}

/**
 * 新增子节点并进入文字编辑
 * @param parentId 父节点 id
 */
function addChild(parentId: string): void {
	if (!data.value.id) {
		createRootFromPlaceholder();

		return;
	}

	const id = createDiagramId("node");

	pendingEditRef.value = id;
	commit(insertChildAt(data.value, parentId, {
		id,
		text: "新节点",
	}, Number.MAX_SAFE_INTEGER));
	setSelection([id]);
}

/**
 * 新增同级节点，中心主题上新增同级等同新增子节点
 * @param id 节点 id
 */
function addSibling(id: string): void {
	if (!id) {
		return;
	}

	if (!data.value.id) {
		createRootFromPlaceholder();

		return;
	}

	const node = findNode(geometryRef.value.nodes, id);

	if (!node) {
		return;
	}

	if (node.depth === 0 || !node.parentId) {
		addChild(id);

		return;
	}

	const newId = createDiagramId("node");
	const siblings = getChildrenIds(geometryRef.value.nodes, node.parentId);
	const index = siblings.indexOf(id) + 1;

	pendingEditRef.value = newId;
	commit(insertChildAt(data.value, node.parentId, {
		id: newId,
		text: "新节点",
	}, index));
	setSelection([newId]);
}

/**
 * 从占位中心主题创建真实根节点
 */
function createRootFromPlaceholder(): void {
	const id = createDiagramId("root");

	pendingEditRef.value = id;
	commit({
		id,
		text: "中心主题",
	});
	setSelection([id]);
}

/**
 * 方向键在父子与同级之间切换选择
 * @param key 按键
 * @param id 当前选中节点 id
 */
function navigate(key: string, id: string): void {
	const node = findNode(geometryRef.value.nodes, id);

	if (!node) {
		return;
	}

	if (key === "ArrowLeft") {
		if (node.parentId) {
			setSelection([node.parentId]);
		}

		return;
	}

	if (key === "ArrowRight") {
		if (node.hasChildren && !node.collapsed) {
			const children = getChildrenIds(geometryRef.value.nodes, id);

			if (children.length) {
				setSelection([children[0]]);
			}
		}

		return;
	}

	const siblings = getChildrenIds(geometryRef.value.nodes, node.parentId);
	const index = siblings.indexOf(id);

	if (index < 0) {
		return;
	}

	const nextIndex = key === "ArrowUp" ? index - 1 : index + 1;

	if (siblings[nextIndex]) {
		setSelection([siblings[nextIndex]]);
	}
}

/**
 * 处理思维导图专属快捷键：Tab 加子节点，Enter 加同级，空格折叠，方向键切换选择
 * @param event 键盘事件
 */
function handleKey(event: KeyboardEvent): void {
	const target = event.target as Element | null;

	if (target && target.closest("input, textarea, select, [contenteditable=\"true\"]")) {
		return;
	}

	if (!props.editable || event.ctrlKey || event.metaKey || event.altKey) {
		return;
	}

	const id = selection.value.length ? selection.value[0] : "";
	const key = event.key;

	if (key === "Tab") {
		event.preventDefault();
		event.stopImmediatePropagation();

		if (id) {
			addChild(id);
		}

		return;
	}

	if (key === "Enter") {
		event.preventDefault();
		event.stopImmediatePropagation();

		if (id) {
			addSibling(id);
		}

		return;
	}

	if (key === " ") {
		event.preventDefault();
		event.stopImmediatePropagation();

		if (id) {
			toggleCollapse(id);
		}

		return;
	}

	if (key === "ArrowLeft" || key === "ArrowRight" || key === "ArrowUp" || key === "ArrowDown") {
		event.preventDefault();
		event.stopImmediatePropagation();

		if (id) {
			navigate(key, id);
		}
	}
}

onMounted(() => {
	if (rootRef.value) {
		rootRef.value.addEventListener("keydown", handleKey, true);
	}
});

onBeforeUnmount(() => {
	if (rootRef.value) {
		rootRef.value.removeEventListener("keydown", handleKey, true);
	}
});

/**
 * 新增节点后下一帧打开文字编辑
 */
watch(data, async () => {
	await nextTick();
	const id = pendingEditRef.value;

	if (id && layoutBoxes.value[id]) {
		pendingEditRef.value = null;
		editText(id);
	}
});

defineExpose(useDiagramExport(rootRef, "思维导图"));
</script>
