<!--
用分组框、带图标的节点与连线展示系统拓扑，支持嵌套分组、双向与流动连线、样式面板与画布内编辑
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-architecture', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{
			height: typeof height === 'number' ? `${height}px` : height,
		}"
		tabindex="0"
		role="group"
		aria-label="架构图"
	>
		<svg
			class="ch-diagram__svg"
		>
			<g
				class="ch-diagram__world"
			>
				<g
					class="ch-architecture__groups"
				>
					<ArchitectureGroup
						v-for="group in normalized.groups"
						:key="group.id"
						:group="group"
						:box="layout.groupBoxes[group.id]"
						:look="currentLook"
						:seed="seed"
						:is-selected="selection.includes(group.id)"
					/>
				</g>

				<g
					class="ch-diagram__edges"
				>
					<ArchitectureEdge
						v-for="edge in normalized.edges"
						:key="edge.id"
						:edge="edge"
						:drawing="routed.drawings[edge.id]"
						:label="labels[edge.id] || null"
						:label-point="routed.labelPoints[edge.id] || routed.drawings[edge.id].labelPoint"
						:line-height="LABEL_OPTIONS.lineHeight"
						:order="(layout.ranks[edge.from] || 0) + 1"
						:is-selected="selection.includes(edge.id)"
					/>
				</g>

				<g
					class="ch-diagram__nodes"
				>
					<ArchitectureNode
						v-for="node in normalized.nodes"
						:key="node.id"
						:node="node"
						:box="layout.nodeBoxes[node.id]"
						:name-block="nameMeasures[node.id]"
						:desc-block="descMeasures[node.id] || null"
						:icon-paths="getIconPaths(node.icon)"
						:line-height="getNameOptions(node.style).lineHeight"
						:order="layout.ranks[node.id] || 0"
						:look="currentLook"
						:seed="seed"
						:is-selected="selection.includes(node.id)"
						:is-editable="editable"
					/>
				</g>
			</g>
		</svg>

		<div
			v-if="isEmpty"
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
			aria-label="新增节点与分组"
		>
			<button
				v-for="item in ARCH_ICON_ITEMS"
				:key="item.name"
				type="button"
				class="ch-diagram__tool"
				:data-connection-value="item.name"
				data-connection-property="icon"
				:title="`新增${item.label}`"
				:aria-label="`新增${item.label}`"
				@click="addNode(item.name)"
				v-html="buildIconSvg(item.paths)"
			></button>

			<span
				class="ch-architecture__toolbar-sep"
			></span>

			<button
				type="button"
				class="ch-diagram__tool"
				title="新增分组"
				aria-label="新增分组"
				@click="addGroup"
				v-html="buildIconSvg(GROUP_ICON_PATHS)"
			></button>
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
			></button>

			<span
				class="ch-diagram__zoom-label"
				title="当前缩放"
				data-zoom-label
			></span>

			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="in"
				title="放大"
				aria-label="放大"
				v-html="DIAGRAM_ICONS.zoomIn"
			></button>

			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="fit"
				title="适应画布"
				aria-label="适应画布"
				v-html="DIAGRAM_ICONS.fit"
			></button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import ArchitectureEdge from "@/components/ChArchitecture/ArchitectureEdge.vue";
import ArchitectureGroup from "@/components/ChArchitecture/ArchitectureGroup.vue";
import ArchitectureNode from "@/components/ChArchitecture/ArchitectureNode.vue";
import { useDiagram } from "@/composables/useDiagram";
import { applyEdgeChangeToItems, applyEdgeDrawing, applyStyleChangeToItems, buildParallelIndex, buildTextBlock, cloneSelection, createDiagramId, DIAGRAM_ICONS, drawEdge, filterUniqueById, findEdgeElement, getFontSizePx, getStrokeWidthPx, hashSeed, layoutLayered, normalizeEdgeStyle, normalizeNodeStyle, placeEdgeLabels, planEdgePorts, snapToGrid } from "@/utils/diagram";

import type { DiagramClipboard } from "@/composables/useDiagram";
import type { ArchitectureData, ArchitectureEdge as ArchitectureEdgeItem, ArchitectureGroup as ArchitectureGroupItem, ArchitectureNode as ArchitectureNodeItem, DiagramEdgeChange, DiagramBox, DiagramDirection, DiagramEdgeDrawing, DiagramEdgeStyle, DiagramLabelInput, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramPortPlan, DiagramShapeKind, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextBlock } from "@/types";

interface ArchitectureProps {
	data?: ArchitectureData;
	direction?: DiagramDirection;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

interface ArchIconItem {
	name: string;
	label: string;
	paths: string[];
}

interface ArchNode extends ArchitectureNodeItem {
	style: DiagramNodeStyle;
}

interface ArchEdge extends ArchitectureEdgeItem {
	style: DiagramEdgeStyle;
}

interface ArchLayoutResult {
	groupBoxes: Record<string, DiagramBox>;
	groupOrigins: Record<string, DiagramPoint>;
	nodeBoxes: Record<string, DiagramBox>;
	boxes: Record<string, DiagramBox>;
	ranks: Record<string, number>;
}

interface EdgeContext {
	boxes: Record<string, DiagramBox>;
	obstacles: DiagramBox[];
	kinds: Record<string, DiagramShapeKind>;
	ports: Record<string, DiagramPortPlan>;
	parallel: Record<string, { index: number; count: number }>;
	look: DiagramLook;
	seed: number;
	direction: DiagramDirection;
}

const EMPTY_DATA: ArchitectureData = {
	groups: [],
	nodes: [],
	edges: [],
};

const ICON_ATTRIBUTES = "viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.6\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"";

const ARCH_ICON_ITEMS: ArchIconItem[] = [
	{
		name: "user",
		label: "用户",
		paths: ["M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8z", "M5 20c1.4-3.3 4-5 7-5s5.6 1.7 7 5"],
	},

	{
		name: "browser",
		label: "浏览器",
		paths: ["M4 6a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z", "M4 9h16"],
	},

	{
		name: "phone",
		label: "手机",
		paths: ["M8 3h8a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H8a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z", "M11 18h2"],
	},

	{
		name: "server",
		label: "服务器",
		paths: ["M5 4h14a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1z", "M5 14h14a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1v-4a1 1 0 0 1 1-1z", "M8 7.5h.01", "M8 17.5h.01"],
	},

	{
		name: "database",
		label: "数据库",
		paths: ["M5 6a7 2.5 0 0 1 14 0", "M5 6v12a7 2.5 0 0 0 14 0V6", "M5 12a7 2.5 0 0 0 14 0"],
	},

	{
		name: "cache",
		label: "缓存",
		paths: ["M4 12a8 8 0 0 1 14.6-4.2", "M20 4v3.4h-3.4", "M20 12a8 8 0 0 1-14.6 4.2", "M4 20v-3.4h3.4"],
	},

	{
		name: "queue",
		label: "队列",
		paths: ["M4 6h16", "M4 11h16", "M4 16h12"],
	},

	{
		name: "storage",
		label: "存储",
		paths: ["M4 7h16v11a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z", "M4 7l2-3h12l2 3", "M9 12h6"],
	},

	{
		name: "load-balancer",
		label: "负载均衡",
		paths: ["M12 3 6 9h12z", "M6 9v6", "M12 9v6", "M18 9v6", "M4 15h4", "M10 15h4", "M16 15h4"],
	},

	{
		name: "gateway",
		label: "网关",
		paths: ["M4 20V11a8 8 0 0 1 16 0v9", "M4 20h16"],
	},

	{
		name: "function",
		label: "函数",
		paths: ["M5 5l6 14 4-10 4 10"],
	},

	{
		name: "container",
		label: "容器",
		paths: ["M4 6h16v12a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V6z", "M4 10h16", "M8 10v8", "M12 10v8", "M16 10v8"],
	},

	{
		name: "cloud",
		label: "云",
		paths: ["M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9z"],
	},

	{
		name: "third-party",
		label: "第三方",
		paths: ["M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71", "M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"],
	},
];

const ARCH_ICON_PATHS: Record<string, string[]> = {};

for (const item of ARCH_ICON_ITEMS) {
	ARCH_ICON_PATHS[item.name] = item.paths;
}

const FALLBACK_ICON_PATHS = ["M5 5h14a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1z"];

const GROUP_ICON_PATHS = ["M4 6h16v13H4z", "M4 10h16"];

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["icon", "stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle", "fontSize", "textAlign"],
	edge: ["stroke", "strokeWidth", "strokeStyle", "startArrow", "endArrow", "routing", "animated", "reverse"],
	shapes: [],
	options: {
		icon: [],
	},
};

