/**
 * 思维导图的展平、分支侧解析、树布局与树结构修改等纯逻辑
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */
import { buildEdgeStyleVars, buildNodeStyleVars, drawEdge, getColorValue, getFontSizePx, hashSeed, normalizeEdgeStyle, normalizeNodeStyle, snapToGrid } from "@/utils/diagram";

import type { DiagramBox, DiagramEdgeDrawing, DiagramEdgeStyle, DiagramFontSize, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramPortPlan, DiagramStyleChange, DiagramTextBlock, MindMapData, MindMapLayout, MindMapNode, MindMapSide } from "@/types";

export interface FlatNode {
	id: string;
	parentId: string | null;
	text: string;
	depth: number;
	side: MindMapSide;
	branchId: string | null;
	branchIndex: number;
	forcedSide: MindMapSide | null;
	hasChildren: boolean;
	hiddenCount: number;
	collapsed: boolean;
	position?: DiagramPoint;
	style: DiagramNodeStyle;
	edgeStyle: DiagramEdgeStyle;
}

export interface DropAction {
	kind: "reparent" | "reorder" | "free";
	targetId?: string;
	parentId?: string;
	index?: number;
	position?: DiagramPoint;
}

export const PLACEHOLDER_ID = "\u0000placeholder";

export const BRANCH_TONES = ["red", "orange", "yellow", "green", "blue", "violet"];

export const LEVEL_GAP = 56;

export const SIBLING_GAP = 18;

export const RADIUS = 8;

export const UNDERLINE_GAP = 4;

export const SELECTION_PADDING = 5;

export const SELECTION_RADIUS = 8;

export const COLLAPSE_RADIUS = 8;

export const COLLAPSE_OFFSET = 14;

export const COLLAPSE_HIT = 20;

const CENTER_TEXT_WIDTH = 240;

const BRANCH_TEXT_WIDTH = 180;

const LEAF_TEXT_WIDTH = 200;

const LINE_HEIGHT_RATIO = 1.4;

const CENTER_PADDING_X = 26;

const CENTER_PADDING_Y = 16;

const BRANCH_PADDING_X = 20;

const BRANCH_PADDING_Y = 12;

const LEAF_PADDING_X = 10;

const LEAF_PADDING_Y = 6;

const MIN_CENTER_HEIGHT = 46;

const MIN_BRANCH_HEIGHT = 36;

const MIN_LEAF_HEIGHT = 26;

const DROP_PAD = 8;

const REORDER_X_TOLERANCE = 56;

const HALF = 2;

/**
 * 读取合法的展开方向
 */
export function normalizeLayout(layout: MindMapLayout | undefined): MindMapLayout {
	return layout === "right" ? "right" : "both";
}

/**
 * 统计节点在整棵子树中的后代数量，折叠时作为隐藏计数
 */
export function countDescendants(node: MindMapNode): number {
	let count = 0;

	for (const child of node.children || []) {
		count += 1 + countDescendants(child);
	}

	return count;
}

/**
 * 按深度读取默认字号
 */
export function getDefaultFontSize(depth: number): DiagramFontSize {
	if (depth === 0) {
		return "lg";
	}

	if (depth === 1) {
		return "md";
	}

	return "sm";
}

/**
 * 读取分支侧字段，非法取值返回空
 */
function normalizeSideForced(side: MindMapSide | undefined): MindMapSide | null {
	return side === "left" || side === "right" ? side : null;
}

/**
 * 为一组分支配左右侧：显式 side 优先，其余按子树节点数向较轻一侧分配
 */
function resolveBranchSides(branches: FlatNode[], flat: FlatNode[]): Map<string, MindMapSide> {
	const result = new Map<string, MindMapSide>();
	const weightById = new Map<string, number>();

	for (const branch of branches) {
		let weight = 0;

		for (const node of flat) {
			if (node.branchId === branch.id) {
				weight++;
			}
		}

		weightById.set(branch.id, weight);
	}

	let leftWeight = 0;
	let rightWeight = 0;

	for (const branch of branches) {
		const weight = weightById.get(branch.id) || 0;

		if (branch.forcedSide === "left") {
			result.set(branch.id, "left");
			leftWeight += weight;
		} else if (branch.forcedSide === "right") {
			result.set(branch.id, "right");
			rightWeight += weight;
		} else if (leftWeight <= rightWeight) {
			result.set(branch.id, "left");
			leftWeight += weight;
		} else {
			result.set(branch.id, "right");
			rightWeight += weight;
		}
	}

	return result;
}

/**
 * 展平树结构并解析分支侧：折叠的子树不再展开，重复 id 只保留第一个
 */
