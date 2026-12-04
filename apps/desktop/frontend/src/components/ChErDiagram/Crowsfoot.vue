<!--
以表格形式展示数据表字段，并用鸟足标记的连线表示表之间的一对一、一对多与多对多关系
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="[
			'ch-diagram',
			'ch-erdiagram',
			`is-${currentLook}`,
			{ 'is-editable': editable, 'is-in': isShown },
		]"
		:style="{
			height: typeof height === 'number' ? `${height}px` : height,
		}"
		tabindex="0"
		role="group"
		aria-label="实体关系图"
	>
		<svg class="ch-diagram__svg">
			<g class="ch-diagram__world">
				<g class="ch-diagram__edges">
					<ErRelation
						v-for="relation in normalized.relations"
						:key="relation.id"
						:relation="relation"
						:drawing="geometry.drawings[relation.id]"
						:label="geometry.labels[relation.id] || null"
						:label-point="
							geometry.labelPoints[relation.id] || geometry.drawings[relation.id].labelPoint
						"
						:order="(geometry.ranks[relation.from] || 0) + 1"
						:is-selected="selection.includes(relation.id)"
						:is-highlighted="highlightedRelationIds.has(relation.id)"
					/>
				</g>

				<g class="ch-diagram__nodes">
					<ErEntity
						v-for="entity in normalized.entities"
						:key="entity.id"
						:entity="entity"
						:box="geometry.entityBoxes[entity.id]"
						:measure="geometry.measures[entity.id]"
						:rank="geometry.ranks[entity.id] || 0"
						:look="currentLook"
						:seed="seed"
						:is-selected="selection.includes(entity.id)"
					/>
				</g>

				<g class="ch-diagram__fields">
					<template
						v-for="entity in normalized.entities"
						:key="`fields-${entity.id}`"
					>
						<ErField
							v-for="field in entity.fields"
							:key="field.id"
							:field="field"
							:box="geometry.fieldBoxes[field.id]"
							:name-block="geometry.measures[entity.id].nameBlocks[field.id]"
							:style="entity.style"
							:look="currentLook"
							:is-selected="selection.includes(field.id)"
							:is-editable="editable"
							:is-highlighted="highlightedFieldIds.has(field.id)"
							@hover="setHoveredFieldId"
						/>
					</template>
				</g>
			</g>
		</svg>

		<div
			v-if="!normalized.entities.length"
			class="ch-diagram__empty"
		>
			暂无内容
		</div>

		<div
			v-if="editable"
			class="ch-diagram__toolbar"
			data-diagram-ui
			data-diagram-toolbar
			role="toolbar"
			aria-label="新增实体"
		>
			<button
				type="button"
				class="ch-diagram__tool"

				title="新增实体"
				aria-label="新增实体"
				@click="addEntity"
				v-html="TABLE_ICON"
			></button>
		</div>

		<div
			v-if="singleEntityId"
			class="ch-erdiagram__anchor"
			data-diagram-ui
			:data-anchor-id="singleEntityId"
		>
			<button
				title="添加字段"
				aria-label="添加字段"
				type="button"
				class="ch-erdiagram__anchor-btn"
				@click="addField(singleEntityId)"
			>
				添加字段
			</button>
		</div>

		<div
			class="ch-diagram__zoom"
			data-diagram-ui
			role="toolbar"
			aria-label="缩放"
		>
			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="out"

				title="缩小"
				aria-label="缩小"
				v-html="DIAGRAM_ICONS.zoomOut"
			></button>

			<span
				class="ch-diagram__zoom-label"
				title="当前缩放"
				data-zoom-label
			></span>

			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="in"

				title="放大"
				aria-label="放大"
				v-html="DIAGRAM_ICONS.zoomIn"
			></button>

			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="fit"

				title="适应画布"
				aria-label="适应画布"
				v-html="DIAGRAM_ICONS.fit"
			></button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";

