<!--
组织结构图：自上而下布局的成员卡片树，可折叠、拖动改上下级、键盘增员并原地编辑文字
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-org-chart', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{
			height: typeof height === 'number' ? `${height}px` : height,
		}"
		tabindex="0"
		role="group"
		aria-label="组织结构图"
		@keydown="handleKeyDown"
	>
		<svg
			class="ch-diagram__svg"
		>
			<g
				class="ch-diagram__world"
			>
				<g
					class="ch-org-chart__links"
				>
					<path
						v-for="link in linkPaths"
						:key="`${link.from}:${link.to}`"
						class="ch-org-chart__link"
						:data-link-from="link.from"
						:data-link-to="link.to"
						:d="link.d"
					>
					</path>
				</g>

				<g
					class="ch-org-chart__nodes"
				>
					<OrgChartNode
						v-for="node in visibleInfo.visible"
						:key="node.id"
						:node="node"
						:box="layout.boxes[node.id]"
						:measure="measures[node.id]"
						:clip-prefix="clipPrefix"
						:look="currentLook"
						:seed="seed"
						:depth="layout.depths[node.id] || 0"
						:is-selected="selection.includes(node.id)"
						:child-count="childCounts[node.id] || 0"
						:is-collapsed="node.collapsed"
						@toggle="toggleCollapse"
					/>
				</g>
			</g>
		</svg>

		<div
			v-if="flatNodes.length === 0"
			class="ch-diagram__empty"
		>
			暂无内容
		</div>

		<div
			v-if="editable && selectedNodeId"
			class="ch-org-chart__avatar-input"
			data-diagram-ui
			:data-anchor-id="selectedNodeId"
		>
			<input
				v-model="avatarDraft"
				type="text"
				placeholder="头像地址"
				aria-label="头像地址"
				@keydown="handleAvatarKeydown"
				@blur="handleAvatarBlur"
			>
			</input>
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
				title="添加下级"
				aria-label="添加下级"
				@click="addMember(selection[0] || data?.id || '', 'child')"
			>
				添加下级
			</button>

			<button
				type="button"
				class="ch-diagram__tool"
				data-tree-add="sibling"
				title="添加同级"
				aria-label="添加同级"
				:disabled="selection.length !== 1 || selection[0] === data?.id"
				@click="addMember(selection[0], 'sibling')"
			>
				添加同级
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
import { computed, nextTick, ref, shallowRef, watch, watchEffect } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import OrgChartNode from "@/components/ChOrgChart/OrgChartNode.vue";
import { useDiagram } from "@/composables/useDiagram";
import { buildTextBlock, createDiagramId, DIAGRAM_ICONS, drawPolyline, getFontSizePx, hashSeed, normalizeNodeStyle, warnOnce } from "@/utils/diagram";
import { createUid } from "@/utils/uid";

import type { DiagramBox, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextBlock, OrgChartData, OrgChartNode as OrgChartNodeItem } from "@/types";

interface OrgChartProps {
	data?: OrgChartData | null;
	wrapAfter?: number;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

/**
 * 规范化后的扁平节点，parentId 为 null 表示根节点
 */
interface OrgFlatNode {
	id: string;
	parentId: string | null;
	name: string;
	title: string;
	avatar: string;
	department: string;
	color: string;
	collapsed: boolean;
	position: DiagramPoint | null;
	style: DiagramNodeStyle;
}

/**
 * 单个节点卡片的测量结果，坐标均为卡片局部坐标
 */
interface OrgMeasure {
	width: number;
	height: number;
	nameBlock: DiagramTextBlock;
	titleBlock: DiagramTextBlock;
	deptBlock: DiagramTextBlock | null;
	nameLineHeight: number;
	titleLineHeight: number;
	deptLineHeight: number;
	nameBox: DiagramBox;
	titleBox: DiagramBox;
	deptBox: DiagramBox;
	avatarCx: number;
	avatarCy: number;
	textColumnX: number;
	textColumnWidth: number;
}

type OrgLinkKind = "straight" | "row" | "wrap";

interface OrgLink {
	from: string;
	to: string;
	kind: OrgLinkKind;
	busX: number;
}

interface OrgLinkPath {
	from: string;
	to: string;
	d: string;
}

/**
 * 画布几何快照，供控制器回调读取最新布局结果
 */
interface OrgGeometry {
	flatNodes: OrgFlatNode[];
	visible: OrgFlatNode[];
	boxes: Record<string, DiagramBox>;
	links: OrgLink[];
	measures: Record<string, OrgMeasure>;
}

const props = withDefaults(defineProps<OrgChartProps>(), {
	data: undefined,
	wrapAfter: 4,
	look: "formal",
	editable: false,
	seed: 1,
	height: 460,
});

const emit = defineEmits<{
	change: [data: OrgChartData | null];
	select: [ids: string[]];
}>();

const HALF = 2;

const LEVEL_GAP = 64;

const SIBLING_GAP = 32;

const WRAP_GAP = 18;

const WRAP_BUS_GAP = 24;

const AVATAR_SIZE = 36;

const CARD_GAP = 12;

const CARD_PADDING_X = 14;

const CARD_PADDING_Y = 12;

const COLOR_BAR_HEIGHT = 4;

const MIN_CARD_WIDTH = 148;

const MIN_CARD_HEIGHT = 64;

const MAX_CARD_TEXT_WIDTH = 200;

const TITLE_GAP = 4;

const DEPT_GAP = 4;

const NAME_LINE_RATIO = 1.35;

const EMPTY_DATA: OrgChartData | null = null;

const TITLE_OPTIONS = {
	maxWidth: MAX_CARD_TEXT_WIDTH,
	formalSize: 12,
	sketchSize: 15,
	lineHeight: 20,
};

const DEPT_OPTIONS = {
	maxWidth: MAX_CARD_TEXT_WIDTH,
	formalSize: 11,
	sketchSize: 14,
	lineHeight: 19,
};

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle", "fontSize", "textAlign"],
	edge: [],
};