export function flattenMindMap(data: MindMapData | undefined, editable: boolean, placeholderRoot: MindMapNode): FlatNode[] {
	const root: MindMapNode = data && data.id ? data : editable ? placeholderRoot : {
		id: "",
		text: "",
	};

	if (!root.id) {
		return [];
	}

	const seen = new Set<string>();
	const flat: FlatNode[] = [];

	/**
	 * 遍历可见节点并记录父节点与一级分支归属
	 */
	const collect = (node: MindMapNode, parentId: string | null, depth: number, branchId: string | null): void => {
		if (!node || !node.id || seen.has(node.id)) {
			return;
		}

		seen.add(node.id);
		const children = node.children || [];
		const style = normalizeNodeStyle(node.style);

		if (!style.fontSize) {
			style.fontSize = getDefaultFontSize(depth);
		}

		flat.push({
			id: node.id,
			parentId,
			text: node.text === undefined || node.text === null ? "" : String(node.text),
			depth,
			side: "right",
			branchId: depth === 0 ? null : depth === 1 ? node.id : branchId,
			branchIndex: 0,
			forcedSide: normalizeSideForced(node.side),
			hasChildren: children.length > 0,
			hiddenCount: countDescendants(node),
			collapsed: Boolean(node.collapsed),
			position: node.position,
			style,
			edgeStyle: normalizeEdgeStyle(node.edgeStyle),
		});

		if (node.collapsed) {
			return;
		}

		for (const child of children) {
			collect(child, node.id, depth + 1, depth === 0 ? child.id : branchId);
		}
	};

	collect(root, null, 0, null);

	const branches: FlatNode[] = [];

	for (const node of flat) {
		if (node.depth === 1) {
			branches.push(node);
		}
	}

	const sides = resolveBranchSides(branches, flat);
	const branchIndexById = new Map<string, number>();

	for (const [index, branch] of branches.entries()) {
		branchIndexById.set(branch.id, index);
	}

	for (const node of flat) {
		node.branchIndex = branchIndexById.get(node.branchId || "") || 0;
		node.side = node.depth === 0 ? "right" : sides.get(node.branchId || "") || "right";
	}

	return flat;
}

/**
 * 按节点层级与样式组装文字测量参数
 */
export function getTextOptions(node: FlatNode): { maxWidth: number; formalSize: number; sketchSize: number; lineHeight: number } {
	const formalSize = getFontSizePx(node.style.fontSize, "formal");
	const sketchSize = getFontSizePx(node.style.fontSize, "sketch");
	const maxWidth = node.depth === 0 ? CENTER_TEXT_WIDTH : node.depth === 1 ? BRANCH_TEXT_WIDTH : LEAF_TEXT_WIDTH;

	return {
		maxWidth,
		formalSize,
		sketchSize,
		lineHeight: Math.round(sketchSize * LINE_HEIGHT_RATIO),
	};
}

/**
 * 按文字计算节点尺寸：中心主题与一级分支带内边距，更深层级只留文字与下划线的空间
 */
export function measureNode(node: FlatNode, block: DiagramTextBlock): { width: number; height: number } {
	if (node.depth === 0) {
		return {
			width: block.width + CENTER_PADDING_X * HALF,
			height: Math.max(MIN_CENTER_HEIGHT, block.height + CENTER_PADDING_Y * HALF),
		};
	}

	if (node.depth === 1) {
		return {
			width: block.width + BRANCH_PADDING_X * HALF,
			height: Math.max(MIN_BRANCH_HEIGHT, block.height + BRANCH_PADDING_Y * HALF),
		};
	}

	return {
		width: block.width + LEAF_PADDING_X * HALF,
		height: Math.max(MIN_LEAF_HEIGHT, block.height + LEAF_PADDING_Y * HALF),
	};
}

/**
 * 布局思维导图：中心主题居中，左右分支各自纵向堆叠，自由节点连同子树放到指定坐标
 */