for (const icon of ARCH_ICON_ITEMS) {
	STYLE_SCHEMA.options!.icon.push({
		value: icon.name,
		label: icon.label,
		icon: buildIconSvg(icon.paths),
	});
}

const NAME_MAX_WIDTH = 132;

const DESC_MAX_WIDTH = 132;

const LINE_HEIGHT_RATIO = 1.35;

const DESC_LINE_HEIGHT_RATIO = 1.3;

const LABEL_OPTIONS = {
	maxWidth: 120,
	formalSize: 12,
	sketchSize: 15,
	lineHeight: 18,
};

const NODE_MIN_WIDTH = 96;

const NODE_MIN_HEIGHT = 52;

const NODE_PADDING_X = 14;

const NODE_PADDING_Y = 12;

const ICON_SIZE = 22;

const ICON_GAP = 8;

const DESC_GAP = 4;

const DESC_FORMAL_SIZE = 11;

const DESC_SKETCH_SIZE = 13;

const SIZE_STEP = 8;

const RANK_GAP_TB = 56;

const RANK_GAP_LR = 80;

const NODE_GAP = 40;

const GROUP_PADDING = 16;

const GROUP_TITLE_HEIGHT = 24;

const GROUP_CONTENT_TOP = GROUP_PADDING + GROUP_TITLE_HEIGHT;

const GROUP_MIN_WIDTH = 120;

const GROUP_MIN_HEIGHT = 104;

const LABEL_PADDING_X = 6;

const LABEL_PADDING_Y = 3;

const DEFAULT_HEIGHT = 460;

const DEFAULT_SEED = 1;

const EDGE_EDITOR_WIDTH = 120;

const EDGE_EDITOR_HEIGHT = 28;

const GROUP_EDITOR_WIDTH = 160;

const GROUP_EDITOR_HEIGHT = 26;

const HALF = 2;

/**
 * 把图标路径数组组装为内联 SVG 字符串，用于工具条与图标菜单按钮
 * @param paths 路径数组
 * @return SVG 字符串
 */
function buildIconSvg(paths: string[]): string {
	let body = "";

	for (const d of paths) {
		body += `<path d="${d}"/>`;
	}

	return `<svg ${ICON_ATTRIBUTES}>${body}</svg>`;
}

/**
 * 按步长向上取整，节点尺寸与 8px 网格对齐
 * @param value 数值
 * @return 取整后的数值
 */
function ceilToStep(value: number): number {
	return Math.ceil(value / SIZE_STEP) * SIZE_STEP;
}

/**
 * 读取合法图标，不在内置集合时使用通用方块
 * @param icon 图标名
 * @return 合法图标名
 */
function normalizeIcon(icon: string | undefined): string {
	return icon && ARCH_ICON_PATHS[icon] ? icon : "";
}

/**
 * 读取连线样式：兼容旧字段 dashed 与 bidirectional，新样式字段优先
 * @param edge 连线
 * @return 连线样式
 */
function readEdgeStyle(edge: ArchitectureEdgeItem): DiagramEdgeStyle {
	const style = normalizeEdgeStyle(edge.style);

	if (edge.animated) {
		style.strokeStyle = "dashed";
	} else if (!style.strokeStyle && edge.dashed) {
		style.strokeStyle = "dashed";
	}

	if (edge.bidirectional) {
		style.startArrow = style.startArrow || "arrow";
		style.endArrow = style.endArrow || "arrow";
	}

	return style;
}

/**
 * 按节点字号组装名称文字测量参数
 * @param style 节点样式
 * @return 测量参数
 */
function getNameOptions(style: DiagramNodeStyle): { maxWidth: number; formalSize: number; sketchSize: number; lineHeight: number } {
	const formalSize = getFontSizePx(style.fontSize, "formal");
	const sketchSize = getFontSizePx(style.fontSize, "sketch");

	return {
		maxWidth: NAME_MAX_WIDTH,
		formalSize,
		sketchSize,
		lineHeight: Math.round(sketchSize * LINE_HEIGHT_RATIO),
	};
}

/**
 * 组装说明文字测量参数
 * @return 测量参数
 */
function getDescOptions(): { maxWidth: number; formalSize: number; sketchSize: number; lineHeight: number } {
	return {
		maxWidth: DESC_MAX_WIDTH,
		formalSize: DESC_FORMAL_SIZE,
		sketchSize: DESC_SKETCH_SIZE,
		lineHeight: Math.round(DESC_SKETCH_SIZE * DESC_LINE_HEIGHT_RATIO),
	};
}

/**
 * 按文字计算节点尺寸：上方图标、下方名称与可选说明
 * @param style 节点样式
 * @param nameBlock 名称文字块
 * @param descBlock 说明文字块
 * @return 节点尺寸
 */
function measureNode(style: DiagramNodeStyle, nameBlock: DiagramTextBlock, descBlock: DiagramTextBlock | null): { width: number; height: number } {
	const contentWidth = Math.max(nameBlock.width, descBlock ? descBlock.width : 0);
	const nameHeight = nameBlock.lines.length * getNameOptions(style).lineHeight;
	let contentHeight = NODE_PADDING_Y + ICON_SIZE + ICON_GAP + nameHeight;

	if (descBlock) {
		contentHeight += DESC_GAP + descBlock.height;
	}

	contentHeight += NODE_PADDING_Y;

	return {
		width: Math.max(NODE_MIN_WIDTH, ceilToStep(contentWidth + NODE_PADDING_X * HALF)),
		height: Math.max(NODE_MIN_HEIGHT, ceilToStep(contentHeight)),
	};
}