import ErEntity from "@/components/ChErDiagram/ErEntity.vue";
import ErField from "@/components/ChErDiagram/ErField.vue";
import ErRelation from "@/components/ChErDiagram/ErRelation.vue";
import {
	buildLabelPoints,
	buildRelationDrawing,
	ceilToStep,
	DEFAULT_HEIGHT,
	DEFAULT_SEED,
	EDITOR_HEIGHT,
	EDITOR_WIDTH,
	FIELD_ROW_HEIGHT,
	getAllEntityBoxes,
	getFieldFontSize,
	getTitleOptions,
	HALF,
	HEADER_HEIGHT,
	KEY_BADGE_WIDTH,
	KEY_GAP,
	LABEL_OPTIONS,
	MIN_ENTITY_WIDTH,
	NAME_TYPE_GAP,
	NODE_GAP,
	normalizeCardinality,
	normalizeData,
	RANK_GAP_LR,
	ROW_PAD_X,
	STYLE_SCHEMA,
	TABLE_ICON,
	measureTypeWidth,
} from "@/components/ChErDiagram/erUtils";
import { useDiagram } from "@/composables/useDiagram";
import {
	buildParallelIndex, applyEdgeChangeToItems,
	applyEdgeDrawing,
	applyStyleChangeToItems,
	buildTextBlock,
	createDiagramId,
	DIAGRAM_ICONS,
	findEdgeElement,
	getFontSizePx,
	layoutLayered,
	snapToGrid,
} from "@/utils/diagram";

import type {
	ErEntity as ErEntityItem,
	ErEntityMeasure,
	ErRelation as ErRelationItem,
	ErRouteContext,
} from "@/components/ChErDiagram/erUtils";
import type { DiagramClipboard } from "@/composables/useDiagram";
import type {
	DiagramEdgeChange,
	DiagramBox,
	DiagramDirection,
	DiagramEdgeDrawing,
	DiagramLook,
	DiagramPoint,
	DiagramStyleChange,
	DiagramStyleSelection,
	DiagramTextBlock,
	ErDiagramData,
	ErDiagramEntity,
	ErDiagramField,
	ErDiagramRelation,
} from "@/types";

interface ErDiagramProps {
	data?: ErDiagramData;
	direction?: DiagramDirection;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
}

interface ErGeometry {
	entities: ErEntityItem[];
	relations: ErRelationItem[];
	entityBoxes: Record<string, DiagramBox>;
	fieldBoxes: Record<string, DiagramBox>;
	nodeBoxes: Record<string, DiagramBox>;
	entityFields: Record<string, string[]>;
	fieldMeta: Record<string, { entityId: string; index: number }>;
	measures: Record<string, ErEntityMeasure>;
	labels: Record<string, DiagramTextBlock>;
	drawings: Record<string, DiagramEdgeDrawing>;
	labelPoints: Record<string, DiagramPoint>;
	ranks: Record<string, number>;
}

const EMPTY_DATA: ErDiagramData = {
	entities: [],
	relations: [],
};

const props = withDefaults(defineProps<ErDiagramProps>(), {
	data: undefined,
	direction: "LR",
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	height: DEFAULT_HEIGHT,
});

const emit = defineEmits<{
	change: [data: ErDiagramData];
	select: [ids: string[]];
}>();

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));

const currentDirection = computed<DiagramDirection>(() => (props.direction === "LR" ? "LR" : "TB"));

const hoveredFieldId = ref<string | null>(null);

function setHoveredFieldId(fieldId: string | null): void {
	hoveredFieldId.value = fieldId;
}

const diagram = useDiagram<ErDiagramData>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: ErDiagramData) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getEdgeNodeBoxes: (): Record<string, DiagramBox> => geometry.value.entityBoxes,
	getEdgeDrawing: (id: string): DiagramEdgeDrawing | null => geometry.value.drawings[id] || null,
	buildAdjustedData: (current: ErDiagramData, id: string, change: DiagramEdgeChange) => ({
		...current,
		relations: applyEdgeChangeToItems(current.relations || [], id, change),
	}),
	getNodeBoxes: (): Record<string, DiagramBox> => geometry.value.nodeBoxes,
	getElementIds: (next: ErDiagramData) => {
		const ids: string[] = [];

		for (const entity of next.entities || []) {
			ids.push(entity.id);

			for (const field of entity.fields || []) {
				ids.push(field.id);
			}
		}

		for (const relation of next.relations || []) {
			ids.push(relation.id);
		}

		return ids;
	},
	getAllIds: (): string[] => {
		const ids: string[] = [];

		for (const entity of normalized.value.entities) {
			ids.push(entity.id);
		}

		for (const relation of normalized.value.relations) {
			ids.push(relation.id);
		}

		return ids;
	},
	getAnchorPoint: (id: string) => getAnchorPoint(id),
	onPreviewMove: (offsets: Record<string, DiagramPoint>) => {
		previewMove(offsets);
	},
	buildMovedData: (current: ErDiagramData, positions: Record<string, DiagramPoint>) =>
		buildMovedData(current, positions),
	buildConnectedData: (current: ErDiagramData, fromId: string, toId: string) =>
		buildConnectedData(current, fromId, toId),
	buildDeletedData: (current: ErDiagramData, ids: string[]) => buildDeletedData(current, ids),
	buildClonedData: (
		current: ErDiagramData,
		source: DiagramClipboard<ErDiagramData>,
		offset: DiagramPoint,
	) => buildClonedData(current, source, offset),
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: ErDiagramData, ids: string[]) => getStyleSelection(current, ids),
	buildStyledData: (current: ErDiagramData, ids: string[], change: DiagramStyleChange) =>
		buildStyledData(current, ids, change),
	onEditText: (id: string) => {
		editText(id);
	},
});