export function layoutMindMap(nodes: FlatNode[], sizes: Record<string, { width: number; height: number }>, layout: MindMapLayout): Record<string, DiagramPoint> {
	const children = new Map<string | null, string[]>();
	const byId = new Map<string, FlatNode>();

	for (const node of nodes) {
		byId.set(node.id, node);
		const key = node.parentId;

		if (!children.has(key)) {
			children.set(key, []);
		}

		children.get(key)?.push(node.id);
	}

	const positions: Record<string, DiagramPoint> = {};
	const extents = new Map<string, number>();

	/**
	 * 读取参与布局的子节点，跳过带固定坐标的自由子节点
	 */
	const visibleKids = (id: string): string[] => {
		const result: string[] = [];

		for (const childId of children.get(id) || []) {
			const child = byId.get(childId);

			if (child && !child.position) {
				result.push(childId);
			}
		}

		return result;
	};

	/**
	 * 计算节点子树在纵向占用的高度，自由子节点不参与堆叠
	 */
	const measure = (id: string): number => {
		const cached = extents.get(id);

		if (cached !== undefined) {
			return cached;
		}

		const size = sizes[id];
		const kids = visibleKids(id);
		let total = 0;

		for (let index = 0; index < kids.length; index++) {
			total += measure(kids[index]) + (index > 0 ? SIBLING_GAP : 0);
		}

		const extent = Math.max(size.height, total);

		extents.set(id, extent);

		return extent;
	};

	/**
	 * 以给定纵向中心放置节点并递归放置子树
	 */
	const place = (id: string, x: number, centerY: number): void => {
		const size = sizes[id];

		positions[id] = {
			x,
			y: centerY - size.height / HALF,
		};

		const kids = visibleKids(id);

		if (kids.length === 0) {
			return;
		}

		let total = 0;

		for (let index = 0; index < kids.length; index++) {
			total += measure(kids[index]) + (index > 0 ? SIBLING_GAP : 0);
		}

		let cursor = centerY - total / HALF;

		for (const childId of kids) {
			const child = byId.get(childId) as FlatNode;
			const childSize = sizes[childId];
			const childX = child.side === "left" ? x - LEVEL_GAP - childSize.width : x + size.width + LEVEL_GAP;

			place(childId, childX, cursor + measure(childId) / HALF);
			cursor += measure(childId) + SIBLING_GAP;
		}
	};

	const rootId = nodes[0] ? nodes[0].id : "";

	if (!rootId || !byId.has(rootId)) {
		return positions;
	}

	const rootSize = sizes[rootId];

	positions[rootId] = {
		x: 0,
		y: -rootSize.height / HALF,
	};

	/**
	 * 把根节点的一侧分支纵向堆叠
	 */
	const stackRootChildren = (kids: string[], side: MindMapSide): void => {
		if (kids.length === 0) {
			return;
		}

		let total = 0;

		for (let index = 0; index < kids.length; index++) {
			total += measure(kids[index]) + (index > 0 ? SIBLING_GAP : 0);
		}

		let cursor = -total / HALF;

		for (const childId of kids) {
			const childSize = sizes[childId];
			const childX = side === "left" ? -LEVEL_GAP - childSize.width : rootSize.width + LEVEL_GAP;

			place(childId, childX, cursor + measure(childId) / HALF);
			cursor += measure(childId) + SIBLING_GAP;
		}
	};

	const rightKids: string[] = [];
	const leftKids: string[] = [];

	for (const childId of visibleKids(rootId)) {
		const child = byId.get(childId) as FlatNode;
		const side = layout === "right" ? "right" : child.side;

		if (side === "left") {
			leftKids.push(childId);
		} else {
			rightKids.push(childId);
		}
	}

	stackRootChildren(rightKids, "right");
	stackRootChildren(leftKids, "left");

	for (const node of nodes) {
		if (!node.position || node.id === rootId) {
			continue;
		}

		place(node.id, node.position.x, node.position.y + sizes[node.id].height / HALF);
	}

	return positions;
}

/**
 * 读取连线宽度，随层级递减
 */
export function getEdgeWidthPx(depth: number, look: DiagramLook): number {
	if (look === "sketch") {
		return depth <= 1 ? 2.5 : depth === 2 ? 2 : 1.5;
	}

	return depth <= 1 ? 2 : depth === 2 ? 1.5 : 1.2;
}

/**
 * 绘制父节点到子节点的平滑曲线连线
 */
export function buildEdgeDrawing(node: FlatNode, boxes: Record<string, DiagramBox>, look: DiagramLook, seed: number, layout: MindMapLayout): DiagramEdgeDrawing {
	const parentBox = boxes[node.parentId || ""];
	const box = boxes[node.id];

	if (!parentBox || !box) {
		return {
			line: "",
			head: "",
			headFill: "",
			hit: "",
			points: [],
			labelPoint: {
				x: 0,
				y: 0,
			},
		};
	}

	const side = layout === "right" ? "right" : node.side;
	const ports: DiagramPortPlan = side === "left" ? {
		fromSide: "left",
		toSide: "right",
		fromOffset: 0,
		toOffset: 0,
	} : {
		fromSide: "right",
		toSide: "left",
		fromOffset: 0,
		toOffset: 0,
	};

	return drawEdge({
		fromBox: parentBox,
		toBox: box,
		fromShape: "round-rect",
		toShape: node.depth === 1 ? "round-rect" : "rect",
		obstacles: [parentBox, box],
		direction: "LR",
		look,
		seed: hashSeed(seed, node.id),
		parallelIndex: 0,
		parallelCount: 1,
		labelPosition: "middle",
		ports,
		waypoints: null,
		routing: "curved",
		startArrow: node.edgeStyle.startArrow || "none",
		endArrow: node.edgeStyle.endArrow || "none",
		strokeWidth: getEdgeWidthPx(node.depth, look),
	});
}

