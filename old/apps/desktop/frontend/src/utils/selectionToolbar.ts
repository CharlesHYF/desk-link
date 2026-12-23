/**
 * 根据选中元素与画布边界定位低代码操作条
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
const SELECTION_TOOLBAR_GAP = 6;
const SELECTION_BORDER_WIDTH = 1.5;

/**
 * 计算操作条相对选中元素的垂直位置
 */
export function getSelectionToolbarTop(
	nodeTop: number,
	nodeHeight: number,
	toolbarHeight: number,
	canvasTop: number,
): number {
	const above = -toolbarHeight - SELECTION_TOOLBAR_GAP - SELECTION_BORDER_WIDTH;

	if (nodeTop + above < canvasTop) {
		return nodeHeight + SELECTION_TOOLBAR_GAP - SELECTION_BORDER_WIDTH;
	}

	return above;
}

/**
 * 监听设计器内容、尺寸和滚动变化，保持操作条与选中框分离
 */
export function attachSelectionToolbar(root: HTMLElement): () => void {
	function updateToolbar(): void {
		for (const toolbar of root.querySelectorAll<HTMLElement>(".ch-lc__selection-tools")) {
			const node = toolbar.closest<HTMLElement>(".ch-lc__node");
			const canvas = toolbar.closest<HTMLElement>(".ch-lc__canvas");

			if (!node || !canvas) {
				continue;
			}

			const nodeBounds = node.getBoundingClientRect();
			const canvasBounds = canvas.getBoundingClientRect();
			const scrollArea = canvas.closest<HTMLElement>(".ch-lc__workspace");
			const visibleTop = Math.max(
				canvasBounds.top,
				scrollArea?.getBoundingClientRect().top || canvasBounds.top,
			);
			const toolbarBounds = toolbar.getBoundingClientRect();
			const top = getSelectionToolbarTop(
				nodeBounds.top,
				nodeBounds.height,
				toolbarBounds.height,
				visibleTop,
			);

			toolbar.style.top = `${top + SELECTION_BORDER_WIDTH - node.clientTop}px`;
			toolbar.style.bottom = "auto";
			const rightOverflow = Math.max(0, toolbarBounds.width - nodeBounds.width);

			toolbar.style.right = `${-Math.min(rightOverflow, Math.max(0, canvasBounds.right - nodeBounds.right))}px`;
		}
	}

	const observer = new MutationObserver(updateToolbar);
	const resizeObserver =
		typeof ResizeObserver === "undefined" ? null : new ResizeObserver(updateToolbar);

	observer.observe(root, {
		childList: true,
		subtree: true,
	});
	resizeObserver?.observe(root);
	root.addEventListener("scroll", updateToolbar, true);
	window.addEventListener("resize", updateToolbar);
	updateToolbar();

	return () => {
		observer.disconnect();
		resizeObserver?.disconnect();
		root.removeEventListener("scroll", updateToolbar, true);
		window.removeEventListener("resize", updateToolbar);
	};
}
