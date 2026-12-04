/**
 * 管理连线控制点、端点改接、线段与标签拖动及手动路线提交
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */
import { DRAG_THRESHOLD } from "@/utils/diagram/edit";
import { drawEdge } from "@/utils/diagram/route";
import { applyPortHighlight, getSnappedPort, getAlignedEdgeCoordinate } from "./edgeSnap";

import type {
	DiagramControllerCallbacks,
	DiagramEdgeChange,
	DiagramEdgeDrawing,
	DiagramPoint,
} from "@/types";

interface EdgeGesture {
	id: string;
	pointerId: number;
	kind: string;
	index: number;
	start: DiagramPoint;
	client: DiagramPoint;
	drawing: DiagramEdgeDrawing;
	change: DiagramEdgeChange;
	isMoved: boolean;
	targetId: string | null;
	targetPort?: DiagramEdgeChange["fromPort"];
	labelTransform: string | null;
	isLabelHandle: boolean;
}

const SVG_NAMESPACE = "http://www.w3.org/2000/svg";
const HALF = 2;
const HANDLE_RADIUS = 4;
const HANDLE_HIT_SIZE = 8;
const CONTROL_REACH = 60;
const MIN_CONTROL_SEGMENT_LENGTH = 24;
const LABEL_HANDLE_GAP = 4;
const QUARTER = 4;
const CONTROL_SEGMENT_RATIOS = [
	1 / HALF,

	1 / QUARTER,

	1 - 1 / QUARTER,
];
const LABEL_DEFAULT_OFFSET = 0.5;

/**
 * 将终点手柄移至箭头尖端前方，避免覆盖箭头
 */
function getEndHandlePoint(points: DiagramPoint[], zoom: number): DiagramPoint {
	const end = points[points.length - 1];
	const before = points[points.length - HALF];
	const length = Math.hypot(end.x - before.x, end.y - before.y) || 1;
	const distance = HANDLE_HIT_SIZE / zoom;

	return {
		x: end.x + ((end.x - before.x) / length) * distance,
		y: end.y + ((end.y - before.y) / length) * distance,
	};
}

/**
 * 将连线修改应用到新数组，改接实体时清除原字段引用
 */
export function applyEdgeChangeToItems<
	TEdge extends { id: string; from: string; to: string; fromField?: string; toField?: string },
>(edges: TEdge[], id: string, change: DiagramEdgeChange): TEdge[] {
	const result: TEdge[] = [];

	for (const edge of edges) {
		if (edge.id !== id) {
			result.push(edge);
			continue;
		}

		const next = {
			...edge,
			...change,
		};

		if (change.from !== undefined && change.from !== edge.from) {
			delete next.fromField;
		}

		if (change.to !== undefined && change.to !== edge.to) {
			delete next.toField;
		}

		if (change.controlPoints) {
			delete (next as TEdge & { waypoints?: DiagramPoint[] }).waypoints;
		}

		result.push(next);
	}

	return result;
}

/**
 * 计算指针在折线上最近点的长度比例
 */
export function getEdgeLabelOffset(points: DiagramPoint[], point: DiagramPoint): number {
	let closestDistance = Infinity;
	let closestLength = 0;
	let lengthBefore = 0;

	for (let index = 1; index < points.length; index++) {
		const start = points[index - 1];
		const end = points[index];
		const deltaX = end.x - start.x;
		const deltaY = end.y - start.y;
		const squared = deltaX * deltaX + deltaY * deltaY;
		const ratio = squared
			? Math.max(
					0,
					Math.min(1, ((point.x - start.x) * deltaX + (point.y - start.y) * deltaY) / squared),
				)
			: 0;
		const distance = Math.hypot(
			point.x - start.x - deltaX * ratio,
			point.y - start.y - deltaY * ratio,
		);
		const length = Math.sqrt(squared);

		if (distance < closestDistance) {
			closestDistance = distance;
			closestLength = lengthBefore + length * ratio;
		}

		lengthBefore += length;
	}

	return lengthBefore ? closestLength / lengthBefore : LABEL_DEFAULT_OFFSET;
}

/**
 * 平移正交线段，首尾段增加连接拐点以保留节点端点
 */
