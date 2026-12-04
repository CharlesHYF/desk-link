/**
 * 图示画布的指针、滚轮与键盘交互控制：平移缩放、选择、框选、拖动、连线、删除、撤销与原地文字编辑
 * 创建日期：2026-10-14
 * 修改日期：2026-12-04
 */

import { drawEdge, getSidePoint, runRoutePreview } from "./route";
import { applyPortHighlight, getSnappedPort } from "./edgeSnap";
import { applyNetworkJumps } from "./edgeNetwork";

import { createEdgeEditor } from "@/utils/diagram/edgeEdit";

import { buildRectFromPoints, DRAG_THRESHOLD, getIdsInRect, getNudgeOffset, isSameIds, mergeIds, snapToGrid, toggleId } from "@/utils/diagram/edit";
import { buildViewportTransform, clampZoom, fitViewport, getBoundsOfBoxes, toScreenBox, toWorldPoint, ZOOM_STEP, zoomAround } from "@/utils/diagram/viewport";

import type { DiagramBox, DiagramController, DiagramControllerCallbacks, DiagramEdgeDrawing, DiagramPoint, DiagramTextEditorOptions, DiagramViewport, DiagramSide, DiagramRouting } from "@/types";

type GestureKind = "pan" | "drag" | "marquee" | "connect";

interface Gesture {
	kind: GestureKind;
	pointerId: number;
	startClient: DiagramPoint;
	startWorld: DiagramPoint;
	startViewport: DiagramViewport;
	isMoved: boolean;
	isShift: boolean;
	targetId: string | null;
	isEdgeTarget: boolean;
	dragIds: string[];
	origins: Record<string, DiagramPoint>;
	elements: Record<string, Element>;
	offset: DiagramPoint;
	baseSelection: string[];
	currentWorld: DiagramPoint;
	connectTarget: string | null;
	fromPort?: DiagramSide;
	toPort?: DiagramSide;
	routing?: DiagramRouting;
}

interface Pinch {
	startDistance: number;
	startMidpoint: DiagramPoint;
	startViewport: DiagramViewport;
}

const SVG_NAMESPACE = "http://www.w3.org/2000/svg";

const HALF = 2;

const PERCENT = 100;

const WHEEL_ZOOM_SPEED = 0.0025;

const WHEEL_LINE_HEIGHT = 16;

const WHEEL_MOUSE_MIN_DELTA = 40;

const PINCH_POINTERS = 2;

const SELF_LOOP_ROOM = 32;

const EDITOR_MIN_WIDTH = 96;

const EDITOR_MIN_HEIGHT = 32;

const EDITOR_VIEWPORT_PADDING = 8;

const TOOLBAR_GAP = 8;

const PANEL_PAN_DURATION = 220;

const PANEL_PAN_EASING_POWER = 3;

const UI_SELECTOR = "[data-diagram-ui]";

const EDITABLE_TARGET_SELECTOR = "input, textarea, select, [contenteditable=\"true\"]";

/**
 * 读取元素在 data 属性中记录的 id
 */
function readDataId(element: Element | null, attribute: string): string | null {
	if (!element) {
		return null;
	}

	return element.getAttribute(attribute);
}

/**
 * 在根元素内查找带指定 data 属性值的元素
 */
