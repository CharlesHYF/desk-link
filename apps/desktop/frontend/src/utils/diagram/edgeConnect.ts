/**
 * 组装锚点连接与空白处新增形状的数据变更
 * 创建日期：2026-10-15
 * 修改日期：2026-10-15
 */
import { createDiagramId } from "./edit";

import type { DiagramConnectionDraft, DiagramEdgeChange } from "@/types";

interface ConnectionElement {
	id: string;
	from?: string;
	to?: string;
	lane?: string;
	group?: string;
	[key: string]: unknown;
}

interface ConnectionCollections {
	nodes?: ConnectionElement[];
	states?: ConnectionElement[];
	entities?: ConnectionElement[];
	edges?: ConnectionElement[];
	transitions?: ConnectionElement[];
	relations?: ConnectionElement[];
	[key: string]: unknown;
}

/**
 * 组装一次新建节点及连线，调用方仅提交一次历史
 */
export function buildDiagramConnection<TData>(
	current: TData,
	from: string,
	to: string,
	ports: DiagramEdgeChange = {},
	draft?: DiagramConnectionDraft,
): TData {
	const source = current as unknown as ConnectionCollections;
	let nodeKey: "entities" | "states" | "nodes" = "nodes";
	let edgeKey: "relations" | "transitions" | "edges" = "edges";

	if (source.entities) {
		nodeKey = "entities";
		edgeKey = "relations";
	} else if (source.states) {
		nodeKey = "states";
		edgeKey = "transitions";
	}

	const nodes = [...(source[nodeKey] || [])];
	const edges = [...(source[edgeKey] || [])];
	let targetId = to;
	let sourceId = from;
	let sourceField: string | undefined;

	if (nodeKey === "entities") {
		for (const entity of nodes) {
			const fields = entity.fields as Array<{ id: string }> | undefined;

			if (fields?.some((field) => field.id === from)) {
				sourceId = entity.id;
				sourceField = from;
				break;
			}
		}
	}

	if (draft) {
		targetId = createDiagramId("node");
		const parent = nodes.find((node) => node.id === from);
		const node: ConnectionElement = {
			id: targetId,
			position: draft.position,
		};

		if (nodeKey === "entities") {
			node.name = draft.label;
			node.fields = [];
		} else if (nodeKey === "states") {
			node.kind = draft.value || "state";
			node.name = draft.label;
		} else if (draft.property === "icon") {
			node.icon = draft.value;
			node.name = draft.label;
			node.group = parent?.group;
		} else {
			node.shape = draft.value || "process";
			node.text = draft.label;

			if (parent?.lane) {
				node.lane = parent.lane;
			}
		}

		nodes.push(node);
	}

	edges.push({
		id: createDiagramId("edge"),
		from: sourceId,
		to: targetId,
		...ports,
	});

	if (nodeKey === "entities") {
		const edge = edges[edges.length - 1];

		edge.fromField = sourceField;
		edge.fromCardinality = "one";
		edge.toCardinality = "many";
	}

	return {
		...current,
		[nodeKey]: nodes,
		[edgeKey]: edges,
	};
}

/**
 * 创建浮层宿主并统一清理菜单外点击与 Esc 监听
 */
export function createConnectionMenuHost(
	point: { x: number; y: number },
	buttons: HTMLButtonElement[],
) {
	const host = document.createElement("div");
	const labels: Array<{ value: string; label: string }> = [];
	let cleanup = (): void => {};

	host.className = "ch-diagram__connection-menu";
	host.style.position = "fixed";
	host.style.left = `${point.x}px`;
	host.style.top = `${point.y}px`;
	host.style.zIndex = "1000";
	document.body.appendChild(host);

	for (const [index, button] of buttons.entries()) {
		labels.push({
			value: String(index),
			label: button.getAttribute("aria-label") || button.textContent || "节点",
		});
	}

	const closeOutside = (event: Event): void => {
		const target = event.target as Element | null;

		if (
			event instanceof KeyboardEvent
				? event.key === "Escape"
				: !host.contains(target) && !target?.closest(".ch-menu")
		) {
			cleanup();
		}
	};

	document.addEventListener("pointerdown", closeOutside);
	document.addEventListener("keydown", closeOutside);

	return {
		host,
		labels,
		setCleanup: (next: () => void): void => {
			cleanup = next;
		},
		destroy: (): void => {
			document.removeEventListener("pointerdown", closeOutside);
			document.removeEventListener("keydown", closeOutside);
			host.remove();
		},
	};
}

/**
 * 将端口信息写入组件已创建的新连线，保留字段引用等图专属数据
 */
export function applyConnectionPorts<TData>(
	previous: TData,
	next: TData,
	ports: DiagramEdgeChange = {},
): TData {
	const before = previous as unknown as ConnectionCollections;
	const after = next as unknown as ConnectionCollections;
	const result = { ...after };

	for (const key of ["edges", "transitions", "relations"] as const) {
		if (!after[key]) {
			continue;
		}

		const previousIds = new Set<string>();
		const edges: ConnectionElement[] = [];

		for (const edge of before[key] || []) {
			previousIds.add(edge.id);
		}

		for (const edge of after[key] || []) {
			edges.push(previousIds.has(edge.id) ? edge : { ...edge, ...ports });
		}

		result[key] = edges;
	}

	return result as unknown as TData;
}
