/**
 * 滚动容器查找、浮层定位、动效速度、剪贴板与液态玻璃折射滤镜等浏览器工具，折射位移贴图移植自 shuding/liquid-glass（MIT）
 * 创建日期：2026-10-13
 * 修改日期：2026-12-04
 */
import type { ScrollInfo } from "@/types";

export type ScrollHost = Window | HTMLElement;

export interface FloatingPosition {
	top: number;
	left: number;
	isUp: boolean;
}

const MS_PER_SECOND = 1000;

const VIEWPORT_GAP = 8;

const SVG_NAMESPACE = "http://www.w3.org/2000/svg";

const LIQUID_GLASS_PHOTO_LIMIT = 120;

const LIQUID_GLASS_MORPH_PEAK = 0.35;

const LIQUID_GLASS_MORPH_DURATION = 360;

const LIQUID_GLASS_FILTER_ID = "ch-liquid-glass";

const LIQUID_GLASS_SVG_ID = "ch-liquid-glass-svg";

const LIQUID_GLASS_ROOT_ATTRIBUTE = "data-ch-refraction";

const LIQUID_GLASS_FILTER_VARIABLE = "--ch-glass-refraction";

// 可能带玻璃折射的表面，实际是否折射以计算后的 backdrop-filter 是否含 url() 为准，范围只由 CSS 选择器决定
const LIQUID_GLASS_TARGET_SELECTOR = [
	".ch-card",

	".demo-header",

	".ch-slider__thumb",

	".ch-switch__thumb",

	".ch-tabs__ink",

	".ch-sidebar",

	".ch-navbar",

	".ch-tabbar",

	".ch-appbar",

	".ch-menu",

	".ch-select__menu",

	".ch-tree-select__menu",

	".ch-pop",

	".ch-tour__pop",

	".ch-sidebar__fly",

	".ch-navbar__panel",

	".ch-navbar__mega",

	".ch-navbar__sub",

	".ch-modal__panel",

	".ch-drawer__panel",

	".ch-sheet",

	".ch-toast",

	".ch-tooltip__pop",

	".ch-btn",

	".ch-backtop__btn",

	".ch-convo__down",

	".ch-suggest button",

	".ch-input",

	".ch-select__trigger",

	".ch-tree-select__trigger",

	".ch-tabs__nav",

	".ch-switch__track",

	".ch-prompt",
].join(", ");

// 移植自 shuding/liquid-glass 的默认尺寸，元素尚未测量时使用
const LIQUID_GLASS_DEFAULT_WIDTH = 300;

const LIQUID_GLASS_DEFAULT_HEIGHT = 200;

const LIQUID_GLASS_DEFAULT_RADIUS = 24;

// 限制边缘折射带为短边的六分之一且不超过 24px
const LIQUID_GLASS_EDGE_BAND = 24;

const LIQUID_GLASS_EDGE_DIVISOR = 6;

const LIQUID_GLASS_DISPERSION = 2;

const LIQUID_GLASS_LENS_MAGNIFICATION = 0.18;

// 边缘处背景向内取样的最大距离，单位为 CSS 像素
const LIQUID_GLASS_MAX_SHIFT = 10;

// 位移贴图按元素尺寸的四分之一生成，位移场平滑，拉伸后观感不变
const LIQUID_GLASS_MAP_DPI = 0.25;

// 元素尺寸与圆角取整到 8px 后复用同一个滤镜，控制滤镜数量
const LIQUID_GLASS_SIZE_STEP = 8;

const LIQUID_GLASS_CHANNEL_MAX = 255;

const LIQUID_GLASS_CHANNEL_CENTER = 0.5;

const LIQUID_GLASS_PIXEL_CHANNELS = 4;

let liquidGlassResizeObserver: ResizeObserver | null = null;

let liquidGlassMutationObserver: MutationObserver | null = null;

let isLiquidGlassScanScheduled = false;

const pendingLiquidGlassRoots = new Set<Element>();

/**
 * 读取全局动效速度倍率，关闭动效时为 0
 */
export function getMotionSpeed(): number {
	if (typeof window === "undefined") {
		return 1;
	}

	const raw = Number.parseFloat(
		getComputedStyle(document.documentElement).getPropertyValue("--ch-speed"),
	);

	return Number.isNaN(raw) ? 1 : raw;
}

/**
 * 解析 CSS 时长列表为毫秒数组
 * @param value CSS 时长字符串
 */