function findByData(root: HTMLElement, attribute: string, id: string): Element | null {
	const escaped = typeof CSS !== "undefined" && CSS.escape ? CSS.escape(id) : id.replace(/["\\]/g, "\\$&");

	return root.querySelector(`[${attribute}="${escaped}"]`);
}

/**
 * 创建画布交互控制器：事件绑定在根元素上，拖动不捕获指针，指针离开根元素即结束
 */
export function createDiagramController(root: HTMLElement, callbacks: DiagramControllerCallbacks): DiagramController {
	let viewport: DiagramViewport = {
		x: 0,
		y: 0,
		zoom: 1,
	};
	let gesture: Gesture | null = null;
	let pinch: Pinch | null = null;
	let closeConnectionMenu: (() => void) | null = null;
	let panelPanFrame = 0;
	let frameId = 0;
	let isFramePending = false;
	let isViewportDirty = false;
	let isDragDirty = false;
	let isMarqueeDirty = false;
	let isConnectDirty = false;
	let editorElement: HTMLTextAreaElement | null = null;
	const touches = new Map<number, DiagramPoint>();

	/**
	 * 读取画布世界坐标所在的分组
	 */
	const getWorld = (): SVGGElement | null => root.querySelector(".ch-diagram__world");

	/**
	 * 获取或创建框选与连线预览所在的覆盖层
	 */
	const getOverlay = (): SVGGElement | null => {
		const world = getWorld();

		if (!world) {
			return null;
		}

		let overlay = world.querySelector<SVGGElement>(":scope > .ch-diagram__overlay");

		if (!overlay) {
			overlay = document.createElementNS(SVG_NAMESPACE, "g");
			overlay.setAttribute("class", "ch-diagram__overlay");
			world.appendChild(overlay);
		}

		return overlay;
	};

	/**
	 * 获取覆盖层中的指定元素，不存在时创建
	 */
	const getOverlayShape = (className: string, tagName: string): SVGElement | null => {
		const overlay = getOverlay();

		if (!overlay) {
			return null;
		}

		let shape = overlay.querySelector<SVGElement>(`.${className}`);

		if (!shape) {
			shape = document.createElementNS(SVG_NAMESPACE, tagName);
			shape.setAttribute("class", className);
			overlay.appendChild(shape);
		}

		return shape;
	};

	/**
	 * 删除覆盖层中的指定元素
	 */
	const removeOverlayShape = (className: string): void => {
		const shape = root.querySelector(`.ch-diagram__overlay > .${className}`);

		if (shape) {
			shape.remove();
		}
	};

	/**
	 * 读取左侧面板预留宽度并限制为画布宽度的一半
	 */
	const getLeftInset = (): number => Math.max(0, Math.min(root.clientWidth / HALF, callbacks.getLeftInset?.() || 0));

	/**
	 * 读取顶部工具条占用的高度，适应画布时让出该区域
	 */
	const getTopInset = (): number => {
		const toolbar = root.querySelector<HTMLElement>("[data-diagram-toolbar]");

		if (!toolbar) {
			return 0;
		}

		return toolbar.offsetTop + toolbar.offsetHeight + TOOLBAR_GAP;
	};

	/**
	 * 读取右下角缩放条占用的高度，适应画布时让出该区域
	 */
	const getBottomInset = (): number => {
		const zoomBar = root.querySelector<HTMLElement>(".ch-diagram__zoom");

		if (!zoomBar) {
			return 0;
		}

		return Math.max(0, root.clientHeight - zoomBar.offsetTop) + TOOLBAR_GAP;
	};

	/**
	 * 把客户端坐标换算为根元素内坐标
	 */
	const toLocalPoint = (clientX: number, clientY: number): DiagramPoint => {
		const rect = root.getBoundingClientRect();

		return {
			x: clientX - rect.left,
			y: clientY - rect.top,
		};
	};

	/**
	 * 把客户端坐标换算为世界坐标
	 */
	const toWorld = (clientX: number, clientY: number): DiagramPoint => toWorldPoint(viewport, toLocalPoint(clientX, clientY));

	const edgeEditor = createEdgeEditor(root, callbacks, toWorld, () => viewport.zoom, applyEdgeDrawing);

	/**
	 * 按当前视口更新浮动菜单等锚定元素的位置
	 */
	const positionAnchors = (): void => {
		if (!callbacks.getAnchorPoint) {
			return;
		}

		for (const element of root.querySelectorAll<HTMLElement>("[data-anchor-id]")) {
			const point = callbacks.getAnchorPoint(element.getAttribute("data-anchor-id") || "");

			if (!point) {
				continue;
			}

			element.style.left = `${point.x * viewport.zoom + viewport.x}px`;
			element.style.top = `${point.y * viewport.zoom + viewport.y}px`;
		}
	};

	/**
	 * 把视口写入画布：世界分组的 transform、点阵背景位置、缩放比例文字与锚定元素
	 */
	const applyViewport = (): void => {
		const world = getWorld();

		if (world) {
			world.setAttribute("transform", buildViewportTransform(viewport));
		}

		root.style.setProperty("--dg-pan-x", `${viewport.x}px`);
		root.style.setProperty("--dg-pan-y", `${viewport.y}px`);
		root.style.setProperty("--dg-zoom", String(viewport.zoom));

		for (const label of root.querySelectorAll("[data-zoom-label]")) {
			label.textContent = `${Math.round(viewport.zoom * PERCENT)}%`;
		}

		positionAnchors();
		edgeEditor.refresh();

		if (callbacks.getEdgeDrawing) {
			applyNetworkJumps(root, callbacks.getEdgeDrawing);
		}

		if (callbacks.onViewportChange) {
			callbacks.onViewportChange(viewport);
		}
	};

	/**
	 * 按当前拖动偏移更新被拖动节点的位置，并通知组件更新相连连线
	 */
	const applyDrag = (): void => {
		if (!gesture || gesture.kind !== "drag") {
			return;
		}

		const offsets: Record<string, DiagramPoint> = {};

		for (const id of gesture.dragIds) {
			const origin = gesture.origins[id];
			const element = gesture.elements[id];

			offsets[id] = gesture.offset;

			if (element) {
				element.setAttribute("transform", `translate(${origin.x + gesture.offset.x} ${origin.y + gesture.offset.y})`);
			}
		}

		if (callbacks.onPreviewMove) {
			runRoutePreview(() => callbacks.onPreviewMove?.(offsets));
		}
	};

	/**
	 * 更新框选矩形
	 */
	const applyMarquee = (): void => {
		if (!gesture || gesture.kind !== "marquee") {
			return;
		}

		const rect = buildRectFromPoints(gesture.startWorld, gesture.currentWorld);
		const shape = getOverlayShape("ch-diagram__marquee", "rect");

		if (!shape) {
			return;
		}

		shape.setAttribute("x", String(rect.x));
		shape.setAttribute("y", String(rect.y));
		shape.setAttribute("width", String(rect.width));
		shape.setAttribute("height", String(rect.height));
	};

	/**
	 * 更新连线预览与目标节点高亮
	 */
	const applyConnect = (): void => {
		if (!gesture || gesture.kind !== "connect" || !gesture.targetId) {
			return;
		}

		const boxes = callbacks.getNodeBoxes();
		const target = getSnappedPort(gesture.currentWorld, boxes, viewport.zoom);
		const source = boxes[gesture.targetId];
		const shape = getOverlayShape("ch-diagram__connector", "path");

		gesture.connectTarget = target?.id || null;
		gesture.toPort = target?.side;
		applyPortHighlight(root, target);

		if (shape && source) {
			let template: DiagramEdgeDrawing | null = null;

			for (const edge of root.querySelectorAll("[data-edge-id]")) {
				template = callbacks.getEdgeDrawing?.(edge.getAttribute("data-edge-id") || "") || null;

				if (template?.routeInput) {
					break;
				}
			}

			const obstacles: DiagramBox[] = [];

			for (const box of Object.values(boxes)) {
				obstacles.push(box);
			}

			gesture.routing = template?.routeInput?.routing || (root.classList.contains("is-sketch") ? "curved" : "orthogonal");
			const drawing = drawEdge({
				...template?.routeInput,
				fromBox: source,
				toBox: target ? boxes[target.id] : { ...gesture.currentWorld, width: 0, height: 0 },
				fromShape: template?.routeInput?.fromShape || "rect",
				toShape: "rect",
				fromPort: gesture.fromPort,
				toPort: target?.side,
				obstacles,
				direction: template?.routeInput?.direction || "TB",
				look: root.classList.contains("is-sketch") ? "sketch" : "formal",
				seed: 1,
				parallelIndex: 0,
				parallelCount: 1,
				ports: null,
				manualWaypoints: undefined,
				controlPoints: undefined,
				waypoints: null,
				isSelfLoop: target?.id === gesture.targetId,
			});

			shape.setAttribute("d", drawing.line);
		}
	};

	/**
	 * 在下一帧统一写入 DOM，避免同一帧内多次更新
	 */
	const flushFrame = (): void => {
		isFramePending = false;

		if (isViewportDirty) {
			isViewportDirty = false;
			applyViewport();
		}

		if (isDragDirty) {
			isDragDirty = false;
			applyDrag();
		}

		if (isMarqueeDirty) {
			isMarqueeDirty = false;
			applyMarquee();
		}

		if (isConnectDirty) {
			isConnectDirty = false;
			applyConnect();
		}
	};

	/**
	 * 请求下一帧写入
	 */
	const requestFlush = (): void => {
		if (isFramePending) {
			return;
		}

		isFramePending = true;
		frameId = requestAnimationFrame(flushFrame);
	};

	/**
	 * 立即写入尚未执行的帧更新
	 */
	const flushNow = (): void => {
		if (!isFramePending) {
			return;
		}

		cancelAnimationFrame(frameId);
		flushFrame();
	};

	/**
	 * 设置视口并在下一帧写入
	 */
	const updateViewport = (next: DiagramViewport): void => {
		viewport = next;
		isViewportDirty = true;
		requestFlush();
	};

	/**
	 * 更新选择，内容相同时不触发
	 */
	const select = (ids: string[]): void => {
		if (isSameIds(ids, callbacks.getSelection())) {
			return;
		}

		callbacks.onSelect(ids);
		edgeEditor.refresh();
	};

	/**
	 * 读取已选中的节点 id，忽略连线等非节点元素
	 */
	const getSelectedNodeIds = (selection: string[]): string[] => {
		const boxes = callbacks.getNodeBoxes();
		const ids: string[] = [];

		for (const id of selection) {
			if (boxes[id]) {
				ids.push(id);
			}
		}

		return ids;
	};

	/**
	 * 开始一次手势
	 */
	const startGesture = (kind: GestureKind, event: PointerEvent, targetId: string | null, isEdgeTarget: boolean): Gesture => {
		const startWorld = toWorld(event.clientX, event.clientY);

		gesture = {
			kind,
			pointerId: event.pointerId,
			startClient: {
				x: event.clientX,
				y: event.clientY,
			},
			startWorld,
			startViewport: viewport,
			isMoved: false,
			isShift: event.shiftKey,
			targetId,
			isEdgeTarget,
			dragIds: [],
			origins: {},
			elements: {},
			offset: {
				x: 0,
				y: 0,
			},
			baseSelection: callbacks.getSelection(),
			currentWorld: startWorld,
			connectTarget: null,
		};

		return gesture;
	};

	/**
	 * 开始拖动节点：记录被拖动节点的起点与元素
	 */
	const startDrag = (event: PointerEvent, nodeId: string): void => {
		const selection = callbacks.getSelection();
		let dragIds = getSelectedNodeIds(selection);

		if (event.shiftKey) {
			dragIds = mergeIds(dragIds, [nodeId]);
		} else if (!selection.includes(nodeId)) {
			select([nodeId]);
			dragIds = [nodeId];
		}

		const current = startGesture("drag", event, nodeId, false);
		const boxes = callbacks.getNodeBoxes();

		for (const id of dragIds) {
			const box = boxes[id];
			const element = findByData(root, "data-node-id", id);

			if (!box) {
				continue;
			}

			current.dragIds.push(id);
			current.origins[id] = {
				x: box.x,
				y: box.y,
			};

			if (element) {
				current.elements[id] = element;
			}
		}
	};

	/**
	 * 处理按下：按目标区分连线、拖动节点、框选与平移
	 */
	const handlePointerDown = (event: PointerEvent): void => {
		const target = event.target as Element | null;

		if (!target || target.closest(UI_SELECTOR) || target.closest(".ch-diagram__editor")) {
			return;
		}

		if (event.pointerType === "touch") {
			touches.set(event.pointerId, {
				x: event.clientX,
				y: event.clientY,
			});

			if (touches.size === PINCH_POINTERS) {
				cancelGesture();
				startPinch();

				return;
			}
		}

		if (event.button !== 0 || gesture) {
			return;
		}

		if (document.activeElement !== root) {
			root.focus({
				preventScroll: true,
			});
		}

		if (edgeEditor.handlePointerDown(event)) {
			return;
		}

		const isEditable = callbacks.isEditable();
		const port = target.closest("[data-port]");
		const nodeId = readDataId(target.closest("[data-node-id]"), "data-node-id");
		const edgeId = readDataId(target.closest("[data-edge-id]"), "data-edge-id");

		event.preventDefault();

		if (port?.closest("[data-reconnect-only]")) {
			return;
		}

		if (isEditable && port && nodeId) {
			const current = startGesture("connect", event, nodeId, false);

			current.fromPort = port.getAttribute("data-port") as DiagramSide;
			const box = callbacks.getNodeBoxes()[nodeId];

			if (box) {
				current.startWorld = getSidePoint(box, "rect", current.fromPort, 0);
			}
			root.classList.add("is-connecting");

			return;
		}

		if (isEditable && nodeId) {
			startDrag(event, nodeId);

			return;
		}

		if (isEditable && event.shiftKey) {
			startGesture("marquee", event, edgeId, Boolean(edgeId));

			return;
		}

		if (isEditable && edgeId) {
			startGesture("pan", event, edgeId, true);

			return;
		}

		startGesture("pan", event, null, false);
	};

	/**
	 * 处理移动：超过 3px 后才视为拖动，按手势类型更新画面
	 */
	const handlePointerMove = (event: PointerEvent): void => {
		if (edgeEditor.handlePointerMove(event)) {
			return;
		}

		if (event.pointerType === "touch" && touches.has(event.pointerId)) {
			touches.set(event.pointerId, {
				x: event.clientX,
				y: event.clientY,
			});

			if (pinch) {
				updatePinch();

				return;
			}
		}

		if (!gesture || gesture.pointerId !== event.pointerId) {
			return;
		}

		const deltaX = event.clientX - gesture.startClient.x;
		const deltaY = event.clientY - gesture.startClient.y;

		if (!gesture.isMoved && Math.hypot(deltaX, deltaY) < DRAG_THRESHOLD) {
			return;
		}

		if (!gesture.isMoved) {
			gesture.isMoved = true;
			root.classList.add(gesture.kind === "pan" ? "is-panning" : "is-dragging");
		}

		gesture.currentWorld = toWorldPoint(gesture.startViewport, toLocalPoint(event.clientX, event.clientY));

		if (gesture.kind === "pan") {
			updateViewport({
				x: gesture.startViewport.x + deltaX,
				y: gesture.startViewport.y + deltaY,
				zoom: gesture.startViewport.zoom,
			});

			return;
		}

		if (gesture.kind === "drag") {
			gesture.offset = {
				x: deltaX / viewport.zoom,
				y: deltaY / viewport.zoom,
			};
			isDragDirty = true;
		} else if (gesture.kind === "marquee") {
			isMarqueeDirty = true;
		} else {
			isConnectDirty = true;
		}

		requestFlush();
	};

	/**
	 * 结束拖动：位置吸附到网格后提交
	 */
	const finishDrag = (current: Gesture): void => {
		if (!current.isMoved) {
			if (current.isShift && current.targetId) {
				select(toggleId(callbacks.getSelection(), current.targetId));
			} else if (current.targetId) {
				select([current.targetId]);
			}

			return;
		}

		const positions: Record<string, DiagramPoint> = {};
		const offsets: Record<string, DiagramPoint> = {};

		for (const id of current.dragIds) {
			const origin = current.origins[id];
			const position = {
				x: snapToGrid(origin.x + current.offset.x),
				y: snapToGrid(origin.y + current.offset.y),
			};

			positions[id] = position;
			offsets[id] = {
				x: position.x - origin.x,
				y: position.y - origin.y,
			};

			current.elements[id]?.setAttribute("transform", `translate(${position.x} ${position.y})`);
		}

		if (callbacks.onPreviewMove) {
			runRoutePreview(() => callbacks.onPreviewMove?.(offsets));
		}

		if (callbacks.onMove) {
			callbacks.onMove(positions, null);
		}
	};

	/**
	 * 结束当前手势并提交结果
	 */
	const finishGesture = (shouldOpenMenu = true): void => {
		const current = gesture;

		if (!current) {
			return;
		}

		flushNow();
		gesture = null;
		root.classList.remove("is-panning", "is-dragging", "is-connecting");

		if (current.kind === "drag") {
			finishDrag(current);

			return;
		}

		if (current.kind === "marquee") {
			removeOverlayShape("ch-diagram__marquee");
			const rect = buildRectFromPoints(current.startWorld, current.currentWorld);
			if (!current.isMoved && current.isEdgeTarget && current.targetId) {
				select(toggleId(callbacks.getSelection(), current.targetId));

				return;
			}

			const ids = current.isMoved ? getIdsInRect(rect, callbacks.getNodeBoxes()) : [];

			select(mergeIds(current.baseSelection, ids));

			return;
		}

		if (current.kind === "connect") {
			removeOverlayShape("ch-diagram__connector");

			if (current.connectTarget) {
				findByData(root, "data-node-id", current.connectTarget)?.classList.remove("is-connect-target");
			}

			applyPortHighlight(root, null);

			if (current.isMoved && current.targetId && callbacks.onConnect) {
				const ports = {
					fromPort: current.fromPort,
					toPort: current.toPort,
					style: { routing: current.routing },
				};

				if (current.connectTarget) {
					callbacks.onConnect(current.targetId, current.connectTarget, ports);
				} else if (shouldOpenMenu && callbacks.mountConnectionMenu) {
					const buttons: HTMLButtonElement[] = [];

					for (const button of root.querySelectorAll<HTMLButtonElement>("[data-diagram-toolbar] button")) {
						const label = button.getAttribute("aria-label") || button.textContent || "";

						if (!button.disabled && label.startsWith("新增") && !label.includes("分组") && !label.includes("泳道")) {
							buttons.push(button);
						}
					}

					if (buttons.length) {
						closeConnectionMenu?.();
						const bounds = root.getBoundingClientRect();
						const screen = { x: current.currentWorld.x * viewport.zoom + viewport.x + bounds.left, y: current.currentWorld.y * viewport.zoom + viewport.y + bounds.top };

						closeConnectionMenu = callbacks.mountConnectionMenu(screen, buttons, (index) => {
							const button = buttons[index];
							let value = button.getAttribute("data-connection-value") || undefined;
							let property = button.getAttribute("data-connection-property") || undefined;

							for (const key of ["shape", "kind", "icon"]) {
								if (button.hasAttribute(`data-add-${key}`)) {
									value = button.getAttribute(`data-add-${key}`) || undefined;
									property = key;
								}
							}

							callbacks.onConnect?.(current.targetId!, "", ports, {
								position: current.currentWorld,
								index,
								value,
								property,
								label: (button.getAttribute("aria-label") || "节点").replace(/^新增/, "").replace(/节点$/, ""),
							});
							closeConnectionMenu?.();
							closeConnectionMenu = null;
						});
					}
				}
			}

			return;
		}

		if (current.isMoved || !callbacks.isEditable()) {
			return;
		}

		if (current.isEdgeTarget && current.targetId) {
			select(current.isShift ? toggleId(callbacks.getSelection(), current.targetId) : [current.targetId]);

			return;
		}

		select([]);
	};

	/**
	 * 取消当前手势：拖动中的节点回到起点，不提交
	 */
	const cancelGesture = (): void => {
		edgeEditor.cancel();
		applyPortHighlight(root, null);
		closeConnectionMenu?.();
		closeConnectionMenu = null;
		const current = gesture;

		if (!current) {
			return;
		}

		flushNow();
		gesture = null;
		applyPortHighlight(root, null);
		root.classList.remove("is-panning", "is-dragging", "is-connecting");
		removeOverlayShape("ch-diagram__marquee");
		removeOverlayShape("ch-diagram__connector");

		if (current.kind !== "drag" || !current.isMoved) {
			return;
		}

		const offsets: Record<string, DiagramPoint> = {};

		for (const id of current.dragIds) {
			const origin = current.origins[id];
			current.elements[id]?.setAttribute("transform", `translate(${origin.x} ${origin.y})`);
			offsets[id] = {
				x: 0,
				y: 0,
			};
		}

		if (callbacks.onPreviewMove) {
			runRoutePreview(() => callbacks.onPreviewMove?.(offsets));
		}
	};

	/**
	 * 处理松开、取消与离开
	 */
	const handlePointerEnd = (event: PointerEvent): void => {
		edgeEditor.handlePointerEnd(event);

		if (event.type === "pointercancel") {
			cancelGesture();

			return;
		}
		if (event.pointerType === "touch") {
			touches.delete(event.pointerId);

			if (pinch && touches.size < PINCH_POINTERS) {
				pinch = null;

				return;
			}
		}

		if (event.type === "pointerleave") {
			touches.clear();
			pinch = null;
			finishGesture(false);

			return;
		}

		if (gesture && gesture.pointerId === event.pointerId) {
			finishGesture();
		}
	};

	/**
	 * 读取两个触点的距离与中点
	 */
	const readTouches = (): { distance: number; midpoint: DiagramPoint } | null => {
		const points: DiagramPoint[] = [];

		for (const point of touches.values()) {
			points.push(point);
		}

		if (points.length < PINCH_POINTERS) {
			return null;
		}

		return {
			distance: Math.hypot(points[1].x - points[0].x, points[1].y - points[0].y),
			midpoint: toLocalPoint((points[0].x + points[1].x) / HALF, (points[0].y + points[1].y) / HALF),
		};
	};

	/**
	 * 开始双指捏合缩放
	 */
	const startPinch = (): void => {
		const state = readTouches();

		if (!state || state.distance <= 0) {
			return;
		}

		pinch = {
			startDistance: state.distance,
			startMidpoint: state.midpoint,
			startViewport: viewport,
		};
	};

	/**
	 * 按双指距离缩放，按中点移动平移
	 */
	const updatePinch = (): void => {
		const state = readTouches();

		if (!state || !pinch) {
			return;
		}

		const zoomed = zoomAround(pinch.startViewport, pinch.startViewport.zoom * state.distance / pinch.startDistance, pinch.startMidpoint);

		updateViewport({
			x: zoomed.x + state.midpoint.x - pinch.startMidpoint.x,
			y: zoomed.y + state.midpoint.y - pinch.startMidpoint.y,
			zoom: zoomed.zoom,
		});
	};

	/**
	 * 处理滚轮：按住 Ctrl 或 Cmd 时以指针为中心缩放，触控板捏合同样带 Ctrl
	 */
	const handleWheel = (event: WheelEvent): void => {
		if ((event.target as Element | null)?.closest(UI_SELECTOR)) {
			return;
		}

		event.preventDefault();

		if (edgeEditor.isBusy() || gesture) {
			return;
		}

		const isMouseWheel = event.deltaMode !== 0 || (event.deltaX === 0 && Number.isInteger(event.deltaY) && Math.abs(event.deltaY) >= WHEEL_MOUSE_MIN_DELTA);

		if (!event.ctrlKey && !event.metaKey && !isMouseWheel) {
			updateViewport({
				x: viewport.x - event.deltaX,
				y: viewport.y - event.deltaY,
				zoom: viewport.zoom,
			});

			return;
		}

		let delta = event.deltaY;

		if (event.deltaMode === 1) {
			delta *= WHEEL_LINE_HEIGHT;
		} else if (event.deltaMode === 2) {
			delta *= root.clientHeight;
		}

		updateViewport(zoomAround(viewport, viewport.zoom * Math.exp(-delta * WHEEL_ZOOM_SPEED), toLocalPoint(event.clientX, event.clientY)));
	};

	/**
	 * 处理方向键：选中节点按网格移动，连续按键合并为一步撤销
	 */
	const nudgeSelection = (event: KeyboardEvent): boolean => {
		const offset = getNudgeOffset(event.key, event.shiftKey);

		if (!offset || !callbacks.onMove) {
			return false;
		}

		const ids = getSelectedNodeIds(callbacks.getSelection());

		if (!ids.length) {
			return false;
		}

		const boxes = callbacks.getNodeBoxes();
		const positions: Record<string, DiagramPoint> = {};

		for (const id of ids) {
			positions[id] = {
				x: boxes[id].x + offset.x,
				y: boxes[id].y + offset.y,
			};
		}

		callbacks.onMove(positions, `nudge:${ids.join(",")}`);

		return true;
	};

	/**
	 * 处理键盘快捷键，文字编辑中的按键不处理
	 */
	const handleKeyDown = (event: KeyboardEvent): void => {
		const target = event.target as Element | null;

		if (target && target.closest(EDITABLE_TARGET_SELECTOR)) {
			return;
		}

		if (!callbacks.isEditable()) {
			return;
		}

		const key = event.key.toLowerCase();
		const isModified = event.ctrlKey || event.metaKey;

		if (isModified && key === "z") {
			event.preventDefault();

			if (event.shiftKey) {
				callbacks.onRedo?.();
			} else {
				callbacks.onUndo?.();
			}

			return;
		}

		if (isModified && key === "y") {
			event.preventDefault();
			callbacks.onRedo?.();

			return;
		}

		if (isModified && key === "a" && callbacks.getAllIds) {
			event.preventDefault();
			select(callbacks.getAllIds());

			return;
		}

		if (isModified && key === "d" && callbacks.onDuplicate) {
			event.preventDefault();

			if (callbacks.getSelection().length) {
				callbacks.onDuplicate(callbacks.getSelection());
			}

			return;
		}

		if (isModified && key === "c" && callbacks.onCopy && callbacks.getSelection().length) {
			callbacks.onCopy(callbacks.getSelection());

			return;
		}

		if (isModified && key === "v" && callbacks.onPaste) {
			event.preventDefault();
			callbacks.onPaste();

			return;
		}

		if (isModified || event.altKey) {
			return;
		}

		const selection = callbacks.getSelection();

		if ((event.key === "Delete" || event.key === "Backspace") && selection.length && callbacks.onDelete) {
			event.preventDefault();
			callbacks.onDelete(selection);

			return;
		}

		if (event.key === "Escape" && selection.length) {
			event.preventDefault();
			select([]);

			return;
		}

		if (nudgeSelection(event)) {
			event.preventDefault();
		}
	};

	/**
	 * 处理双击：进入文字编辑
	 */
	const handleDoubleClick = (event: MouseEvent): void => {
		if (edgeEditor.handleDoubleClick(event)) {
			return;
		}

		const target = event.target as Element | null;

		if (!target || !callbacks.isEditable() || !callbacks.onEditText || target.closest(UI_SELECTOR)) {
			return;
		}

		const textId = readDataId(target.closest("[data-text-id]"), "data-text-id");

		if (!textId) {
			return;
		}

		event.preventDefault();
		callbacks.onEditText(textId);
	};

	/**
	 * 处理缩放工具条按钮
	 */
	const handleClick = (event: MouseEvent): void => {
		const button = (event.target as Element | null)?.closest("[data-zoom]");

		if (!button || !root.contains(button)) {
			return;
		}

		const action = button.getAttribute("data-zoom");

		if (action === "in") {
			controller.zoomBy(ZOOM_STEP);
		} else if (action === "out") {
			controller.zoomBy(1 / ZOOM_STEP);
		} else if (action === "fit") {
			controller.fit();
		}
	};

	/**
	 * 记录当前打开的文字编辑框，供 isBusy 判断
	 */
	const handleEditorOpen = (event: Event): void => {
		editorElement = (event as CustomEvent<HTMLTextAreaElement>).detail;
	};

	const handleEdgeHover = (event: PointerEvent): void => {
		if (gesture || edgeEditor.isBusy()) {
			return;
		}

		const target = event.target as Element | null;
		const edge = target?.closest("[data-edge-id]");
		const drawing = callbacks.getEdgeDrawing?.(edge?.getAttribute("data-edge-id") || "");
		const input = drawing?.routeInput;

		for (const node of root.querySelectorAll("[data-node-id]")) {
			const id = node.getAttribute("data-node-id") || "";
			const box = callbacks.getNodeBoxes()[id];
			const isEndpoint = Boolean(input && box && ((box.x === input.fromBox.x && box.y === input.fromBox.y) || (box.x === input.toBox.x && box.y === input.toBox.y)));

			node.classList.toggle("is-edge-hover", event.type === "pointerover" && isEndpoint);
		}
	};

	const cancelPanelPan = (): void => {
		cancelAnimationFrame(panelPanFrame);
	};

	const handlePanelPan = (event: Event): void => {
		if (!getWorld()) {
			return;
		}

		event.preventDefault();
		cancelPanelPan();
		const offset = (event as CustomEvent<DiagramPoint>).detail;
		const origin = { ...viewport };
		const speed = parseFloat(
			getComputedStyle(document.documentElement).getPropertyValue("--ch-speed"),
		);
		const isMotionOff =
			document.documentElement.getAttribute("data-ch-motion") === "off" || speed === 0;
		const duration = isMotionOff ? 0 : PANEL_PAN_DURATION * (Number.isFinite(speed) ? speed : 1);
		const startedAt = performance.now();
		const advancePan = (now: number): void => {
			const progress = duration <= 0 ? 1 : Math.min(1, (now - startedAt) / duration);
			const eased = 1 - (1 - progress) ** PANEL_PAN_EASING_POWER;

			viewport = {
				x: origin.x + offset.x * eased,
				y: origin.y + offset.y * eased,
				zoom: origin.zoom,
			};
			applyViewport();

			if (progress < 1) {
				panelPanFrame = requestAnimationFrame(advancePan);
			}
		};

		advancePan(startedAt);
	};

	root.addEventListener("ch:diagram-panel-pan", handlePanelPan);
	root.addEventListener("ch:diagram-panel-cancel", cancelPanelPan);
	root.addEventListener("pointerdown", cancelPanelPan);
	root.addEventListener("wheel", cancelPanelPan);

	root.addEventListener("pointerover", handleEdgeHover);
	root.addEventListener("pointerout", handleEdgeHover);
	root.addEventListener("pointerdown", handlePointerDown);
	root.addEventListener("pointermove", handlePointerMove);
	root.addEventListener("pointerup", handlePointerEnd);
	root.addEventListener("pointercancel", handlePointerEnd);
	root.addEventListener("pointerleave", handlePointerEnd);
	root.addEventListener("wheel", handleWheel, {
		passive: false,
	});
	root.addEventListener("keydown", handleKeyDown);
	root.addEventListener("dblclick", handleDoubleClick);
	root.addEventListener("click", handleClick);

	const controller: DiagramController = {
		getViewport(): DiagramViewport {
			return viewport;
		},

		setViewport(next: DiagramViewport): void {
			viewport = {
				x: next.x,
				y: next.y,
				zoom: clampZoom(next.zoom),
			};
			applyViewport();
		},

		applyViewport(): void {
			applyViewport();
		},

		zoomBy(factor: number): void {
			const inset = getTopInset();
			const center = {
				x: getLeftInset() + (root.clientWidth - getLeftInset()) / HALF,
				y: inset + (root.clientHeight - inset) / HALF,
			};

			viewport = zoomAround(viewport, viewport.zoom * factor, center);
			applyViewport();
		},

		fit(): void {
			const boxes: DiagramBox[] = [];
			const nodeBoxes = callbacks.getNodeBoxes();

			for (const id of Object.keys(nodeBoxes)) {
				boxes.push(nodeBoxes[id]);
			}

			const bounds = getBoundsOfBoxes(boxes);
			const inset = getTopInset();

			if (bounds) {
				bounds.y -= SELF_LOOP_ROOM;
				bounds.width += SELF_LOOP_ROOM;
				bounds.height += SELF_LOOP_ROOM;
			}

			let fitted = fitViewport(bounds, root.clientWidth - getLeftInset(), root.clientHeight - inset);
			const zoomBar = root.querySelector<HTMLElement>(".ch-diagram__zoom");

			if (bounds && zoomBar && (bounds.x + bounds.width) * fitted.zoom + fitted.x + getLeftInset() > zoomBar.offsetLeft) {
				fitted = fitViewport(bounds, root.clientWidth - getLeftInset(), root.clientHeight - inset - getBottomInset());
			}

			viewport = {
				x: fitted.x + getLeftInset(),
				y: fitted.y + inset,
				zoom: fitted.zoom,
			};
			applyViewport();
		},

		getWorldCenter(): DiagramPoint {
			const inset = getTopInset();

			return toWorldPoint(viewport, {
				x: getLeftInset() + (root.clientWidth - getLeftInset()) / HALF,
				y: inset + (root.clientHeight - inset) / HALF,
			});
		},

		getScreenBox(box: DiagramBox): DiagramBox {
			return toScreenBox(viewport, box);
		},

		isBusy(): boolean {
			return edgeEditor.isBusy() || Boolean(gesture && gesture.isMoved) || Boolean(editorElement && editorElement.isConnected);
		},

		destroy(): void {
			cancelPanelPan();
			root.removeEventListener("ch:diagram-panel-pan", handlePanelPan);
			root.removeEventListener("ch:diagram-panel-cancel", cancelPanelPan);
			root.removeEventListener("pointerdown", cancelPanelPan);
			root.removeEventListener("wheel", cancelPanelPan);
			closeConnectionMenu?.();
			edgeEditor.destroy();
			cancelGesture();
			cancelAnimationFrame(frameId);
			root.removeEventListener("pointerover", handleEdgeHover);
			root.removeEventListener("pointerout", handleEdgeHover);
			root.removeEventListener("pointerdown", handlePointerDown);
			root.removeEventListener("pointermove", handlePointerMove);
			root.removeEventListener("pointerup", handlePointerEnd);
			root.removeEventListener("pointercancel", handlePointerEnd);
			root.removeEventListener("pointerleave", handlePointerEnd);
			root.removeEventListener("wheel", handleWheel);
			root.removeEventListener("keydown", handleKeyDown);
			root.removeEventListener("dblclick", handleDoubleClick);
			root.removeEventListener("click", handleClick);
			root.removeEventListener("ch:diagram-editor", handleEditorOpen);

			if (editorElement) {
				editorElement.remove();
				editorElement = null;
			}
		},
	};

	root.addEventListener("ch:diagram-editor", handleEditorOpen);

	return controller;
}

/**
 * 在画布上方叠加文字输入框：Enter 确认，Shift+Enter 换行，Esc 取消，失焦确认；返回关闭函数
 */
export function openTextEditor(root: HTMLElement, controller: DiagramController, options: DiagramTextEditorOptions): () => void {
	const existing = root.querySelector(".ch-diagram__editor");

	if (existing) {
		(existing as HTMLTextAreaElement).blur();
	}

	let screenBox = controller.getScreenBox(options.box);
	const viewport = controller.getViewport();
	const zoom = viewport.zoom;
	const desiredWidth = Math.max(EDITOR_MIN_WIDTH, screenBox.width);
	const desiredHeight = Math.max(EDITOR_MIN_HEIGHT, screenBox.height);
	const width = root.clientWidth > 0 ? Math.min(desiredWidth, root.clientWidth) : desiredWidth;
	const height = root.clientHeight > 0 ? Math.min(desiredHeight, root.clientHeight) : desiredHeight;
	const left = screenBox.x + (screenBox.width - width) / HALF;
	const top = screenBox.y + (screenBox.height - height) / HALF;
	let offsetX = 0;
	let offsetY = 0;

	if (root.clientWidth > 0) {
		const padding = root.clientWidth - width >= EDITOR_VIEWPORT_PADDING * HALF ? EDITOR_VIEWPORT_PADDING : 0;

		offsetX = Math.max(padding, Math.min(root.clientWidth - width - padding, left)) - left;
	}

	if (root.clientHeight > 0) {
		const padding = root.clientHeight - height >= EDITOR_VIEWPORT_PADDING * HALF ? EDITOR_VIEWPORT_PADDING : 0;

		offsetY = Math.max(padding, Math.min(root.clientHeight - height - padding, top)) - top;
	}

	if (offsetX || offsetY) {
		controller.setViewport({
			x: viewport.x + offsetX,
			y: viewport.y + offsetY,
			zoom,
		});
		screenBox = controller.getScreenBox(options.box);
	}
	const editor = document.createElement("textarea");
	let isClosed = false;

	editor.className = options.isSketch ? "ch-diagram__editor is-sketch" : "ch-diagram__editor";
	editor.value = options.value;
	editor.rows = 1;
	editor.setAttribute("aria-label", "编辑文字");
	editor.style.left = `${screenBox.x + (screenBox.width - width) / HALF}px`;
	editor.style.top = `${screenBox.y + (screenBox.height - height) / HALF}px`;
	editor.style.width = `${width}px`;
	editor.style.height = `${height}px`;
	editor.style.fontSize = `${options.fontSize * zoom}px`;

	/**
	 * 关闭输入框并把焦点还给画布
	 */
	const close = (): void => {
		if (isClosed) {
			return;
		}

		isClosed = true;
		editor.remove();
		root.focus({
			preventScroll: true,
		});
	};

	editor.addEventListener("keydown", (event: KeyboardEvent) => {
		event.stopPropagation();

		if (event.isComposing) {
			return;
		}

		if (event.key === "Enter" && !event.shiftKey) {
			event.preventDefault();
			const value = editor.value;

			close();
			options.onCommit(value);

			return;
		}

		if (event.key === "Escape") {
			event.preventDefault();
			close();
			options.onCancel?.();
		}
	});
	editor.addEventListener("blur", () => {
		if (isClosed) {
			return;
		}

		const value = editor.value;

		close();
		options.onCommit(value);
	});
	editor.addEventListener("pointerdown", (event: PointerEvent) => {
		event.stopPropagation();
	});
	root.appendChild(editor);
	root.dispatchEvent(new CustomEvent("ch:diagram-editor", {
		detail: editor,
	}));
	editor.focus({
		preventScroll: true,
	});
	editor.select();

	return close;
}

/**
 * 把连线绘制结果写入连线元素：data-part 为 line、head、hit 的路径与 label 分组位置
 */
export function applyEdgeDrawing(element: Element, drawing: DiagramEdgeDrawing): void {
	for (const part of element.querySelectorAll("[data-part]")) {
		const name = part.getAttribute("data-part");

		if (name === "line") {
			part.setAttribute("d", drawing.line);
		} else if (name === "head") {
			part.setAttribute("d", drawing.head);
		} else if (name === "head-fill") {
			part.setAttribute("d", drawing.headFill);
		} else if (name === "hit") {
			part.setAttribute("d", drawing.hit);
		} else if (name === "label") {
			part.setAttribute("transform", `translate(${drawing.labelPoint.x} ${drawing.labelPoint.y})`);
		}
	}
}

/**
 * 在根元素内查找连线元素
 */
export function findEdgeElement(root: HTMLElement, id: string): Element | null {
	return findByData(root, "data-edge-id", id);
}
