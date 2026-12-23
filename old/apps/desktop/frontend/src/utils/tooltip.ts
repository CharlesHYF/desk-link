/**
 * 管理文字提示的浮层定位与图标按钮提示适配
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
interface TooltipActions {
	show: () => void;
	hide: () => void;
	refresh: () => void;
}

type TooltipBinding = (() => void) & TooltipActions;

const HOVER_DELAY_MS = 300;
const TOOLTIP_GAP = 8;
const VIEWPORT_PADDING = 8;
const TOUCH_HIDE_MS = 1800;
const CENTER_DIVISOR = 2;
const installedDocuments = new WeakSet<Document>();
let tooltipSequence = 0;

/**
 * 绑定提示并将浮层放到文档根节点，避免滚动容器裁切
 */
export function bindTooltip(
	element: HTMLElement,
	getContent: () => string | HTMLElement,
	placement = "top",
	isDisabled = () => false,
): TooltipBinding {
	const ownerDocument = element.ownerDocument;
	const ownerWindow = ownerDocument.defaultView!;
	let popup: HTMLElement | null = null;
	let hoverTimer = 0;
	let touchTimer = 0;
	let previousDescription: string | null = null;
	const popupId = `ch-tooltip-${++tooltipSequence}`;

	function hideTooltip(): void {
		ownerWindow.clearTimeout(hoverTimer);
		ownerWindow.clearTimeout(touchTimer);
		if (!popup) {
			return;
		}

		popup.remove();
		popup = null;
		ownerDocument.removeEventListener("scroll", hideTooltip, true);
		ownerDocument.removeEventListener("keydown", hideByKey);
		ownerWindow.removeEventListener("resize", hideTooltip);

		if (previousDescription === null) {
			element.removeAttribute("aria-describedby");
		} else {
			element.setAttribute("aria-describedby", previousDescription);
		}
	}

	function showTooltip(): void {
		ownerWindow.clearTimeout(hoverTimer);

		if (popup || isDisabled() || !element.isConnected) {
			return;
		}

		const content = getContent();

		if (!content || (typeof content !== "string" && !content.textContent?.trim())) {
			return;
		}

		popup = ownerDocument.createElement("span");
		popup.className = "ch-tooltip__pop is-floating";
		popup.id = popupId;
		popup.setAttribute("role", "tooltip");

		if (typeof content === "string") {
			popup.textContent = content;
		} else {
			const copy = content.cloneNode(true) as HTMLElement;

			copy.removeAttribute("hidden");
			popup.append(copy);
		}

		ownerDocument.body.append(popup);
		ownerDocument.addEventListener("scroll", hideTooltip, true);
		ownerDocument.addEventListener("keydown", hideByKey);
		ownerWindow.addEventListener("resize", hideTooltip);
		previousDescription = element.getAttribute("aria-describedby");
		element.setAttribute("aria-describedby", [
			previousDescription,

			popupId,
		].join(" ").trim());
		const anchor = element.getBoundingClientRect();
		const bounds = popup.getBoundingClientRect();
		const isBelow =
			placement === "bottom" || anchor.top < bounds.height + TOOLTIP_GAP + VIEWPORT_PADDING;
		let left = anchor.left + (anchor.width - bounds.width) / CENTER_DIVISOR;
		let top = isBelow ? anchor.bottom + TOOLTIP_GAP : anchor.top - bounds.height - TOOLTIP_GAP;

		if (placement === "left") {
			left = anchor.left - bounds.width - TOOLTIP_GAP;
			top = anchor.top + (anchor.height - bounds.height) / CENTER_DIVISOR;
		} else if (placement === "right") {
			left = anchor.right + TOOLTIP_GAP;
			top = anchor.top + (anchor.height - bounds.height) / CENTER_DIVISOR;
		}

		popup.classList.toggle("is-bottom", isBelow);
		popup.style.left = `${Math.max(VIEWPORT_PADDING, Math.min(left, ownerWindow.innerWidth - bounds.width - VIEWPORT_PADDING))}px`;
		popup.style.top = `${Math.max(VIEWPORT_PADDING, Math.min(top, ownerWindow.innerHeight - bounds.height - VIEWPORT_PADDING))}px`;
	}

	function scheduleTooltip(): void {
		ownerWindow.clearTimeout(hoverTimer);
		hoverTimer = ownerWindow.setTimeout(showTooltip, HOVER_DELAY_MS);
	}

	function showTouchTooltip(): void {
		showTooltip();
		ownerWindow.clearTimeout(touchTimer);
		touchTimer = ownerWindow.setTimeout(hideTooltip, TOUCH_HIDE_MS);
	}

	function hideByKey(event: KeyboardEvent): void {
		if (event.key === "Escape") {
			hideTooltip();
		}
	}

	element.addEventListener("mouseenter", scheduleTooltip);
	element.addEventListener("mouseleave", hideTooltip);
	element.addEventListener("focusin", showTooltip);
	element.addEventListener("focusout", hideTooltip);
	element.addEventListener("touchstart", showTouchTooltip, {
		passive: true,
	});

	const dispose = (): void => {
		hideTooltip();
		element.removeEventListener("mouseenter", scheduleTooltip);
		element.removeEventListener("mouseleave", hideTooltip);
		element.removeEventListener("focusin", showTooltip);
		element.removeEventListener("focusout", hideTooltip);
		element.removeEventListener("touchstart", showTouchTooltip);
	};
	if (element.contains(ownerDocument.activeElement)) {
		showTooltip();
	}

	return Object.assign(dispose, {
		show: showTooltip,
		hide: hideTooltip,
		refresh: () => {
			if (popup) {
				hideTooltip();
				showTooltip();
			}
		},
	});
}