function parseDurations(value: string): number[] {
	const durations: number[] = [];

	for (const part of value.split(",")) {
		const trimmed = part.trim();
		const amount = Number.parseFloat(trimmed) || 0;
		durations.push(trimmed.endsWith("ms") ? amount : amount * MS_PER_SECOND);
	}

	return durations;
}

/**
 * 计算元素当前过渡或动画的最长耗时
 * @param element 目标元素
 */
export function getTransitionDuration(element: Element | null): number {
	if (!element) {
		return 0;
	}

	const style = getComputedStyle(element);
	let longest = 0;
	const pairs: Array<[string, string]> = [
		[style.transitionDuration, style.transitionDelay],
		[style.animationDuration, style.animationDelay],
	];

	for (const [durationText, delayText] of pairs) {
		const durations = parseDurations(durationText || "0s");
		const delays = parseDurations(delayText || "0s");

		for (const [index, duration] of durations.entries()) {
			longest = Math.max(longest, duration + (delays[index % delays.length] || 0));
		}
	}

	return longest;
}

/**
 * 查找滚动宿主，mode 为 window、选择器、元素或 parent（向上查找可滚动祖先）
 * @param element 起点元素
 * @param mode 查找方式
 */
export function getScrollHost(
	element: HTMLElement | null,
	mode: string | HTMLElement = "window",
): ScrollHost {
	if (mode instanceof HTMLElement) {
		return mode;
	}

	if (!mode || mode === "window") {
		return window;
	}

	if (mode !== "parent") {
		const found = document.querySelector<HTMLElement>(mode);

		return found ?? window;
	}

	let parent = element ? element.parentElement : null;

	while (parent && parent !== document.body) {
		const overflowY = getComputedStyle(parent).overflowY;

		if (overflowY === "auto" || overflowY === "scroll") {
			return parent;
		}

		parent = parent.parentElement;
	}

	return window;
}

/**
 * 读取滚动宿主的当前位置与最大可滚动距离
 * @param host 滚动宿主
 */
export function getScrollInfo(host: ScrollHost): ScrollInfo {
	if (host instanceof Window) {
		return {
			top: window.scrollY,
			max: document.documentElement.scrollHeight - window.innerHeight,
		};
	}

	return {
		top: host.scrollTop,
		max: host.scrollHeight - host.clientHeight,
	};
}

/**
 * 计算浮层相对触发器的位置，下方空间不足且上方足够时向上展开
 * @param anchor 触发器位置
 * @param panelWidth 浮层宽度
 * @param panelHeight 浮层高度
 * @param alignEnd 是否右对齐
 */
export function computeFloatingPosition(
	anchor: DOMRect,
	panelWidth: number,
	panelHeight: number,
	alignEnd: boolean = false,
): FloatingPosition {
	const viewportWidth = window.innerWidth;
	const viewportHeight = window.innerHeight;
	const spaceBelow = viewportHeight - anchor.bottom - VIEWPORT_GAP;
	const spaceAbove = anchor.top - VIEWPORT_GAP;
	const isUp = spaceBelow < panelHeight && spaceAbove > spaceBelow;
	const top = isUp ? anchor.top - VIEWPORT_GAP - panelHeight : anchor.bottom + VIEWPORT_GAP;
	const preferredLeft = alignEnd ? anchor.right - panelWidth : anchor.left;
	const maxLeft = viewportWidth - panelWidth - VIEWPORT_GAP;
	const left = Math.max(VIEWPORT_GAP, Math.min(maxLeft, preferredLeft));

	return {
		top: Math.max(VIEWPORT_GAP, top),
		left,
		isUp,
	};
}

/**
 * 写入剪贴板，安全上下文不可用时使用隐藏文本域降级
 * @param text 待复制文本
 */
export async function copyText(text: string): Promise<boolean> {
	if (navigator.clipboard && window.isSecureContext) {
		try {
			await navigator.clipboard.writeText(text);

			return true;
		} catch {
			return copyTextByTextarea(text);
		}
	}

	return copyTextByTextarea(text);
}

/**
 * 通过临时文本域执行复制命令
 * @param text 待复制文本
 */
function copyTextByTextarea(text: string): boolean {
	const textarea = document.createElement("textarea");
	textarea.value = text;
	textarea.style.position = "fixed";
	textarea.style.opacity = "0";
	document.body.appendChild(textarea);
	textarea.select();
	let isCopied = false;

	try {
		isCopied = document.execCommand("copy");
	} catch {
		isCopied = false;
	}

	textarea.remove();

	return isCopied;
}