const clipPrefix = createUid("org");

const geometryRef = shallowRef<OrgGeometry>({
	flatNodes: [],
	visible: [],
	boxes: {},
	links: [],
	measures: {},
});

/**
 * 读取三个数中的最大值
 * @param first 第一个数
 * @param second 第二个数
 * @param third 第三个数
 */
function maxNumber(first: number, second: number, third: number): number {
	return Math.max(first, Math.max(second, third));
}

/**
 * 读取字号对应的文字测量参数
 * @param style 节点样式
 */
function getNameOptions(style: DiagramNodeStyle): { maxWidth: number; formalSize: number; sketchSize: number; lineHeight: number } {
	const formalSize = getFontSizePx(style.fontSize, "formal");
	const sketchSize = getFontSizePx(style.fontSize, "sketch");

	return {
		maxWidth: MAX_CARD_TEXT_WIDTH,
		formalSize,
		sketchSize,
		lineHeight: Math.round(sketchSize * NAME_LINE_RATIO),
	};
}

/**
 * 按文字计算卡片尺寸与内部区域
 * @param nameBlock 姓名块
 * @param titleBlock 职位块
 * @param deptBlock 部门块
 * @param nameLineHeight 姓名行高
 * @param titleLineHeight 职位行高
 * @param deptLineHeight 部门行高
 */
function measureCard(nameBlock: DiagramTextBlock, titleBlock: DiagramTextBlock, deptBlock: DiagramTextBlock | null, nameLineHeight: number, titleLineHeight: number, deptLineHeight: number): OrgMeasure {
	const textColumnWidth = maxNumber(nameBlock.width, titleBlock.width, deptBlock ? deptBlock.width : 0);
	const textColumnX = CARD_PADDING_X + AVATAR_SIZE + CARD_GAP;
	const width = Math.max(MIN_CARD_WIDTH, textColumnX + textColumnWidth + CARD_PADDING_X);
	const titleAreaHeight = Math.max(titleLineHeight, titleBlock.height);
	const deptGap = deptBlock ? DEPT_GAP : 0;
	const deptHeight = deptBlock ? deptBlock.height : 0;
	const textHeight = nameBlock.height + TITLE_GAP + titleAreaHeight + deptGap + deptHeight;
	const innerHeight = Math.max(AVATAR_SIZE, textHeight);
	const height = Math.max(MIN_CARD_HEIGHT, COLOR_BAR_HEIGHT + CARD_PADDING_Y * HALF + innerHeight);
	const avatarCy = COLOR_BAR_HEIGHT + CARD_PADDING_Y + innerHeight / HALF;
	const avatarCx = CARD_PADDING_X + AVATAR_SIZE / HALF;
	const textTop = COLOR_BAR_HEIGHT + CARD_PADDING_Y + (innerHeight - textHeight) / HALF;
	const nameY = textTop;
	const titleY = nameY + nameBlock.height + TITLE_GAP;
	const deptY = titleY + titleAreaHeight + deptGap;

	return {
		width,
		height,
		nameBlock,
		titleBlock,
		deptBlock,
		nameLineHeight,
		titleLineHeight,
		deptLineHeight,
		nameBox: {
			x: textColumnX,
			y: nameY,
			width: textColumnWidth,
			height: nameBlock.height,
		},
		titleBox: {
			x: textColumnX,
			y: titleY,
			width: textColumnWidth,
			height: titleAreaHeight,
		},
		deptBox: {
			x: textColumnX,
			y: deptY,
			width: textColumnWidth,
			height: deptHeight,
		},
		avatarCx,
		avatarCy,
		textColumnX,
		textColumnWidth,
	};
}

/**
 * 把树拍平成带 parentId 的节点列表，重复 id 只保留先出现的节点
 * @param root 根节点
 */
function flattenTree(root: OrgChartNodeItem | null | undefined): OrgFlatNode[] {
	const result: OrgFlatNode[] = [];
	const seen = new Set<string>();

	const visit = (node: OrgChartNodeItem, parentId: string | null): void => {
		if (!node || typeof node.id !== "string" || !node.id) {
			return;
		}

		if (seen.has(node.id)) {
			warnOnce(`[CH UI] 组织结构图节点存在重复 id：${node.id}，后出现的节点不渲染`);

			return;
		}

		seen.add(node.id);
		result.push({
			id: node.id,
			parentId,
			name: node.name === undefined || node.name === null ? "" : String(node.name),
			title: node.title === undefined || node.title === null ? "" : String(node.title),
			avatar: node.avatar === undefined || node.avatar === null ? "" : String(node.avatar),
			department: node.department === undefined || node.department === null ? "" : String(node.department),
			color: typeof node.color === "string" ? node.color : "",
			collapsed: Boolean(node.collapsed),
			position: node.position && typeof node.position.x === "number" && typeof node.position.y === "number" ? {
				x: node.position.x,
				y: node.position.y,
			} : null,
			style: normalizeNodeStyle(node.style),
		});

		if (node.children) {
			for (const child of node.children) {
				visit(child, node.id);
			}
		}
	};

	if (root) {
		visit(root, null);
	}

	return result;
}

