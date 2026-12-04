/**
 * 渲染陈氏实体关系图并接入公共画布编辑与样式面板
 * 创建日期：2026-10-14
 * 修改日期：2026-12-04
 */
import * as diagram from "@/utils/diagram";
import { mountDiagramConnectionMenu } from "@/utils/diagramConnectionUi";
import { buildChenGeometry, buildChenEdgeDrawing, normalizeChenData } from "./chenModel";

import type { ChenOptions, ChenNode, ChenEdge, ChenGeometry } from "./chenModel";
import type { ErDiagramData, ErConnection } from "@/types/modules/erDiagram";
import type {
	DiagramPoint,
	DiagramBox,
	DiagramStyleSchema,
	DiagramStyleSelection,
	DiagramStyleChange,
	DiagramEdgeChange,
} from "@/types/modules/diagram";

const SVG_NAMESPACE = "http://www.w3.org/2000/svg";
const HALF = 2;
const DOUBLE_INSET = 5;
const PORT_RADIUS = 4;
const LABEL_WIDTH = 24;
const LABEL_HEIGHT = 22;
const LABEL_SHIFT = 14;
const DEFAULT_HEIGHT = 460;
const PANEL_MIN_WIDTH = 480;
const PANEL_RESERVED_WIDTH = 240;
const DEFAULT_SEED = 1;
const DUPLICATE_OFFSET = 32;
const TEXT_LINE_CENTER = 0.5;
const UNDERLINE_OFFSET = 3;
const ZOOM_LABELS: Record<string, string> = {
	out: "缩小",
	in: "放大",
	fit: "适应画布",
};
const CARDINALITIES = ["one", "zero-or-one", "many", "zero-or-many", "one-or-many"] as const;
const CARDINALITY_OPTIONS = [
	{
		value: "one",
		label: "一",
	},

	{
		value: "zero-or-one",
		label: "零或一",
	},

	{
		value: "many",
		label: "多",
	},

	{
		value: "zero-or-many",
		label: "零或多",
	},

	{
		value: "one-or-many",
		label: "一或多",
	},
];
const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["fromCardinality", "toCardinality", "stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle", "fontSize"],
	edge: ["stroke", "strokeWidth", "strokeStyle", "routing"],
	options: {
		fromCardinality: CARDINALITY_OPTIONS,
		toCardinality: CARDINALITY_OPTIONS,
	},
};
const TYPE_OPTIONS: Record<ChenNode["kind"], string[][]> = {
	entity: [
		["strong", "强实体"],

		["weak", "弱实体"],
	],
	attribute: [
		["normal", "普通"],

		["primary", "主键"],

		["multiple", "多值"],

		["derived", "派生"],
	],
	relation: [
		["normal", "普通联系"],

		["identifying", "识别联系"],
	],
};
const LEGEND_ITEMS = [
	["entity", "强实体：单线矩形"],

	["weak", "弱实体：双线矩形"],

	["attribute", "普通属性：单线椭圆"],

	["multiple", "多值属性：双线椭圆"],

	["derived", "派生属性：虚线椭圆"],

	["primary", "主键属性：名称下划线"],

	["relation", "普通联系：单线菱形"],

	["identifying", "识别联系：双线菱形"],

	["partial", "部分参与：单线连线"],

	["total", "完全参与：双线连线"],
];
const EMPTY: ErDiagramData = {
	entities: [],
	relations: [],
};

/**
 * 创建 SVG 元素并设置属性，文字通过 textContent 写入
 */
function createSvg(
	tag: string,
	attributes: Record<string, string | number>,
	parent: Element,
): SVGElement {
	const element = document.createElementNS(SVG_NAMESPACE, tag);

	for (const key of Object.keys(attributes)) {
		element.setAttribute(key, String(attributes[key]));
	}

	parent.appendChild(element);

	return element;
}

/**
 * 组装节点样式变量供公共形状与字体样式使用
 */
function buildStyleText(variables: Record<string, string | number | undefined>): string {
	const declarations: string[] = [];

	for (const key of Object.keys(variables)) {
		if (variables[key] !== undefined) {
			declarations.push(`${key}:${variables[key]}`);
		}
	}

	return declarations.join(";");
}

/**
 * 创建三端结构一致的陈氏画布，所有提交均生成独立数据副本
 */
