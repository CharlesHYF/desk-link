/**
 * 图示画布视口的计算：缩放限制、以指定点为中心缩放、适应画布与坐标换算
 * 创建日期：2026-10-14
 * 修改日期：2026-10-14
 */

import type { DiagramBox, DiagramPoint, DiagramViewport } from "@/types";

export const MIN_ZOOM = 0.25;

export const MAX_ZOOM = 4;

export const ZOOM_STEP = 1.2;

export const FIT_PADDING = 28;

const HALF = 2;

/**
 * 把缩放比例限制在 25% 到 400% 之间
 */
export function clampZoom(zoom: number): number {
	return Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, zoom));
}

/**
 * 以屏幕上的一点为中心缩放，缩放前后该点对应的世界坐标不变
 */
export function zoomAround(viewport: DiagramViewport, nextZoom: number, anchor: DiagramPoint): DiagramViewport {
	const zoom = clampZoom(nextZoom);
	const worldX = (anchor.x - viewport.x) / viewport.zoom;
	const worldY = (anchor.y - viewport.y) / viewport.zoom;

	return {
		x: anchor.x - worldX * zoom,
		y: anchor.y - worldY * zoom,
		zoom,
	};
}

/**
 * 计算让内容完整显示并居中的视口，最大不超过 100%
 */
export function fitViewport(bounds: DiagramBox | null, width: number, height: number, padding = FIT_PADDING): DiagramViewport {
	if (!bounds || width <= 0 || height <= 0) {
		return {
			x: 0,
			y: 0,
			zoom: 1,
		};
	}

	const availableWidth = Math.max(1, width - padding * HALF);
	const availableHeight = Math.max(1, height - padding * HALF);
	const zoom = clampZoom(Math.min(1, availableWidth / Math.max(1, bounds.width), availableHeight / Math.max(1, bounds.height)));

	return {
		x: (width - bounds.width * zoom) / HALF - bounds.x * zoom,
		y: (height - bounds.height * zoom) / HALF - bounds.y * zoom,
		zoom,
	};
}

/**
 * 把画布内的屏幕坐标换算为世界坐标
 */
export function toWorldPoint(viewport: DiagramViewport, point: DiagramPoint): DiagramPoint {
	return {
		x: (point.x - viewport.x) / viewport.zoom,
		y: (point.y - viewport.y) / viewport.zoom,
	};
}

/**
 * 把世界坐标中的矩形换算为画布内的屏幕矩形
 */
export function toScreenBox(viewport: DiagramViewport, box: DiagramBox): DiagramBox {
	return {
		x: box.x * viewport.zoom + viewport.x,
		y: box.y * viewport.zoom + viewport.y,
		width: box.width * viewport.zoom,
		height: box.height * viewport.zoom,
	};
}

/**
 * 计算一组矩形的外接矩形，为空时返回 null
 */
export function getBoundsOfBoxes(boxes: DiagramBox[]): DiagramBox | null {
	if (!boxes.length) {
		return null;
	}

	let minX = Number.POSITIVE_INFINITY;
	let minY = Number.POSITIVE_INFINITY;
	let maxX = Number.NEGATIVE_INFINITY;
	let maxY = Number.NEGATIVE_INFINITY;

	for (const box of boxes) {
		minX = Math.min(minX, box.x);
		minY = Math.min(minY, box.y);
		maxX = Math.max(maxX, box.x + box.width);
		maxY = Math.max(maxY, box.y + box.height);
	}

	return {
		x: minX,
		y: minY,
		width: maxX - minX,
		height: maxY - minY,
	};
}

/**
 * 组装视口对应的 SVG transform 属性值
 */
export function buildViewportTransform(viewport: DiagramViewport): string {
	return `translate(${viewport.x} ${viewport.y}) scale(${viewport.zoom})`;
}