/**
 * 组装节点样式变量：中心主题主色实心，一级分支分支色描边，更深层级分支色下划线
 */
export function buildNodeVars(node: FlatNode, look: DiagramLook): Record<string, string> {
	const vars: Record<string, string> = {};

	if (node.depth === 0) {
		vars["--dg-node-fill"] = "var(--ch-primary)";
		vars["--dg-node-stroke"] = "var(--ch-primary)";
	} else {
		const tone = BRANCH_TONES[node.branchIndex % BRANCH_TONES.length];
		const strokeVar = getColorValue(tone, "stroke");

		vars["--dg-node-stroke"] = strokeVar;

		if (node.depth === 1 && look === "sketch") {
			vars["--dg-node-hachure"] = `color-mix(in oklch, ${strokeVar} 46%, var(--ch-surface))`;
		} else if (node.depth === 1) {
			vars["--dg-node-fill"] = `color-mix(in oklch, ${strokeVar} 12%, var(--ch-surface))`;
		}
	}

	return {
		...vars,
		...buildNodeStyleVars(node.style, look),
	};
}

/**
 * 组装连线样式变量，宽度随层级递减
 */
export function buildEdgeVars(node: FlatNode, look: DiagramLook): Record<string, string | number> {
	return {
		"--dg-w": `${getEdgeWidthPx(node.depth, look)}px`,
		...buildEdgeStyleVars(node.edgeStyle),
	};
}

/**
 * 在展平节点中按 id 查找节点
 */
export function findNode(nodes: FlatNode[], id: string): FlatNode | null {
	for (const node of nodes) {
		if (node.id === id) {
			return node;
		}
	}

	return null;
}

/**
 * 判断 nodeId 是否是 ancestorId 的后代
 */
export function isDescendant(nodes: FlatNode[], ancestorId: string, nodeId: string): boolean {
	let current = nodeId;
	let guard = 0;

	while (current && guard <= nodes.length) {
		const node = findNode(nodes, current);

		if (!node) {
			return false;
		}

		if (node.parentId === ancestorId) {
			return true;
		}

		current = node.parentId || "";
		guard++;
	}

	return false;
}

/**
 * 从树中摘除指定节点及其子树，返回摘除的节点与剩余树
 */
export function extractNode(root: MindMapNode | undefined, id: string): { removed: MindMapNode | null; tree: MindMapNode | undefined } {
	if (!root) {
		return {
			removed: null,
			tree: root,
		};
	}

	if (root.id === id) {
		return {
			removed: root,
			tree: undefined,
		};
	}

	const children = root.children || [];
	const nextChildren: MindMapNode[] = [];
	let removed: MindMapNode | null = null;

	for (const child of children) {
		if (child.id === id) {
			removed = child;
			continue;
		}

		const result = extractNode(child, id);

		if (result.removed) {
			removed = result.removed;
			nextChildren.push(result.tree as MindMapNode);
		} else {
			nextChildren.push(child);
		}
	}

	if (!removed) {
		return {
			removed: null,
			tree: root,
		};
	}

	return {
		removed,
		tree: {
			...root,
			children: nextChildren.length ? nextChildren : undefined,
		},
	};
}

/**
 * 把节点插入到指定父节点的指定位置
 */
export function insertChildAt(root: MindMapNode | undefined, parentId: string, child: MindMapNode, index: number): MindMapNode {
	if (!root) {
		return child;
	}

	if (root.id === parentId) {
		const children = [...(root.children || [])];
		const clamped = Math.max(0, Math.min(index, children.length));

		children.splice(clamped, 0, child);

		return {
			...root,
			children,
			collapsed: false,
		};
	}

	const nextChildren: MindMapNode[] = [];

	for (const item of root.children || []) {
		nextChildren.push(insertChildAt(item, parentId, child, index));
	}

	return {
		...root,
		children: nextChildren,
	};
}

/**
 * 修改指定节点的字段，返回新树
 */
