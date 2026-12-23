/**
 * 计算陈氏实体关系图的节点布局与属性、联系连线
 * 创建日期：2026-10-14
 * 修改日期：2026-10-15
 */
import * as diagram from "@/utils/diagram";

import type {
	ErDiagramData,
	ErDiagramEntity,
	ErDiagramField,
	ErDiagramRelation,
} from "@/types/modules/erDiagram";
import type {
	DiagramBox,
	DiagramPoint,
	DiagramNodeStyle,
	DiagramEdgeDrawing,
	DiagramShapeKind,
	DiagramTextBlock,
	DiagramLook,
	DiagramDirection,
} from "@/types/modules/diagram";

export interface ChenOptions {
	data?: ErDiagramData;
	look?: DiagramLook;
	direction?: DiagramDirection;
	editable?: boolean;
	seed?: number;
	height?: number | string;
	onChange?: (next: ErDiagramData) => void;
	onSelect?: (ids: string[]) => void;
}

export interface ChenNode {
	id: string;
	name: string;
	kind: "entity" | "attribute" | "relation";
	shape: DiagramShapeKind;
	owner?: string;
	style: DiagramNodeStyle;
	isDouble: boolean;
	isDerived: boolean;
	isPrimary: boolean;
	block: DiagramTextBlock;
	box: DiagramBox;
}

export interface ChenEdge {
	id: string;
	from: string;
	to: string;
	owner: string;
	end?: "from" | "to";
	label: string;
	isTotal: boolean;
	drawing: DiagramEdgeDrawing;
}

export interface ChenGeometry {
	nodes: ChenNode[];
	edges: ChenEdge[];
	boxes: Record<string, DiagramBox>;
	entityBoxes: Record<string, DiagramBox>;
}

const HALF = 2;
const TEXT_WIDTH = 150;
const LINE_HEIGHT_RATIO = 1.4;
const ENTITY_PADDING = 32;
const ATTRIBUTE_PADDING = 36;
const MIN_ENTITY_WIDTH = 100;
const MIN_ATTRIBUTE_WIDTH = 92;
const MIN_NODE_HEIGHT = 44;
const DIAMOND_WIDTH = 108;
const DIAMOND_HEIGHT = 72;
const INNER_COUNT = 8;
const INNER_RADIUS_X = 154;
const INNER_RADIUS_Y = 114;
const OUTER_RADIUS_X = 286;
const OUTER_RADIUS_Y = 222;
const OUTER_RING_CLEARANCE_FACTOR = 2;
const NODE_GAP = 80;
const RANK_GAP = 84;
const FOOTPRINT_PADDING = 32;
const ATTRIBUTE_GAP = 16;
const ANGLE_STEPS = 72;
const FULL_CIRCLE = Math.PI * HALF;
const DOUBLE_OFFSET = 2.5;
const CARDINALITIES = ["one", "zero-or-one", "many", "zero-or-many", "one-or-many"];

/**
 * 读取有限的手动坐标，避免非法坐标影响整个画布
 */
export function getChenPosition(position?: DiagramPoint): DiagramPoint | undefined {
	return position && Number.isFinite(position.x) && Number.isFinite(position.y)
		? position
		: undefined;
}

/**
 * 规范化实体、字段与关系引用，并保留使用者的扩展字段
 */