const rootRef = diagram.rootRef;
const data = diagram.data;
const selection = diagram.selection;
const isShown = diagram.isShown;
const fontVersion = diagram.fontVersion;
const setSelection = diagram.setSelection;
const commit = diagram.commit;
const openEditor = diagram.openEditor;
const getController = diagram.getController;

const normalized = computed<{ entities: ErEntityItem[]; relations: ErRelationItem[] }>(() =>
	normalizeData(data.value),
);

const geometry = computed<ErGeometry>(() => {
	void fontVersion.value;
	const entities = normalized.value.entities;
	const relations = normalized.value.relations;
	const measures: Record<string, ErEntityMeasure> = {};
	const layoutNodes = [];
	const fieldBoxes: Record<string, DiagramBox> = {};
	const entityFields: Record<string, string[]> = {};
	const fieldMeta: Record<string, { entityId: string; index: number }> = {};

	for (const entity of entities) {
		const title = buildTextBlock(entity.name, getTitleOptions(entity.style));
		const fieldFormal = getFieldFontSize(entity.style, "formal");
		const fieldSketch = getFieldFontSize(entity.style, "sketch");
		const nameBlocks: Record<string, DiagramTextBlock> = {};
		const typeWidths: Record<string, number> = {};
		let maxRowWidth = 0;

		for (const field of entity.fields) {
			const nameBlock = buildTextBlock(field.name, {
				maxWidth: 9999,
				formalSize: fieldFormal,
				sketchSize: fieldSketch,
				lineHeight: FIELD_ROW_HEIGHT,
			});

			nameBlocks[field.id] = nameBlock;
			const typeText = `${field.type}${field.nullable ? "?" : ""}`;

			typeWidths[field.id] = measureTypeWidth(typeText, fieldFormal, fieldSketch);
			const keyWidth = field.key ? KEY_BADGE_WIDTH + KEY_GAP : 0;

			maxRowWidth = Math.max(
				maxRowWidth,
				keyWidth + nameBlock.width + NAME_TYPE_GAP + typeWidths[field.id],
			);
		}

		const width = Math.max(
			MIN_ENTITY_WIDTH,
			ceilToStep(Math.max(title.width, maxRowWidth) + ROW_PAD_X * HALF),
		);

		measures[entity.id] = {
			title,
			nameBlocks,
			typeWidths,
			width,
			height: HEADER_HEIGHT + entity.fields.length * FIELD_ROW_HEIGHT,
		};
		layoutNodes.push({
			id: entity.id,
			width: measures[entity.id].width,
			height: measures[entity.id].height,
			position: entity.position || null,
		});
	}

	const result = layoutLayered(layoutNodes, relations, {
		direction: currentDirection.value,
		rankGap: RANK_GAP_LR,
		nodeGap: NODE_GAP,
	});
	const entityBoxes: Record<string, DiagramBox> = {};
	const nodeBoxes: Record<string, DiagramBox> = {};

	for (const node of layoutNodes) {
		entityBoxes[node.id] = {
			x: result.positions[node.id].x,
			y: result.positions[node.id].y,
			width: node.width,
			height: node.height,
		};
		nodeBoxes[node.id] = entityBoxes[node.id];
	}

	for (const entity of entities) {
		const box = entityBoxes[entity.id];
		const fieldIds: string[] = [];

		for (const [index, field] of entity.fields.entries()) {
			const fieldBox: DiagramBox = {
				x: box.x,
				y: box.y + HEADER_HEIGHT + index * FIELD_ROW_HEIGHT,
				width: box.width,
				height: FIELD_ROW_HEIGHT,
			};

			fieldBoxes[field.id] = fieldBox;
			nodeBoxes[field.id] = fieldBox;
			fieldMeta[field.id] = {
				entityId: entity.id,
				index,
			};
			fieldIds.push(field.id);
		}

		entityFields[entity.id] = fieldIds;
	}

	const labels: Record<string, DiagramTextBlock> = {};

	for (const relation of relations) {
		if (relation.label) {
			labels[relation.id] = buildTextBlock(relation.label, LABEL_OPTIONS);
		}
	}

	const routeContext: ErRouteContext = {
		parallel: buildParallelIndex(relations),
		look: currentLook.value,
		seed: props.seed,
		direction: currentDirection.value,
		entityBoxes,
		fieldBoxes,
	};
	const drawings: Record<string, DiagramEdgeDrawing> = {};
	const lines: Array<{ id: string; points: DiagramPoint[] }> = [];

	for (const relation of relations) {
		drawings[relation.id] = buildRelationDrawing(relation, routeContext);
		lines.push({
			id: relation.id,
			points: drawings[relation.id].points,
		});
	}

	return {
		entities,
		relations,
		entityBoxes,
		fieldBoxes,
		nodeBoxes,
		entityFields,
		fieldMeta,
		measures,
		labels,
		drawings,
		labelPoints: buildLabelPoints(
			relations,
			drawings,
			labels,
			getAllEntityBoxes(entityBoxes),
			lines,
		),
		ranks: result.ranks,
	};
});