export function setNodeField(root: MindMapNode | undefined, id: string, patch: Partial<MindMapNode>): MindMapNode | undefined {
	if (!root) {
		return root;
	}

	const next: MindMapNode = {
		...root,
		...(root.id === id ? patch : {}),
	};

	if (root.children) {
		const nextChildren: MindMapNode[] = [];

		for (const child of root.children) {
			nextChildren.push(setNodeField(child, id, patch) as MindMapNode);
		}

		next.children = nextChildren;
	}

	return next;
}

/**
 * 读取某个父节点的直接子节点 id 列表，保持顺序
 */
export function getChildrenIds(nodes: FlatNode[], parentId: string | null): string[] {
	const ids: string[] = [];

	for (const node of nodes) {
		if (node.parentId === parentId) {
			ids.push(node.id);
		}
	}

	return ids;
}

/**
 * 计算拖动结束后的落点：放到节点上重挂父节点，放到同级间隔中调整顺序，放到空白处成为自由节点
 */
export function computeDropAction(nodes: FlatNode[], boxes: Record<string, DiagramBox>, id: string, newPos: DiagramPoint): DropAction | null {
	const box = boxes[id];

	if (!box) {
		return null;
	}

	const center = {
		x: newPos.x + box.width / HALF,
		y: newPos.y + box.height / HALF,
	};

	for (const node of nodes) {
		if (node.id === id || isDescendant(nodes, id, node.id)) {
			continue;
		}

		const targetBox = boxes[node.id];

		if (!targetBox) {
			continue;
		}

		const isInside = center.x >= targetBox.x - DROP_PAD && center.x <= targetBox.x + targetBox.width + DROP_PAD && center.y >= targetBox.y - DROP_PAD && center.y <= targetBox.y + targetBox.height + DROP_PAD;

		if (isInside) {
			return {
				kind: "reparent",
				targetId: node.id,
			};
		}
	}

	const dragged = findNode(nodes, id);

	if (dragged && dragged.parentId) {
		const siblings: FlatNode[] = [];

		for (const node of nodes) {
			if (node.parentId === dragged.parentId && node.id !== id) {
				siblings.push(node);
			}
		}

		if (siblings.length > 0) {
			const siblingBox = boxes[siblings[0].id];

			if (siblingBox && Math.abs(newPos.x - siblingBox.x) < REORDER_X_TOLERANCE) {
				let index = 0;

				for (const sibling of siblings) {
					const siblingCenterY = boxes[sibling.id].y + boxes[sibling.id].height / HALF;

					if (center.y > siblingCenterY) {
						index++;
					}
				}

				return {
					kind: "reorder",
					parentId: dragged.parentId,
					index,
				};
			}
		}
	}

	return {
		kind: "free",
		position: {
			x: snapToGrid(newPos.x),
			y: snapToGrid(newPos.y),
		},
	};
}

/**
 * 把落点动作写入树，返回新数据；无效落点返回空
 */
export function applyDropAction(current: MindMapNode | undefined, id: string, action: DropAction): MindMapNode | null {
	if (!current || !current.id) {
		return null;
	}

	if (action.kind === "reparent" && action.targetId) {
		const result = extractNode(current, id);

		if (!result.removed || result.tree === undefined) {
			return null;
		}

		const child: MindMapNode = {
			...result.removed,
		};

		delete child.position;
		delete child.side;

		return insertChildAt(result.tree, action.targetId, child, Number.MAX_SAFE_INTEGER);
	}

	if (action.kind === "reorder" && action.parentId) {
		const result = extractNode(current, id);

		if (!result.removed || result.tree === undefined) {
			return null;
		}

		return insertChildAt(result.tree, action.parentId, result.removed, action.index || 0);
	}

	return setNodeField(current, id, {
		position: action.position,
	}) || null;
}

/**
 * 递归修改树中的节点字段
 */
export function walkTree(root: MindMapNode | undefined, visit: (node: MindMapNode) => MindMapNode): MindMapNode | undefined {
	if (!root) {
		return root;
	}

	const next = visit(root);

	if (next.children) {
		const children: MindMapNode[] = [];

		for (const child of next.children) {
			children.push(walkTree(child, visit) as MindMapNode);
		}

		next.children = children;
	}

	return next;
}

/**
 * 把样式修改写入节点的 style 或 edgeStyle 字段
 */
export function applyStyleToField(node: MindMapNode, change: DiagramStyleChange, field: "style" | "edgeStyle"): MindMapNode {
	const next: MindMapNode = {
		...node,
	};

	if (change.reset) {
		delete next[field];

		return next;
	}

	const currentStyle = node[field] as Record<string, unknown> | undefined;

	if (change.patch) {
		next[field] = {
			...(currentStyle || {}),
			...change.patch,
		};
	}

	return next;
}