export function createChenErDiagram(root: HTMLElement, initialOptions: ChenOptions) {
	let options = { ...initialOptions };
	let source = normalizeChenData(options.data || EMPTY);
	let geometry: ChenGeometry;
	let selection: string[] = [];
	let lastEmitted: ErDiagramData | undefined;
	let isDestroyed = false;
	let clipboard: {
		source: ErDiagramData;
		ids: string[];
		boxes: Record<string, DiagramBox>;
	} | null = null;
	let closeEditor: (() => void) | undefined;
	const history = diagram.createHistory<ErDiagramData>();
	const svg = createSvg(
		"svg",
		{
			class: "ch-diagram__svg",
		},
		root,
	);
	const world = createSvg(
		"g",
		{
			class: "ch-diagram__world",
		},
		svg,
	);
	const edgesGroup = createSvg(
		"g",
		{
			class: "ch-diagram__edges",
		},
		world,
	);
	const nodesGroup = createSvg(
		"g",
		{
			class: "ch-diagram__nodes",
		},
		world,
	);
	const toolbar = document.createElement("div");
	const menu = document.createElement("div");
	const zoom = document.createElement("div");
	const empty = document.createElement("div");

	toolbar.className = "ch-diagram__toolbar";
	toolbar.setAttribute("data-diagram-ui", "");
	toolbar.setAttribute("data-diagram-toolbar", "");
	toolbar.setAttribute("role", "toolbar");
	toolbar.setAttribute("aria-label", "新增实体");
	menu.className = "ch-erdiagram__anchor";
	menu.setAttribute("data-diagram-ui", "");
	zoom.className = "ch-diagram__zoom";
	zoom.setAttribute("data-diagram-ui", "");
	zoom.setAttribute("role", "toolbar");
	zoom.setAttribute("aria-label", "缩放");
	empty.className = "ch-diagram__empty";
	empty.textContent = "暂无内容";
	root.append(toolbar, menu, zoom, empty);

	const getLook = () => (options.look === "sketch" ? "sketch" : "formal");
	const copySource = (): ErDiagramData => JSON.parse(JSON.stringify(source));

	const applyData = (next: ErDiagramData): void => {
		source = normalizeChenData(next);
		lastEmitted = next;
		render();
		options.onChange?.(next);
	};

	const commit = (next: ErDiagramData, mergeKey: string | null = null): void => {
		history.push(source, mergeKey);
		applyData(next);
	};

	const getNode = (id: string): ChenNode | undefined =>
		geometry.nodes.find((node) => node.id === id);

	const getConnection = (
		edge: ChenEdge,
		next: ErDiagramData,
		isCreating = true,
	): ErConnection => {
		if (edge.end) {
			const relation = next.relations.find((candidate) => candidate.id === edge.owner)!;
			const key = edge.end === "from" ? "fromConnection" : "toConnection";

			if (!isCreating) {
				return relation[key] || {};
			}

			relation[key] = relation[key] || {};

			return relation[key]!;
		}

		for (const entity of next.entities) {
			const field = entity.fields.find((candidate) => candidate.id === edge.owner);

			if (field) {
				if (!isCreating) {
					return field.connection || {};
				}

				field.connection = field.connection || {};

				return field.connection;
			}
		}

		return {};
	};

	const getAnchorPoint = (id: string): DiagramPoint | null => {
		const node = getNode(id);
		const edge = geometry.edges.find((candidate) => candidate.id === id);

		if (node) {
			return {
				x: node.box.x + node.box.width / HALF,
				y: node.box.y + node.box.height,
			};
		}

		return edge?.drawing.labelPoint || null;
	};

	const selectNodes = (ids: string[]): void => {
		selection = ids;
		options.onSelect?.(ids);
		renderSelection();
	};

	const editText = (id: string): void => {
		const node = getNode(id);

		if (!options.editable || !node) {
			return;
		}

		closeEditor?.();
		closeEditor = diagram.openTextEditor(root, controller, {
			box: node.box,
			value: node.name,
			fontSize: diagram.getFontSizePx(node.style.fontSize, getLook()),
			isSketch: getLook() === "sketch",
			onCommit: (value) => {
				const next = copySource();

				for (const entity of next.entities) {
					if (entity.id === id) {
						entity.name = value.trim();
					}

					for (const field of entity.fields) {
						if (field.id === id) {
							field.name = value.trim();
						}
					}
				}

				for (const relation of next.relations) {
					if (relation.id === id) {
						relation.label = value.trim();
					}
				}

				commit(next);
			},
		});
	};

	const buildMoveBoxes = (offsets: Record<string, DiagramPoint>): Record<string, DiagramBox> => {
		const boxes: Record<string, DiagramBox> = {};

		for (const node of geometry.nodes) {
			const offset = offsets[node.id] || (node.owner ? offsets[node.owner] : undefined);

			boxes[node.id] = {
				...node.box,
				x: node.box.x + (offset?.x || 0),
				y: node.box.y + (offset?.y || 0),
			};
		}

		return boxes;
	};

	const previewMove = (offsets: Record<string, DiagramPoint>): void => {
		const boxes = buildMoveBoxes(offsets);
		const movedNodes: ChenNode[] = [];
		const movedIds = new Set<string>();

		for (const node of geometry.nodes) {
			if (offsets[node.id] || (node.owner && offsets[node.owner])) {
				movedIds.add(node.id);
			}

			movedNodes.push({
				...node,
				box: boxes[node.id],
			});
		}

		for (const element of nodesGroup.querySelectorAll("[data-node-id]")) {
			const id = element.getAttribute("data-node-id") || "";

			if (!movedIds.has(id)) {
				continue;
			}

			const box = boxes[id];

			if (box) {
				element.setAttribute("transform", `translate(${box.x} ${box.y})`);
			}
		}

		for (const edge of geometry.edges) {
			if (!movedIds.has(edge.from) && !movedIds.has(edge.to)) {
				continue;
			}

			const element = diagram.findEdgeElement(root, edge.id);

			if (element) {
				diagram.applyEdgeDrawing(element, buildChenEdgeDrawing(edge, movedNodes, options, source));
			}
		}
	};

	const moveNodes = (positions: Record<string, DiagramPoint>, mergeKey: string | null): void => {
		const next = copySource();
		const offsets: Record<string, DiagramPoint> = {};

		for (const id of Object.keys(positions)) {
			const box = geometry.boxes[id];

			if (box) {
				offsets[id] = {
					x: positions[id].x - box.x,
					y: positions[id].y - box.y,
				};
			}
		}

		const boxes = buildMoveBoxes(offsets);

		for (const entity of next.entities) {
			entity.position = {
				x: boxes[entity.id].x,
				y: boxes[entity.id].y,
			};

			for (const field of entity.fields) {
				if (offsets[entity.id] || offsets[field.id]) {
					field.position = {
						x: boxes[field.id].x,
						y: boxes[field.id].y,
					};
				}
			}
		}

		for (const relation of next.relations) {
			relation.position = {
				x: boxes[relation.id].x,
				y: boxes[relation.id].y,
			};
		}

		commit(next, mergeKey);
	};

	const deleteNodes = (ids: string[]): void => {
		const next = copySource();
		const entities = [];
		const relations = [];

		for (const entity of next.entities) {
			if (ids.includes(entity.id)) {
				continue;
			}

			const fields = [];

			for (const field of entity.fields) {
				if (!ids.includes(field.id) && !ids.includes(`${field.id}::attribute`)) {
					fields.push(field);
				}
			}

			entity.fields = fields;
			entities.push(entity);
		}

		for (const relation of next.relations) {
			if (
				ids.includes(relation.id) ||
				ids.includes(relation.from) ||
				ids.includes(relation.to) ||
				ids.includes(`${relation.id}::from`) ||
				ids.includes(`${relation.id}::to`)
			) {
				continue;
			}

			if (relation.fromField && ids.includes(relation.fromField)) {
				delete relation.fromField;
			}

			if (relation.toField && ids.includes(relation.toField)) {
				delete relation.toField;
			}

			relations.push(relation);
		}

		selection = [];
		commit({
			entities,
			relations,
		});
	};

	const cloneNodes = (snapshot: NonNullable<typeof clipboard>): void => {
		const next = copySource();
		const entityIds: Record<string, string> = {};
		const fieldIds: Record<string, string> = {};
		const clonedIds: string[] = [];

		for (const entity of snapshot.source.entities) {
			if (!snapshot.ids.includes(entity.id)) {
				continue;
			}

			const clone = JSON.parse(JSON.stringify(entity)) as typeof entity;
			const box = snapshot.boxes[entity.id];

			clone.id = diagram.createDiagramId("entity");
			entityIds[entity.id] = clone.id;
			clonedIds.push(clone.id);
			clone.position = {
				x: box.x + DUPLICATE_OFFSET,
				y: box.y + DUPLICATE_OFFSET,
			};

			for (const field of clone.fields) {
				const previousId = field.id;

				field.id = diagram.createDiagramId("attribute");
				fieldIds[previousId] = field.id;

				if (field.position) {
					field.position.x += DUPLICATE_OFFSET;
					field.position.y += DUPLICATE_OFFSET;
				}
			}

			next.entities.push(clone);
		}

		for (const relation of snapshot.source.relations) {
			if (!entityIds[relation.from] || !entityIds[relation.to]) {
				continue;
			}

			const clone = JSON.parse(JSON.stringify(relation)) as typeof relation;

			clone.id = diagram.createDiagramId("relation");
			clone.from = entityIds[relation.from];
			clone.to = entityIds[relation.to];
			clone.fromField = relation.fromField ? fieldIds[relation.fromField] : undefined;
			clone.toField = relation.toField ? fieldIds[relation.toField] : undefined;

			if (clone.position) {
				clone.position.x += DUPLICATE_OFFSET;
				clone.position.y += DUPLICATE_OFFSET;
			}

			next.relations.push(clone);
		}

		if (clonedIds.length) {
			selection = clonedIds;
			commit(next);
		}
	};

	const controller = diagram.createDiagramController(root, {
		mountConnectionMenu: mountDiagramConnectionMenu,
		getLeftInset: () =>
			options.editable && root.clientWidth >= PANEL_MIN_WIDTH ? PANEL_RESERVED_WIDTH : 0,
		isEditable: () => Boolean(options.editable),
		getNodeBoxes: () => geometry?.boxes || {},
		getEdgeNodeBoxes: (id, endpoint) => {
			if (endpoint === "to") {
				const edge = geometry.edges.find((candidate) => candidate.id === id);

				if (edge?.end) {
					return { [edge.to]: geometry.boxes[edge.to] };
				}
			}

			return geometry?.entityBoxes || {};
		},
		getSelection: () => selection,
		getAnchorPoint,
		onSelect: selectNodes,
		onPreviewMove: previewMove,
		onMove: moveNodes,
		getEdgeDrawing: (id) => geometry.edges.find((edge) => edge.id === id)?.drawing || null,
		onEdgeChange: (id, change: DiagramEdgeChange) => {
			const edge = geometry.edges.find((candidate) => candidate.id === id);

			if (
				!edge ||
				(change.to && change.to !== edge.to) ||
				(change.from && (!edge.end || !geometry.entityBoxes[change.from]))
			) {
				return;
			}

			const next = copySource();
			const connection = getConnection(edge, next);

			if (change.fromPort) {
				connection.fromPort = change.fromPort;
			}

			if (change.toPort) {
				connection.toPort = change.toPort;
			}

			if (change.controlPoints) {
				connection.controlPoints = change.controlPoints;
				delete connection.waypoints;
			}

			if (change.waypoints) {
				connection.waypoints = change.waypoints;
			}

			if (change.labelOffset !== undefined) {
				connection.labelOffset = change.labelOffset;
			}

			if (change.from && edge.end) {
				const relation = next.relations.find((candidate) => candidate.id === edge.owner)!;

				relation[edge.end] = change.from;
				delete relation[edge.end === "from" ? "fromField" : "toField"];
			}

			commit(next);
		},
		onConnect: (from, to, ports, draft) => {
			if (draft && geometry.entityBoxes[from]) {
				commit(diagram.buildDiagramConnection(source, from, to, ports, draft));

				return;
			}

			if (!geometry.entityBoxes[from] || !geometry.entityBoxes[to]) {
				return;
			}

			const next = copySource();
			const id = diagram.createDiagramId("relation");

			next.relations.push({
				id,
				from,
				to,
				label: "关系",
				...ports,
				fromCardinality: "one",
				toCardinality: "many",
			});
			selection = [id];
			commit(next);
		},
		onDelete: deleteNodes,
		onUndo: () => {
			const previous = history.undo(source);

			if (previous) {
				applyData(previous);
			}
		},
		onRedo: () => {
			const next = history.redo(source);

			if (next) {
				applyData(next);
			}
		},
		onEditText: editText,
		getAllIds: () => Object.keys(geometry.boxes),
		onDuplicate: (ids) =>
			cloneNodes({
				source,
				ids,
				boxes: geometry.boxes,
			}),
		onCopy: (ids) => {
			clipboard = {
				source,
				ids,
				boxes: geometry.boxes,
			};
		},
		onPaste: () => {
			if (clipboard) {
				cloneNodes(clipboard);
			}
		},
	});

	const panel = diagram.createStylePanel(root, STYLE_SCHEMA, (change: DiagramStyleChange) => {
		const next = copySource();

		for (const entity of next.entities) {
			const targets = [entity, ...entity.fields];

			for (const target of targets) {
				if (selection.includes(target.id) && change.target === "node" && !change.property) {
					target.style = change.reset
						? undefined
						: {
								...target.style,
								...change.patch,
							};

					if (change.reset && "connection" in target) {
						delete target.connection;
					}
				}
			}
		}

		for (const relation of next.relations) {
			if (selection.includes(relation.id) && change.target === "node") {
				if (change.property) {
					const { key, value } = change.property;

					if (key === "fromCardinality" || key === "toCardinality") {
						const cardinality = CARDINALITIES.find((candidate) => candidate === value);

						if (cardinality) {
							relation[key] = cardinality;
						}
					}
				}

				if (!change.property) {
					relation.style = change.reset
						? undefined
						: {
								...relation.style,
								...change.patch,
							};
				}

				if (change.reset) {
					delete relation.fromConnection;
					delete relation.toConnection;
				}
			}
		}

		for (const edge of geometry.edges) {
			if (selection.includes(edge.id) && change.target === "edge") {
				const connection = getConnection(edge, next);

				connection.style = change.reset
					? undefined
					: {
							...connection.style,
							...change.patch,
						};

				if (change.reset) {
					delete connection.waypoints;
					delete connection.labelOffset;
					delete connection.fromPort;
					delete connection.toPort;
					delete connection.controlPoints;
				}
			}
		}

		commit(next);
	});

	const typeRow = document.createElement("div");
	const panelElement = root.querySelector<HTMLElement>(".ch-diagram__panel")!;
	const legend = document.createElement("details");
	const legendSummary = document.createElement("summary");
	const legendItems = document.createElement("div");

	typeRow.className = "ch-diagram__panel-row ch-erdiagram__types";
	typeRow.setAttribute("data-key", "type");
	panelElement.insertBefore(typeRow, panelElement.children[1]);
	legend.className = "ch-erdiagram__legend";
	legend.setAttribute("data-diagram-ui", "");
	legend.open = (root.clientWidth || window.innerWidth) >= PANEL_MIN_WIDTH;
	legendSummary.textContent = "图例";
	legendSummary.title = "展开或折叠图例";
	legendItems.className = "ch-erdiagram__legend-items";

	for (const [kind, label] of LEGEND_ITEMS) {
		const row = document.createElement("div");
		const symbol = document.createElement("span");
		const text = document.createElement("span");

		row.className = "ch-erdiagram__legend-item";
		symbol.className = `ch-erdiagram__legend-symbol is-${kind}`;
		symbol.setAttribute("aria-hidden", "true");
		text.textContent = label;
		row.append(symbol, text);
		legendItems.appendChild(row);
	}

	legend.append(legendSummary, legendItems);
	root.appendChild(legend);

	/**
	 * 修改同类选中节点的业务类型并记录一次撤销历史
	 */
	function updateNodeType(kind: ChenNode["kind"], value: string): void {
		const next = copySource();

		for (const entity of next.entities) {
			if (kind === "entity" && selection.includes(entity.id)) {
				entity.weak = value === "weak";
			}

			for (const field of entity.fields) {
				if (kind !== "attribute" || !selection.includes(field.id)) {
					continue;
				}

				delete field.key;
				field.multivalued = value === "multiple";
				field.derived = value === "derived";

				if (value === "primary") {
					field.key = "PK";
				}
			}
		}

		for (const relation of next.relations) {
			if (kind === "relation" && selection.includes(relation.id)) {
				relation.identifying = value === "identifying";
			}
		}

		commit(next);
	}

	/**
	 * 读取节点业务类型用于分段按钮的选中态
	 */
	function getNodeType(node: ChenNode): string {
		if (node.kind === "entity") {
			return node.isDouble ? "weak" : "strong";
		}

		if (node.kind === "relation") {
			return node.isDouble ? "identifying" : "normal";
		}

		if (node.isPrimary) {
			return "primary";
		}

		if (node.isDouble) {
			return "multiple";
		}

		return node.isDerived ? "derived" : "normal";
	}

	/**
	 * 同类节点多选时显示类型分段，混合类型或连线选择时隐藏
	 */
	function renderTypes(): void {
		typeRow.replaceChildren();
		typeRow.hidden = true;
		const first = selection.length ? getNode(selection[0]) : undefined;

		if (!options.editable || !first) {
			return;
		}

		let commonValue = getNodeType(first);

		for (const id of selection) {
			const node = getNode(id);

			if (!node || node.kind !== first.kind) {
				return;
			}

			if (getNodeType(node) !== commonValue) {
				commonValue = "";
			}
		}

		typeRow.hidden = false;
		const label = document.createElement("div");
		const buttons = document.createElement("div");

		label.className = "ch-diagram__panel-label";
		label.textContent = "类型";
		buttons.className = "ch-diagram__panel-options";
		buttons.setAttribute("role", "group");
		buttons.setAttribute("aria-label", "类型");

		for (const [value, text] of TYPE_OPTIONS[first.kind]) {
			const button = addButton(buttons, text, () => updateNodeType(first.kind, value));

			button.setAttribute("data-value", value);
			button.setAttribute("aria-pressed", String(value === commonValue));
		}

		typeRow.append(label, buttons);
	}

	/**
	 * 创建画布按钮并阻止控件操作触发节点选择
	 */
	function addButton(parent: HTMLElement, label: string, action: () => void): HTMLButtonElement {
		const button = document.createElement("button");

		button.type = "button";
		button.className = "ch-erdiagram__anchor-btn";
		button.textContent = label;
		button.title = label;
		button.setAttribute("aria-label", label);
		button.addEventListener("click", action);
		parent.appendChild(button);

		return button;
	}

	/**
	 * 更新选中外观、节点样式面板与实体、联系浮动菜单
	 */
	function renderSelection(): void {
		menu.replaceChildren();
		menu.hidden = true;
		menu.removeAttribute("data-anchor-id");
		const styles: DiagramStyleSelection = {
			nodes: [],
			edges: [],
			look: getLook(),
		};

		for (const element of root.querySelectorAll("[data-node-id], [data-edge-id]")) {
			const id = element.getAttribute("data-node-id") || element.getAttribute("data-edge-id") || "";

			element.classList.toggle("is-selected", selection.includes(id));
		}

		if (options.editable) {
			for (const node of geometry.nodes) {
				if (selection.includes(node.id)) {
					const relation = source.relations.find((candidate) => candidate.id === node.id);

					styles.nodes.push({
						style: node.style,
						properties: relation ? {
							fromCardinality: relation.fromCardinality || "one",
							toCardinality: relation.toCardinality || "one",
						} : undefined,
					});
				}
			}

			for (const edge of geometry.edges) {
				if (selection.includes(edge.id)) {
					styles.edges.push(getConnection(edge, source, false).style || {});
				}
			}

			const node = selection.length === 1 ? getNode(selection[0]) : undefined;

			if (node && node.kind === "entity") {
				menu.hidden = false;
				menu.setAttribute("data-anchor-id", node.id);

				if (node.kind === "entity") {
					addButton(menu, "添加属性", () => {
						const next = copySource();
						const entity = next.entities.find((candidate) => candidate.id === node.id)!;
						const id = diagram.createDiagramId("attribute");

						entity.fields.push({
							id,
							name: "属性",
							type: "",
						});
						selection = [id];
						commit(next);
						editText(id);
					});
				}
			}
		}

		panel.update(styles);
		renderTypes();
		controller.applyViewport();
	}

	/**
	 * 渲染节点轮廓、弱实体与多值双线、属性主键及实体连接点
	 */
	function renderNode(node: ChenNode): void {
		const group = createSvg(
			"g",
			{
				class: `ch-diagram__node ch-erdiagram__chen-node is-${node.kind} ${diagram.buildStrokeClassNames(node.style.strokeWidth, node.isDerived ? "dashed" : node.style.strokeStyle)}`,
				"data-node-id": node.id,
				"data-text-id": node.id,
				"data-chen-kind": node.kind,
				transform: `translate(${node.box.x} ${node.box.y})`,
				style: buildStyleText(diagram.buildNodeStyleVars(node.style, getLook())),
			},
			nodesGroup,
		);
		const body = createSvg(
			"g",
			{
				class: "ch-diagram__node-body",
			},
			group,
		);
		const drawing = diagram.drawShape(
			node.shape,
			node.box.width,
			node.box.height,
			getLook(),
			diagram.hashSeed(options.seed ?? DEFAULT_SEED, node.id),
			{
				fillStyle: diagram.getSketchFillStyle(node.style, true),
			},
		);

		createSvg(
			"path",
			{
				class: "ch-diagram__shape-fill",
				d: drawing.fill,
			},
			body,
		);
		createSvg(
			"path",
			{
				class: "ch-diagram__shape-hachure",
				d: drawing.hachure,
			},
			body,
		);
		createSvg(
			"path",
			{
				class: "ch-diagram__shape-stroke",
				d: drawing.stroke,
			},
			body,
		);

		if (node.isDouble) {
			const inner = diagram.drawShape(
				node.shape,
				node.box.width - DOUBLE_INSET * HALF,
				node.box.height - DOUBLE_INSET * HALF,
				getLook(),
				diagram.hashSeed(options.seed ?? DEFAULT_SEED, node.id + ":inner"),
			);

			createSvg(
				"path",
				{
					class: "ch-diagram__shape-stroke ch-erdiagram__chen-double",
					transform: `translate(${DOUBLE_INSET} ${DOUBLE_INSET})`,
					d: inner.stroke,
				},
				body,
			);
		}

		const text = createSvg(
			"text",
			{
				class: `ch-diagram__text ch-erdiagram__chen-text${node.isPrimary ? " is-primary" : ""}`,
				"text-anchor": "middle",
			},
			body,
		);
		const lineHeight = node.block.height / Math.max(1, node.block.lines.length);
		let index = 0;

		for (const line of node.block.lines) {
			const span = createSvg(
				"tspan",
				{
					x: node.box.width / HALF,
					y: (node.box.height - node.block.height) / HALF + lineHeight * (index + TEXT_LINE_CENTER),
				},
				text,
			);

			span.textContent = line;

			if (node.isPrimary) {
				const computed = getComputedStyle(text);
				const fontSize = parseFloat(computed.fontSize) || diagram.getFontSizePx(node.style.fontSize, getLook());
				const measuredWidth = typeof (span as SVGTextContentElement).getComputedTextLength === "function"
					? (span as SVGTextContentElement).getComputedTextLength()
					: 0;
				const width = measuredWidth > 0 ? measuredWidth : diagram.measureTextWidth(line, fontSize, computed.fontFamily || diagram.SKETCH_FONT_FAMILY);
				const left = (node.box.width - width) / HALF;
				const underlineY = Number(span.getAttribute("y")) + fontSize / HALF + UNDERLINE_OFFSET;

				createSvg(
					"path",
					{
						class: "ch-erdiagram__chen-underline",
						d: diagram.drawPolyline([
							{
								x: left,
								y: underlineY,
							},

							{
								x: left + width,
								y: underlineY,
							},
						], getLook(), diagram.hashSeed(options.seed ?? DEFAULT_SEED, `${node.id}:underline:${index}`), false),
					},
					body,
				);
			}

			index++;
		}

		if (options.editable && node.kind !== "attribute") {
			const ports = createSvg(
				"g",
				{
					class: "ch-diagram__ports",
				},
				group,
			);

			if (node.kind === "relation") {
				ports.setAttribute("data-reconnect-only", "");
			}

			for (const side of ["left", "right", "top", "bottom"]) {
				let portX = node.box.width / HALF;
				let portY = node.box.height / HALF;

				if (side === "left") {
					portX = 0;
				} else if (side === "right") {
					portX = node.box.width;
				} else if (side === "top") {
					portY = 0;
				} else {
					portY = node.box.height;
				}

				createSvg(
					"circle",
					{
						class: "ch-diagram__port",
						"data-port": side,
						cx: portX,
						cy: portY,
						r: PORT_RADIUS,
					},
					ports,
				);
			}
		}
	}

	/**
	 * 渲染联系两端与属性连线，基数标签沿线可拖动
	 */
	function renderEdge(edge: ChenEdge): void {
		const connection = getConnection(edge, source, false);
		const style = diagram.normalizeEdgeStyle(connection.style);
		const group = createSvg(
			"g",
			{
				class: `ch-diagram__edge ch-erdiagram__chen-edge ${diagram.buildStrokeClassNames(style.strokeWidth, style.strokeStyle)}`,
				"data-edge-id": edge.id,
				"data-chen-owner": edge.owner,
				"data-participation": edge.isTotal ? "total" : "partial",
				style: buildStyleText(diagram.buildEdgeStyleVars(style)),
			},
			edgesGroup,
		);

		createSvg(
			"path",
			{
				class: "ch-diagram__edge-hit",
				"data-part": "hit",
				d: edge.drawing.hit,
			},
			group,
		);
		createSvg(
			"path",
			{
				class: "ch-diagram__edge-line",
				"data-part": "line",
				d: edge.drawing.line,
			},
			group,
		);

		if (edge.label) {
			const point = edge.drawing.labelPoint;
			const label = createSvg(
				"g",
				{
					class: "ch-diagram__edge-label",
					"data-part": "label",
					transform: `translate(${point.x} ${point.y})`,
				},
				group,
			);

			createSvg(
				"rect",
				{
					x: -LABEL_WIDTH / HALF,
					y: -LABEL_HEIGHT - LABEL_SHIFT / HALF,
					width: LABEL_WIDTH,
					height: LABEL_HEIGHT,
					rx: PORT_RADIUS,
				},
				label,
			);
			const text = createSvg(
				"text",
				{
					class: "ch-diagram__label-text",
					x: 0,
					y: -LABEL_SHIFT,
				},
				label,
			);

			text.textContent = edge.label;
		}
	}

	/**
	 * 重算数据布局并更新画布，控制器单独维护视口
	 */
	function render(): void {
		root.classList.add("ch-diagram", "ch-erdiagram", "is-chen", "is-in");
		root.classList.toggle("is-formal", getLook() === "formal");
		root.classList.toggle("is-sketch", getLook() === "sketch");
		root.classList.toggle("is-editable", Boolean(options.editable));
		root.style.height =
			typeof options.height === "string" ? options.height : `${options.height ?? DEFAULT_HEIGHT}px`;
		root.tabIndex = 0;
		root.setAttribute("role", "group");
		root.setAttribute("aria-label", "实体关系图");
		geometry = buildChenGeometry(source, options);
		edgesGroup.replaceChildren();
		nodesGroup.replaceChildren();

		for (const edge of geometry.edges) {
			renderEdge(edge);
		}

		for (const node of geometry.nodes) {
			renderNode(node);
		}

		toolbar.hidden = !options.editable;
		empty.hidden = source.entities.length > 0;
		renderSelection();
	}

	addButton(toolbar, "新增实体", () => {
		const next = copySource();
		const center = controller.getWorldCenter();
		const id = diagram.createDiagramId("entity");

		next.entities.push({
			id,
			name: "实体",
			fields: [],
			position: center,
		});
		selection = [id];
		commit(next);
		editText(id);
	});

	const zoomIcons: Record<string, string> = {
		out: diagram.DIAGRAM_ICONS.zoomOut,
		in: diagram.DIAGRAM_ICONS.zoomIn,
		fit: diagram.DIAGRAM_ICONS.fit,
	};

	for (const action of ["out", "in", "fit"]) {
		const button = addButton(zoom, ZOOM_LABELS[action], () => {});

		button.className = "ch-diagram__tool";
		button.setAttribute("data-zoom", action);
		button.innerHTML = zoomIcons[action];

		if (action === "out") {
			const label = document.createElement("span");

			label.className = "ch-diagram__zoom-label";
			label.setAttribute("data-zoom-label", "");
			label.title = "当前缩放";
			zoom.appendChild(label);
		}
	}

	const loadFont = (): void => {
		if (getLook() === "sketch") {
			diagram.loadSketchFont().then(() => {
				if (!isDestroyed) {
					render();
					controller.fit();
				}
			});
		}
	};

	render();
	controller.fit();
	loadFont();

	return {
		update(nextOptions: ChenOptions) {
			const isDataReplaced =
				nextOptions.data !== undefined &&
				nextOptions.data !== lastEmitted &&
				nextOptions.data !== options.data;
			const shouldFit =
				isDataReplaced ||
				(nextOptions.editable !== undefined && nextOptions.editable !== options.editable);
			const previousLook = getLook();

			options = {
				...options,
				...nextOptions,
			};

			if (nextOptions.data !== undefined) {
				source = normalizeChenData(nextOptions.data);

				if (isDataReplaced) {
					history.clear();
					selection = [];
				}
			}

			if (!options.editable) {
				closeEditor?.();
				closeEditor = undefined;
				selection = [];
			}

			render();

			if (shouldFit) {
				controller.fit();
			}

			if (previousLook !== getLook()) {
				loadFont();
			}
		},
		getData: () => source,
		destroy() {
			isDestroyed = true;
			closeEditor?.();
			panel.destroy();
			controller.destroy();
			root.replaceChildren();
			root.classList.remove("is-chen", "is-formal", "is-sketch", "is-editable", "is-in");
		},
	};
}