/**
 * 可见节点集合与父子索引
 */
interface OrgVisibleInfo {
	visible: OrgFlatNode[];
	byId: Map<string, OrgFlatNode>;
	childrenByParent: Map<string, OrgFlatNode[]>;
	roots: string[];
}

/**
 * 收集可见节点：折叠节点的下级不进入画布
 * @param nodes 全部扁平节点
 */
function collectVisible(nodes: OrgFlatNode[]): OrgVisibleInfo {
	const byId = new Map<string, OrgFlatNode>();

	for (const node of nodes) {
		byId.set(node.id, node);
	}

	const childrenByParent = new Map<string, OrgFlatNode[]>();
	const roots: string[] = [];

	for (const node of nodes) {
		if (node.parentId && byId.has(node.parentId)) {
			const list = childrenByParent.get(node.parentId) || [];

			list.push(node);
			childrenByParent.set(node.parentId, list);
		} else {
			roots.push(node.id);
		}
	}

	const visible: OrgFlatNode[] = [];
	const visited = new Set<string>();
	const queue: string[] = [...roots];
	let cursor = 0;

	while (cursor < queue.length) {
		const id = queue[cursor];

		cursor++;

		if (visited.has(id)) {
			continue;
		}

		visited.add(id);
		const node = byId.get(id);

		if (!node) {
			continue;
		}

		visible.push(node);

		if (node.collapsed) {
			continue;
		}

		for (const child of childrenByParent.get(id) || []) {
			queue.push(child.id);
		}
	}

	return {
		visible,
		byId,
		childrenByParent,
		roots,
	};
}

interface OrgLayout {
	boxes: Record<string, DiagramBox>;
	links: OrgLink[];
	depths: Record<string, number>;
}

interface SubtreeLayout {
	width: number;
	height: number;
	placements: Map<string, DiagramPoint>;
}

/**
 * 自上而下布局组织结构树，叶子过多时竖向排列，带 position 的子树按自由节点摆放
 * @param visible 可见节点
 * @param measures 卡片测量
 * @param wrapAfter 竖向排列阈值
 */