/**
 * 拖动中更新字段行位置并重绘相连关系
 * @param offsets 被拖动元素的位移
 */
function previewMove(offsets: Record<string, DiagramPoint>): void {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	const entityBoxes: Record<string, DiagramBox> = {
		...geometry.value.entityBoxes,
	};
	const fieldBoxes: Record<string, DiagramBox> = {
		...geometry.value.fieldBoxes,
	};

	for (const id of Object.keys(offsets)) {
		const box = geometry.value.nodeBoxes[id];

		if (!box) {
			continue;
		}

		if (geometry.value.fieldMeta[id]) {
			fieldBoxes[id] = {
				...box,
				x: box.x + offsets[id].x,
				y: box.y + offsets[id].y,
			};
		} else {
			entityBoxes[id] = {
				...box,
				x: box.x + offsets[id].x,
				y: box.y + offsets[id].y,
			};
		}
	}

	for (const entityId of Object.keys(offsets)) {
		const fieldIds = geometry.value.entityFields[entityId];

		if (!fieldIds) {
			continue;
		}

		for (const fieldId of fieldIds) {
			const origin = geometry.value.fieldBoxes[fieldId];
			const element = root.querySelector(`[data-node-id="${fieldId}"]`);

			fieldBoxes[fieldId] = {
				...origin,
				x: origin.x + offsets[entityId].x,
				y: origin.y + offsets[entityId].y,
			};

			if (element) {
				element.setAttribute(
					"transform",
					`translate(${fieldBoxes[fieldId].x} ${fieldBoxes[fieldId].y})`,
				);
			}
		}
	}

	const routeContext: ErRouteContext = {
		parallel: buildParallelIndex(geometry.value.relations),
		look: currentLook.value,
		seed: props.seed,
		direction: currentDirection.value,
		entityBoxes,
		fieldBoxes,
	};

	for (const relation of geometry.value.relations) {
		const isTouched =
			offsets[relation.from] ||
			offsets[relation.to] ||
			offsets[relation.fromField || ""] ||
			offsets[relation.toField || ""];

		if (!isTouched) {
			continue;
		}

		const drawing = buildRelationDrawing(relation, routeContext);
		const element = findEdgeElement(root, relation.id);

		if (element) {
			applyEdgeDrawing(element, {
				...drawing,
				labelPoint: drawing.labelPoint,
			});
		}
	}
}

/**
 * 读取样式面板需要的选中元素样式
 * @param current 当前数据
 * @param ids 选中元素
 */