/**
 * 平滑滚动到指定位置，关闭动效时立即跳转
 * @param host 滚动宿主
 * @param top 目标位置
 */
export function scrollHostTo(host: ScrollHost, top: number): void {
	const behavior: ScrollBehavior = getMotionSpeed() ? "smooth" : "auto";
	host.scrollTo({
		top,
		behavior,
	});
}

/**
 * 检查浏览器能否在 backdrop-filter 中渲染 SVG 滤镜，WebKit 与 Gecko 能解析 url() 但不渲染
 */
function canUseLiquidGlassRefraction(): boolean {
	if (typeof CSS === "undefined" || typeof CSS.supports !== "function") {
		return false;
	}

	if (!CSS.supports("backdrop-filter", `url(#${LIQUID_GLASS_FILTER_ID}) blur(1px)`)) {
		return false;
	}

	if (
		CSS.supports("-webkit-backdrop-filter", "blur(1px)") ||
		CSS.supports("-moz-appearance", "none")
	) {
		return false;
	}

	return true;
}

/**
 * 计算 Hermite 平滑插值，移植自 shuding/liquid-glass 的 smoothStep
 */
function computeSmoothStep(edgeStart: number, edgeEnd: number, value: number): number {
	const ratio = Math.max(0, Math.min(1, (value - edgeStart) / (edgeEnd - edgeStart)));

	return ratio * ratio * (3 - 2 * ratio);
}

/**
 * 计算点到圆角矩形边界的有符号距离，内部为负，移植自 shuding/liquid-glass 的 roundedRectSDF
 */
function computeRoundedRectDistance(
	x: number,
	y: number,
	halfWidth: number,
	halfHeight: number,
	radius: number,
): number {
	const offsetX = Math.abs(x) - halfWidth + radius;
	const offsetY = Math.abs(y) - halfHeight + radius;

	return (
		Math.min(Math.max(offsetX, offsetY), 0) +
		Math.hypot(Math.max(offsetX, 0), Math.max(offsetY, 0)) -
		radius
	);
}

/**
 * 用画布生成位移贴图，红绿通道分别记录横纵位移，越靠近边缘越向中心取样
 * @return 贴图地址与 feDisplacementMap 的 scale，画布不可用时为 null
 */
function buildLiquidGlassMap(
	width: number,
	height: number,
	radius: number,
	isLens: boolean,
): { href: string; scale: number } | null {
	const canvas = document.createElement("canvas");
	const mapWidth = Math.max(1, Math.round(width * LIQUID_GLASS_MAP_DPI));
	const mapHeight = Math.max(1, Math.round(height * LIQUID_GLASS_MAP_DPI));
	canvas.width = mapWidth;
	canvas.height = mapHeight;

	let context: CanvasRenderingContext2D | null = null;

	try {
		context = canvas.getContext("2d");
	} catch {
		return null;
	}

	if (!context) {
		return null;
	}

	const halfWidth = width / 2;
	const halfHeight = height / 2;
	const cornerRadius = Math.min(radius, halfWidth, halfHeight);
	const edgeBand = Math.min(
		LIQUID_GLASS_EDGE_BAND,
		width / LIQUID_GLASS_EDGE_DIVISOR,
		height / LIQUID_GLASS_EDGE_DIVISOR,
	);
	const shifts = new Float32Array(mapWidth * mapHeight * 2);
	let maxShift = 0;
	let shiftIndex = 0;

	for (let row = 0; row < mapHeight; row++) {
		for (let column = 0; column < mapWidth; column++) {
			const pointX = (column + 0.5) / LIQUID_GLASS_MAP_DPI - halfWidth;
			const pointY = (row + 0.5) / LIQUID_GLASS_MAP_DPI - halfHeight;
			const distance = computeRoundedRectDistance(
				pointX,
				pointY,
				halfWidth,
				halfHeight,
				cornerRadius,
			);
			const edgeWeight = computeSmoothStep(0, 1, computeSmoothStep(edgeBand, 0, -distance));
			const length = Math.hypot(pointX, pointY) || 1;
			const shift = edgeWeight * LIQUID_GLASS_MAX_SHIFT * LIQUID_GLASS_MAP_DPI;
			const shiftX = isLens
				? -pointX * LIQUID_GLASS_LENS_MAGNIFICATION * LIQUID_GLASS_MAP_DPI
				: (-shift * pointX) / length;
			const shiftY = isLens
				? -pointY * LIQUID_GLASS_LENS_MAGNIFICATION * LIQUID_GLASS_MAP_DPI
				: (-shift * pointY) / length;
			shifts[shiftIndex] = shiftX;
			shifts[shiftIndex + 1] = shiftY;
			shiftIndex += 2;
			maxShift = Math.max(maxShift, Math.abs(shiftX), Math.abs(shiftY));
		}
	}

	// 与原实现一致，位移按最大值归一化到通道中心 0.5 两侧
	const normalizer = Math.max(maxShift, 1e-6) * 2;
	const image = context.createImageData(mapWidth, mapHeight);

	for (let pixel = 0; pixel < mapWidth * mapHeight; pixel++) {
		const offset = pixel * LIQUID_GLASS_PIXEL_CHANNELS;
		image.data[offset] =
			(shifts[pixel * 2] / normalizer + LIQUID_GLASS_CHANNEL_CENTER) * LIQUID_GLASS_CHANNEL_MAX;
		image.data[offset + 1] =
			(shifts[pixel * 2 + 1] / normalizer + LIQUID_GLASS_CHANNEL_CENTER) * LIQUID_GLASS_CHANNEL_MAX;
		image.data[offset + 2] = 0;
		image.data[offset + 3] = LIQUID_GLASS_CHANNEL_MAX;
	}

	context.putImageData(image, 0, 0);

	return {
		href: canvas.toDataURL(),
		scale: normalizer / LIQUID_GLASS_MAP_DPI,
	};
}