export function buildShiftedEdgePoints(
	points: DiagramPoint[],
	index: number,
	offset: DiagramPoint,
): DiagramPoint[] {
	const result: DiagramPoint[] = [];

	for (const point of points) {
		result.push({ ...point });
	}

	const start = result[index];
	const end = result[index + 1];
	const isHorizontal = start.y === end.y;
	const shiftedStart = {
		x: start.x + (isHorizontal ? 0 : offset.x),
		y: start.y + (isHorizontal ? offset.y : 0),
	};
	const shiftedEnd = {
		x: end.x + (isHorizontal ? 0 : offset.x),
		y: end.y + (isHorizontal ? offset.y : 0),
	};

	result[index] = shiftedStart;
	result[index + 1] = shiftedEnd;

	if (index === 0) {
		result.unshift(points[0]);
	}

	if (index + 1 === points.length - 1) {
		result.push(points[points.length - 1]);
	}

	return result.slice(1, -1);
}

/**
 * 接入控制器的连线编辑，预览只写入当前连线与公共覆盖层
 */
export function createEdgeEditor(
	root: HTMLElement,
	callbacks: DiagramControllerCallbacks,
	toWorld: (clientX: number, clientY: number) => DiagramPoint,
	getZoom: () => number,
	applyDrawing: (element: Element, drawing: DiagramEdgeDrawing) => void,
) {
	let gesture: EdgeGesture | null = null;

	const findEdge = (id: string): Element | null => {
		for (const element of root.querySelectorAll("[data-edge-id]")) {
			if (element.getAttribute("data-edge-id") === id) {
				return element;
			}
		}

		return null;
	};

	const clearHighlight = (): void => {
		applyPortHighlight(root, null);
		root.querySelector(".ch-diagram__edge-guide")?.remove();
	};

	const refresh = (): void => {
		if (gesture) {
			return;
		}

		root.querySelector(".ch-diagram__edge-controls")?.remove();
		root.classList.remove("has-edge-controls");

		if (!callbacks.isEditable() || !callbacks.getEdgeDrawing || !callbacks.onEdgeChange) {
			return;
		}

		const world = root.querySelector(".ch-diagram__world");
		const group = document.createElementNS(SVG_NAMESPACE, "g");

		group.setAttribute("class", "ch-diagram__edge-controls");
		world?.appendChild(group);

		const addHandle = (id: string, kind: string, index: number, point: DiagramPoint): void => {
			const circle = document.createElementNS(SVG_NAMESPACE, kind === "segment" ? "ellipse" : "circle");

			circle.setAttribute("class", `ch-diagram__edge-control is-${kind}`);
			circle.setAttribute("data-edge-control", kind);
			circle.setAttribute("data-control-edge", id);
			circle.setAttribute("data-control-index", String(index));
			circle.setAttribute("cx", String(point.x));
			circle.setAttribute("cy", String(point.y));
			circle.setAttribute("r", String(HANDLE_RADIUS / getZoom()));
			if (kind === "segment") {
				const points = callbacks.getEdgeDrawing?.(id)?.points || [];
				const isHorizontal = points[index]?.y === points[index + 1]?.y;

				circle.setAttribute("rx", String((isHorizontal ? HALF : HANDLE_RADIUS) / getZoom()));
				circle.setAttribute("ry", String((isHorizontal ? HANDLE_RADIUS : HALF) / getZoom()));
			}

			circle.setAttribute("stroke-width", String(HALF));
			circle.style.setProperty("--dg-handle-zoom", String(getZoom()));
			group.appendChild(circle);
			const hit = document.createElementNS(SVG_NAMESPACE, "circle");

			for (const attribute of circle.attributes) {
				hit.setAttribute(attribute.name, attribute.value);
			}

			hit.removeAttribute("data-edge-control");
			hit.setAttribute("data-edge-control-hit", kind);
			hit.setAttribute("class", "ch-diagram__edge-control-hit");
			hit.setAttribute("r", String(HANDLE_HIT_SIZE / getZoom()));
			group.insertBefore(hit, circle);
		};

		for (const id of callbacks.getSelection()) {
			const drawing = callbacks.getEdgeDrawing(id);

			if (!drawing?.routeInput || drawing.points.length < HALF) {
				continue;
			}

			const points = drawing.controlPoints || drawing.points;
			const lastIndex = points.length - 1;
			const input = drawing.routeInput;
			const routing = input.routing || (input.look === "sketch" ? "curved" : "orthogonal");

			root.classList.add("has-edge-controls");

			if (drawing.canReconnectFrom !== false) {
				addHandle(id, "from", 0, points[0]);
			}

			if (drawing.canReconnectTo !== false) {
				addHandle(id, "to", lastIndex, getEndHandlePoint(drawing.points, getZoom()));
			}

			const label = findEdge(id)?.querySelector('[data-part="label"]');
			const labelRect = label?.querySelector("rect");
			const translation = /translate\(([-\d.]+)[ ,]+([-\d.]+)\)/.exec(label?.getAttribute("transform") || "");
			const labelX = Number(translation?.[1] ?? drawing.labelPoint.x);
			const labelY = Number(translation?.[2] ?? drawing.labelPoint.y);
			const radius = HANDLE_RADIUS / getZoom();
			const labelBox = labelRect
				? {
				x: labelX + Number(labelRect.getAttribute("x")),
				y: labelY + Number(labelRect.getAttribute("y")),
				width: Number(labelRect.getAttribute("width")),
				height: Number(labelRect.getAttribute("height")),
				}
				: null;
			const canShowHandle = (point: DiagramPoint): boolean => {
				if (
					Math.hypot(point.x - points[0].x, point.y - points[0].y) < radius * HALF ||
					Math.hypot(point.x - points[lastIndex].x, point.y - points[lastIndex].y) < radius * HALF
				) {
					return false;
				}

				return (
					!labelBox ||
					point.x + radius < labelBox.x ||
					point.x - radius > labelBox.x + labelBox.width ||
					point.y + radius < labelBox.y ||
					point.y - radius > labelBox.y + labelBox.height
				);
			};

			if (labelBox) {
				addHandle(id, "label", 0, {
					x: labelBox.x + labelBox.width + LABEL_HANDLE_GAP / getZoom() + radius,
					y: labelBox.y - LABEL_HANDLE_GAP / getZoom() - radius,
				});
			}

			if (routing === "curved") {
				const start = drawing.points[0];
				const end = drawing.points[drawing.points.length - 1];
				const controls = drawing.bezierControls || [
					{ x: start.x + CONTROL_REACH, y: start.y },

					{ x: end.x - CONTROL_REACH, y: end.y },
				];

				for (const [index, point] of controls.entries()) {
					const anchor = index === 0 ? start : end;
					const guide = document.createElementNS(SVG_NAMESPACE, "path");

					guide.setAttribute("class", "ch-diagram__bezier-guide");
					guide.setAttribute("data-bezier-guide", String(index));
					guide.setAttribute("d", `M${anchor.x} ${anchor.y}L${point.x} ${point.y}`);
					group.appendChild(guide);
					addHandle(id, "bezier", index, point);
				}

				continue;
			}

			for (let index = 0; index < lastIndex; index++) {
				const start = points[index];
				const end = points[index + 1];

				if (Math.hypot(end.x - start.x, end.y - start.y) * getZoom() < MIN_CONTROL_SEGMENT_LENGTH) {
					continue;
				}

				for (const ratio of CONTROL_SEGMENT_RATIOS) {
					const point = {
						x: start.x + (end.x - start.x) * ratio,
						y: start.y + (end.y - start.y) * ratio,
					};

					if (canShowHandle(point)) {
						addHandle(id, "segment", index, point);
						break;
					}
				}
			}

			if (routing !== "orthogonal") {
				for (const [index, point] of (input.manualWaypoints || []).entries()) {
					if (canShowHandle(point)) {
						addHandle(id, "waypoint", index, point);
					}
				}
			}
		}
	};

	const handlePointerDown = (event: PointerEvent): boolean => {
		const target = event.target as Element | null;
		const handle = target?.closest("[data-edge-control], [data-edge-control-hit]");
		const label = target?.closest("[data-part='label']");
		const id =
			handle?.getAttribute("data-control-edge") ||
			label?.closest("[data-edge-id]")?.getAttribute("data-edge-id");

		if (
			event.button !== 0 ||
			!callbacks.isEditable() ||
			!callbacks.onEdgeChange ||
			!id ||
			(!handle && !callbacks.getSelection().includes(id))
		) {
			return false;
		}

		const drawing = callbacks.getEdgeDrawing?.(id);

		if (!drawing?.routeInput) {
			return false;
		}

		event.preventDefault();
		gesture = {
			id,
			pointerId: event.pointerId,
			kind: handle?.getAttribute("data-edge-control") || handle?.getAttribute("data-edge-control-hit") || "label",
			isLabelHandle: handle?.getAttribute("data-edge-control") === "label",
			index: Number(handle?.getAttribute("data-control-index") || 0),
			start: toWorld(event.clientX, event.clientY),
			client: { x: event.clientX, y: event.clientY },
			drawing,
			change: {},
			isMoved: false,
			targetId: null,
			labelTransform:
				findEdge(id)?.querySelector("[data-part=label]")?.getAttribute("transform") || null,
		};

		return true;
	};

	const handlePointerMove = (event: PointerEvent): boolean => {
		if (!gesture || gesture.pointerId !== event.pointerId) {
			return false;
		}

		const current = gesture;

		if (
			!current.isMoved &&
			Math.hypot(event.clientX - current.client.x, event.clientY - current.client.y) <
				DRAG_THRESHOLD
		) {
			return true;
		}

		current.isMoved = true;
		root.classList.add("is-dragging");
		const point = toWorld(event.clientX, event.clientY);
		const input = current.drawing.routeInput!;
		const routing = input.routing || (input.look === "sketch" ? "curved" : "orthogonal");
		const nextInput = { ...input };

		if (current.kind === "from" || current.kind === "to") {
			clearHighlight();
			const boxes = callbacks.getEdgeNodeBoxes?.(current.id, current.kind) || callbacks.getNodeBoxes();
			const target = getSnappedPort(point, boxes, getZoom());
			const targetId = target?.id || null;

			current.targetId = targetId;
			current.targetPort = target?.side;
			applyPortHighlight(root, target);

			if (current.kind === "from") {
				nextInput.fromPort = target?.side;
			} else {
				nextInput.toPort = target?.side;
			}

			const box = targetId ? boxes[targetId] : { x: point.x, y: point.y, width: 0, height: 0 };

			if (current.kind === "from") {
				nextInput.fromBox = box;
			} else {
				nextInput.toBox = box;
			}

			nextInput.ports = null;
			nextInput.isSelfLoop = false;
		} else if (current.kind === "bezier") {
			const start = current.drawing.points[0];
			const end = current.drawing.points[current.drawing.points.length - 1];
			const controls = [...(current.drawing.bezierControls || [
				{ x: start.x + CONTROL_REACH, y: start.y },

				{ x: end.x - CONTROL_REACH, y: end.y },
			])];

			controls[current.index] = point;
			current.change = { controlPoints: controls };
			nextInput.controlPoints = controls;
			nextInput.manualWaypoints = undefined;
		} else if (current.kind === "label") {
			const translation = /translate\(([-\d.]+)[ ,]+([-\d.]+)\)/.exec(current.labelTransform || "");
			const anchor = {
				x: Number(translation?.[1] ?? current.drawing.labelPoint.x),
				y: Number(translation?.[2] ?? current.drawing.labelPoint.y),
			};
			const labelPoint = current.isLabelHandle
				? {
					x: anchor.x + point.x - current.start.x,
					y: anchor.y + point.y - current.start.y,
				}
				: point;

			current.change = {
				labelOffset: getEdgeLabelOffset(current.drawing.points, labelPoint),
			};
			nextInput.labelOffset = current.change.labelOffset;
		} else {
			let waypoints: DiagramPoint[];

			if (routing === "orthogonal") {
				const segmentStart = current.drawing.points[current.index];
				const segmentEnd = current.drawing.points[current.index + 1];
				const axis = segmentStart.y === segmentEnd.y ? "y" : "x";
				const routes: DiagramPoint[][] = [];

				for (const element of root.querySelectorAll("[data-edge-id]")) {
					const id = element.getAttribute("data-edge-id") || "";
					const other = id !== current.id ? callbacks.getEdgeDrawing?.(id) : null;

					if (other) {
						routes.push(other.points);
					}
				}

				const aligned = getAlignedEdgeCoordinate(segmentStart[axis] + point[axis] - current.start[axis], axis, callbacks.getNodeBoxes(), routes, getZoom());

				root.querySelector(".ch-diagram__edge-guide")?.remove();

				if (aligned.isSnapped) {
					const guide = document.createElementNS(SVG_NAMESPACE, "path");
					const extent = CONTROL_REACH * CONTROL_REACH;

					guide.setAttribute("class", "ch-diagram__edge-guide");
					guide.setAttribute("data-diagram-export-exclude", "");
					guide.setAttribute("d", axis === "x" ? `M${aligned.value} ${-extent}V${extent}` : `M${-extent} ${aligned.value}H${extent}`);
					root.querySelector(".ch-diagram__world")?.appendChild(guide);
				}

				point[axis] = current.start[axis] + aligned.value - segmentStart[axis];
				waypoints = buildShiftedEdgePoints(current.drawing.points, current.index, {
					x: point.x - current.start.x,
					y: point.y - current.start.y,
				});
			} else {
				waypoints = [...(input.manualWaypoints || [])];

				if (current.kind === "waypoint") {
					waypoints[current.index] = point;
				} else {
					waypoints.splice(current.index, 0, point);
				}
			}

			current.change = { waypoints };
			nextInput.manualWaypoints = waypoints;
		}

		let drawing = drawEdge(nextInput);

		if (current.drawing.decorate) {
			drawing = current.drawing.decorate(drawing);
		}

		for (const control of root.querySelectorAll("[data-edge-control], [data-edge-control-hit]")) {
			if (control.getAttribute("data-control-edge") !== current.id) {
				continue;
			}

			const kind = control.getAttribute("data-edge-control") || control.getAttribute("data-edge-control-hit");
			let position: DiagramPoint | null = null;

			if (kind === "from") {
				position = drawing.points[0];
			} else if (kind === "to") {
				position = getEndHandlePoint(drawing.points, getZoom());
			} else if (
				kind === current.kind &&
				Number(control.getAttribute("data-control-index")) === current.index
			) {
				position = point;

				if (routing === "orthogonal" && current.kind !== "label") {
					const start = current.drawing.points[current.index];
					const end = current.drawing.points[current.index + 1];

					position =
						start.y === end.y
							? {
									x: (start.x + end.x) / HALF,
									y: start.y + point.y - current.start.y,
								}
							: {
									x: start.x + point.x - current.start.x,
									y: (start.y + end.y) / HALF,
								};
				}
			}

			if (position) {
				control.setAttribute("cx", String(position.x));
				control.setAttribute("cy", String(position.y));
			}
		}

		if (current.kind === "bezier") {
			const anchor = current.index === 0 ? drawing.points[0] : drawing.points[drawing.points.length - 1];

			root.querySelector(`[data-bezier-guide="${current.index}"]`)?.setAttribute("d", `M${anchor.x} ${anchor.y}L${point.x} ${point.y}`);
		}

		const element = findEdge(current.id);

		if (element) {
			applyDrawing(element, drawing);
		}

		return true;
	};

	const finish = (shouldCommit: boolean): void => {
		const current = gesture;

		if (!current) {
			return;
		}

		gesture = null;
		clearHighlight();
		root.classList.remove("is-dragging");

		if (!current.isMoved) {
			return;
		}

		const element = findEdge(current.id);

		if (element) {
			applyDrawing(element, current.drawing);

			if (current.labelTransform) {
				element
					.querySelector("[data-part=label]")
					?.setAttribute("transform", current.labelTransform);
			}
		}

		if (shouldCommit && current.isMoved) {
			if (current.kind === "from" || current.kind === "to") {
				if (current.targetId) {
					callbacks.onEdgeChange?.(current.id, {
						[current.kind]: current.targetId,
						[`${current.kind}Port`]: current.targetPort,
					});
				}
			} else {
				callbacks.onEdgeChange?.(current.id, current.change);
			}
		}

		refresh();
	};

	const handlePointerEnd = (event: PointerEvent): void => {
		if (gesture && (event.type === "pointerleave" || event.pointerId === gesture.pointerId)) {
			finish(event.type !== "pointercancel");
		}
	};

	const handleDoubleClick = (event: MouseEvent): boolean => {
		const handle = (event.target as Element | null)?.closest("[data-edge-control], [data-edge-control-hit]");

		if (!handle) {
			return false;
		}

		event.preventDefault();
		const id = handle.getAttribute("data-control-edge") || "";
		const drawing = callbacks.getEdgeDrawing?.(id);

		if (
			callbacks.isEditable() &&
			(handle.getAttribute("data-edge-control") || handle.getAttribute("data-edge-control-hit")) === "waypoint" &&
			drawing?.routeInput
		) {
			const waypoints = [...(drawing.routeInput.manualWaypoints || [])];

			waypoints.splice(Number(handle.getAttribute("data-control-index")), 1);
			callbacks.onEdgeChange?.(id, { waypoints });
			refresh();
		}

		return true;
	};

	return {
		refresh,
		handlePointerDown,
		handlePointerMove,
		handlePointerEnd,
		handleDoubleClick,
		isBusy: () => Boolean(gesture),
		cancel: () => finish(false),
		destroy: () => {
			finish(false);
			root.querySelector(".ch-diagram__edge-controls")?.remove();
			root.classList.remove("has-edge-controls");
		},
	};
}