export function normalizeChenData(source: ErDiagramData): ErDiagramData {
	const entities: ErDiagramEntity[] = [];
	const relations: ErDiagramRelation[] = [];
	const ids = new Set<string>();
	const entityIds = new Set<string>();

	for (const entity of source.entities || []) {
		if (!entity.id || ids.has(entity.id)) {
			continue;
		}

		ids.add(entity.id);
		entityIds.add(entity.id);
		entities.push({
			...entity,
			name: String(entity.name ?? ""),
			position: getChenPosition(entity.position),
			fields: [],
		});
	}

	for (const entity of entities) {
		const original = source.entities.find((candidate) => candidate.id === entity.id)!;

		for (const field of original.fields || []) {
			if (!field.id || ids.has(field.id)) {
				continue;
			}

			ids.add(field.id);
			entity.fields.push({
				...field,
				name: String(field.name ?? ""),
				position: getChenPosition(field.position),
			});
		}
	}

	for (const relation of source.relations || []) {
		if (
			!relation.id ||
			ids.has(relation.id) ||
			!entityIds.has(relation.from) ||
			!entityIds.has(relation.to)
		) {
			continue;
		}

		ids.add(relation.id);
		relations.push({
			...relation,
			position: getChenPosition(relation.position),
			fromCardinality: CARDINALITIES.includes(relation.fromCardinality || "")
				? relation.fromCardinality
				: "one",
			toCardinality: CARDINALITIES.includes(relation.toCardinality || "")
				? relation.toCardinality
				: "many",
		});
	}

	return {
		entities,
		relations,
	};
}

/**
 * 测量实体、属性与联系文字并预留对应形状的安全边距
 */
function buildNode(
	id: string,
	name: string,
	kind: ChenNode["kind"],
	style: DiagramNodeStyle | undefined,
): ChenNode {
	const normalizedStyle = diagram.normalizeNodeStyle(style);
	const sketchSize = diagram.getFontSizePx(normalizedStyle.fontSize, "sketch");
	const block = diagram.buildTextBlock(name, {
		maxWidth: TEXT_WIDTH,
		formalSize: diagram.getFontSizePx(normalizedStyle.fontSize, "formal"),
		sketchSize,
		lineHeight: Math.ceil(sketchSize * LINE_HEIGHT_RATIO),
	});
	let width = Math.max(MIN_ENTITY_WIDTH, block.width + ENTITY_PADDING);
	let height = Math.max(MIN_NODE_HEIGHT, block.height + ENTITY_PADDING);
	let shape: DiagramShapeKind = "rect";

	if (kind === "attribute") {
		shape = "ellipse";
		width = Math.max(MIN_ATTRIBUTE_WIDTH, (block.width + ATTRIBUTE_PADDING) * Math.SQRT2);
		height = Math.max(MIN_NODE_HEIGHT, (block.height + ATTRIBUTE_PADDING / HALF) * Math.SQRT2);
	} else if (kind === "relation") {
		shape = "diamond";
		width = Math.max(DIAMOND_WIDTH, (block.width + ENTITY_PADDING) * HALF);
		height = Math.max(DIAMOND_HEIGHT, (block.height + ENTITY_PADDING / HALF) * HALF);
	}

	return {
		id,
		name,
		kind,
		shape,
		style: normalizedStyle,
		isDouble: false,
		isDerived: false,
		isPrimary: false,
		block,
		box: {
			x: 0,
			y: 0,
			width,
			height,
		},
	};
}

/**
 * 检查属性候选框是否与保留框相交
 */
function hasBoxCollision(box: DiagramBox, obstacles: DiagramBox[]): boolean {
	for (const obstacle of obstacles) {
		if (
			box.x < obstacle.x + obstacle.width + ATTRIBUTE_GAP &&
			box.x + box.width + ATTRIBUTE_GAP > obstacle.x &&
			box.y < obstacle.y + obstacle.height + ATTRIBUTE_GAP &&
			box.y + box.height + ATTRIBUTE_GAP > obstacle.y
		) {
			return true;
		}
	}

	return false;
}

/**
 * 检查连线路径是否穿过属性框的安全区域
 */