function getStyleSelection(current: ErDiagramData, ids: string[]): DiagramStyleSelection {
	const result: DiagramStyleSelection = {
		nodes: [],
		edges: [],
	};

	for (const entity of current.entities || []) {
		if (ids.includes(entity.id)) {
			result.nodes.push({
				style: entity.style || {},
			});
		}
	}

	for (const relation of current.relations || []) {
		if (ids.includes(relation.id)) {
			result.edges.push({
			...relation.style,
			strokeStyle: relation.style?.strokeStyle || (relation.identifying === false ? "dashed" : "solid"),
			properties: {
				fromCardinality: normalizeCardinality(relation.fromCardinality),
				toCardinality: normalizeCardinality(relation.toCardinality),
				identifying: String(relation.identifying !== false),
			},
		});
		}
	}

	return result;
}

/**
 * 把样式面板的修改写入选中元素；关系的反转同时交换字段与基数
 * @param current 当前数据
 * @param ids 选中元素
 * @param change 样式修改
 */
function buildStyledData(
	current: ErDiagramData,
	ids: string[],
	change: DiagramStyleChange,
): ErDiagramData | null {
	if (change.target === "node") {
		return {
			...current,
			entities: applyStyleChangeToItems(current.entities || [], ids, change),
		};
	}

	const relations: ErDiagramRelation[] = [];

	for (const relation of current.relations || []) {
		if (!ids.includes(relation.id)) {
			relations.push(relation);
			continue;
		}

		const next: ErDiagramRelation = {
			...relation,
		};

		if (change.property) {
			const { key, value } = change.property;

			if (key === "fromCardinality" || key === "toCardinality") {
				next[key] = normalizeCardinality(value);
			} else if (key === "identifying") {
				next.identifying = value === "true";
			}
		}

		if (change.reset) {
			delete next.style;
			delete next.waypoints;
			delete next.labelOffset;
		}

		if (change.patch) {
			next.style = {
				...(relation.style || {}),
				...change.patch,
			};
		}

		if (change.reverse) {
			next.from = relation.to;
			next.to = relation.from;
			next.fromField = relation.toField;
			next.toField = relation.fromField;
			next.fromCardinality = relation.toCardinality;
			next.toCardinality = relation.fromCardinality;
		}

		relations.push(next);
	}

	return {
		...current,
		relations,
	};
}

/**
 * 提交移动结果：实体写入坐标，字段行按新位置重排
 * @param current 当前数据
 * @param positions 移动后的坐标
 */
function buildMovedData(
	current: ErDiagramData,
	positions: Record<string, DiagramPoint>,
): ErDiagramData {
	const movedEntities: Record<string, DiagramPoint> = {};
	const movedFields: Record<string, DiagramPoint> = {};

	for (const id of Object.keys(positions)) {
		if (geometry.value.fieldMeta[id]) {
			movedFields[id] = positions[id];
		} else {
			movedEntities[id] = positions[id];
		}
	}

	const entities: ErDiagramEntity[] = [];

	for (const entity of current.entities || []) {
		if (!movedEntities[entity.id]) {
			entities.push(entity);
			continue;
		}

		entities.push({
			...entity,
			position: movedEntities[entity.id],
		});
	}

	if (Object.keys(movedFields).length) {
		for (let entityIndex = 0; entityIndex < entities.length; entityIndex++) {
			const entity = entities[entityIndex];
			let fields = entity.fields;

			for (const fieldId of Object.keys(movedFields)) {
				const meta = geometry.value.fieldMeta[fieldId];

				if (!meta || meta.entityId !== entity.id || entity.fields.length <= 1) {
					continue;
				}

				const entityBox = geometry.value.entityBoxes[entity.id];
				const targetIndex = Math.max(
					0,
					Math.min(
						entity.fields.length - 1,
						Math.round((movedFields[fieldId].y - entityBox.y - HEADER_HEIGHT) / FIELD_ROW_HEIGHT),
					),
				);
				const oldIndex = entity.fields.findIndex((field) => field.id === fieldId);

				if (oldIndex < 0 || oldIndex === targetIndex) {
					continue;
				}

				const reordered = entity.fields.slice();
				const removed = reordered.splice(oldIndex, 1)[0];

				reordered.splice(targetIndex, 0, removed);
				fields = reordered;
			}

			if (fields !== entity.fields) {
				entities[entityIndex] = {
					...entity,
					fields,
				};
			}
		}
	}

	return {
		...current,
		entities,
	};
}

/**
 * 从一个字段拖到另一个字段创建关系，默认为一对多
 * @param current 当前数据
 * @param fromId 起点字段
 * @param toId 终点字段
 */
