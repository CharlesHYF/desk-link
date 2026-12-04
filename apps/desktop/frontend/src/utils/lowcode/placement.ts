/**
 * 计算指针拖动阈值与节点放置位置
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
export const LOWCODE_DRAG_THRESHOLD = 4;
export const LOWCODE_SCROLL_EDGE = 40;
export const LOWCODE_SCROLL_STEP = 12;
export function getPlacement(
	rectangles: { top: number; bottom: number }[],
	pointerY: number,
): number {
	for (let index = 0; index < rectangles.length; index += 1) {
		const rectangle = rectangles[index];
		if (pointerY < (rectangle.top + rectangle.bottom) / 2) {
			return index;
		}
	}

	return rectangles.length;
}
export function getScrollOffset(top: number, bottom: number, pointerY: number): number {
	if (pointerY < top + LOWCODE_SCROLL_EDGE) {
		return -LOWCODE_SCROLL_STEP;
	}
	if (pointerY > bottom - LOWCODE_SCROLL_EDGE) {
		return LOWCODE_SCROLL_STEP;
	}

	return 0;
}
export function isDragDistance(
	startX: number,
	startY: number,
	pointerX: number,
	pointerY: number,
): boolean {
	return Math.hypot(pointerX - startX, pointerY - startY) > LOWCODE_DRAG_THRESHOLD;
}