/**
 * 读取合法的分组尺寸，非法时按未设置处理
 * @param size 分组尺寸
 * @return 合法尺寸或空
 */
function normalizeSize(size: { width: number; height: number } | undefined): { width: number; height: number } | null {
	if (!size || !Number.isFinite(size.width) || !Number.isFinite(size.height) || size.width <= 0 || size.height <= 0) {
		return null;
	}

	return {
		width: size.width,
		height: size.height,
	};
}

/**
 * 规范化数据：过滤重复 id 与引用不存在元素的连线，校验图标、样式并把旧字段并入样式
 * @param data 原始数据
 * @return 规范化后的分组、节点与连线
 */
function normalizeData(data: ArchitectureData): { groups: ArchitectureGroupItem[]; nodes: ArchNode[]; edges: ArchEdge[] } {
	const groups: ArchitectureGroupItem[] = [];

	for (const group of filterUniqueById(data.groups || [], "架构图分组")) {
		const size = normalizeSize(group.size);

		groups.push({
			id: group.id,
			title: group.title === undefined || group.title === null ? "" : String(group.title),
			parent: group.parent,
			position: group.position && Number.isFinite(group.position.x) && Number.isFinite(group.position.y) ? group.position : undefined,
			size: size || undefined,
		});
	}

	const groupIds = new Set<string>();

	for (const group of groups) {
		groupIds.add(group.id);
	}

	const nodes: ArchNode[] = [];
	const nodeIds = new Set<string>();

	for (const node of filterUniqueById(data.nodes || [], "架构图节点")) {
		const group = node.group && groupIds.has(node.group) ? node.group : undefined;

		nodes.push({
			...node,
			icon: normalizeIcon(node.icon),
			name: node.name === undefined || node.name === null ? "" : String(node.name),
			description: node.description === undefined || node.description === null ? "" : String(node.description),
			group,
			position: node.position && Number.isFinite(node.position.x) && Number.isFinite(node.position.y) ? node.position : undefined,
			style: normalizeNodeStyle(node.style),
		});
		nodeIds.add(node.id);
	}

	const edges: ArchEdge[] = [];

	for (const edge of filterUniqueById(data.edges || [], "架构图连线")) {
		const fromExists = nodeIds.has(edge.from) || groupIds.has(edge.from);
		const toExists = nodeIds.has(edge.to) || groupIds.has(edge.to);

		if (fromExists && toExists) {
			edges.push({
				...edge,
				style: readEdgeStyle(edge),
			});
		}
	}

	return {
		groups,
		nodes,
		edges,
	};
}

/**
 * 识别分组环：父链回到自身时，环中的分组都归到最外层
 * @param groups 分组列表
 * @return 环中分组的 id 集合
 */
function detectCycleGroups(groups: ArchitectureGroupItem[]): Set<string> {
	const byId = new Map<string, ArchitectureGroupItem>();

	for (const group of groups) {
		byId.set(group.id, group);
	}

	const cycleGroups = new Set<string>();

	for (const group of groups) {
		const chain: string[] = [];
		const chainSet = new Set<string>();
		let current: string | undefined = group.id;

		while (current && !chainSet.has(current)) {
			chainSet.add(current);
			chain.push(current);
			const parent: string | undefined = byId.get(current)?.parent;

			current = parent && byId.has(parent) && parent !== current ? parent : undefined;
		}

		if (current) {
			const startIndex = chain.indexOf(current);

			for (let index = startIndex; index < chain.length; index++) {
				cycleGroups.add(chain[index]);
			}
		}
	}

	return cycleGroups;
}

/**
 * 计算架构图布局：分组内先分层，再把分组当作整体参与上层布局
 * @param groups 分组
 * @param nodes 节点
 * @param edges 连线
 * @param measures 文字测量结果
 * @param direction 布局方向
 * @return 布局结果
 */
