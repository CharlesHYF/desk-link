/**
 * 计算挂载到 body 的浮层位置，根据上下空间自动选择展开方向且不遮挡触发器
 * 创建日期：2026-10-13
 * 修改日期：2026-12-04
 */
import { nextTick, onBeforeUnmount, ref, watch } from "vue";

import type { Ref } from "vue";

export interface FloatingOptions {
	isAlignEnd?: () => boolean;
	isPreferUp?: () => boolean;
	shouldMatchWidth?: boolean;
	gap?: number;
	maxHeight?: number;
}

export interface FloatingState {
	floatingStyle: Ref<Record<string, string>>;
	isUp: Ref<boolean>;
	updatePosition: () => void;
}

const DEFAULT_GAP = 6;

const VIEWPORT_MARGIN = 8;

const MIN_PANEL_HEIGHT = 120;

/**
 * 跟踪触发器位置并输出浮层的 fixed 定位样式
 * @param anchor 触发器元素
 * @param panel 浮层元素
 * @param isOpen 读取浮层是否展开
 * @param options 对齐、方向偏好与尺寸选项
 */
export function useFloating(anchor: Ref<HTMLElement | null>, panel: Ref<HTMLElement | null>, isOpen: () => boolean, options: FloatingOptions = {}): FloatingState {
	const floatingStyle = ref<Record<string, string>>({});
	const isUp = ref(false);
	const gap = options.gap ?? DEFAULT_GAP;

	function updatePosition(): void {
		const anchorElement = anchor.value;

		if (!anchorElement || !isOpen()) {
			return;
		}

		const rect = anchorElement.getBoundingClientRect();
		const viewportWidth = window.innerWidth;
		const viewportHeight = window.innerHeight;
		const panelElement = panel.value;
		const naturalHeight = panelElement ? panelElement.scrollHeight : 0;
		const desiredHeight = options.maxHeight ? Math.min(options.maxHeight, naturalHeight) : naturalHeight;
		const panelWidth = panelElement ? panelElement.offsetWidth : rect.width;
		const spaceBelow = viewportHeight - rect.bottom - gap - VIEWPORT_MARGIN;
		const spaceAbove = rect.top - gap - VIEWPORT_MARGIN;
		const shouldPreferUp = options.isPreferUp ? options.isPreferUp() : false;
		let shouldOpenUp = desiredHeight > spaceBelow && spaceAbove > spaceBelow;

		if (shouldPreferUp) {
			shouldOpenUp = desiredHeight <= spaceAbove || spaceAbove > spaceBelow;
		}

		const available = Math.max(MIN_PANEL_HEIGHT, shouldOpenUp ? spaceAbove : spaceBelow);
		const style: Record<string, string> = {};

		if (shouldOpenUp) {
			style.top = "auto";
			style.bottom = `${viewportHeight - rect.top + gap}px`;
		} else {
			style.top = `${rect.bottom + gap}px`;
			style.bottom = "auto";
		}

		if (options.shouldMatchWidth) {
			style.width = `${rect.width}px`;
		}

		const isAlignEnd = options.isAlignEnd ? options.isAlignEnd() : false;
		const widthForClamp = options.shouldMatchWidth ? rect.width : panelWidth;

		if (isAlignEnd) {
			const right = Math.max(VIEWPORT_MARGIN, viewportWidth - rect.right);
			style.left = "auto";
			style.right = `${right}px`;
		} else {
			const maxLeft = Math.max(VIEWPORT_MARGIN, viewportWidth - widthForClamp - VIEWPORT_MARGIN);
			style.left = `${Math.min(Math.max(VIEWPORT_MARGIN, rect.left), maxLeft)}px`;
			style.right = "auto";
		}

		if (options.maxHeight) {
			style.maxHeight = `${Math.min(options.maxHeight, available)}px`;
		}

		isUp.value = shouldOpenUp;
		floatingStyle.value = style;
	}

	const handleViewportChange = (): void => {
		updatePosition();
	};

	watch(isOpen, (isNowOpen) => {
		if (isNowOpen) {
			updatePosition();
			void nextTick(updatePosition);
			window.addEventListener("scroll", handleViewportChange, true);
			window.addEventListener("resize", handleViewportChange);

			return;
		}

		window.removeEventListener("scroll", handleViewportChange, true);
		window.removeEventListener("resize", handleViewportChange);
	}, {
		flush: "post",
	});

	onBeforeUnmount(() => {
		window.removeEventListener("scroll", handleViewportChange, true);
		window.removeEventListener("resize", handleViewportChange);
	});

	return {
		floatingStyle,
		isUp,
		updatePosition,
	};
}