function computeOrgLayout(visible: OrgFlatNode[], measures: Record<string, OrgMeasure>, wrapAfter: number): OrgLayout {
	const byId = new Map<string, OrgFlatNode>();

	for (const node of visible) {
		byId.set(node.id, node);
	}

	const childrenByParent = new Map<string, OrgFlatNode[]>();
	const roots: string[] = [];

	for (const node of visible) {
		if (node.parentId && byId.has(node.parentId)) {
			const list = childrenByParent.get(node.parentId) || [];

			list.push(node);
			childrenByParent.set(node.parentId, list);
		} else {
			roots.push(node.id);
		}
	}

	const positions: Record<string, DiagramPoint> = {};
	const layoutModes: Record<string, "leaf" | "single" | "row" | "wrap"> = {};
	const wrapBus: Record<string, number> = {};
	const placed = new Set<string>();

	const readPlaceableChildren = (id: string): OrgFlatNode[] => {
		const result: OrgFlatNode[] = [];

		for (const child of childrenByParent.get(id) || []) {
			if (!child.position) {
				result.push(child);
			}
		}

		return result;
	};

	const measurePlace = (id: string): SubtreeLayout => {
		const size = measures[id];
		const children = readPlaceableChildren(id);

		if (children.length === 0) {
			layoutModes[id] = "leaf";
			const placements = new Map<string, DiagramPoint>();

			placements.set(id, {
				x: 0,
				y: 0,
			});

			return {
				width: size.width,
				height: size.height,
				placements,
			};
		}

		const childSubtrees: SubtreeLayout[] = [];
		let isAllLeaves = true;

		for (const child of children) {
			const subtree = measurePlace(child.id);

			childSubtrees.push(subtree);

			if (subtree.placements.size > 1) {
				isAllLeaves = false;
			}
		}

		const isWrap = children.length > wrapAfter && isAllLeaves;
		const placements = new Map<string, DiagramPoint>();

		if (isWrap) {
			let columnWidth = 0;
			let columnHeight = 0;

			for (const subtree of childSubtrees) {
				columnWidth = Math.max(columnWidth, subtree.width);
				columnHeight += subtree.height;
			}

			columnHeight += (children.length - 1) * WRAP_GAP;
			const width = Math.max(size.width, columnWidth);
			const height = size.height + LEVEL_GAP + columnHeight;
			const nodeX = (width - size.width) / HALF;

			placements.set(id, {
				x: nodeX,
				y: 0,
			});

			let cursorY = size.height + LEVEL_GAP;

			for (let index = 0; index < children.length; index++) {
				const subtree = childSubtrees[index];
				const childX = nodeX + size.width / HALF - subtree.width / HALF;

				for (const [childId, point] of subtree.placements) {
					placements.set(childId, {
						x: childX + point.x,
						y: cursorY + point.y,
					});
				}

				cursorY += subtree.height + WRAP_GAP;
			}

			layoutModes[id] = "wrap";

			return {
				width,
				height,
				placements,
			};
		}

		let childrenWidth = 0;
		let childRowHeight = 0;

		for (const subtree of childSubtrees) {
			childrenWidth += subtree.width;
			childRowHeight = Math.max(childRowHeight, subtree.height);
		}

		childrenWidth += (children.length - 1) * SIBLING_GAP;
		const width = Math.max(size.width, childrenWidth);
		const height = size.height + LEVEL_GAP + childRowHeight;
		const nodeX = (width - size.width) / HALF;

		placements.set(id, {
			x: nodeX,
			y: 0,
		});

		let cursorX = (width - childrenWidth) / HALF;

		for (let index = 0; index < children.length; index++) {
			const subtree = childSubtrees[index];

			for (const [childId, point] of subtree.placements) {
				placements.set(childId, {
					x: cursorX + point.x,
					y: size.height + LEVEL_GAP + point.y,
				});
			}

			cursorX += subtree.width + SIBLING_GAP;
		}

		layoutModes[id] = children.length === 1 ? "single" : "row";

		return {
			width,
			height,
			placements,
		};
	};

	for (const rootId of roots) {
		const subtree = measurePlace(rootId);

		for (const [childId, point] of subtree.placements) {
			positions[childId] = {
				x: point.x,
				y: point.y,
			};
			placed.add(childId);
		}
	}

	for (const node of visible) {
		if (!node.position || placed.has(node.id)) {
			continue;
		}

		const subtree = measurePlace(node.id);

		for (const [childId, point] of subtree.placements) {
			positions[childId] = {
				x: node.position.x + point.x,
				y: node.position.y + point.y,
			};
			placed.add(childId);
		}
	}

	for (const node of visible) {
		if (!placed.has(node.id)) {
			positions[node.id] = {
				x: 0,
				y: 0,
			};
		}
	}

	const boxes: Record<string, DiagramBox> = {};

	for (const node of visible) {
		const measure = measures[node.id];
		const position = positions[node.id];

		boxes[node.id] = {
			x: position.x,
			y: position.y,
			width: measure.width,
			height: measure.height,
		};
	}

	for (const node of visible) {
		if (layoutModes[node.id] !== "wrap") {
			continue;
		}

		let busX = Number.POSITIVE_INFINITY;

		for (const child of readPlaceableChildren(node.id)) {
			busX = Math.min(busX, boxes[child.id].x);
		}

		wrapBus[node.id] = busX - WRAP_BUS_GAP;
	}

	const links: OrgLink[] = [];

	for (const node of visible) {
		const parentId = node.parentId;

		if (!parentId || !byId.has(parentId)) {
			continue;
		}

		let kind: OrgLinkKind;

		if (node.position) {
			kind = "straight";
		} else if (layoutModes[parentId] === "single") {
			kind = "straight";
		} else if (layoutModes[parentId] === "wrap") {
			kind = "wrap";
		} else {
			kind = "row";
		}

		links.push({
			from: parentId,
			to: node.id,
			kind,
			busX: kind === "wrap" ? wrapBus[parentId] : 0,
		});
	}

	const depths: Record<string, number> = {};
	const depthQueue: Array<{ id: string; depth: number }> = [];

	for (const rootId of roots) {
		depthQueue.push({
			id: rootId,
			depth: 0,
		});
	}

	let depthCursor = 0;

	while (depthCursor < depthQueue.length) {
		const item = depthQueue[depthCursor];

		depthCursor++;

		if (depths[item.id] !== undefined) {
			continue;
		}

		depths[item.id] = item.depth;

		for (const child of childrenByParent.get(item.id) || []) {
			if (!child.position) {
				depthQueue.push({
					id: child.id,
					depth: item.depth + 1,
				});
			}
		}
	}

	for (const node of visible) {
		if (depths[node.id] === undefined) {
			depths[node.id] = 0;
		}
	}

	return {
		boxes,
		links,
		depths,
	};
}

/**
 * 按连线类型组装父子之间的走线点
 * @param link 连线
 * @param boxes 节点矩形
 */
function buildLinkPoints(link: OrgLink, boxes: Record<string, DiagramBox>): DiagramPoint[] {
	const parent = boxes[link.from];
	const child = boxes[link.to];
	const parentCenterX = parent.x + parent.width / HALF;
	const parentBottom = parent.y + parent.height;
	const childCenterX = child.x + child.width / HALF;
	const childTop = child.y;

	if (link.kind === "straight") {
		return [
			{
				x: parentCenterX,
				y: parentBottom,
			},

			{
				x: childCenterX,
				y: childTop,
			},
		];
	}

	const busY = parentBottom + LEVEL_GAP / HALF;

	if (link.kind === "wrap") {
		const childCenterY = child.y + child.height / HALF;

		return [
			{
				x: parentCenterX,
				y: parentBottom,
			},

			{
				x: parentCenterX,
				y: busY,
			},

			{
				x: link.busX,
				y: busY,
			},

			{
				x: link.busX,
				y: childCenterY,
			},

			{
				x: child.x,
				y: childCenterY,
			},
		];
	}

	return [
		{
			x: parentCenterX,
			y: parentBottom,
		},

		{
			x: parentCenterX,
			y: busY,
		},

		{
			x: childCenterX,
			y: busY,
		},

		{
			x: childCenterX,
			y: childTop,
		},
	];
}