function buildArchitectureLayout(groups: ArchitectureGroupItem[], nodes: ArchNode[], edges: ArchEdge[], measures: Record<string, DiagramTextBlock>, direction: DiagramDirection): ArchLayoutResult {
	const groupById = new Map<string, ArchitectureGroupItem>();

	for (const group of groups) {
		groupById.set(group.id, group);
	}

	const cycleGroups = detectCycleGroups(groups);
	const childrenMap = new Map<string, string[]>();
	const nodeGroupsMap = new Map<string, string[]>();
	const topGroupIds: string[] = [];
	const topNodeIds: string[] = [];

	for (const group of groups) {
		const parent = group.parent && groupById.has(group.parent) && !cycleGroups.has(group.id) ? group.parent : undefined;

		if (parent && parent !== group.id) {
			const list = childrenMap.get(parent) || [];

			list.push(group.id);
			childrenMap.set(parent, list);
		} else {
			topGroupIds.push(group.id);
		}
	}

	for (const node of nodes) {
		if (node.group && groupById.has(node.group) && !cycleGroups.has(node.group)) {
			const list = nodeGroupsMap.get(node.group) || [];

			list.push(node.id);
			nodeGroupsMap.set(node.group, list);
		} else {
			topNodeIds.push(node.id);
		}
	}

	const sizes = new Map<string, { width: number; height: number }>();

	for (const node of nodes) {
		sizes.set(node.id, measureNode(node.style, measures[node.id], node.description ? measures[`${node.id}__desc`] : null));
	}

	const groupSizes = new Map<string, { width: number; height: number }>();
	const groupRel = new Map<string, Record<string, DiagramPoint>>();
	const ranks: Record<string, number> = {};
	const depth = new Map<string, number>();

	const assignDepth = (id: string, value: number): void => {
		depth.set(id, Math.max(depth.get(id) || 0, value));

		for (const child of childrenMap.get(id) || []) {
			assignDepth(child, value + 1);
		}
	};

	for (const id of topGroupIds) {
		assignDepth(id, 0);
	}

	const orderedGroups: string[] = [];

	for (const group of groups) {
		orderedGroups.push(group.id);
	}

	orderedGroups.sort((left, right) => (depth.get(right) || 0) - (depth.get(left) || 0));

	const resolveToScope = (id: string, scopeSet: Set<string>): string | null => {
		if (scopeSet.has(id)) {
			return id;
		}

		let current: string | undefined;

		for (const [groupId, nodeIds] of nodeGroupsMap) {
			if (nodeIds.includes(id)) {
				current = groupId;
				break;
			}
		}

		if (!current && groupById.has(id)) {
			current = groupById.get(id)?.parent;
		}

		while (current && !scopeSet.has(current)) {
			current = groupById.has(current) ? groupById.get(current)?.parent : undefined;
		}

		return current && scopeSet.has(current) ? current : null;
	};

	const buildScopeEdges = (itemSet: Set<string>): Array<{ from: string; to: string }> => {
		const result: Array<{ from: string; to: string }> = [];
		const seen = new Set<string>();

		for (const edge of edges) {
			const from = resolveToScope(edge.from, itemSet);
			const to = resolveToScope(edge.to, itemSet);

			if (!from || !to || from === to) {
				continue;
			}

			const key = from < to ? `${from}\u0000${to}` : `${to}\u0000${from}`;

			if (seen.has(key)) {
				continue;
			}

			seen.add(key);
			result.push({
				from,
				to,
			});
		}

		return result;
	};

	const computeGroup = (id: string): void => {
		const childIds = childrenMap.get(id) || [];
		const ownNodeIds = nodeGroupsMap.get(id) || [];
		const itemIds: string[] = [];

		for (const childId of childIds) {
			itemIds.push(childId);
		}

		for (const nodeId of ownNodeIds) {
			itemIds.push(nodeId);
		}

		const layoutNodes: Array<{ id: string; width: number; height: number; position: DiagramPoint | null }> = [];

		for (const itemId of itemIds) {
			const size = groupSizes.get(itemId) || sizes.get(itemId) || {
				width: NODE_MIN_WIDTH,
				height: NODE_MIN_HEIGHT,
			};
			const fixed = groupById.has(itemId) ? groupById.get(itemId)?.position : nodes.find((node) => node.id === itemId)?.position;

			layoutNodes.push({
				id: itemId,
				width: size.width,
				height: size.height,
				position: fixed && Number.isFinite(fixed.x) && Number.isFinite(fixed.y) ? fixed : null,
			});
		}

		const scopeSet = new Set(itemIds);
		const scopeEdges = buildScopeEdges(scopeSet);
		const result = layoutLayered(layoutNodes, scopeEdges, {
			direction,
			rankGap: direction === "LR" ? RANK_GAP_LR : RANK_GAP_TB,
			nodeGap: NODE_GAP,
		});
		const rel: Record<string, DiagramPoint> = {};

		for (const itemId of itemIds) {
			rel[itemId] = result.positions[itemId] || {
				x: 0,
				y: 0,
			};
			ranks[itemId] = result.ranks[itemId] || 0;
		}

		groupRel.set(id, rel);

		let maxX = 0;
		let maxY = 0;

		for (const itemId of itemIds) {
			const size = groupSizes.get(itemId) || sizes.get(itemId) || {
				width: NODE_MIN_WIDTH,
				height: NODE_MIN_HEIGHT,
			};
			const point = rel[itemId];

			maxX = Math.max(maxX, point.x + size.width);
			maxY = Math.max(maxY, point.y + size.height);
		}

		const specified = normalizeSize(groupById.get(id)?.size);

		groupSizes.set(id, {
			width: Math.max(specified ? specified.width : 0, GROUP_MIN_WIDTH, maxX + GROUP_PADDING * HALF),
			height: Math.max(specified ? specified.height : 0, GROUP_MIN_HEIGHT, maxY + GROUP_CONTENT_TOP + GROUP_PADDING),
		});
	};

	for (const id of orderedGroups) {
		computeGroup(id);
	}

	const groupBoxes: Record<string, DiagramBox> = {};
	const groupOrigins: Record<string, DiagramPoint> = {};
	const nodeBoxes: Record<string, DiagramBox> = {};

	const placeGroup = (id: string, outerTopLeft: DiagramPoint): void => {
		const size = groupSizes.get(id) || {
			width: GROUP_MIN_WIDTH,
			height: GROUP_MIN_HEIGHT,
		};

		groupBoxes[id] = {
			x: outerTopLeft.x,
			y: outerTopLeft.y,
			width: size.width,
			height: size.height,
		};
		groupOrigins[id] = {
			x: outerTopLeft.x + GROUP_PADDING,
			y: outerTopLeft.y + GROUP_CONTENT_TOP,
		};

		const rel = groupRel.get(id) || {};

		for (const itemId of Object.keys(rel)) {
			const point = rel[itemId];
			const itemWorld = {
				x: groupOrigins[id].x + point.x,
				y: groupOrigins[id].y + point.y,
			};

			if (groupById.has(itemId)) {
				placeGroup(itemId, itemWorld);
			} else {
				const nodeSize = sizes.get(itemId) || {
					width: NODE_MIN_WIDTH,
					height: NODE_MIN_HEIGHT,
				};

				nodeBoxes[itemId] = {
					x: itemWorld.x,
					y: itemWorld.y,
					width: nodeSize.width,
					height: nodeSize.height,
				};
			}
		}
	};

	const rootItems: string[] = [];

	for (const id of topGroupIds) {
		rootItems.push(id);
	}

	for (const id of topNodeIds) {
		rootItems.push(id);
	}

	const rootLayoutNodes: Array<{ id: string; width: number; height: number; position: DiagramPoint | null }> = [];

	for (const itemId of rootItems) {
		const size = groupSizes.get(itemId) || sizes.get(itemId) || {
			width: NODE_MIN_WIDTH,
			height: NODE_MIN_HEIGHT,
		};
		const fixed = groupById.has(itemId) ? groupById.get(itemId)?.position : nodes.find((node) => node.id === itemId)?.position;

		rootLayoutNodes.push({
			id: itemId,
			width: size.width,
			height: size.height,
			position: fixed && Number.isFinite(fixed.x) && Number.isFinite(fixed.y) ? fixed : null,
		});
	}

	const rootSet = new Set(rootItems);
	const rootResult = layoutLayered(rootLayoutNodes, buildScopeEdges(rootSet), {
		direction,
		rankGap: direction === "LR" ? RANK_GAP_LR : RANK_GAP_TB,
		nodeGap: NODE_GAP,
	});

	for (const itemId of rootItems) {
		const point = rootResult.positions[itemId] || {
			x: 0,
			y: 0,
		};

		ranks[itemId] = rootResult.ranks[itemId] || 0;

		if (groupById.has(itemId)) {
			placeGroup(itemId, point);
		} else {
			const size = sizes.get(itemId) || {
				width: NODE_MIN_WIDTH,
				height: NODE_MIN_HEIGHT,
			};

			nodeBoxes[itemId] = {
				x: point.x,
				y: point.y,
				width: size.width,
				height: size.height,
			};
		}
	}

	const boxes: Record<string, DiagramBox> = {};

	for (const group of groups) {
		if (groupBoxes[group.id]) {
			boxes[group.id] = groupBoxes[group.id];
		}
	}

	for (const node of nodes) {
		if (nodeBoxes[node.id]) {
			boxes[node.id] = nodeBoxes[node.id];
		}
	}

	return {
		groupBoxes,
		groupOrigins,
		nodeBoxes,
		boxes,
		ranks,
	};
}

/**
 * 绘制一条连线
 * @param edge 连线
 * @param context 走线上下文
 * @return 连线绘制结果
 */
