/**
 * 图示编辑的纯计算：网格吸附、框选命中、选择切换、方向键位移与唯一 id 过滤
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramBox, DiagramPoint } from "@/types";

export const GRID_SIZE = 8;

export const DRAG_THRESHOLD = 3;

export const NUDGE_FAST_STEPS = 5;

const ID_RADIX = 36;

const warnedMessages = new Set<string>();

let idSequence = 0;

/**
 * 把数值吸附到网格
 */
export function snapToGrid(value: number, grid = GRID_SIZE): number {
	return Math.round(value / grid) * grid;
}

/**
 * 由两个角点组装规范化矩形
 */
export function buildRectFromPoints(start: DiagramPoint, end: DiagramPoint): DiagramBox {
	return {
		x: Math.min(start.x, end.x),
		y: Math.min(start.y, end.y),
		width: Math.abs(end.x - start.x),
		height: Math.abs(end.y - start.y),
	};
}

/**
 * 判断两个矩形是否相交
 */
export function isBoxIntersecting(left: DiagramBox, right: DiagramBox): boolean {
	return left.x < right.x + right.width && right.x < left.x + left.width && left.y < right.y + right.height && right.y < left.y + left.height;
}

/**
 * 获取与框选矩形相交的元素 id
 */
export function getIdsInRect(rect: DiagramBox, boxes: Record<string, DiagramBox>): string[] {
	const ids: string[] = [];

	for (const id of Object.keys(boxes)) {
		if (isBoxIntersecting(rect, boxes[id])) {
			ids.push(id);
		}
	}

	return ids;
}

/**
 * 获取包含该点的最上层元素 id，没有时返回 null
 */
export function getIdAtPoint(point: DiagramPoint, boxes: Record<string, DiagramBox>, excludeId: string | null = null): string | null {
	const ids = Object.keys(boxes);

	for (let index = ids.length - 1; index >= 0; index--) {
		const id = ids[index];
		const box = boxes[id];

		if (id === excludeId) {
			continue;
		}

		if (point.x >= box.x && point.x <= box.x + box.width && point.y >= box.y && point.y <= box.y + box.height) {
			return id;
		}
	}

	return null;
}

/**
 * 切换 id 是否选中，返回新数组
 */
export function toggleId(ids: string[], id: string): string[] {
	const next: string[] = [];
	let isFound = false;

	for (const current of ids) {
		if (current === id) {
			isFound = true;
			continue;
		}

		next.push(current);
	}

	if (!isFound) {
		next.push(id);
	}

	return next;
}

/**
 * 合并两组 id 并去重
 */
export function mergeIds(left: string[], right: string[]): string[] {
	const next: string[] = [];

	for (const id of [...left, ...right]) {
		if (!next.includes(id)) {
			next.push(id);
		}
	}

	return next;
}

/**
 * 判断两组 id 内容是否相同
 */
export function isSameIds(left: string[], right: string[]): boolean {
	if (left.length !== right.length) {
		return false;
	}

	for (const id of left) {
		if (!right.includes(id)) {
			return false;
		}
	}

	return true;
}

/**
 * 读取方向键对应的位移，Shift 时每次五格，其他按键返回 null
 */
export function getNudgeOffset(key: string, isFast: boolean): DiagramPoint | null {
	const step = GRID_SIZE * (isFast ? NUDGE_FAST_STEPS : 1);

	if (key === "ArrowUp") {
		return {
			x: 0,
			y: -step,
		};
	}

	if (key === "ArrowDown") {
		return {
			x: 0,
			y: step,
		};
	}

	if (key === "ArrowLeft") {
		return {
			x: -step,
			y: 0,
		};
	}

	if (key === "ArrowRight") {
		return {
			x: step,
			y: 0,
		};
	}

	return null;
}

/**
 * 在开发环境输出一次警告，同一文案只输出一次
 */
export function warnOnce(message: string): void {
	if (warnedMessages.has(message)) {
		return;
	}

	warnedMessages.add(message);

	if (import.meta.env && import.meta.env.DEV) {
		console.warn(message);
	}
}

/**
 * 过滤 id 重复的元素：保留先出现的，后出现的不渲染并警告一次
 */
export function filterUniqueById<TItem extends { id: string }>(items: TItem[], label: string): TItem[] {
	const seen = new Set<string>();
	const result: TItem[] = [];

	for (const item of items) {
		if (!item || typeof item.id !== "string" || !item.id) {
			continue;
		}

		if (seen.has(item.id)) {
			warnOnce(`[CH UI] ${label} 存在重复 id：${item.id}，后出现的元素不渲染`);
			continue;
		}

		seen.add(item.id);
		result.push(item);
	}

	return result;
}

/**
 * 生成图示元素的唯一 id
 */
export function createDiagramId(prefix: string): string {
	idSequence++;

	return `${prefix}-${Date.now().toString(ID_RADIX)}-${idSequence}`;
}

/**
 * 复制选中的节点及选中节点之间的连线：新节点写入平移后的 position，返回新元素与新 id
 */
export function cloneSelection<TNode extends { id: string; position?: DiagramPoint }, TEdge extends { id: string; from: string; to: string }>(nodes: TNode[], edges: TEdge[], ids: string[], boxes: Record<string, DiagramBox>, offset: DiagramPoint): { nodes: Array<TNode & { position: DiagramPoint }>; edges: TEdge[]; ids: string[] } {
	const idMap = new Map<string, string>();
	const clonedNodes: Array<TNode & { position: DiagramPoint }> = [];
	const clonedEdges: TEdge[] = [];
	const clonedIds: string[] = [];

	for (const node of nodes) {
		const box = boxes[node.id];

		if (!ids.includes(node.id) || !box) {
			continue;
		}

		const id = createDiagramId("node");

		idMap.set(node.id, id);
		clonedIds.push(id);
		clonedNodes.push({
			...node,
			id,
			position: {
				x: box.x + offset.x,
				y: box.y + offset.y,
			},
		});
	}

	for (const edge of edges) {
		const from = idMap.get(edge.from);
		const to = idMap.get(edge.to);

		if (!from || !to) {
			continue;
		}

		const id = createDiagramId("edge");

		clonedIds.push(id);
		clonedEdges.push({
			...edge,
			id,
			from,
			to,
		});
	}

	return {
		nodes: clonedNodes,
		edges: clonedEdges,
		ids: clonedIds,
	};
}