function buildConnectedData(
	current: ErDiagramData,
	fromId: string,
	toId: string,
): ErDiagramData | null {
	const fromMeta = geometry.value.fieldMeta[fromId];
	const toMeta = geometry.value.fieldMeta[toId];

	if (!fromMeta || !toMeta || fromId === toId) {
		return null;
	}

	return {
		...current,
		relations: [
			...(current.relations || []),
			{
				id: createDiagramId("rel"),
				from: fromMeta.entityId,
				to: toMeta.entityId,
				fromField: fromId,
				toField: toId,
				fromCardinality: "one",
				toCardinality: "many",
				identifying: true,
			},
		],
	};
}

/**
 * 删除实体或字段或关系；删除字段时引用它的关系改为从实体边框连出
 * @param current 当前数据
 * @param ids 待删除元素
 */
function buildDeletedData(current: ErDiagramData, ids: string[]): ErDiagramData {
	const entities: ErDiagramEntity[] = [];

	for (const entity of current.entities || []) {
		if (ids.includes(entity.id)) {
			continue;
		}

		const fields: ErDiagramField[] = [];

		for (const field of entity.fields || []) {
			if (!ids.includes(field.id)) {
				fields.push(field);
			}
		}

		entities.push({
			...entity,
			fields,
		});
	}

	const relations: ErDiagramRelation[] = [];

	for (const relation of current.relations || []) {
		if (ids.includes(relation.id) || ids.includes(relation.from) || ids.includes(relation.to)) {
			continue;
		}

		const next: ErDiagramRelation = {
			...relation,
		};

		if (relation.fromField && ids.includes(relation.fromField)) {
			delete next.fromField;
		}

		if (relation.toField && ids.includes(relation.toField)) {
			delete next.toField;
		}

		relations.push(next);
	}

	return {
		...current,
		entities,
		relations,
	};
}

/**
 * 复制选中的实体连同字段，选中实体之间的关系一并复制，id 全部重新生成
 * @param current 当前数据
 * @param source 复制来源
 * @param offset 复制位移
 */
function buildClonedData(
	current: ErDiagramData,
	source: DiagramClipboard<ErDiagramData>,
	offset: DiagramPoint,
): { data: ErDiagramData; ids: string[] } | null {
	const entityIdMap = new Map<string, string>();
	const fieldIdMap = new Map<string, string>();
	const clonedEntities: ErDiagramEntity[] = [];
	const clonedRelations: ErDiagramRelation[] = [];
	const clonedIds: string[] = [];

	for (const entity of source.data.entities || []) {
		const box = source.boxes[entity.id];

		if (!source.ids.includes(entity.id) || !box) {
			continue;
		}

		const newEntityId = createDiagramId("entity");

		entityIdMap.set(entity.id, newEntityId);
		clonedIds.push(newEntityId);
		const fields: ErDiagramField[] = [];

		for (const field of entity.fields || []) {
			const newFieldId = createDiagramId("field");

			fieldIdMap.set(field.id, newFieldId);
			clonedIds.push(newFieldId);
			fields.push({
				...field,
				id: newFieldId,
			});
		}

		clonedEntities.push({
			...entity,
			id: newEntityId,
			fields,
			position: {
				x: box.x + offset.x,
				y: box.y + offset.y,
			},
		});
	}

	for (const relation of source.data.relations || []) {
		const from = entityIdMap.get(relation.from);
		const to = entityIdMap.get(relation.to);

		if (!from || !to) {
			continue;
		}

		const newRelationId = createDiagramId("rel");

		clonedIds.push(newRelationId);
		const next: ErDiagramRelation = {
			...relation,
			id: newRelationId,
			from,
			to,
		};

		if (relation.fromField) {
			const mappedFrom = fieldIdMap.get(relation.fromField);

			if (mappedFrom) {
				next.fromField = mappedFrom;
			} else {
				delete next.fromField;
			}
		}

		if (relation.toField) {
			const mappedTo = fieldIdMap.get(relation.toField);

			if (mappedTo) {
				next.toField = mappedTo;
			} else {
				delete next.toField;
			}
		}

		clonedRelations.push(next);
	}

	if (!clonedEntities.length) {
		return null;
	}

	return {
		data: {
			...current,
			entities: [...(current.entities || []), ...clonedEntities],
			relations: [...(current.relations || []), ...clonedRelations],
		},
		ids: clonedIds,
	};
}

/**
 * 读取视口锚点：实体为底部中点，关系为标签位置
 * @param id 实体或关系 id
 */