/**
 * 获取指定尺寸与圆角的折射滤镜 id，相同取整尺寸复用同一个滤镜，必要时生成并插入
 * @return 滤镜 id，画布不可用时为 null
 */
function getLiquidGlassFilterId(
	svg: Element,
	filterId: string,
	width: number,
	height: number,
	radius: number,
): string | null {
	if (document.getElementById(filterId)) {
		return filterId;
	}

	const map = buildLiquidGlassMap(width, height, radius, filterId.endsWith("-lens"));

	if (!map) {
		return null;
	}

	const filter = document.createElementNS(SVG_NAMESPACE, "filter");
	filter.setAttribute("id", filterId);
	filter.setAttribute("x", "0");
	filter.setAttribute("y", "0");
	filter.setAttribute("width", "1");
	filter.setAttribute("height", "1");
	filter.setAttribute("color-interpolation-filters", "sRGB");

	const image = document.createElementNS(SVG_NAMESPACE, "feImage");
	image.setAttribute("href", map.href);
	image.setAttribute("preserveAspectRatio", "none");
	image.setAttribute("result", "map");

	filter.appendChild(image);

	const channels = ["red", "green", "blue"];

	for (const [channelIndex, channel] of channels.entries()) {
		const displacement = document.createElementNS(SVG_NAMESPACE, "feDisplacementMap");
		displacement.setAttribute("in", "SourceGraphic");
		displacement.setAttribute("in2", "map");
		displacement.setAttribute(
			"scale",
			String(map.scale + (1 - channelIndex) * LIQUID_GLASS_DISPERSION),
		);
		displacement.setAttribute("xChannelSelector", "R");
		displacement.setAttribute("yChannelSelector", "G");
		displacement.setAttribute("result", channel + "-displaced");
		filter.appendChild(displacement);

		const matrix = document.createElementNS(SVG_NAMESPACE, "feColorMatrix");
		const coefficients = [];

		for (let row = 0; row < LIQUID_GLASS_PIXEL_CHANNELS; row++) {
			for (let column = 0; column <= LIQUID_GLASS_PIXEL_CHANNELS; column++) {
				const isChannel = row === channelIndex && column === channelIndex;
				const isAlpha = row === LIQUID_GLASS_PIXEL_CHANNELS - 1 && column === row;
				coefficients.push(isChannel || isAlpha ? 1 : 0);
			}
		}

		matrix.setAttribute("in", channel + "-displaced");
		matrix.setAttribute("type", "matrix");
		matrix.setAttribute("values", coefficients.join(" "));
		matrix.setAttribute("result", channel);
		filter.appendChild(matrix);
	}

	for (const channel of ["green", "blue"]) {
		const composite = document.createElementNS(SVG_NAMESPACE, "feComposite");
		composite.setAttribute("in", channel === "green" ? "red" : "red-green");
		composite.setAttribute("in2", channel);
		composite.setAttribute("operator", "arithmetic");
		composite.setAttribute("k2", "1");
		composite.setAttribute("k3", "1");
		composite.setAttribute("result", channel === "green" ? "red-green" : "glass");
		filter.appendChild(composite);
	}

	const alphaMask = document.createElementNS(SVG_NAMESPACE, "feComposite");
	alphaMask.setAttribute("in", "glass");
	alphaMask.setAttribute("in2", "SourceGraphic");
	alphaMask.setAttribute("operator", "in");
	filter.appendChild(alphaMask);

	svg.appendChild(filter);

	return filterId;
}