/**
 * 读取按钮的可见文字，跳过图标、装饰与隐藏内容
 */
export function getButtonText(button: HTMLElement): string {
	const copy = button.cloneNode(true) as HTMLElement;

	for (const decoration of copy.querySelectorAll(
		'svg, [aria-hidden="true"], [hidden], .ch-btn__fx, .ch-btn__ok, .ch-tooltip__pop',
	)) {
		decoration.remove();
	}

	const text = copy.textContent?.trim() || "";

	return /[\p{L}\p{N}]/u.test(text) ? text : "";
}

/**
 * 适配动态图标按钮，保留原有按钮结构与事件
 */
export function installIconTooltips(ownerDocument: Document): void {
	if (installedDocuments.has(ownerDocument)) {
		return;
	}

	installedDocuments.add(ownerDocument);
	const bindings = new Map<HTMLElement, ReturnType<typeof bindTooltip>>();

	function prepareButton(button: HTMLElement): void {
		if (button.getAttribute("role") === "switch") {
			return;
		}

		const hasText = Boolean(getButtonText(button));
		const label = button.getAttribute("aria-label") || button.getAttribute("title");

		if (!hasText && label) {
			if (button.getAttribute("aria-label") !== label) {
				button.setAttribute("aria-label", label);
			}
			if (button.hasAttribute("title")) {
				button.removeAttribute("title");
			}
		}

		const hasWrapper = Boolean(button.closest(".ch-tooltip"));

		if (hasText || !label || hasWrapper) {
			bindings.get(button)?.();
			bindings.delete(button);
			button.removeAttribute("data-ch-tooltip");

			return;
		}

		bindings.get(button)?.refresh();

		if (!bindings.has(button)) {
			button.setAttribute("data-ch-tooltip", "");
			bindings.set(
				button,
				bindTooltip(button, () => button.getAttribute("aria-label") || ""),
			);
		}
	}

	function prepareRoot(root: Node): void {
		if (!(root instanceof ownerDocument.defaultView!.HTMLElement)) {
			return;
		}

		if (root.matches("button")) {
			prepareButton(root);
		}

		for (const button of root.querySelectorAll<HTMLElement>("button")) {
			prepareButton(button);
		}
	}

	const observer = new MutationObserver((records) => {
		for (const record of records) {
			if (record.type === "attributes") {
				prepareRoot(record.target);
				continue;
			}

			const parentButton = (record.target as Element).closest?.("button");

			if (parentButton) {
				prepareButton(parentButton);
			}

			for (const added of record.addedNodes) {
				prepareRoot(added);
			}
		}

		for (const [button, dispose] of bindings) {
			if (!button.isConnected) {
				dispose();
				bindings.delete(button);
			}
		}
	});

	prepareRoot(ownerDocument.documentElement);
	observer.observe(ownerDocument.documentElement, {
		childList: true,
		subtree: true,
		attributes: true,
		attributeFilter: [
			"title",

			"aria-label",
		],
	});
}

if (typeof document !== "undefined") {
	installIconTooltips(document);
}