function getAnchorPoint(id: string): DiagramPoint | null {
	const box = geometry.value.entityBoxes[id];

	if (box) {
		return {
			x: box.x + box.width / HALF,
			y: box.y + box.height,
		};
	}

	return (
		geometry.value.labelPoints[id] ||
		(geometry.value.drawings[id] ? geometry.value.drawings[id].labelPoint : null)
	);
}

/**
 * 查找字段所属实体与字段对象
 * @param id 字段 id
 */
function findField(id: string): { entity: ErDiagramEntity; field: ErDiagramField } | null {
	for (const entity of data.value.entities || []) {
		for (const field of entity.fields || []) {
			if (field.id === id) {
				return {
					entity,
					field,
				};
			}
		}
	}

	return null;
}

/**
 * 解析字段编辑框的"字段名 类型"格式
 * @param value 编辑框内容
 */
function parseFieldValue(value: string): { name: string; type: string; nullable: boolean } {
	const parts = value.trim().split(/\s+/);
	const name = parts[0] || "";
	let type = "";
	let nullable = false;

	if (parts.length >= HALF) {
		type = parts[1];

		if (type.endsWith("?")) {
			nullable = true;
			type = type.slice(0, -1);
		}
	}

	return {
		name,
		type,
		nullable,
	};
}

/**
 * 打开实体名、字段或关系名的原地编辑
 * @param id 实体、字段或关系 id
 */
function editText(id: string): void {
	const entityBox = geometry.value.entityBoxes[id];

	if (entityBox) {
		const entity = normalized.value.entities.find((item) => item.id === id);

		openEditor({
			box: {
				x: entityBox.x + 2,
				y: entityBox.y + 2,
				width: entityBox.width - 4,
				height: HEADER_HEIGHT - 4,
			},
			value: entity ? entity.name : "",
			fontSize: getFontSizePx(entity ? entity.style.fontSize : undefined, currentLook.value),
			isSketch: currentLook.value === "sketch",
			onCommit: (value: string) => {
				updateEntityName(id, value.trim());
			},
		});

		return;
	}

	const fieldBox = geometry.value.fieldBoxes[id];

	if (fieldBox) {
		const found = findField(id);

		if (!found) {
			return;
		}

		const fieldValue = `${found.field.name} ${found.field.type}${found.field.nullable ? "?" : ""}`;

		openEditor({
			box: {
				x: fieldBox.x + 2,
				y: fieldBox.y + 1,
				width: fieldBox.width - 4,
				height: fieldBox.height - 2,
			},
			value: fieldValue,
			fontSize: getFieldFontSize(found.entity.style || {}, currentLook.value),
			isSketch: currentLook.value === "sketch",
			onCommit: (value: string) => {
				updateField(id, parseFieldValue(value));
			},
		});

		return;
	}

	const relation = normalized.value.relations.find((item) => item.id === id);
	const point = getAnchorPoint(id);

	if (!relation || !point) {
		return;
	}

	openEditor({
		box: {
			x: point.x - EDITOR_WIDTH / HALF,
			y: point.y - EDITOR_HEIGHT / HALF,
			width: EDITOR_WIDTH,
			height: EDITOR_HEIGHT,
		},
		value: relation.label || "",
		fontSize: currentLook.value === "sketch" ? LABEL_OPTIONS.sketchSize : LABEL_OPTIONS.formalSize,
		isSketch: currentLook.value === "sketch",
		onCommit: (value: string) => {
			updateRelationLabel(id, value.trim());
		},
	});
}

/**
 * 修改实体名
 * @param id 实体 id
 * @param name 新名称
 */
function updateEntityName(id: string, name: string): void {
	const entities: ErDiagramEntity[] = [];
	let isChanged = false;

	for (const entity of data.value.entities || []) {
		if (entity.id !== id) {
			entities.push(entity);
			continue;
		}

		isChanged = isChanged || entity.name !== name;
		entities.push({
			...entity,
			name,
		});
	}

	if (isChanged) {
		commit({
			...data.value,
			entities,
		});
	}
}

/**
 * 修改一个字段
 * @param id 字段 id
 * @param patch 字段新值
 */