/**
 * 把尺寸取整到复用粒度
 */
function roundLiquidGlassSize(size: number): number {
	return Math.max(
		LIQUID_GLASS_SIZE_STEP,
		Math.round(size / LIQUID_GLASS_SIZE_STEP) * LIQUID_GLASS_SIZE_STEP,
	);
}

/**
 * 按元素当前尺寸与圆角给它指定折射滤镜，未启用折射或不可见的元素跳过
 */
function applyLiquidGlassFilter(element: HTMLElement): void {
	const svg = document.getElementById(LIQUID_GLASS_SVG_ID);
	const computed = getComputedStyle(element);

	if (!svg || !computed.backdropFilter || !computed.backdropFilter.includes("url(")) {
		return;
	}

	const width = element.offsetWidth;
	const height = element.offsetHeight;

	if (!width || !height) {
		return;
	}

	const roundedWidth = roundLiquidGlassSize(width);
	const roundedHeight = roundLiquidGlassSize(height);
	const radius =
		Math.round((parseFloat(computed.borderTopLeftRadius) || 0) / LIQUID_GLASS_SIZE_STEP) *
		LIQUID_GLASS_SIZE_STEP;
	const filterId = getLiquidGlassFilterId(
		svg,
		`${LIQUID_GLASS_FILTER_ID}-${roundedWidth}x${roundedHeight}r${radius}`,
		roundedWidth,
		roundedHeight,
		radius,
	);

	if (filterId) {
		element.style.setProperty(LIQUID_GLASS_FILTER_VARIABLE, `url(#${filterId})`);

		if (element.matches(".ch-slider__thumb, .ch-switch__thumb")) {
			const lensId = getLiquidGlassFilterId(
				svg,
				filterId + "-lens",
				roundedWidth,
				roundedHeight,
				radius,
			);

			if (lensId) {
				element.style.setProperty("--ch-glass-lens", `url(#${lensId})`);
			}
		}
	}
}

/**
 * 给元素指定折射滤镜并观察它的尺寸变化
 */
function watchLiquidGlassElement(element: HTMLElement): void {
	applyLiquidGlassFilter(element);

	if (liquidGlassResizeObserver) {
		liquidGlassResizeObserver.observe(element);
	}
}

/**
 * 查找根节点及其后代中可能折射的表面，指定滤镜并观察尺寸变化
 */
function scanLiquidGlassElements(root: Element): void {
	const elements: HTMLElement[] = [];

	if (root instanceof HTMLElement && root.matches(LIQUID_GLASS_TARGET_SELECTOR)) {
		elements.push(root);
	}

	for (const element of root.querySelectorAll<HTMLElement>(LIQUID_GLASS_TARGET_SELECTOR)) {
		elements.push(element);
	}

	for (const element of elements) {
		watchLiquidGlassElement(element);
	}
}

/**
 * 在下一帧统一处理新插入的节点，避免逐个节点同步计算样式
 */
function scheduleLiquidGlassScan(root: Element): void {
	pendingLiquidGlassRoots.add(root);

	if (isLiquidGlassScanScheduled) {
		return;
	}

	isLiquidGlassScanScheduled = true;
	const schedule =
		typeof requestAnimationFrame === "function"
			? requestAnimationFrame
			: (callback: () => void) => setTimeout(callback, 0);

	schedule(() => {
		isLiquidGlassScanScheduled = false;
		const roots = Array.from(pendingLiquidGlassRoots);
		pendingLiquidGlassRoots.clear();

		for (const pendingRoot of roots) {
			if (pendingRoot.isConnected) {
				scanLiquidGlassElements(pendingRoot);
			}
		}
	});
}