/**
 * 遍历树并返回新树，fn 对每个节点返回替换后的节点
 * @param root 根节点
 * @param fn 替换函数
 */
function mapTree(root: OrgChartNodeItem | null | undefined, fn: (node: OrgChartNodeItem) => OrgChartNodeItem): OrgChartNodeItem | null {
	if (!root) {
		return null;
	}

	const next = fn(root);

	if (!next.children) {
		return next;
	}

	const children: OrgChartNodeItem[] = [];

	for (const child of next.children) {
		const mapped = mapTree(child, fn);

		if (mapped) {
			children.push(mapped);
		}
	}

	return {
		...next,
		children,
	};
}

/**
 * 修改指定节点字段
 * @param root 根节点
 * @param id 节点 id
 * @param patch 字段
 */
function setNodeField(root: OrgChartNodeItem | null, id: string, patch: Partial<OrgChartNodeItem>): OrgChartNodeItem | null {
	return mapTree(root, (node) => (node.id === id ? {
		...node,
		...patch,
	} : node));
}

/**
 * 查找节点在树中的父节点 id
 * @param root 根节点
 * @param id 节点 id
 */
function findParentId(root: OrgChartNodeItem | null, id: string): string | null {
	if (!root) {
		return null;
	}

	let result: string | null = null;

	const visit = (node: OrgChartNodeItem, parentId: string | null): boolean => {
		if (node.id === id) {
			result = parentId;

			return true;
		}

		if (node.children) {
			for (const child of node.children) {
				if (visit(child, node.id)) {
					return true;
				}
			}
		}

		return false;
	};

	visit(root, null);

	return result;
}

/**
 * 从父节点下摘除节点并返回摘除的节点
 * @param root 根节点
 * @param id 节点 id
 */
function detachNode(root: OrgChartNodeItem | null, id: string): { root: OrgChartNodeItem | null; node: OrgChartNodeItem | null } {
	if (!root) {
		return {
			root: null,
			node: null,
		};
	}

	if (root.id === id) {
		return {
			root,
			node: null,
		};
	}

	let removed: OrgChartNodeItem | null = null;
	const next = mapTree(root, (node) => {
		if (removed || !node.children) {
			return node;
		}

		let matchIndex = -1;

		for (let index = 0; index < node.children.length; index++) {
			if (node.children[index].id === id) {
				matchIndex = index;
				break;
			}
		}

		if (matchIndex < 0) {
			return node;
		}

		removed = node.children[matchIndex];
		const children: OrgChartNodeItem[] = [];

		for (let index = 0; index < node.children.length; index++) {
			if (index !== matchIndex) {
				children.push(node.children[index]);
			}
		}

		return {
			...node,
			children,
		};
	});

	return {
		root: next,
		node: removed,
	};
}

/**
 * 在指定节点下追加下级
 * @param root 根节点
 * @param parentId 父节点 id
 * @param newNode 新节点
 */
function addChild(root: OrgChartNodeItem | null, parentId: string, newNode: OrgChartNodeItem): OrgChartNodeItem | null {
	return mapTree(root, (node) => {
		if (node.id !== parentId) {
			return node;
		}

		return {
			...node,
			children: [...(node.children || []), newNode],
			collapsed: false,
		};
	});
}

/**
 * 在指定节点后插入同级
 * @param root 根节点
 * @param siblingId 同级节点 id
 * @param newNode 新节点
 */
function addSibling(root: OrgChartNodeItem | null, siblingId: string, newNode: OrgChartNodeItem): OrgChartNodeItem | null {
	return mapTree(root, (node) => {
		if (!node.children) {
			return node;
		}

		const children: OrgChartNodeItem[] = [];
		let inserted = false;

		for (const child of node.children) {
			children.push(child);

			if (child.id === siblingId) {
				children.push(newNode);
				inserted = true;
			}
		}

		return inserted ? {
			...node,
			children,
		} : node;
	});
}

/**
 * 删除节点，其下级上移到被删节点的上级之下；根节点只有一个下级时由它成为新根
 * @param root 根节点
 * @param id 节点 id
 */
function removeNode(root: OrgChartNodeItem | null, id: string): { root: OrgChartNodeItem | null; denied: boolean } {
	if (!root) {
		return {
			root: null,
			denied: false,
		};
	}

	if (root.id === id) {
		const children = root.children || [];

		if (children.length === 1) {
			return {
				root: children[0],
				denied: false,
			};
		}

		return {
			root,
			denied: true,
		};
	}

	const next = mapTree(root, (node) => {
		if (!node.children) {
			return node;
		}

		let matchIndex = -1;

		for (let index = 0; index < node.children.length; index++) {
			if (node.children[index].id === id) {
				matchIndex = index;
				break;
			}
		}

		if (matchIndex < 0) {
			return node;
		}

		const removed = node.children[matchIndex];
		const children: OrgChartNodeItem[] = [];

		for (let index = 0; index < node.children.length; index++) {
			if (index === matchIndex) {
				for (const promoted of removed.children || []) {
					children.push(promoted);
				}
			} else {
				children.push(node.children[index]);
			}
		}

		return {
			...node,
			children,
		};
	});

	return {
		root: next,
		denied: false,
	};
}

/**
 * 把节点改为目标节点的下级并清除自由坐标
 * @param root 根节点
 * @param id 节点 id
 * @param targetId 目标节点 id
 */