function buildEdgeDrawing(edge: ArchEdge, context: EdgeContext): DiagramEdgeDrawing {
	const parallel = context.parallel[edge.id] || {
		index: 0,
		count: 1,
	};

	return drawEdge({
		fromBox: context.boxes[edge.from],
		toBox: context.boxes[edge.to],
		fromShape: context.kinds[edge.from],
		toShape: context.kinds[edge.to],
		obstacles: context.obstacles,
		direction: context.direction,
		look: context.look,
		seed: hashSeed(context.seed, edge.id),
		parallelIndex: parallel.index,
		parallelCount: parallel.count,
		isSelfLoop: edge.from === edge.to,
		labelPosition: "middle",
		ports: context.ports[edge.id] || null,
		waypoints: null,
		manualWaypoints: edge.waypoints,
		fromPort: edge.fromPort,
		toPort: edge.toPort,
		controlPoints: edge.controlPoints,
		labelOffset: edge.labelOffset,
		routing: edge.style.routing,
		startArrow: edge.style.startArrow || "none",
		endArrow: edge.style.endArrow || "arrow",
		strokeWidth: getStrokeWidthPx(edge.style.strokeWidth, context.look),
	});
}

/**
 * 读取全部矩形组成的障碍物列表
 * @param boxes 元素框
 * @return 障碍物列表
 */
function getObstacles(boxes: Record<string, DiagramBox>): DiagramBox[] {
	const obstacles: DiagramBox[] = [];

	for (const id of Object.keys(boxes)) {
		obstacles.push(boxes[id]);
	}

	return obstacles;
}

/**
 * 计算连线标签底框尺寸
 * @param block 标签文字块
 * @return 标签尺寸
 */
function getLabelSize(block: DiagramTextBlock): { width: number; height: number } {
	return {
		width: block.width + LABEL_PADDING_X * HALF,
		height: block.height + LABEL_PADDING_Y * HALF,
	};
}

/**
 * 为带标签的连线计算标签位置，避开节点、其他标签与其他连线
 * @param edges 连线
 * @param drawings 连线绘制结果
 * @param labels 标签文字块
 * @param obstacles 障碍物
 * @param lines 连线走线
 * @return 标签位置
 */
function buildLabelPoints(edges: ArchEdge[], drawings: Record<string, DiagramEdgeDrawing>, labels: Record<string, DiagramTextBlock>, obstacles: DiagramBox[], lines: Array<{ id: string; points: DiagramPoint[] }>): Record<string, DiagramPoint> {
	const inputs: DiagramLabelInput[] = [];

	for (const edge of edges) {
		const block = labels[edge.id];
		const drawing = drawings[edge.id];

		if (!block || !drawing) {
			continue;
		}

		const size = getLabelSize(block);

		inputs.push({
			id: edge.id,
			points: drawing.points,
			width: size.width,
			height: size.height,
		});
	}

	const positions = placeEdgeLabels(inputs, obstacles, lines);

	for (const edge of edges) {
		const drawing = drawings[edge.id];

		if (Number.isFinite(edge.labelOffset) && drawing) {
			positions[edge.id] = drawing.labelPoint;
		}
	}

	return positions;
}

const props = withDefaults(defineProps<ArchitectureProps>(), {
	data: undefined,
	direction: "LR",
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	height: DEFAULT_HEIGHT,
});

const emit = defineEmits<{
	change: [data: ArchitectureData];
	select: [ids: string[]];
}>();

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const currentDirection = computed<DiagramDirection>(() => (props.direction === "LR" ? "LR" : "TB"));

const { rootRef, data, selection, isShown, fontVersion, setSelection, commit, openEditor, getController } = useDiagram<ArchitectureData>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: ArchitectureData) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getEdgeDrawing: (id: string): DiagramEdgeDrawing | null => routed.value.drawings[id] || null,
	buildAdjustedData: (current: ArchitectureData, id: string, change: DiagramEdgeChange) => ({
		...current,
		edges: applyEdgeChangeToItems(current.edges || [], id, change),
	}),
	getNodeBoxes: (): Record<string, DiagramBox> => layout.value.boxes,
	getElementIds: (next: ArchitectureData) => {
		const ids: string[] = [];

		for (const group of next.groups || []) {
			ids.push(group.id);
		}

		for (const node of next.nodes || []) {
			ids.push(node.id);
		}

		for (const edge of next.edges || []) {
			ids.push(edge.id);
		}

		return ids;
	},
	getAllIds: () => {
		const ids: string[] = [];

		for (const group of normalized.value.groups) {
			ids.push(group.id);
		}

		for (const node of normalized.value.nodes) {
			ids.push(node.id);
		}

		for (const edge of normalized.value.edges) {
			ids.push(edge.id);
		}

		return ids;
	},
	getAnchorPoint: (id: string) => getAnchorPoint(id),
	onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
		previewMove(offsets);
	},
	buildMovedData: (current: ArchitectureData, positions: Record<string, DiagramPoint>) => buildMovedData(current, positions),
	buildConnectedData: (current: ArchitectureData, fromId: string, toId: string) => ({
		...current,
		edges: [...(current.edges || []), {
			id: createDiagramId("edge"),
			from: fromId,
			to: toId,
		}],
	}),
	buildDeletedData: (current: ArchitectureData, ids: string[]) => buildDeletedData(current, ids),
	buildClonedData: (current: ArchitectureData, source: DiagramClipboard<ArchitectureData>, offset: DiagramPoint) => buildClonedData(current, source, offset),
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: ArchitectureData, ids: string[]) => getStyleSelection(current, ids),
	buildStyledData: (current: ArchitectureData, ids: string[], change: DiagramStyleChange) => buildStyledData(current, ids, change),
	onEditText: (id: string) => {
		editText(id);
	},
});

const normalized = computed<{ groups: ArchitectureGroupItem[]; nodes: ArchNode[]; edges: ArchEdge[] }>(() => normalizeData(data.value));

const nameMeasures = computed<Record<string, DiagramTextBlock>>(() => {
	const result: Record<string, DiagramTextBlock> = {};

	void fontVersion.value;

	for (const node of normalized.value.nodes) {
		result[node.id] = buildTextBlock(node.name, getNameOptions(node.style));
	}

	return result;
});

const descMeasures = computed<Record<string, DiagramTextBlock>>(() => {
	const result: Record<string, DiagramTextBlock> = {};

	void fontVersion.value;

	for (const node of normalized.value.nodes) {
		if (node.description) {
			result[node.id] = buildTextBlock(node.description, getDescOptions());
		}
	}

	return result;
});

const measures = computed(() => {
	const result: Record<string, DiagramTextBlock> = {
		...nameMeasures.value,
	};

	for (const node of normalized.value.nodes) {
		if (descMeasures.value[node.id]) {
			result[`${node.id}__desc`] = descMeasures.value[node.id];
		}
	}

	return result;
});