/**
 * 启动观察器，新插入的表面与尺寸变化的表面自动更新折射滤镜，只启动一次
 */
function startLiquidGlassObservers(): void {
	if (liquidGlassMutationObserver || typeof MutationObserver === "undefined") {
		return;
	}

	if (typeof ResizeObserver !== "undefined") {
		liquidGlassResizeObserver = new ResizeObserver((entries) => {
			for (const entry of entries) {
				applyLiquidGlassFilter(entry.target as HTMLElement);
			}
		});
	}

	liquidGlassMutationObserver = new MutationObserver((records) => {
		for (const record of records) {
			// 类名变化可能让已有元素变成玻璃表面，只检查该元素本身
			if (record.type === "attributes") {
				if (
					record.target instanceof HTMLElement &&
					record.target.matches(LIQUID_GLASS_TARGET_SELECTOR)
				) {
					watchLiquidGlassElement(record.target);
				}

				continue;
			}

			for (const node of record.addedNodes) {
				if (node instanceof Element) {
					scheduleLiquidGlassScan(node);
				}
			}
		}
	});

	liquidGlassMutationObserver.observe(document.body, {
		childList: true,
		subtree: true,
		attributes: true,
		attributeFilter: ["class"],
	});
}

/**
 * 统一记录玻璃表面的指针高光并绑定演示照片平移，普通风格表面跳过
 */
function startLiquidGlassInteractions(): void {
	if (document.documentElement.hasAttribute("data-ch-glass-listening")) {
		return;
	}

	document.documentElement.setAttribute("data-ch-glass-listening", "");
	let dragScene: HTMLElement | null = null;
	let dragPointer = 0;
	let dragStartX = 0;
	let dragStartY = 0;
	let photoStartX = 0;
	let photoStartY = 0;

	const stopPhotoDrag = (): void => {
		dragScene?.removeAttribute("data-glass-dragging");
		dragScene = null;
	};

	document.addEventListener("pointerdown", (event: PointerEvent) => {
		const target = event.target instanceof Element ? event.target : null;
		const scene = target?.closest<HTMLElement>(".demo-glass-scene");

		if (!scene || target?.closest("button, input, [role='tab']")) {
			return;
		}

		dragScene = scene;
		dragPointer = event.pointerId;
		dragStartX = event.clientX;
		dragStartY = event.clientY;
		photoStartX = parseFloat(scene.style.getPropertyValue("--glass-photo-x")) || 0;
		photoStartY = parseFloat(scene.style.getPropertyValue("--glass-photo-y")) || 0;
		scene.setAttribute("data-glass-dragging", "");
		event.preventDefault();
	});

	document.addEventListener(
		"pointermove",
		(event: PointerEvent) => {
			if (dragScene && event.pointerId === dragPointer) {
				const bounds = dragScene.getBoundingClientRect();

				if (
					event.clientX < bounds.left ||
					event.clientX > bounds.right ||
					event.clientY < bounds.top ||
					event.clientY > bounds.bottom
				) {
					stopPhotoDrag();
				} else {
					const photoX = Math.max(
						-LIQUID_GLASS_PHOTO_LIMIT,
						Math.min(LIQUID_GLASS_PHOTO_LIMIT, photoStartX + event.clientX - dragStartX),
					);
					const photoY = Math.max(
						-LIQUID_GLASS_PHOTO_LIMIT,
						Math.min(LIQUID_GLASS_PHOTO_LIMIT, photoStartY + event.clientY - dragStartY),
					);
					dragScene.style.setProperty("--glass-photo-x", `${photoX}px`);
					dragScene.style.setProperty("--glass-photo-y", `${photoY}px`);
				}
			}

			let surface =
				event.target instanceof Element
					? event.target.closest<HTMLElement>(LIQUID_GLASS_TARGET_SELECTOR)
					: null;

			while (surface) {
				if (surface.closest('[data-ch-style="glass"], [data-ch-glass-scope]')) {
					const bounds = surface.getBoundingClientRect();
					surface.style.setProperty("--ch-glass-pointer-x", `${event.clientX - bounds.left}px`);
					surface.style.setProperty("--ch-glass-pointer-y", `${event.clientY - bounds.top}px`);
				}

				surface = surface.parentElement?.closest<HTMLElement>(LIQUID_GLASS_TARGET_SELECTOR) ?? null;
			}
		},
		{
			passive: true,
		},
	);

	document.addEventListener("pointerup", stopPhotoDrag);
	document.addEventListener("pointercancel", stopPhotoDrag);
	window.addEventListener("blur", stopPhotoDrag);

	const glassAnimations = new Set<Animation>();

	const animateSelectedInk = (event: Event): void => {
		const target =
			event.target instanceof Element ? event.target.closest<HTMLElement>(".ch-tab") : null;
		const nav = target?.closest<HTMLElement>(".ch-tabs--pill");
		const ink = nav?.querySelector<HTMLElement>(".ch-tabs__ink");

		if (
			!ink ||
			!nav?.closest('[data-ch-style="glass"], [data-ch-glass-scope]') ||
			document.documentElement.dataset.chMotion === "off" ||
			typeof ink.animate !== "function"
		) {
			return;
		}

		const animation = ink.animate(
			[
				{
					scale: "1 1",
				},

				{
					scale: "1.18 0.88",
					offset: LIQUID_GLASS_MORPH_PEAK,
				},

				{
					scale: "1 1",
				},
			],
			{
				duration: LIQUID_GLASS_MORPH_DURATION * getMotionSpeed(),
				easing: "cubic-bezier(.2,.8,.2,1)",
			},
		);
		glassAnimations.add(animation);
		animation.onfinish = () => {
			glassAnimations.delete(animation);
		};
		animation.oncancel = () => {
			glassAnimations.delete(animation);
		};
	};

	document.addEventListener("click", animateSelectedInk);
	document.addEventListener("keydown", (event: KeyboardEvent) => {
		if (
			event.key === "ArrowLeft" ||
			event.key === "ArrowRight" ||
			event.key === "Home" ||
			event.key === "End"
		) {
			animateSelectedInk(event);
		}
	});

	if (typeof MutationObserver !== "undefined") {
		const motionObserver = new MutationObserver(() => {
			if (document.documentElement.dataset.chMotion === "off") {
				for (const animation of glassAnimations) {
					animation.cancel();
				}
			}
		});
		motionObserver.observe(document.documentElement, {
			attributes: true,
			attributeFilter: ["data-ch-motion"],
		});
	}
}