function updateField(id: string, patch: { name: string; type: string; nullable: boolean }): void {
	const entities: ErDiagramEntity[] = [];
	let isChanged = false;

	for (const entity of data.value.entities || []) {
		const fields: ErDiagramField[] = [];
		let entityChanged = false;

		for (const field of entity.fields || []) {
			if (field.id !== id) {
				fields.push(field);
				continue;
			}

			const next: ErDiagramField = {
				...field,
				name: patch.name,
				type: patch.type,
				nullable: patch.nullable,
			};

			entityChanged =
				entityChanged ||
				field.name !== patch.name ||
				field.type !== patch.type ||
				Boolean(field.nullable) !== patch.nullable;
			fields.push(next);
		}

		isChanged = isChanged || entityChanged;
		entities.push(
			entityChanged
				? {
						...entity,
						fields,
					}
				: entity,
		);
	}

	if (isChanged) {
		commit({
			...data.value,
			entities,
		});
	}
}

/**
 * 修改关系名，清空时移除该字段
 * @param id 关系 id
 * @param label 关系名
 */
function updateRelationLabel(id: string, label: string): void {
	const relations: ErDiagramRelation[] = [];
	let isChanged = false;

	for (const relation of data.value.relations || []) {
		if (relation.id !== id) {
			relations.push(relation);
			continue;
		}

		const next: ErDiagramRelation = {
			...relation,
			label,
		};

		if (!label) {
			delete next.label;
		}

		isChanged = isChanged || (relation.label || "") !== label;
		relations.push(next);
	}

	if (isChanged) {
		commit({
			...data.value,
			relations,
		});
	}
}

/**
 * 在可见区域中央新增实体并进入文字编辑
 */
function addEntity(): void {
	const controller = getController();

	if (!controller) {
		return;
	}

	const id = createDiagramId("entity");
	const center = controller.getWorldCenter();

	commit({
		...data.value,
		entities: [
			...(data.value.entities || []),
			{
				id,
				name: "实体",
				fields: [],
				position: {
					x: snapToGrid(center.x - MIN_ENTITY_WIDTH / HALF),
					y: snapToGrid(center.y - HEADER_HEIGHT / HALF),
				},
			},
		],
	});
	setSelection([id]);
	void nextTick(() => {
		editText(id);
	});
}

/**
 * 为选中实体添加一个字段并进入文字编辑
 * @param entityId 实体 id
 */
function addField(entityId: string): void {
	const id = createDiagramId("field");
	const entities: ErDiagramEntity[] = [];

	for (const entity of data.value.entities || []) {
		if (entity.id !== entityId) {
			entities.push(entity);
			continue;
		}

		entities.push({
			...entity,
			fields: [
				...(entity.fields || []),
				{
					id,
					name: "字段",
					type: "类型",
				},
			],
		});
	}

	commit({
		...data.value,
		entities,
	});
	setSelection([id]);
	void nextTick(() => {
		editText(id);
	});
}



const selectedEntityIds = computed(() => {
	const ids: string[] = [];

	for (const entity of normalized.value.entities) {
		if (selection.value.includes(entity.id)) {
			ids.push(entity.id);
		}
	}

	return ids;
});

const selectedRelationIds = computed(() => {
	const ids: string[] = [];

	for (const relation of normalized.value.relations) {
		if (selection.value.includes(relation.id)) {
			ids.push(relation.id);
		}
	}

	return ids;
});

const singleEntityId = computed(() =>
	selectedEntityIds.value.length === 1 && selectedRelationIds.value.length === 0
		? selectedEntityIds.value[0]
		: null,
);

const highlightedRelationIds = computed(() => {
	const ids = new Set<string>();

	if (!hoveredFieldId.value) {
		return ids;
	}

	for (const relation of normalized.value.relations) {
		if (relation.fromField === hoveredFieldId.value || relation.toField === hoveredFieldId.value) {
			ids.add(relation.id);
		}
	}

	return ids;
});

const highlightedFieldIds = computed(() => {
	const ids = new Set<string>();

	if (!hoveredFieldId.value) {
		return ids;
	}

	for (const relation of normalized.value.relations) {
		if (relation.fromField === hoveredFieldId.value || relation.toField === hoveredFieldId.value) {
			if (relation.fromField && relation.fromField !== hoveredFieldId.value) {
				ids.add(relation.fromField);
			}

			if (relation.toField && relation.toField !== hoveredFieldId.value) {
				ids.add(relation.toField);
			}
		}
	}

	return ids;
});

defineExpose(useDiagramExport(rootRef, "实体关系图"));
</script>