function reparentNode(root: OrgChartNodeItem | null, id: string, targetId: string): OrgChartNodeItem | null {
	const detached = detachNode(root, id);

	if (!detached.node) {
		return null;
	}

	const clean: OrgChartNodeItem = {
		...detached.node,
	};

	delete clean.position;

	return addChild(detached.root, targetId, clean);
}

/**
 * 把节点移到同级目标的前面或后面并清除自由坐标
 * @param root 根节点
 * @param id 节点 id
 * @param targetId 目标节点 id
 * @param before 是否放在目标前面
 */
function reorderNode(root: OrgChartNodeItem | null, id: string, targetId: string, before: boolean): OrgChartNodeItem | null {
	const detached = detachNode(root, id);

	if (!detached.node) {
		return null;
	}

	const clean: OrgChartNodeItem = {
		...detached.node,
	};

	delete clean.position;

	let done = false;
	const next = mapTree(detached.root, (node) => {
		if (done || !node.children) {
			return node;
		}

		let targetIndex = -1;

		for (let index = 0; index < node.children.length; index++) {
			if (node.children[index].id === targetId) {
				targetIndex = index;
				break;
			}
		}

		if (targetIndex < 0) {
			return node;
		}

		const children: OrgChartNodeItem[] = [];
		const insertIndex = before ? targetIndex : targetIndex + 1;

		for (let index = 0; index < node.children.length; index++) {
			if (index === insertIndex) {
				children.push(clean);
			}

			children.push(node.children[index]);
		}

		if (insertIndex === node.children.length) {
			children.push(clean);
		}

		done = true;

		return {
			...node,
			children,
		};
	});

	return next;
}

/**
 * 收集节点在可见集合中的全部后代 id
 * @param visible 可见节点
 * @param id 节点 id
 */
function collectDescendantIds(visible: OrgFlatNode[], id: string): Set<string> {
	const childrenByParent = new Map<string, string[]>();

	for (const node of visible) {
		if (!node.parentId) {
			continue;
		}

		const list = childrenByParent.get(node.parentId) || [];

		list.push(node.id);
		childrenByParent.set(node.parentId, list);
	}

	const result = new Set<string>();
	const stack = [id];

	while (stack.length) {
		const current = stack.pop() as string;

		for (const childId of childrenByParent.get(current) || []) {
			if (result.has(childId)) {
				continue;
			}

			result.add(childId);
			stack.push(childId);
		}
	}

	return result;
}

/**
 * 根据拖动落点决定改下级、调整顺序还是成为自由节点；拖入自身子树时无效
 * @param root 根节点
 * @param id 节点 id
 * @param position 拖动后位置
 * @param boxes 节点矩形
 * @param visible 可见节点
 */
function resolveDrop(root: OrgChartNodeItem | null, id: string, position: DiagramPoint, boxes: Record<string, DiagramBox>, visible: OrgFlatNode[]): OrgChartNodeItem | null {
	if (!root) {
		return null;
	}

	const box = boxes[id];

	if (!box) {
		return null;
	}

	const center = {
		x: position.x + box.width / HALF,
		y: position.y + box.height / HALF,
	};
	const descendants = collectDescendantIds(visible, id);

	for (const node of visible) {
		if (!descendants.has(node.id)) {
			continue;
		}

		const target = boxes[node.id];

		if (center.x >= target.x && center.x <= target.x + target.width && center.y >= target.y && center.y <= target.y + target.height) {
			return null;
		}
	}

	let targetId: string | null = null;

	for (const node of visible) {
		if (node.id === id || descendants.has(node.id)) {
			continue;
		}

		const target = boxes[node.id];

		if (center.x >= target.x && center.x <= target.x + target.width && center.y >= target.y && center.y <= target.y + target.height) {
			targetId = node.id;
			break;
		}
	}

	if (!targetId) {
		return setNodeField(root, id, {
			position: {
				x: position.x,
				y: position.y,
			},
		});
	}

	const draggedParentId = findParentId(root, id);
	const targetParentId = findParentId(root, targetId);

	if (draggedParentId !== null && draggedParentId === targetParentId) {
		const targetBox = boxes[targetId];
		const before = center.x < targetBox.x + targetBox.width / HALF;

		return reorderNode(root, id, targetId, before);
	}

	return reparentNode(root, id, targetId);
}

/**
 * 把样式面板的修改写入节点
 * @param node 节点
 * @param change 修改
 */