/**
 * 确保文档中有液态玻璃折射滤镜并为带折射的表面按尺寸指定滤镜，只插入一次，浏览器不支持时跳过并降级为模糊效果
 * @return 是否启用折射
 */
export function ensureLiquidGlassFilter(): boolean {
	if (
		typeof document !== "undefined" &&
		document.body &&
		document.querySelector('[data-ch-style="glass"], [data-ch-glass-scope]')
	) {
		startLiquidGlassInteractions();
	}

	if (typeof document === "undefined" || !document.body || !canUseLiquidGlassRefraction()) {
		return false;
	}

	let svg: Element | null = document.getElementById(LIQUID_GLASS_SVG_ID);

	if (!svg) {
		svg = document.createElementNS(SVG_NAMESPACE, "svg");
		svg.setAttribute("id", LIQUID_GLASS_SVG_ID);
		svg.setAttribute("aria-hidden", "true");
		svg.setAttribute("focusable", "false");
		svg.setAttribute("width", "0");
		svg.setAttribute("height", "0");
		svg.setAttribute(
			"style",
			"position: absolute; width: 0; height: 0; overflow: hidden; pointer-events: none;",
		);
		document.body.appendChild(svg);
	}

	// 默认滤镜沿用原实现的 300×200 尺寸，供尚未测量的元素使用
	if (
		!getLiquidGlassFilterId(
			svg,
			LIQUID_GLASS_FILTER_ID,
			LIQUID_GLASS_DEFAULT_WIDTH,
			LIQUID_GLASS_DEFAULT_HEIGHT,
			LIQUID_GLASS_DEFAULT_RADIUS,
		)
	) {
		// 画布不可用时移除空的滤镜容器，保持未启用折射时文档不变
		svg.remove();

		return false;
	}

	if (
		document.documentElement.dataset.chStyle === "glass" ||
		!document.querySelector("[data-ch-glass-scope]")
	) {
		document.documentElement.setAttribute(LIQUID_GLASS_ROOT_ATTRIBUTE, "");
	}

	for (const scope of document.querySelectorAll("[data-ch-glass-scope]")) {
		scope.setAttribute(LIQUID_GLASS_ROOT_ATTRIBUTE, "");
	}
	startLiquidGlassObservers();
	scanLiquidGlassElements(document.body);

	return true;
}
