/**
 * 计算连线锚点吸附与线段对齐位置
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
import { getSidePoint } from "./route";

import type { DiagramBox, DiagramPoint, DiagramShapeKind, DiagramSide } from "@/types";

export interface DiagramPortTarget {
	id: string;
	side: DiagramSide;
	point: DiagramPoint;
}

const SNAP_DISTANCE = 24;
const ALIGN_DISTANCE = 6;
const HALF = 2;
const PORT_SIDES: DiagramSide[] = ["top", "right", "bottom", "left"];

/**
 * 在节点屏幕外扩范围内选择最近的边中点
 */
export function getSnappedPort(
	point: DiagramPoint,
	boxes: Record<string, DiagramBox>,
	zoom: number,
	getShape: (id: string) => DiagramShapeKind = () => "rect",
): DiagramPortTarget | null {
	let result: DiagramPortTarget | null = null;
	let distance = Infinity;
	const margin = SNAP_DISTANCE / zoom;
	let containingId: string | null = null;
	let containingArea = Infinity;

	for (const [id, box] of Object.entries(boxes)) {
		if (
			point.x >= box.x &&
			point.x <= box.x + box.width &&
			point.y >= box.y &&
			point.y <= box.y + box.height &&
			box.width * box.height <= containingArea
		) {
			containingId = id;
			containingArea = box.width * box.height;
		}
	}

	for (const [id, box] of Object.entries(boxes)) {
		if (containingId && id !== containingId) {
			continue;
		}

		if (
			point.x < box.x - margin ||
			point.x > box.x + box.width + margin ||
			point.y < box.y - margin ||
			point.y > box.y + box.height + margin
		) {
			continue;
		}

		for (const side of PORT_SIDES) {
			const anchor = getSidePoint(box, getShape(id), side, 0);
			const nextDistance = Math.hypot(point.x - anchor.x, point.y - anchor.y);

			if (nextDistance < distance) {
				distance = nextDistance;
				result = {
					id,
					side,
					point: anchor,
				};
			}
		}
	}

	return result;
}

/**
 * 显示目标节点全部锚点并高亮当前吸附位置
 */
export function applyPortHighlight(root: HTMLElement, target: DiagramPortTarget | null): void {
	for (const node of root.querySelectorAll("[data-node-id]")) {
		const isTarget = node.getAttribute("data-node-id") === target?.id;

		node.classList.toggle("is-connect-target", isTarget);

		for (const port of node.querySelectorAll("[data-port]")) {
			port.classList.toggle(
				"is-port-target",
				isTarget && port.getAttribute("data-port") === target?.side,
			);
		}
	}
}

/**
 * 获取与节点中心线或其他线段对齐的最近坐标
 */
export function getAlignedEdgeCoordinate(
	value: number,
	axis: "x" | "y",
	boxes: Record<string, DiagramBox>,
	routes: DiagramPoint[][],
	zoom: number,
): { value: number; isSnapped: boolean } {
	let closest = value;
	let distance = ALIGN_DISTANCE / zoom;
	let isSnapped = false;
	const consider = (candidate: number): void => {
		const nextDistance = Math.abs(candidate - value);

		if (nextDistance <= distance) {
			distance = nextDistance;
			closest = candidate;
			isSnapped = true;
		}
	};

	for (const box of Object.values(boxes)) {
		consider(axis === "x" ? box.x + box.width / HALF : box.y + box.height / HALF);
	}

	for (const points of routes) {
		for (let index = 1; index < points.length; index++) {
			if (points[index - 1][axis] === points[index][axis]) {
				consider(points[index][axis]);
			}
		}
	}

	return {
		value: closest,
		isSnapped,
	};
}