function applyStyleChangeToNode(node: OrgChartNodeItem, change: DiagramStyleChange): OrgChartNodeItem {
	const next: OrgChartNodeItem = {
		...node,
	};

	if (change.reset) {
		delete next.style;
	}

	if (change.patch) {
		next.style = {
			...(node.style || {}),
			...change.patch,
		};
	}

	return next;
}

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const { rootRef, data, selection, isShown, fontVersion, setSelection, commit, openEditor, getController } = useDiagram<OrgChartData | null>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: OrgChartData | null) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getNodeBoxes: () => geometryRef.value.boxes,
	getElementIds: (next: OrgChartData | null) => {
		const ids: string[] = [];

		for (const node of flattenTree(next)) {
			ids.push(node.id);
		}

		return ids;
	},
	getAllIds: () => {
		const ids: string[] = [];

		for (const node of geometryRef.value.visible) {
			ids.push(node.id);
		}

		return ids;
	},
	getAnchorPoint: (id: string) => {
		const box = geometryRef.value.boxes[id];

		if (!box) {
			return null;
		}

		return {
			x: box.x,
			y: box.y + box.height,
		};
	},
	onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
		previewMove(offsets);
	},
	buildMovedData: (current: OrgChartData | null, positions: Record<string, DiagramPoint>) => {
		const ids = Object.keys(positions);

		if (ids.length === 0) {
			return null;
		}

		if (ids.length !== 1) {
			let next = current;

			for (const id of ids) {
				next = setNodeField(next, id, {
					position: positions[id],
				});
			}

			return next;
		}

		return resolveDrop(current, ids[0], positions[ids[0]], geometryRef.value.boxes, geometryRef.value.visible);
	},
	buildDeletedData: (current: OrgChartData | null, ids: string[]) => {
		let next = current;

		for (const id of ids) {
			const result = removeNode(next, id);

			if (result.denied) {
				shakeNode(id);

				return null;
			}

			next = result.root;
		}

		return next;
	},
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: OrgChartData | null, ids: string[]) => {
		const result: DiagramStyleSelection = {
			nodes: [],
			edges: [],
		};

		for (const node of flattenTree(current)) {
			if (ids.includes(node.id)) {
				result.nodes.push({
					style: node.style,
				});
			}
		}

		return result;
	},
	buildStyledData: (current: OrgChartData | null, ids: string[], change: DiagramStyleChange) => mapTree(current, (node) => {
		if (!ids.includes(node.id)) {
			return node;
		}

		return applyStyleChangeToNode(node, change);
	}),
	onEditText: (id: string) => {
		editText(id);
	},
});

const flatNodes = computed(() => flattenTree(data.value));

const childCounts = computed(() => {
	const result: Record<string, number> = {};

	for (const node of flatNodes.value) {
		if (node.parentId) {
			result[node.parentId] = (result[node.parentId] || 0) + 1;
		}
	}

	return result;
});

const measures = computed(() => {
	void fontVersion.value;
	const result: Record<string, OrgMeasure> = {};

	for (const node of flatNodes.value) {
		const nameOptions = getNameOptions(node.style);
		const nameBlock = buildTextBlock(node.name, nameOptions);
		const titleBlock = buildTextBlock(node.title, TITLE_OPTIONS);
		const deptBlock = node.department ? buildTextBlock(node.department, DEPT_OPTIONS) : null;

		result[node.id] = measureCard(nameBlock, titleBlock, deptBlock, nameOptions.lineHeight, TITLE_OPTIONS.lineHeight, DEPT_OPTIONS.lineHeight);
	}

	return result;
});

const visibleInfo = computed(() => collectVisible(flatNodes.value));

const layout = computed(() => computeOrgLayout(visibleInfo.value.visible, measures.value, props.wrapAfter));

const linkPaths = computed(() => {
	const result: OrgLinkPath[] = [];

	for (const link of layout.value.links) {
		result.push({
			from: link.from,
			to: link.to,
			d: drawPolyline(buildLinkPoints(link, layout.value.boxes), currentLook.value, hashSeed(props.seed, `${link.from}:${link.to}`), false, 0),
		});
	}

	return result;
});

watchEffect(() => {
	geometryRef.value = {
		flatNodes: flatNodes.value,
		visible: visibleInfo.value.visible,
		boxes: layout.value.boxes,
		links: layout.value.links,
		measures: measures.value,
	};
});

const selectedNodeId = computed(() => (selection.value.length === 1 ? selection.value[0] : null));

const avatarDraft = ref("");

const cancelAvatar = ref(false);

watch(selectedNodeId, (id) => {
	avatarDraft.value = readAvatarValue(id);
});

/**
 * 读取节点当前头像地址
 * @param id 节点 id
 */
function readAvatarValue(id: string | null): string {
	if (!id) {
		return "";
	}

	for (const node of flatNodes.value) {
		if (node.id === id) {
			return node.avatar;
		}
	}

	return "";
}

/**
 * 拖动中只更新被拖动节点的相连走线
 * @param offsets 被拖动节点的位移
 */
function previewMove(offsets: Record<string, DiagramPoint>): void {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	const boxes: Record<string, DiagramBox> = {};

	for (const id of Object.keys(layout.value.boxes)) {
		boxes[id] = {
			...layout.value.boxes[id],
		};
	}

	for (const id of Object.keys(offsets)) {
		if (boxes[id]) {
			boxes[id] = {
				...boxes[id],
				x: boxes[id].x + offsets[id].x,
				y: boxes[id].y + offsets[id].y,
			};
		}
	}

	for (const link of layout.value.links) {
		if (!offsets[link.from] && !offsets[link.to]) {
			continue;
		}

		const path = drawPolyline(buildLinkPoints(link, boxes), currentLook.value, hashSeed(props.seed, `${link.from}:${link.to}`), false, 0);
		const element = root.querySelector(`[data-link-from="${link.from}"][data-link-to="${link.to}"]`);

		if (element) {
			element.setAttribute("d", path);
		}
	}
}

/**
 * 删除被拒绝时抖动节点
 * @param id 节点 id
 */
function shakeNode(id: string): void {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	const element = root.querySelector(`[data-node-id="${id}"]`);

	if (!element) {
		return;
	}

	const body = element.querySelector(".ch-diagram__node-body");

	if (!body) {
		return;
	}

	body.classList.remove("is-shake");
	body.classList.add("is-shake");
	window.setTimeout(() => {
		body.classList.remove("is-shake");
	}, 320);
}

