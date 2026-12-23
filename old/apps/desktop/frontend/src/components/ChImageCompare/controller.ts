/**
 * 管理图片对比的裁切位置、图片状态与指针键盘交互
 * 创建日期：2026-10-15
 * 修改日期：2026-12-04
 */
import type { ChImageCompareOptions } from "@/types";

const MAX_POSITION = 100;
const DEFAULT_POSITION = 50;
const PRECISION = 10;
const LABEL_EDGE = 12;
const LARGE_STEP = 10;
const CLICK_DURATION = 180;
const HINT_DURATION = 650;
const HINT_OFFSET = 7;

function normalizePosition(value: unknown): number {
	return typeof value === "number" && Number.isFinite(value)
		? Math.round(Math.min(MAX_POSITION, Math.max(0, value)) * PRECISION) / PRECISION
		: DEFAULT_POSITION;
}

export function createImageCompare(
	element: HTMLElement,
	options: ChImageCompareOptions,
	getMotionSpeed: () => number,
) {
	let state = {
		...options,
	};
	let position = normalizePosition(
		state.value !== undefined ? state.value : (state.defaultValue ?? DEFAULT_POSITION),
	);
	let isDragging = false;
	let isHovering = false;
	let pointerId: number | null = null;
	let hasMoved = false;
	let hasError = false;
	let hasHintPlayed = false;
	let isDestroyed = false;
	let frameId = 0;
	let finishTimer: number | undefined;
	let pendingEndValue: number | undefined;
	let observer: IntersectionObserver | undefined;
	const images: HTMLImageElement[] = [];
	const loadedImages = new Set<HTMLImageElement>();
	const cleanups: Array<() => void> = [];
	const document = element.ownerDocument;
	const view = document.defaultView!;

	function createNode(tag: string, className: string): HTMLElement {
		const node = document.createElement(tag);
		node.className = className;
		element.appendChild(node);

		return node;
	}

	const placeholder = createNode("span", "ch-image-compare__placeholder ch-sk");
	const errorNode = createNode("span", "ch-image-compare__error");
	const beforeLabel = createNode("span", "ch-image-compare__label ch-image-compare__label--before");
	const afterLabel = createNode("span", "ch-image-compare__label ch-image-compare__label--after");
	const line = createNode("div", "ch-image-compare__line");
	const handle = document.createElement("div");
	handle.className = "ch-image-compare__handle";
	handle.tabIndex = 0;
	handle.setAttribute("role", "slider");
	handle.setAttribute("aria-label", "图片对比分隔线");
	handle.setAttribute("aria-valuemin", "0");
	handle.setAttribute("aria-valuemax", String(MAX_POSITION));
	const icon = document.createElementNS("http://www.w3.org/2000/svg", "svg");
	icon.setAttribute("viewBox", "0 0 24 24");
	icon.setAttribute("aria-hidden", "true");
	const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
	path.setAttribute("d", "m8 7-5 5 5 5m8-10 5 5-5 5M3 12h18");
	icon.appendChild(path);
	handle.appendChild(icon);
	line.appendChild(handle);
	errorNode.textContent = "图片加载失败";
	errorNode.setAttribute("role", "status");
	element.classList.add("ch-image-compare");

	function canAnimate(): boolean {
		return (
			document.documentElement.getAttribute("data-ch-motion") !== "off" &&
			getMotionSpeed() > 0 &&
			!view.matchMedia?.("(prefers-reduced-motion: reduce)").matches
		);
	}

	function canInteract(): boolean {
		return images.length === 2 && loadedImages.size === 2 && !hasError;
	}

	function renderPosition(value = position): void {
		element.style.setProperty("--ch-compare-position", `${value}%`);
		handle.setAttribute("aria-valuenow", String(position));
		beforeLabel.classList.toggle("is-hidden", value < LABEL_EDGE);
		afterLabel.classList.toggle("is-hidden", value > MAX_POSITION - LABEL_EDGE);
	}

	function renderState(): void {
		const isVertical = state.direction === "vertical";
		element.classList.toggle("is-vertical", isVertical);
		element.classList.toggle("is-single", images.length < 2);
		element.classList.toggle("is-error", hasError);
		element.classList.toggle("is-loading", !hasError && loadedImages.size < images.length);
		element.style.aspectRatio = state.aspectRatio || "16 / 10";
		placeholder.hidden = hasError || (images.length > 0 && loadedImages.size === images.length);
		errorNode.hidden = !hasError;
		line.hidden = !canInteract();
		beforeLabel.hidden = !canInteract() || !state.beforeLabel;
		afterLabel.hidden = !canInteract() || !state.afterLabel;
		beforeLabel.textContent = state.beforeLabel || "";
		afterLabel.textContent = state.afterLabel || "";
		handle.setAttribute("aria-orientation", isVertical ? "vertical" : "horizontal");
		renderPosition();
	}

	function cancelMotion(): void {
		view.cancelAnimationFrame(frameId);
		frameId = 0;
		renderPosition();
	}

	function playHint(): void {
		if (hasHintPlayed || !canInteract() || isDestroyed) {
			return;
		}

		hasHintPlayed = true;
		observer?.disconnect();

		if (!canAnimate()) {
			return;
		}

		const startedAt = view.performance.now();
		const initial = position;
		const draw = (now: number): void => {
			const progress = Math.min(1, (now - startedAt) / HINT_DURATION);
			const offset = Math.sin(progress * Math.PI * 2) * HINT_OFFSET * (1 - progress);
			renderPosition(
				normalizePosition(DEFAULT_POSITION + (initial - DEFAULT_POSITION) * progress + offset),
			);

			if (progress < 1 && canAnimate()) {
				frameId = view.requestAnimationFrame(draw);
			} else {
				frameId = 0;
				renderPosition();
			}
		};

		frameId = view.requestAnimationFrame(draw);
	}

	function observeHint(): void {
		if (typeof view.IntersectionObserver === "function") {
			observer?.disconnect();
			observer = new view.IntersectionObserver((entries) => {
				for (const entry of entries) {
					if (entry.isIntersecting) {
						playHint();
					}
				}
			});
			observer.observe(element);
		} else {
			playHint();
		}
	}

	function renderImages(): void {
		cancelMotion();
		cancelPendingEnd();
		hasError = false;
		loadedImages.clear();

		for (const image of images) {
			image.onload = null;
			image.onerror = null;
			image.remove();
		}

		images.length = 0;

		for (const side of [
			"after",

			"before",
		] as const) {
			const source = state[side];

			if (!source?.src) {
				continue;
			}

			const image = document.createElement("img");
			image.className = `ch-image-compare__image ch-image-compare__image--${side}`;
			image.alt = source.alt || "";
			image.draggable = false;
			image.onload = () => {
				loadedImages.add(image);
				renderState();

				if (canInteract()) {
					observeHint();
				}
			};
			image.onerror = () => {
				hasError = true;
				cancelPendingEnd();
				isDragging = false;
				isHovering = false;
				pointerId = null;
				element.classList.remove("is-dragging");
				cancelMotion();
				renderState();
			};
			images.push(image);
			element.insertBefore(image, placeholder);
			image.src = source.src;
		}

		renderState();
	}

	function setPosition(next: number): void {
		const normalized = normalizePosition(next);

		if (position === normalized) {
			return;
		}

		position = normalized;
		renderPosition();
		state.onChange?.(position);
	}

	function getPointerPosition(event: PointerEvent): number | null {
		const bounds = element.getBoundingClientRect();

		if (!bounds.width || !bounds.height) {
			return null;
		}

		const isVertical = state.direction === "vertical";
		const distance = isVertical ? event.clientY - bounds.top : event.clientX - bounds.left;

		return normalizePosition(
			(distance / (isVertical ? bounds.height : bounds.width)) * MAX_POSITION,
		);
	}

	function emitEnd(value = position): void {
		if (!isDestroyed && canInteract()) {
			state.onChangeEnd?.(value);
		}
	}

	function cancelPendingEnd(): void {
		view.clearTimeout(finishTimer);
		finishTimer = undefined;
		pendingEndValue = undefined;
	}

	function flushPendingEnd(): void {
		const value = pendingEndValue;
		cancelPendingEnd();

		if (value !== undefined) {
			emitEnd(value);
		}
	}

	function finishInteraction(): void {
		if (!isDragging && !isHovering) {
			return;
		}

		const shouldAnimate = isDragging && !hasMoved && canAnimate();
		isDragging = false;
		isHovering = false;
		pointerId = null;
		element.classList.remove("is-dragging");

		if (shouldAnimate) {
			pendingEndValue = position;
			finishTimer = view.setTimeout(flushPendingEnd, CLICK_DURATION);
		} else {
			emitEnd();
		}
	}

	function onPointerDown(event: PointerEvent): void {
		if (!canInteract() || (event.button !== undefined && event.button !== 0) || isDragging) {
			return;
		}

		const next = getPointerPosition(event);

		if (next === null) {
			return;
		}

		flushPendingEnd();
		cancelMotion();
		hasHintPlayed = true;
		observer?.disconnect();
		isDragging = true;
		element.classList.add("is-dragging");
		isHovering = false;
		pointerId = event.pointerId;
		hasMoved = false;
		element.classList.toggle("is-smooth", canAnimate());
		handle.focus({
			preventScroll: true,
		});
		event.preventDefault();
		setPosition(next);
	}

	function onPointerMove(event: PointerEvent): void {
		const canHover = state.hover && event.pointerType === "mouse";

		if (
			!canInteract() ||
			(!isDragging && !canHover) ||
			(isDragging && event.pointerId !== pointerId)
		) {
			return;
		}

		const next = getPointerPosition(event);

		if (next === null) {
			return;
		}

		flushPendingEnd();
		cancelMotion();
		hasHintPlayed = true;
		observer?.disconnect();
		hasMoved = true;
		isHovering = !isDragging;
		element.classList.remove("is-smooth");
		element.classList.toggle("is-dragging", isDragging);
		setPosition(next);
	}

	function onKeyDown(event: KeyboardEvent): void {
		if (!canInteract()) {
			return;
		}

		const step = event.shiftKey ? LARGE_STEP : 1;
		let next = position;
		const previousKey = state.direction === "vertical" ? "ArrowUp" : "ArrowLeft";
		const nextKey = state.direction === "vertical" ? "ArrowDown" : "ArrowRight";

		if (event.key === "Home") {
			next = 0;
		} else if (event.key === "End") {
			next = MAX_POSITION;
		} else if (event.key === previousKey) {
			next -= step;
		} else if (event.key === nextKey) {
			next += step;
		} else {
			return;
		}

		event.preventDefault();
		flushPendingEnd();
		cancelMotion();
		hasHintPlayed = true;
		observer?.disconnect();
		element.classList.remove("is-smooth");
		setPosition(next);
		emitEnd();
	}

	function listen<TEvent extends Event>(
		node: EventTarget,
		name: string,
		callback: (event: TEvent) => void,
	): void {
		const listener = callback as EventListener;
		node.addEventListener(name, listener);
		cleanups.push(() => {
			node.removeEventListener(name, listener);
		});
	}

	listen(element, "pointerdown", onPointerDown);
	listen(element, "pointermove", onPointerMove);
	listen<PointerEvent>(element, "pointerup", (event) => {
		if (event.pointerId === pointerId) {
			finishInteraction();
		}
	});
	listen(element, "pointerleave", finishInteraction);
	listen(element, "pointercancel", finishInteraction);
	listen(handle, "keydown", onKeyDown);
	renderImages();

	return {
		update(nextOptions: ChImageCompareOptions): void {
			const shouldReload =
				state.before?.src !== nextOptions.before?.src ||
				state.after?.src !== nextOptions.after?.src;
			state = {
				...nextOptions,
			};

			if (nextOptions.value !== undefined) {
				cancelMotion();
				position = normalizePosition(nextOptions.value);
			}

			if (shouldReload) {
				isDragging = false;
				isHovering = false;
				pointerId = null;
				element.classList.remove("is-dragging");
				renderImages();
			}

			for (const image of images) {
				const source = image.classList.contains("ch-image-compare__image--before")
					? state.before
					: state.after;
				image.alt = source?.alt || "";
			}

			renderState();
		},

		destroy(): void {
			isDestroyed = true;
			cancelMotion();
			cancelPendingEnd();
			observer?.disconnect();

			for (const cleanup of cleanups) {
				cleanup();
			}

			for (const image of images) {
				image.onload = null;
				image.onerror = null;
			}

			element.replaceChildren();
		},
	};
}