const labels = computed<Record<string, DiagramTextBlock>>(() => {
	const result: Record<string, DiagramTextBlock> = {};

	void fontVersion.value;

	for (const edge of normalized.value.edges) {
		if (edge.label) {
			result[edge.id] = buildTextBlock(edge.label, LABEL_OPTIONS);
		}
	}

	return result;
});

const layout = computed<ArchLayoutResult>(() => buildArchitectureLayout(normalized.value.groups, normalized.value.nodes, normalized.value.edges, measures.value, currentDirection.value));

const kinds = computed<Record<string, DiagramShapeKind>>(() => {
	const result: Record<string, DiagramShapeKind> = {};

	for (const group of normalized.value.groups) {
		result[group.id] = "rect";
	}

	for (const node of normalized.value.nodes) {
		result[node.id] = "round-rect";
	}

	return result;
});

const routed = computed<{ drawings: Record<string, DiagramEdgeDrawing>; ports: Record<string, DiagramPortPlan>; labelPoints: Record<string, DiagramPoint> }>(() => {
	const drawings: Record<string, DiagramEdgeDrawing> = {};
	const obstacles = getObstacles(layout.value.boxes);
	const ports = planEdgePorts(normalized.value.edges, layout.value.boxes, kinds.value, currentDirection.value);
	const parallel = buildParallelIndex(normalized.value.edges);
	const context: EdgeContext = {
		boxes: layout.value.boxes,
		obstacles,
		kinds: kinds.value,
		ports,
		parallel,
		look: currentLook.value,
		seed: props.seed,
		direction: currentDirection.value,
	};
	const lines: Array<{ id: string; points: DiagramPoint[] }> = [];

	for (const edge of normalized.value.edges) {
		drawings[edge.id] = buildEdgeDrawing(edge, context);
		lines.push({
			id: edge.id,
			points: drawings[edge.id].points,
		});
	}

	return {
		drawings,
		ports,
		labelPoints: buildLabelPoints(normalized.value.edges, drawings, labels.value, obstacles, lines),
	};
});

const nodeIdSet = computed<Set<string>>(() => {
	const result = new Set<string>();

	for (const node of normalized.value.nodes) {
		result.add(node.id);
	}

	return result;
});

const isEmpty = computed(() => normalized.value.groups.length === 0 && normalized.value.nodes.length === 0);

/**
 * 读取分组及其全部后代元素
 * @param id 分组 id
 * @return 后代元素 id 列表
 */
function getDescendantIds(id: string): string[] {
	const result: string[] = [];
	const pending: string[] = [id];
	let index = 0;

	while (index < pending.length) {
		const current = pending[index];

		index += 1;

		for (const group of normalized.value.groups) {
			if (group.parent === current) {
				result.push(group.id);
				pending.push(group.id);
			}
		}

		for (const node of normalized.value.nodes) {
			if (node.group === current) {
				result.push(node.id);
			}
		}
	}

	return result;
}

/**
 * 读取分组内容原点或根原点
 * @param parentId 父分组 id
 * @return 内容原点
 */
function getContentOrigin(parentId: string | undefined): DiagramPoint {
	if (parentId && layout.value.groupOrigins[parentId]) {
		return layout.value.groupOrigins[parentId];
	}

	return {
		x: 0,
		y: 0,
	};
}

/**
 * 读取包含某世界坐标点的最内层分组
 * @param point 世界坐标点
 * @return 分组 id 或空
 */
function findGroupAtPoint(point: DiagramPoint): string | undefined {
	let best: string | undefined;
	let bestArea = -1;

	for (const group of normalized.value.groups) {
		const box = layout.value.groupBoxes[group.id];

		if (!box) {
			continue;
		}

		if (point.x >= box.x && point.x <= box.x + box.width && point.y >= box.y && point.y <= box.y + box.height) {
			const area = box.width * box.height;

			if (area < bestArea || bestArea < 0) {
				best = group.id;
				bestArea = area;
			}
		}
	}

	return best;
}

/**
 * 读取图标路径
 * @param icon 图标名
 * @return 路径数组
 */
function getIconPaths(icon: string): string[] {
	return ARCH_ICON_PATHS[icon] || FALLBACK_ICON_PATHS;
}

/**
 * 拖动中移动分组时同步移动其中的节点与子分组，并重绘相连连线
 * @param offsets 被拖动元素的位移
 */
function previewMove(offsets: Record<string, DiagramPoint>): void {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	const shifted: Record<string, DiagramPoint> = {};
	const movedSet = new Set<string>();

	for (const id of Object.keys(offsets)) {
		shifted[id] = offsets[id];
		movedSet.add(id);
	}

	for (const id of Object.keys(offsets)) {
		for (const childId of getDescendantIds(id)) {
			if (movedSet.has(childId)) {
				continue;
			}

			shifted[childId] = offsets[id];
			movedSet.add(childId);
			const childBox = layout.value.boxes[childId];
			const childElement = root.querySelector(`[data-node-id="${childId}"]`);

			if (childBox && childElement) {
				childElement.setAttribute("transform", `translate(${childBox.x + offsets[id].x} ${childBox.y + offsets[id].y})`);
			}
		}
	}

	const boxes: Record<string, DiagramBox> = {
		...layout.value.boxes,
	};

	for (const id of Object.keys(shifted)) {
		const box = layout.value.boxes[id];

		if (box) {
			boxes[id] = {
				...box,
				x: box.x + shifted[id].x,
				y: box.y + shifted[id].y,
			};
		}
	}

	const ports = planEdgePorts(normalized.value.edges, boxes, kinds.value, currentDirection.value);
	const obstacles = getObstacles(boxes);
	const parallel = buildParallelIndex(normalized.value.edges);
	const context: EdgeContext = {
		boxes,
		obstacles,
		kinds: kinds.value,
		ports,
		parallel,
		look: currentLook.value,
		seed: props.seed,
		direction: currentDirection.value,
	};
	const changed: ArchEdge[] = [];
	const drawings: Record<string, DiagramEdgeDrawing> = {};
	const lines: Array<{ id: string; points: DiagramPoint[] }> = [];

	for (const edge of normalized.value.edges) {
		if (!movedSet.has(edge.from) && !movedSet.has(edge.to)) {
			continue;
		}

		changed.push(edge);
		drawings[edge.id] = buildEdgeDrawing(edge, context);
		lines.push({
			id: edge.id,
			points: drawings[edge.id].points,
		});
	}

	const labelPoints = buildLabelPoints(changed, drawings, labels.value, obstacles, lines);

	for (const edge of changed) {
		const element = findEdgeElement(root, edge.id);

		if (element) {
			applyEdgeDrawing(element, {
				...drawings[edge.id],
				labelPoint: labelPoints[edge.id] || drawings[edge.id].labelPoint,
			});
		}
	}
}

/**
 * 拖动结束写入新坐标；节点按落点归属分组，分组连同后代一起移动
 * @param current 当前数据
 * @param positions 吸附后的世界坐标
 * @return 新数据
 */