function hasLineCollision(box: DiagramBox, paths: DiagramPoint[][]): boolean {
	for (const points of paths) {
		for (let index = 1; index < points.length; index++) {
			const start = points[index - 1];
			const end = points[index];
			let low = 0;
			let high = 1;

			for (const axis of ["x", "y"] as const) {
				const delta = end[axis] - start[axis];
				const minimum = box[axis] - ATTRIBUTE_GAP;
				const maximum = box[axis] + (axis === "x" ? box.width : box.height) + ATTRIBUTE_GAP;

				if (delta === 0) {
					if (start[axis] < minimum || start[axis] > maximum) {
						high = -1;
					}
				} else {
					const first = (minimum - start[axis]) / delta;
					const last = (maximum - start[axis]) / delta;

					low = Math.max(low, Math.min(first, last));
					high = Math.min(high, Math.max(first, last));
				}
			}

			if (low <= high) {
				return true;
			}
		}
	}

	return false;
}

/**
 * 绘制普通或完全参与连线，并保留公共控制点接口
 */
export function buildChenEdgeDrawing(
	edge: ChenEdge,
	nodes: ChenNode[],
	options: ChenOptions,
	source: ErDiagramData,
): DiagramEdgeDrawing {
	const from = nodes.find((node) => node.id === edge.from)!;
	const to = nodes.find((node) => node.id === edge.to)!;
	let field: ErDiagramField | undefined;

	for (const entity of source.entities) {
		field = entity.fields.find((candidate) => candidate.id === edge.owner);

		if (field) {
			break;
		}
	}

	const relation = source.relations.find((candidate) => candidate.id === edge.owner);
	const connection = edge.end
		? relation?.[edge.end === "from" ? "fromConnection" : "toConnection"]
		: field?.connection;
	const look = options.look === "sketch" ? "sketch" : "formal";
	const isSelfRelation = Boolean(relation && relation.from === relation.to);
	const drawing = diagram.drawEdge({
		isRadial: !isSelfRelation,
		fromBox: from.box,
		toBox: to.box,
		fromShape: from.shape,
		toShape: to.shape,
		obstacles: [],
		direction: options.direction === "TB" ? "TB" : "LR",
		look,
		seed: diagram.hashSeed(options.seed ?? 1, edge.id),
		parallelIndex: isSelfRelation && edge.end === "to" ? 1 : 0,
		parallelCount: isSelfRelation ? HALF : 1,
		routing: connection?.style?.routing || "straight",
		manualWaypoints: connection?.waypoints,
		fromPort: connection?.fromPort,
		toPort: connection?.toPort,
		controlPoints: connection?.controlPoints,
		labelOffset: connection?.labelOffset,
		startArrow: "none",
		endArrow: "none",
	});
	const decorate = (next: DiagramEdgeDrawing): DiagramEdgeDrawing => {
		let line = next.line;

		if (edge.isTotal) {
			line = "";

			for (const offset of [-DOUBLE_OFFSET, DOUBLE_OFFSET]) {
				const shifted: DiagramPoint[] = [];

				for (let index = 0; index < next.points.length; index++) {
					const previous = next.points[Math.max(0, index - 1)];
					const following = next.points[Math.min(next.points.length - 1, index + 1)];
					const distance = Math.hypot(following.x - previous.x, following.y - previous.y) || 1;

					shifted.push({
						x: next.points[index].x - ((following.y - previous.y) / distance) * offset,
						y: next.points[index].y + ((following.x - previous.x) / distance) * offset,
					});
				}

				line += diagram.drawPolyline(
					shifted,
					look,
					diagram.hashSeed(options.seed ?? 1, edge.id + offset),
					false,
				);
			}
		}

		return {
			...next,
			line,
			canReconnectFrom: Boolean(edge.end),
			canReconnectTo: Boolean(edge.end),
			decorate,
		};
	};

	return decorate(drawing);
}

/**
 * 按实体与联系交替分层，并为属性选择避开已有节点和连线的放射位置
 */
