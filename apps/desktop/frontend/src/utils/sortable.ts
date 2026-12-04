/**
 * 拖拽排序的容器登记、插入位置计算与 FLIP 位移动画
 * 创建日期：2026-10-13
 * 修改日期：2026-10-13
 */

export interface SortableContainer {
	element: HTMLElement;
	group: string;
	isGrid: () => boolean;
	isDisabled: () => boolean;
	getItems: () => unknown[];
	setItems: (items: unknown[]) => void;
	keyOf: (item: unknown, index: number) => string;
	setDraggingKey: (key: string | null) => void;
}

const HALF = 0.5;

const containers = new Set<SortableContainer>();

/**
 * 登记拖拽容器，返回取消登记函数
 * @param container 容器描述
 */
export function registerContainer(container: SortableContainer): () => void {
	containers.add(container);

	return () => {
		containers.delete(container);
	};
}

/**
 * 根据坐标查找同组且可放置的容器
 * @param x 指针横坐标
 * @param y 指针纵坐标
 * @param group 拖拽分组
 */
export function findContainerAt(x: number, y: number, group: string): SortableContainer | null {
	if (typeof document.elementFromPoint !== "function") {
		return null;
	}

	const hit = document.elementFromPoint(x, y);

	if (!hit) {
		return null;
	}

	for (const container of containers) {
		if (container.group === group && !container.isDisabled() && container.element.contains(hit)) {
			return container;
		}
	}

	return null;
}

/**
 * 计算指针位置对应的插入序号，跳过正在拖拽的元素
 * @param rects 其余子元素位置，按顺序排列
 * @param x 指针横坐标
 * @param y 指针纵坐标
 * @param isGrid 是否为网格布局
 */
export function findInsertIndex(rects: DOMRect[], x: number, y: number, isGrid: boolean): number {
	for (const [index, rect] of rects.entries()) {
		if (isGrid) {
			const isBeforeRow = y < rect.top;
			const isUpperLeft = y < rect.top + rect.height * HALF && x < rect.right;
			const isLeftHalf = y < rect.bottom && x < rect.left + rect.width * HALF;

			if (isBeforeRow || isUpperLeft || isLeftHalf) {
				return index;
			}

			continue;
		}

		if (y < rect.top + rect.height * HALF) {
			return index;
		}
	}

	return rects.length;
}

/**
 * 记录容器内各子元素的位置
 * @param element 容器元素
 */
export function captureItemRects(element: HTMLElement): Map<string, DOMRect> {
	const rects = new Map<string, DOMRect>();

	for (const child of Array.from(element.children)) {
		const key = (child as HTMLElement).dataset.sortKey;

		if (key !== undefined) {
			rects.set(key, child.getBoundingClientRect());
		}
	}

	return rects;
}

/**
 * 对位置发生变化的子元素播放 FLIP 位移动画
 * @param element 容器元素
 * @param before 变化前的位置
 * @param skipKey 不参与动画的元素键
 */
export function playFlip(element: HTMLElement, before: Map<string, DOMRect>, skipKey: string): void {
	for (const child of Array.from(element.children)) {
		const node = child as HTMLElement;
		const key = node.dataset.sortKey;

		if (key === undefined || key === skipKey) {
			continue;
		}

		const previous = before.get(key);

		if (!previous) {
			continue;
		}

		const current = node.getBoundingClientRect();
		const deltaX = previous.left - current.left;
		const deltaY = previous.top - current.top;

		if (!deltaX && !deltaY) {
			continue;
		}

		node.style.transition = "none";
		node.style.transform = `translate(${deltaX}px, ${deltaY}px)`;
		void node.offsetWidth;
		node.style.transition = "transform var(--ch-d-slow) var(--ch-ease)";
		node.style.transform = "";
		node.addEventListener("transitionend", () => {
			node.style.transition = "";
		}, {
			once: true,
		});
	}
}