function buildMovedData(current: ArchitectureData, positions: Record<string, DiagramPoint>): ArchitectureData {
	const groups: ArchitectureGroupItem[] = [];

	for (const group of current.groups || []) {
		const position = positions[group.id];

		if (!position) {
			groups.push(group);
			continue;
		}

		const parent = group.parent && layout.value.groupBoxes[group.parent] ? group.parent : undefined;
		const origin = getContentOrigin(parent);

		groups.push({
			...group,
			position: {
				x: position.x - origin.x,
				y: position.y - origin.y,
			},
		});
	}

	const nodes: ArchitectureNodeItem[] = [];

	for (const node of current.nodes || []) {
		const position = positions[node.id];

		if (!position) {
			nodes.push(node);
			continue;
		}

		const center = {
			x: position.x + (layout.value.nodeBoxes[node.id] ? layout.value.nodeBoxes[node.id].width : NODE_MIN_WIDTH) / HALF,
			y: position.y + (layout.value.nodeBoxes[node.id] ? layout.value.nodeBoxes[node.id].height : NODE_MIN_HEIGHT) / HALF,
		};
		const nextGroup = findGroupAtPoint(center);
		const origin = getContentOrigin(nextGroup);

		const next: ArchitectureNodeItem = {
			...node,
			position: {
				x: position.x - origin.x,
				y: position.y - origin.y,
			},
		};

		if (nextGroup) {
			next.group = nextGroup;
		} else {
			delete next.group;
		}

		nodes.push(next);
	}

	return {
		...current,
		groups,
		nodes,
	};
}

/**
 * 删除选中的分组、节点与连线；删除分组只移除分组框，其中的节点与子分组上移一层
 * @param current 当前数据
 * @param ids 选中 id
 * @return 新数据
 */
function buildDeletedData(current: ArchitectureData, ids: string[]): ArchitectureData {
	const removedGroupIds = new Set<string>();
	const removedNodeIds = new Set<string>();

	for (const group of current.groups || []) {
		if (ids.includes(group.id)) {
			removedGroupIds.add(group.id);
		}
	}

	for (const node of current.nodes || []) {
		if (ids.includes(node.id)) {
			removedNodeIds.add(node.id);
		}
	}

	const parentOf = new Map<string, string | undefined>();

	for (const group of current.groups || []) {
		parentOf.set(group.id, group.parent);
	}

	const groups: ArchitectureGroupItem[] = [];

	for (const group of current.groups || []) {
		if (removedGroupIds.has(group.id)) {
			continue;
		}

		let parent = group.parent;

		if (parent && removedGroupIds.has(parent)) {
			parent = parentOf.get(parent);
		}

		const next: ArchitectureGroupItem = {
			...group,
		};

		if (parent) {
			next.parent = parent;
		} else {
			delete next.parent;
		}

		groups.push(next);
	}

	const nodes: ArchitectureNodeItem[] = [];

	for (const node of current.nodes || []) {
		if (removedNodeIds.has(node.id)) {
			continue;
		}

		let group = node.group;

		if (group && removedGroupIds.has(group)) {
			group = parentOf.get(group);
		}

		const next: ArchitectureNodeItem = {
			...node,
		};

		if (group) {
			next.group = group;
		} else {
			delete next.group;
		}

		nodes.push(next);
	}

	const edges: ArchitectureEdgeItem[] = [];

	for (const edge of current.edges || []) {
		if (ids.includes(edge.id)) {
			continue;
		}

		if (removedNodeIds.has(edge.from) || removedNodeIds.has(edge.to) || removedGroupIds.has(edge.from) || removedGroupIds.has(edge.to)) {
			continue;
		}

		edges.push(edge);
	}

	return {
		...current,
		groups,
		nodes,
		edges,
	};
}

/**
 * 复制选中的节点与其间连线，新节点成为自由节点
 * @param current 当前数据
 * @param source 复制内容
 * @param offset 偏移
 * @return 新数据与选中 id，或空
 */
function buildClonedData(current: ArchitectureData, source: DiagramClipboard<ArchitectureData>, offset: DiagramPoint): { data: ArchitectureData; ids: string[] } | null {
	const nodeIds: string[] = [];

	for (const id of source.ids) {
		if (nodeIdSet.value.has(id)) {
			nodeIds.push(id);
		}
	}

	const cloned = cloneSelection(source.data.nodes || [], source.data.edges || [], nodeIds, source.boxes, offset);

	if (!cloned.nodes.length) {
		return null;
	}

	for (const node of cloned.nodes) {
		delete node.group;
	}

	return {
		data: {
			...current,
			nodes: [...(current.nodes || []), ...cloned.nodes],
			edges: [...(current.edges || []), ...cloned.edges],
		},
		ids: cloned.ids,
	};
}

/**
 * 读取样式面板需要的选中元素样式
 * @param current 当前数据
 * @param ids 选中 id
 * @return 选中元素样式
 */
function getStyleSelection(current: ArchitectureData, ids: string[]): DiagramStyleSelection {
	const result: DiagramStyleSelection = {
		nodes: [],
		edges: [],
	};
	const normalizedCurrent = normalizeData(current);

	for (const node of normalizedCurrent.nodes) {
		if (ids.includes(node.id)) {
			result.nodes.push({
				style: node.style,
				properties: {
					icon: node.icon,
				},
			});
		}
	}

	for (const edge of normalizedCurrent.edges) {
		if (ids.includes(edge.id)) {
			result.edges.push({
				...edge.style,
				animated: edge.animated,
			});
		}
	}

	return result;
}

/**
 * 把样式面板的修改写入选中元素；连线的旧字段并入 style 后移除
 * @param current 当前数据
 * @param ids 选中 id
 * @param change 修改内容
 * @return 新数据，或空
 */
function buildStyledData(current: ArchitectureData, ids: string[], change: DiagramStyleChange): ArchitectureData | null {
	if (change.property?.key === "icon") {
		const nodes: ArchitectureNodeItem[] = [];

		for (const node of current.nodes || []) {
			nodes.push(
				ids.includes(node.id)
					? {
							...node,
							icon: change.property.value,
						}
					: node,
			);
		}

		return {
			...current,
			nodes,
		};
	}

	if (change.target === "node") {
		return {
			...current,
			nodes: applyStyleChangeToItems(current.nodes || [], ids, change),
		};
	}

	if (change.animated !== undefined) {
		const edges: ArchitectureEdgeItem[] = [];

		for (const edge of current.edges || []) {
			if (!ids.includes(edge.id)) {
				edges.push(edge);
				continue;
			}

			edges.push({
				...edge,
				animated: change.animated,
			});
		}

		return {
			...current,
			edges,
		};
	}

	const migrated: ArchitectureEdgeItem[] = [];

	for (const edge of current.edges || []) {
		if (!ids.includes(edge.id)) {
			migrated.push(edge);
			continue;
		}

		const next: ArchitectureEdgeItem = {
			...edge,
			style: readEdgeStyle({
				...edge,
				animated: false,
			}),
		};

		if (change.reset) {
			delete next.animated;
		}

		delete next.dashed;
		delete next.bidirectional;

		if (!Object.keys(next.style || {}).length) {
			delete next.style;
		}

		migrated.push(next);
	}

	return {
		...current,
		edges: applyStyleChangeToItems(migrated, ids, change),
	};
}