/**
 * 打开姓名或职位编辑
 * @param rawId 节点 id 或带字段的 id
 */
function editText(rawId: string): void {
	const separatorIndex = rawId.indexOf(":");
	const nodeId = separatorIndex < 0 ? rawId : rawId.slice(0, separatorIndex);
	const field = separatorIndex < 0 || rawId.slice(separatorIndex + 1) !== "title" ? "name" : "title";
	const measure = measures.value[nodeId];
	const box = layout.value.boxes[nodeId];

	if (!measure || !box) {
		return;
	}

	let node: OrgFlatNode | null = null;

	for (const item of flatNodes.value) {
		if (item.id === nodeId) {
			node = item;
			break;
		}
	}

	if (!node) {
		return;
	}

	const area = field === "title" ? measure.titleBox : measure.nameBox;
	const value = field === "title" ? node.title : node.name;
	const fontSize = field === "title" ? (currentLook.value === "sketch" ? TITLE_OPTIONS.sketchSize : TITLE_OPTIONS.formalSize) : getFontSizePx(node.style.fontSize, currentLook.value);

	openEditor({
		box: {
			x: box.x + area.x,
			y: box.y + area.y,
			width: area.width,
			height: area.height,
		},
		value,
		fontSize,
		isSketch: currentLook.value === "sketch",
		onCommit: (nextValue: string) => {
			updateField(nodeId, field, nextValue.trim());
		},
	});
}

/**
 * 修改姓名或职位，内容未变化时不提交
 * @param id 节点 id
 * @param field 字段
 * @param value 新值
 */
function updateField(id: string, field: "name" | "title", value: string): void {
	let currentValue = "";

	for (const node of flatNodes.value) {
		if (node.id === id) {
			currentValue = field === "title" ? node.title : node.name;
			break;
		}
	}

	if (currentValue === value) {
		return;
	}

	const patch: Partial<OrgChartNodeItem> = field === "title" ? {
		title: value,
	} : {
		name: value,
	};
	const next = setNodeField(data.value, id, patch);

	if (next) {
		commit(next);
	}
}

/**
 * 新增下级或同级并进入姓名编辑
 * @param id 选中节点 id
 * @param mode 新增方式
 */
function addMember(id: string, mode: "child" | "sibling"): void {
	const controller = getController();

	if (!controller) {
		return;
	}

	const newNode: OrgChartNodeItem = {
		id: createDiagramId("member"),
		name: "新成员",
		title: "职位",
	};
	const isRoot = data.value ? data.value.id === id : false;
	const next = mode === "child" || isRoot ? addChild(data.value, id, newNode) : addSibling(data.value, id, newNode);

	if (!next) {
		return;
	}

	commit(next);
	setSelection([newNode.id]);
	void nextTick(() => {
		editText(`${newNode.id}:name`);
	});
}

/**
 * 处理 Tab 新增下级与 Enter 新增同级
 * @param event 键盘事件
 */
function handleKeyDown(event: KeyboardEvent): void {
	const target = event.target as Element | null;

	if (target && target.closest("input, textarea, select, [contenteditable=\"true\"]")) {
		return;
	}

	if (!props.editable || event.ctrlKey || event.metaKey || event.altKey) {
		return;
	}

	if (selection.value.length !== 1) {
		return;
	}

	const id = selection.value[0];

	if (event.key === "Tab") {
		event.preventDefault();
		addMember(id, "child");
	} else if (event.key === "Enter") {
		event.preventDefault();
		addMember(id, "sibling");
	}
}

/**
 * 切换折叠状态
 * @param id 节点 id
 */
function toggleCollapse(id: string): void {
	const next = mapTree(data.value, (node) => (node.id === id ? {
		...node,
		collapsed: !node.collapsed,
	} : node));

	if (next) {
		commit(next);
	}
}

/**
 * 保存头像地址，清空时移除字段
 * @param id 节点 id
 * @param value 地址
 */
function commitAvatar(id: string, value: string): void {
	const trimmed = value.trim();
	const currentValue = readAvatarValue(id);

	if (currentValue === trimmed) {
		return;
	}

	const next = mapTree(data.value, (node) => {
		if (node.id !== id) {
			return node;
		}

		const result: OrgChartNodeItem = {
			...node,
		};

		if (trimmed) {
			result.avatar = trimmed;
		} else {
			delete result.avatar;
		}

		return result;
	});

	if (next) {
		commit(next);
	}
}

/**
 * 处理头像输入框按键
 * @param event 键盘事件
 */
function handleAvatarKeydown(event: KeyboardEvent): void {
	if (event.key === "Enter") {
		event.preventDefault();
		const id = selectedNodeId.value;

		if (id) {
			commitAvatar(id, avatarDraft.value);
		}

		(event.target as HTMLInputElement).blur();
	} else if (event.key === "Escape") {
		cancelAvatar.value = true;
		(event.target as HTMLInputElement).blur();
	}
}

/**
 * 处理头像输入框失焦
 * @param event 焦点事件
 */
function handleAvatarBlur(event: FocusEvent): void {
	if (cancelAvatar.value) {
		cancelAvatar.value = false;

		return;
	}

	const id = selectedNodeId.value;

	if (id) {
		commitAvatar(id, (event.target as HTMLInputElement).value);
	}
}

defineExpose(useDiagramExport(rootRef, "组织结构图"));
</script>