export function buildChenGeometry(source: ErDiagramData, options: ChenOptions): ChenGeometry {
	const nodes: ChenNode[] = [];
	const edges: ChenEdge[] = [];
	const boxes: Record<string, DiagramBox> = {};
	const entityBoxes: Record<string, DiagramBox> = {};
	const layeredNodes = [];
	const layeredEdges = [];
	const footprints: Record<string, { width: number; height: number }> = {};
	const radii: Record<string, { innerX: number; innerY: number; outerX: number; outerY: number }> =
		{};

	for (const entity of source.entities) {
		const node = buildNode(entity.id, entity.name, "entity", entity.style);
		let maxAttributeWidth = MIN_ATTRIBUTE_WIDTH;
		let maxAttributeHeight = MIN_NODE_HEIGHT;

		for (const field of entity.fields) {
			const attribute = buildNode(field.id, field.name, "attribute", field.style);

			maxAttributeWidth = Math.max(maxAttributeWidth, attribute.box.width);
			maxAttributeHeight = Math.max(maxAttributeHeight, attribute.box.height);
		}

		const outerCount = Math.max(0, entity.fields.length - INNER_COUNT);
		const innerCount = Math.min(INNER_COUNT, entity.fields.length);
		const clearance = outerCount ? OUTER_RING_CLEARANCE_FACTOR : 1;
		const radius = {
			innerX: Math.max(
				INNER_RADIUS_X,
				((maxAttributeWidth + ATTRIBUTE_GAP) * innerCount * clearance) / FULL_CIRCLE,
			),
			innerY: Math.max(
				INNER_RADIUS_Y,
				((maxAttributeHeight + ATTRIBUTE_GAP) * innerCount * clearance) / FULL_CIRCLE,
			),
			outerX: Math.max(
				OUTER_RADIUS_X,
				((maxAttributeWidth + ATTRIBUTE_GAP) * outerCount) / FULL_CIRCLE,
			),
			outerY: Math.max(
				OUTER_RADIUS_Y,
				((maxAttributeHeight + ATTRIBUTE_GAP) * outerCount) / FULL_CIRCLE,
			),
		};
		radius.outerX = Math.max(radius.outerX, radius.innerX + maxAttributeWidth + ATTRIBUTE_GAP);
		radius.outerY = Math.max(radius.outerY, radius.innerY + maxAttributeHeight + ATTRIBUTE_GAP);
		radii[entity.id] = radius;
		const radiusX = outerCount ? radius.outerX : radius.innerX;
		const radiusY = outerCount ? radius.outerY : radius.innerY;
		const footprint = {
			width: entity.fields.length
				? radiusX * HALF + maxAttributeWidth + FOOTPRINT_PADDING
				: node.box.width,
			height: entity.fields.length
				? radiusY * HALF + maxAttributeHeight + FOOTPRINT_PADDING
				: node.box.height,
		};

		footprints[node.id] = footprint;
		node.isDouble = Boolean(entity.weak);
		nodes.push(node);
		layeredNodes.push({
			id: node.id,
			...footprint,
			position: entity.position
				? {
						x: entity.position.x - (footprint.width - node.box.width) / HALF,
						y: entity.position.y - (footprint.height - node.box.height) / HALF,
					}
				: undefined,
		});
	}

	for (const relation of source.relations) {
		const node = buildNode(relation.id, relation.label || "关系", "relation", relation.style);

		node.isDouble =
			relation.identifying ??
			source.entities.some(
				(entity) => entity.weak && (entity.id === relation.from || entity.id === relation.to),
			);
		nodes.push(node);
		layeredNodes.push({
			id: node.id,
			width: node.box.width,
			height: node.box.height,
			position: relation.position,
		});
		layeredEdges.push(
			{
				from: relation.from,
				to: relation.id,
			},
			{
				from: relation.id,
				to: relation.to,
			},
		);
	}

	const layout = diagram.layoutLayered(layeredNodes, layeredEdges, {
		direction: options.direction === "TB" ? "TB" : "LR",
		rankGap: RANK_GAP,
		nodeGap: NODE_GAP,
	});

	for (const node of nodes) {
		const footprint = footprints[node.id] || node.box;
		const point = layout.positions[node.id];

		node.box.x = point.x + (footprint.width - node.box.width) / HALF;
		node.box.y = point.y + (footprint.height - node.box.height) / HALF;
		boxes[node.id] = node.box;

		if (node.kind === "entity") {
			entityBoxes[node.id] = node.box;
		}
	}

	for (const relation of source.relations) {
		for (const end of ["from", "to"] as const) {
			const cardinality = relation[end === "from" ? "fromCardinality" : "toCardinality"] || "one";
			const isBothMany =
				relation.fromCardinality?.includes("many") && relation.toCardinality?.includes("many");
			let label = "1";

			if (cardinality.includes("many")) {
				label = isBothMany && end === "from" ? "M" : "N";
			}

			const edge: ChenEdge = {
				id: `${relation.id}::${end}`,
				from: relation[end],
				to: relation.id,
				owner: relation.id,
				end,
				label,
				isTotal: !cardinality.startsWith("zero-"),
				drawing: null!,
			};

			edge.drawing = buildChenEdgeDrawing(edge, nodes, options, source);
			edges.push(edge);
		}
	}

	const obstacles: DiagramBox[] = [];
	const paths: DiagramPoint[][] = [];

	for (const edge of edges) {
		paths.push(edge.drawing.points);
	}

	for (const node of nodes) {
		obstacles.push(node.box);
	}

	for (const entity of source.entities) {
		const center = diagram.getBoxCenter(boxes[entity.id]);
		let index = 0;

		for (const field of entity.fields) {
			const node = buildNode(field.id, field.name, "attribute", field.style);
			const ring = index < INNER_COUNT ? 0 : 1;
			const ringIndex = ring ? index - INNER_COUNT : index;
			const ringCount = ring
				? entity.fields.length - INNER_COUNT
				: Math.min(INNER_COUNT, entity.fields.length);
			const radiusX = ring ? radii[entity.id].outerX : radii[entity.id].innerX;
			const radiusY = ring ? radii[entity.id].outerY : radii[entity.id].innerY;
			const initialAngle = -Math.PI / HALF + (ringIndex * FULL_CIRCLE) / ringCount;

			node.owner = entity.id;
			node.isDouble = Boolean(field.multivalued);
			node.isDerived = Boolean(field.derived);
			node.isPrimary = field.key === "PK";

			for (let attempt = 0; attempt < ANGLE_STEPS; attempt++) {
				const angle = initialAngle + (attempt * FULL_CIRCLE) / ANGLE_STEPS;

				node.box.x = center.x + Math.cos(angle) * radiusX - node.box.width / HALF;
				node.box.y = center.y + Math.sin(angle) * radiusY - node.box.height / HALF;

				if (hasBoxCollision(node.box, obstacles) || hasLineCollision(node.box, paths)) {
					continue;
				}

				const spoke = [
					diagram.getShapeBorderPoint("rect", boxes[entity.id], diagram.getBoxCenter(node.box)),
					diagram.getShapeBorderPoint("ellipse", node.box, center),
				];
				let isSpokeBlocked = false;

				for (const obstacle of obstacles) {
					if (obstacle === boxes[entity.id]) {
						continue;
					}

					if (hasLineCollision(obstacle, [spoke])) {
						isSpokeBlocked = true;
						break;
					}
				}

				if (!isSpokeBlocked) {
					break;
				}
			}

			if (field.position) {
				node.box.x = field.position.x;
				node.box.y = field.position.y;
			}

			nodes.push(node);
			boxes[node.id] = node.box;
			obstacles.push(node.box);
			const edge: ChenEdge = {
				id: `${field.id}::attribute`,
				from: entity.id,
				to: field.id,
				owner: field.id,
				label: "",
				isTotal: false,
				drawing: null!,
			};

			edge.drawing = buildChenEdgeDrawing(edge, nodes, options, source);
			edges.push(edge);
			paths.push(edge.drawing.points);
			index++;
		}
	}

	return {
		nodes,
		edges,
		boxes,
		entityBoxes,
	};
}