/**
 * 读取视口锚点：节点与分组为上边中点，连线为标签位置
 * @param id 元素 id
 * @return 锚点坐标
 */
function getAnchorPoint(id: string): DiagramPoint | null {
	const nodeBox = layout.value.nodeBoxes[id];
	const groupBox = layout.value.groupBoxes[id];

	if (nodeBox) {
		return {
			x: nodeBox.x + nodeBox.width / HALF,
			y: nodeBox.y,
		};
	}

	if (groupBox) {
		return {
			x: groupBox.x + groupBox.width / HALF,
			y: groupBox.y,
		};
	}

	return routed.value.labelPoints[id] || (routed.value.drawings[id] ? routed.value.drawings[id].labelPoint : null);
}

/**
 * 打开节点名称、分组标题或连线标签的原地编辑
 * @param id 元素 id
 */
function editText(id: string): void {
	const nodeBox = layout.value.nodeBoxes[id];

	if (nodeBox) {
		let node: ArchNode | null = null;

		for (const item of normalized.value.nodes) {
			if (item.id === id) {
				node = item;
				break;
			}
		}

		if (node) {
			const nameOptions = getNameOptions(node.style);

			openEditor({
				box: {
					x: nodeBox.x + NODE_PADDING_X,
					y: nodeBox.y + NODE_PADDING_Y + ICON_SIZE + ICON_GAP,
					width: nodeBox.width - NODE_PADDING_X * HALF,
					height: nameOptions.lineHeight + 6,
				},
				value: node.name,
				fontSize: getFontSizePx(node.style.fontSize, currentLook.value),
				isSketch: currentLook.value === "sketch",
				onCommit: (value: string) => {
					updateNodeName(id, value.trim());
				},
			});

			return;
		}
	}

	const groupBox = layout.value.groupBoxes[id];

	if (groupBox) {
		let group: ArchitectureGroupItem | null = null;

		for (const item of normalized.value.groups) {
			if (item.id === id) {
				group = item;
				break;
			}
		}

		if (group) {
			openEditor({
				box: {
					x: groupBox.x + GROUP_PADDING,
					y: groupBox.y + GROUP_PADDING,
					width: Math.max(GROUP_EDITOR_WIDTH, groupBox.width - GROUP_PADDING * HALF),
					height: GROUP_EDITOR_HEIGHT,
				},
				value: group.title,
				fontSize: currentLook.value === "sketch" ? 15 : 13,
				isSketch: currentLook.value === "sketch",
				onCommit: (value: string) => {
					updateGroupTitle(id, value.trim());
				},
			});

			return;
		}
	}

	const edge = normalized.value.edges.find((item) => item.id === id);
	const point = getAnchorPoint(id);

	if (!edge || !point) {
		return;
	}

	openEditor({
		box: {
			x: point.x - EDGE_EDITOR_WIDTH / HALF,
			y: point.y - EDGE_EDITOR_HEIGHT / HALF,
			width: EDGE_EDITOR_WIDTH,
			height: EDGE_EDITOR_HEIGHT,
		},
		value: edge.label || "",
		fontSize: currentLook.value === "sketch" ? LABEL_OPTIONS.sketchSize : LABEL_OPTIONS.formalSize,
		isSketch: currentLook.value === "sketch",
		onCommit: (value: string) => {
			updateEdgeLabel(id, value.trim());
		},
	});
}

/**
 * 修改一个节点的名称，内容未变化时不提交
 * @param id 节点 id
 * @param name 新名称
 */
function updateNodeName(id: string, name: string): void {
	const nodes: ArchitectureNodeItem[] = [];
	let isChanged = false;

	for (const node of data.value.nodes || []) {
		if (node.id !== id) {
			nodes.push(node);
			continue;
		}

		const next = {
			...node,
			name,
		};

		isChanged = isChanged || next.name !== node.name;
		nodes.push(next);
	}

	if (isChanged) {
		commit({
			...data.value,
			nodes,
		});
	}
}

/**
 * 修改一个分组标题，内容未变化时不提交
 * @param id 分组 id
 * @param title 新标题
 */
function updateGroupTitle(id: string, title: string): void {
	const groups: ArchitectureGroupItem[] = [];
	let isChanged = false;

	for (const group of data.value.groups || []) {
		if (group.id !== id) {
			groups.push(group);
			continue;
		}

		const next = {
			...group,
			title,
		};

		isChanged = isChanged || next.title !== group.title;
		groups.push(next);
	}

	if (isChanged) {
		commit({
			...data.value,
			groups,
		});
	}
}

/**
 * 修改连线标签，清空时移除该字段
 * @param id 连线 id
 * @param label 新标签
 */
function updateEdgeLabel(id: string, label: string): void {
	const edges: ArchitectureEdgeItem[] = [];
	let isChanged = false;

	for (const edge of data.value.edges || []) {
		if (edge.id !== id) {
			edges.push(edge);
			continue;
		}

		const next: ArchitectureEdgeItem = {
			...edge,
			label,
		};

		if (!label) {
			delete next.label;
		}

		isChanged = isChanged || (edge.label || "") !== label;
		edges.push(next);
	}

	if (isChanged) {
		commit({
			...data.value,
			edges,
		});
	}
}

/**
 * 在可见区域中央新增节点并进入文字编辑
 * @param icon 图标名
 */
function addNode(icon: string): void {
	const controller = getController();

	if (!controller) {
		return;
	}

	let label = "";

	for (const item of ARCH_ICON_ITEMS) {
		if (item.name === icon) {
			label = item.label;
			break;
		}
	}

	const center = controller.getWorldCenter();
	const id = createDiagramId("node");

	commit({
		...data.value,
		nodes: [...(data.value.nodes || []), {
			id,
			icon,
			name: label,
			position: {
				x: snapToGrid(center.x - NODE_MIN_WIDTH / HALF),
				y: snapToGrid(center.y - NODE_MIN_HEIGHT / HALF),
			},
		}],
	});
	setSelection([id]);
	void nextTick(() => {
		editText(id);
	});
}

/**
 * 在可见区域中央新增分组并进入标题编辑
 */
function addGroup(): void {
	const controller = getController();

	if (!controller) {
		return;
	}

	const center = controller.getWorldCenter();
	const id = createDiagramId("group");

	commit({
		...data.value,
		groups: [...(data.value.groups || []), {
			id,
			title: "新分组",
			position: {
				x: snapToGrid(center.x - GROUP_MIN_WIDTH / HALF),
				y: snapToGrid(center.y - GROUP_MIN_HEIGHT / HALF),
			},
		}],
	});
	setSelection([id]);
	void nextTick(() => {
		editText(id);
	});
}

defineExpose(useDiagramExport(rootRef, "架构图"));
</script>
