<!--
用参与者生命线与带箭头消息展示按时间顺序的交互，支持商务与手绘两种外观、激活条、组合片段与画布内编辑
创建日期：2026-10-14
修改日期：2026-10-15
-->
<template>
	<div
		ref="rootRef"
		:class="['ch-diagram', 'ch-sequence', `is-${currentLook}`, { 'is-editable': editable, 'is-in': isShown }]"
		:style="{
			height: rootHeight,
		}"
		tabindex="0"
		role="group"
		aria-label="时序图"
	>
		<svg
			ref="svgRef"
			class="ch-diagram__svg"
		>
			<g
				class="ch-diagram__world"
			>
				<g
					class="ch-sequence__fragments"
				>
					<g
						v-for="view in layout.fragments"
						:key="view.fragment.id"
						class="ch-sequence__fragment"
					>
						<rect
							class="ch-sequence__fragment-frame"
							:x="view.box.x"
							:y="view.box.y"
							:width="view.box.width"
							:height="view.box.height"
							rx="6"
						>
						</rect>

						<path
							class="ch-sequence__fragment-label"
							:d="`M${view.labelBox.x} ${view.labelBox.y}H${view.labelBox.x + view.labelBox.width}V${view.labelBox.y + view.labelBox.height}H${view.labelBox.x}Z`"
						>
						</path>

						<text
							class="ch-sequence__fragment-label-text"
							:x="view.labelBox.x + FRAGMENT_LABEL_W / HALF"
							:y="view.labelBox.y + FRAGMENT_LABEL_H / HALF"
							text-anchor="middle"
							dominant-baseline="central"
						>
							{{ view.labelText }}
						</text>

						<line
							v-for="divider in view.dividers"
							:key="divider.branchIndex"
							class="ch-sequence__fragment-divider"
							:x1="view.box.x"
							:y1="divider.y"
							:x2="view.box.x + view.box.width"
							:y2="divider.y"
						>
						</line>

						<text
							v-for="(condition, index) in view.conditions"
							:key="index"
							class="ch-sequence__fragment-condition"
							:data-text-id="`fragment:${view.fragment.id}:${index}`"
							:x="condition.x"
							:y="condition.y + CONDITION_OPTIONS.lineHeight"
						>
							<tspan
								v-for="(line, lineIndex) in condition.block.lines"
								:key="lineIndex"
								:x="condition.x"
								:y="condition.y + CONDITION_OPTIONS.lineHeight * (lineIndex + 1)"
							>
								{{ line }}
							</tspan>
						</text>
					</g>
				</g>

				<g
					class="ch-sequence__lifelines"
				>
					<line
						v-for="lifeline in layout.lifelines"
						:key="lifeline.participantId"
						class="ch-sequence__lifeline"
						:x1="lifeline.x"
						:y1="lifeline.top"
						:x2="lifeline.x"
						:y2="lifeline.bottom"
					>
					</line>
				</g>

				<g
					class="ch-sequence__activations"
				>
					<rect
						v-for="(activation, index) in layout.activations"
						:key="index"
						class="ch-sequence__activation"
						:x="activation.x"
						:y="activation.y"
						:width="ACTIVATION_WIDTH"
						:height="activation.height"
						rx="2"
					>
					</rect>
				</g>

				<g
					class="ch-sequence__messages"
				>
					<g
						v-for="view in layout.messages"
						:key="view.message.id"
						:class="['ch-diagram__edge', 'ch-sequence__message', buildStrokeClassNames(view.style.strokeWidth, view.strokeStyle), { 'is-selected': selection.includes(view.message.id) }]"
						:data-seq-message="view.message.id"
						:data-text-id="view.message.id"
						:style="{
							'--dg-order': view.index,
							...buildEdgeStyleVars({
								...view.style,
								strokeStyle: view.strokeStyle,
							}),
						}"
					>
						<path
							class="ch-diagram__edge-hit"
							data-part="hit"
							:d="view.drawing.hit"
						>
						</path>

						<path
							:class="['ch-diagram__edge-line', { 'is-draw': view.strokeStyle === 'solid' }]"
							data-part="line"
							:d="view.drawing.line"
							:path-length="view.strokeStyle === 'solid' ? 1 : undefined"
						>
						</path>

						<path
							class="ch-diagram__edge-head"
							data-part="head"
							:d="view.drawing.head"
						>
						</path>

						<path
							class="ch-diagram__edge-head-fill"
							data-part="head-fill"
							:d="view.drawing.headFill"
						>
						</path>

						<text
							class="ch-sequence__message-text"
							text-anchor="middle"
						>
							<tspan
								v-for="(line, lineIndex) in view.textBlock.lines"
								:key="lineIndex"
								:x="view.textX"
								:y="view.y - MESSAGE_TEXT_GAP - view.textBlock.height + MESSAGE_OPTIONS.lineHeight * (lineIndex + 1)"
							>
								{{ line }}
							</tspan>
						</text>
					</g>
				</g>

				<g
					class="ch-sequence__participants"
				>
					<g
						v-for="view in layout.participants"
						:key="view.participant.id"
						:class="['ch-diagram__node', 'ch-sequence__participant', buildStrokeClassNames(view.participant.style.strokeWidth, view.participant.style.strokeStyle), { 'is-selected': selection.includes(view.participant.id) }]"
						:data-seq-participant="view.participant.id"
						:data-text-id="view.participant.id"
						:style="{
							'--dg-order': view.index,
							...buildNodeStyleVars(view.participant.style, currentLook),
						}"
					>
						<g
							class="ch-diagram__node-body"
						>
							<g
								v-if="view.kind === 'actor'"
								class="ch-sequence__actor"
							>
								<path
									class="ch-sequence__actor-head"
									:d="actorFigures[view.participant.id].head"
								>
								</path>

								<path
									class="ch-sequence__actor-body"
									:d="actorFigures[view.participant.id].body"
								>
								</path>
							</g>

							<g
								v-else
								class="ch-sequence__participant-shape"
								:transform="`translate(${view.shapeBox.x} ${view.shapeBox.y})`"
							>
								<path
									class="ch-diagram__shape-fill"
									:d="participantDrawings[view.participant.id].fill"
								>
								</path>

								<path
									v-if="participantDrawings[view.participant.id].hachure"
									class="ch-diagram__shape-hachure"
									:d="participantDrawings[view.participant.id].hachure"
								>
								</path>

								<path
									class="ch-diagram__shape-stroke"
									:d="participantDrawings[view.participant.id].stroke"
								>
								</path>
							</g>

							<text
								class="ch-diagram__text ch-sequence__participant-name"
								text-anchor="middle"
							>
								<tspan
									v-for="(line, lineIndex) in view.nameBlock.lines"
									:key="lineIndex"
									:x="view.lifelineX"
									:y="view.nameY - (view.nameBlock.lines.length - 1) * view.lineHeight / HALF + view.lineHeight * lineIndex"
								>
									{{ line }}
								</tspan>
							</text>
						</g>

						<circle
							v-if="editable"
							class="ch-sequence__port"
							:data-seq-port="view.participant.id"
							:cx="view.lifelineX"
							:cy="layout.lifelineTop - 8"
							r="4.5"
						>
						</circle>
					</g>
				</g>

				<g
					class="ch-sequence__notes"
				>
					<g
						v-for="view in layout.notes"
						:key="view.note.id"
						:class="['ch-sequence__note', { 'is-selected': selection.includes(view.note.id) }]"
						:data-seq-note="view.note.id"
						:data-text-id="view.note.id"
					>
						<path
							class="ch-sequence__note-connector"
							:d="`M${view.connector[0].x} ${view.connector[0].y}L${view.connector[1].x} ${view.connector[1].y}`"
						>
						</path>

						<path
							class="ch-sequence__note-shape"
							:d="buildNotePath(view.box, view.fold)"
						>
						</path>

						<text
							class="ch-sequence__note-text"
						>
							<tspan
								v-for="(line, lineIndex) in view.block.lines"
								:key="lineIndex"
								:x="view.box.x + NOTE_PAD"
								:y="view.box.y + NOTE_PAD + NOTE_OPTIONS.lineHeight * (lineIndex + 1)"
							>
								{{ line }}
							</tspan>
						</text>
					</g>
				</g>

				<path
					ref="connectorRef"
					class="ch-diagram__connector"
					d=""
					style="display: none"
				>
				</path>
			</g>
		</svg>

		<div
			v-if="isEmpty"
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
			aria-label="新增元素"
		>
			<button
				type="button"
				class="ch-diagram__tool"
				title="新增参与者"
				aria-label="新增参与者"
				@click="addParticipant"
				v-html="ADD_PARTICIPANT_ICON"
			>
			</button>

			<button
				type="button"
				class="ch-diagram__tool"
				title="新增片段"
				aria-label="新增片段"
				@click="addFragment"
				v-html="ADD_FRAGMENT_ICON"
			>
			</button>

			<button
				type="button"
				class="ch-diagram__tool"
				title="新增备注"
				aria-label="新增备注"
				@click="addNote"
				v-html="ADD_NOTE_ICON"
			>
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
			>
			</button>

			<span
				class="ch-diagram__zoom-label"
				title="当前缩放"
				data-zoom-label
			>
			</span>

			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="in"
				title="放大"
				aria-label="放大"
				v-html="DIAGRAM_ICONS.zoomIn"
			>
			</button>

			<button
				type="button"
				class="ch-diagram__tool"
				data-zoom="fit"
				title="适应画布"
				aria-label="适应画布"
				v-html="DIAGRAM_ICONS.fit"
			>
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useDiagramExport } from "@/composables/useDiagramExport";
import { useDiagram } from "@/composables/useDiagram";
import { applyStyleChangeToItems, buildEdgeStyleVars, buildNodeStyleVars, buildRoundedPolyline, buildSketchEllipse, buildSketchLine, buildStrokeClassNames, buildTextBlock, createDiagramId, createRandom, DIAGRAM_ICONS, drawArrowMarker, drawPolyline, drawShape, filterUniqueById, fitViewport, getArrowMarkerLength, getFontSizePx, getSketchFillStyle, getStrokeWidthPx, hashSeed, normalizeEdgeStyle, normalizeNodeStyle } from "@/utils/diagram";

import type { DiagramArrowKind, DiagramBox, DiagramEdgeDrawing, DiagramEdgeStyle, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramStrokeStyle, DiagramStyleChange, DiagramStyleSchema, DiagramStyleSelection, DiagramTextBlock, SequenceData, SequenceFragment, SequenceFragmentKind, SequenceMessage, SequenceMessageKind, SequenceNote, SequenceParticipant, SequenceParticipantKind } from "@/types";

interface SequenceProps {
	data?: SequenceData;
	look?: DiagramLook;
	editable?: boolean;
	seed?: number;
	height?: number | string;
	autoNumber?: boolean;
}

interface SeqParticipantView {
	participant: NormalizedParticipant;
	index: number;
	kind: SequenceParticipantKind;
	nameBlock: DiagramTextBlock;
	lineHeight: number;
	columnWidth: number;
	lifelineX: number;
	box: DiagramBox;
	shapeBox: DiagramBox;
	nameY: number;
	isNameInside: boolean;
}

interface SeqMessageView {
	message: NormalizedMessage;
	index: number;
	textBlock: DiagramTextBlock;
	text: string;
	fromX: number;
	toX: number;
	y: number;
	textX: number;
	isSelf: boolean;
	drawing: DiagramEdgeDrawing;
	endArrow: DiagramArrowKind;
	startArrow: DiagramArrowKind;
	strokeStyle: DiagramStrokeStyle;
	strokeWidth: number;
	style: DiagramEdgeStyle;
}

interface SeqActivationView {
	participantId: string;
	x: number;
	y: number;
	height: number;
	depth: number;
}

interface SeqFragmentView {
	fragment: SequenceFragment;
	box: DiagramBox;
	labelText: string;
	labelBox: DiagramBox;
	dividers: Array<{ y: number; branchIndex: number }>;
	conditions: Array<{ text: string; block: DiagramTextBlock; x: number; y: number }>;
}

interface SeqNoteView {
	note: SequenceNote;
	box: DiagramBox;
	fold: number;
	connector: DiagramPoint[];
	block: DiagramTextBlock;
}

interface SeqLifelineView {
	participantId: string;
	x: number;
	top: number;
	bottom: number;
}

interface SeqLayout {
	participants: SeqParticipantView[];
	messages: SeqMessageView[];
	activations: SeqActivationView[];
	fragments: SeqFragmentView[];
	notes: SeqNoteView[];
	lifelines: SeqLifelineView[];
	worldWidth: number;
	contentHeight: number;
	headerHeight: number;
	lifelineTop: number;
}

type NormalizedParticipant = SequenceParticipant & { kind: SequenceParticipantKind; style: DiagramNodeStyle };

type NormalizedMessage = SequenceMessage & { kind: SequenceMessageKind; style: DiagramEdgeStyle };

interface NormalizedSequence {
	participants: NormalizedParticipant[];
	messages: NormalizedMessage[];
	fragments: SequenceFragment[];
	notes: SequenceNote[];
}

interface CustomDrag {
	type: "reorder-participant" | "create-message" | "reorder-message";
	pointerId: number;
	startClientX: number;
	startClientY: number;
	startWorldX: number;
	startWorldY: number;
	id?: string;
	fromId?: string;
	index: number;
	isMoved: boolean;
}

const EMPTY_DATA: SequenceData = {
	participants: [],
	messages: [],
};

const STYLE_SCHEMA: DiagramStyleSchema = {
	node: ["stroke", "fill", "fillStyle", "strokeWidth", "strokeStyle", "fontSize"],
	edge: ["kind", "stroke", "strokeWidth", "strokeStyle", "startArrow", "endArrow", "reverse"],
	shapes: [],
	options: {
		kind: [
			{
				value: "sync",
				label: "同步",
			},

			{
				value: "async",
				label: "异步",
			},

			{
				value: "reply",
				label: "返回",
			},
		],
	},
};

const DEFAULT_SEED = 1;

const MAX_HEIGHT = 560;

const EMPTY_HEIGHT = 200;

const SIDE_PADDING = 28;

const COLUMN_GAP = 40;

const MIN_COLUMN_WIDTH = 88;

const PARTICIPANT_PAD_X = 14;

const PARTICIPANT_BOX_HEIGHT = 38;

const ACTOR_HEAD_RADIUS = 9;

const ACTOR_ICON_HEIGHT = 40;

const DATABASE_HEIGHT = 44;

const DATABASE_WIDTH_PAD = 22;

const NAME_GAP = 6;

const HEADER_TOP = 18;

const LIFELINE_TOP_GAP = 20;

const MESSAGE_TOP_GAP = 24;

const MESSAGE_MIN_ROW = 34;

const MESSAGE_TEXT_GAP = 6;

const MESSAGE_ARROW_GAP = 12;

const TEXT_LIFELINE_MARGIN = 14;

const SELF_CALL_WIDTH = 64;

const SELF_CALL_HEIGHT = 22;

const ACTIVATION_WIDTH = 10;

const ACTIVATION_STEP = 8;

const ACTIVATION_MIN_HEIGHT = 16;

const FRAGMENT_PAD_TOP = 24;

const FRAGMENT_PAD_BOTTOM = 18;

const FRAGMENT_PAD_X = 18;

const FRAGMENT_LABEL_H = 24;

const FRAGMENT_LABEL_W = 44;

const FRAGMENT_COND_GAP = 8;

const FRAGMENT_TOP_EXTRA = 20;

const FRAGMENT_BOTTOM_EXTRA = 18;

const NOTE_WIDTH = 150;

const NOTE_MIN_HEIGHT = 52;

const NOTE_PAD = 12;

const NOTE_GAP = 20;

const NOTE_DOG_EAR = 14;

const LIFELINE_BOTTOM_GAP = 22;

const BOTTOM_HEADER_GAP = 18;

const BOTTOM_PADDING = 20;

const ARROW_SIZE_BASE = 7;

const ARROW_SIZE_GAIN = 1.4;

const LINE_HEIGHT_RATIO = 1.45;

const HALF = 2;

const MESSAGE_OPTIONS = {
	maxWidth: 220,
	formalSize: 12,
	sketchSize: 15,
	lineHeight: 18,
};

const PARTICIPANT_MAX_WIDTH = 160;

const CONDITION_OPTIONS = {
	maxWidth: 200,
	formalSize: 12,
	sketchSize: 15,
	lineHeight: 16,
};

const NOTE_OPTIONS = {
	maxWidth: NOTE_WIDTH - NOTE_PAD * HALF,
	formalSize: 12,
	sketchSize: 15,
	lineHeight: 18,
};

const PARTICIPANT_KINDS: SequenceParticipantKind[] = ["participant", "actor", "database"];

const MESSAGE_KINDS: SequenceMessageKind[] = ["sync", "async", "reply"];

const FRAGMENT_KINDS: SequenceFragmentKind[] = ["loop", "alt", "opt", "par"];

const FRAGMENT_LABELS: Record<SequenceFragmentKind, string> = {
	loop: "循环",
	alt: "分支",
	opt: "可选",
	par: "并行",
};

const ICON_ATTRIBUTES = "viewBox=\"0 0 20 20\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\" aria-hidden=\"true\"";

const ADD_PARTICIPANT_ICON = `<svg ${ICON_ATTRIBUTES}><rect x="3" y="4" width="14" height="12" rx="2"/><path d="M7 16V8M13 16V8"/></svg>`;

const ADD_FRAGMENT_ICON = `<svg ${ICON_ATTRIBUTES}><rect x="3" y="4" width="14" height="12" rx="2"/><path d="M3 8h14"/></svg>`;

const ADD_NOTE_ICON = `<svg ${ICON_ATTRIBUTES}><path d="M4 3h9l3 3v11H4z"/><path d="M13 3v3h3"/></svg>`;

function normalizeParticipantKind(kind: string | undefined): SequenceParticipantKind {
	return kind && PARTICIPANT_KINDS.includes(kind as SequenceParticipantKind) ? kind as SequenceParticipantKind : "participant";
}

function normalizeMessageKind(kind: string | undefined): SequenceMessageKind {
	return kind && MESSAGE_KINDS.includes(kind as SequenceMessageKind) ? kind as SequenceMessageKind : "sync";
}

function normalizeFragmentKind(kind: string | undefined): SequenceFragmentKind {
	return kind && FRAGMENT_KINDS.includes(kind as SequenceFragmentKind) ? kind as SequenceFragmentKind : "loop";
}

function readMessageStrokeStyle(message: SequenceMessage): DiagramStrokeStyle {
	const style = normalizeEdgeStyle(message.style);

	return style.strokeStyle || (normalizeMessageKind(message.kind) === "reply" ? "dashed" : "solid");
}

function readMessageEndArrow(message: SequenceMessage): DiagramArrowKind {
	const style = normalizeEdgeStyle(message.style);

	return style.endArrow || (normalizeMessageKind(message.kind) === "sync" ? "triangle" : "arrow");
}

function readMessageStartArrow(message: SequenceMessage): DiagramArrowKind {
	const style = normalizeEdgeStyle(message.style);

	return style.startArrow || "none";
}

function normalizeData(data: SequenceData): NormalizedSequence {
	const participants: NormalizedParticipant[] = [];
	const participantIds = new Set<string>();

	for (const participant of filterUniqueById(data.participants || [], "时序图参与者")) {
		participants.push({
			...participant,
			kind: normalizeParticipantKind(participant.kind),
			name: participant.name === undefined || participant.name === null ? "" : String(participant.name),
			style: normalizeNodeStyle(participant.style),
		});
		participantIds.add(participant.id);
	}

	const messages: NormalizedMessage[] = [];

	for (const message of filterUniqueById(data.messages || [], "时序图消息")) {
		if (participantIds.has(message.from) && participantIds.has(message.to)) {
			messages.push({
				...message,
				kind: normalizeMessageKind(message.kind),
				text: message.text === undefined || message.text === null ? "" : String(message.text),
				style: normalizeEdgeStyle(message.style),
			});
		}
	}

	const messageIds = new Set<string>();

	for (const message of messages) {
		messageIds.add(message.id);
	}

	const fragments: SequenceFragment[] = [];

	for (const fragment of filterUniqueById(data.fragments || [], "时序图片段")) {
		const branches: SequenceFragment["branches"] = [];

		for (const branch of fragment.branches || []) {
			const ids: string[] = [];

			for (const id of branch && Array.isArray(branch.messageIds) ? branch.messageIds : []) {
				if (messageIds.has(id) && !ids.includes(id)) {
					ids.push(id);
				}
			}

			branches.push({
				condition: branch && branch.condition !== undefined && branch.condition !== null ? String(branch.condition) : "",
				messageIds: ids,
			});
		}

		if (branches.length) {
			fragments.push({
				...fragment,
				kind: normalizeFragmentKind(fragment.kind),
				branches,
			});
		}
	}

	const notes: SequenceNote[] = [];

	for (const note of filterUniqueById(data.notes || [], "时序图备注")) {
		if (!messageIds.has(note.after)) {
			continue;
		}

		const over: string[] = Array.isArray(note.over) ? note.over : [note.over];

		if (!over.some((id) => participantIds.has(id))) {
			continue;
		}

		notes.push({
			...note,
			text: note.text === undefined || note.text === null ? "" : String(note.text),
			over,
		});
	}

	return {
		participants,
		messages,
		fragments,
		notes,
	};
}

function trimPolylineEnd(points: DiagramPoint[], distance: number): DiagramPoint[] {
	if (points.length < HALF || distance <= 0) {
		return points;
	}

	const trimmed = points.slice();
	const last = trimmed[trimmed.length - 1];
	const before = trimmed[trimmed.length - HALF];
	const length = Math.hypot(last.x - before.x, last.y - before.y);

	if (length <= distance) {
		return trimmed;
	}

	trimmed[trimmed.length - 1] = {
		x: last.x - (last.x - before.x) / length * distance,
		y: last.y - (last.y - before.y) / length * distance,
	};

	return trimmed;
}

function buildMessageDrawing(fromX: number, toX: number, y: number, look: DiagramLook, seed: number, strokeWidth: number, endArrow: DiagramArrowKind, startArrow: DiagramArrowKind): DiagramEdgeDrawing {
	const size = ARROW_SIZE_BASE + strokeWidth * ARROW_SIZE_GAIN;
	const isSelf = fromX === toX;
	let points: DiagramPoint[];

	if (isSelf) {
		points = [
			{
				x: fromX,
				y,
			},

			{
				x: fromX + SELF_CALL_WIDTH,
				y,
			},

			{
				x: fromX + SELF_CALL_WIDTH,
				y: y + SELF_CALL_HEIGHT,
			},

			{
				x: fromX,
				y: y + SELF_CALL_HEIGHT,
			},
		];
	} else {
		points = [
			{
				x: fromX,
				y,
			},

			{
				x: toX,
				y,
			},
		];
	}

	const last = points[points.length - 1];
	const endToward = points[points.length - HALF];
	const first = points[0];
	const startToward = points[1];
	const endMarker = drawArrowMarker(endArrow, last, endToward, look, seed + 1, size);
	const startMarker = drawArrowMarker(startArrow, first, startToward, look, seed + HALF, size);
	const endTrim = getArrowMarkerLength(endArrow, size);
	const startTrim = getArrowMarkerLength(startArrow, size);
	let linePoints = trimPolylineEnd(points, endTrim);

	linePoints = trimPolylineEnd(linePoints.slice().reverse(), startTrim).reverse();

	return {
		line: drawPolyline(linePoints, look, seed, false, 6),
		head: endMarker.stroke + startMarker.stroke,
		headFill: endMarker.fill + startMarker.fill,
		hit: buildRoundedPolyline(points, 0),
		points,
		labelPoint: {
			x: (points[0].x + last.x) / HALF,
			y: (points[0].y + last.y) / HALF,
		},
	};
}

/**
 * 计算消息标签的横向位置：优先取线段中点，中点落在中间生命线附近时改到最宽的生命线间隙
 */
function getMessageTextX(fromX: number, toX: number, lifelineXs: number[], textWidth: number): number {
	const left = Math.min(fromX, toX);
	const right = Math.max(fromX, toX);
	const mid = (left + right) / HALF;
	const obstacles: number[] = [];

	for (const x of lifelineXs) {
		if (x > left && x < right) {
			obstacles.push(x);
		}
	}

	if (obstacles.length === 0) {
		return mid;
	}

	const halfWidth = textWidth / HALF + TEXT_LIFELINE_MARGIN;
	const boundaries = [left, ...obstacles, right];
	let best = mid;
	let bestGap = -1;

	for (let index = 1; index < boundaries.length; index++) {
		const gap = boundaries[index] - boundaries[index - 1];

		if (gap > bestGap) {
			bestGap = gap;
			best = (boundaries[index] + boundaries[index - 1]) / HALF;
		}
	}

	if (bestGap < halfWidth * HALF) {
		let nearest = obstacles[0];

		for (const obstacle of obstacles) {
			if (Math.abs(obstacle - mid) < Math.abs(nearest - mid)) {
				nearest = obstacle;
			}
		}

		best = mid <= nearest ? nearest - halfWidth : nearest + halfWidth;
	}

	return best;
}

function buildActorFigure(x: number, y: number, look: DiagramLook, seed: number): { head: string; body: string } {
	if (look === "sketch") {
		const random = createRandom(seed);
		const head = buildSketchEllipse(x, y + ACTOR_HEAD_RADIUS, ACTOR_HEAD_RADIUS * HALF, ACTOR_HEAD_RADIUS * HALF, random);
		const body = buildSketchLine({
			x,
			y: y + 20,
		}, {
			x,
			y: y + 34,
		}, random) + buildSketchLine({
			x: x - 11,
			y: y + 24,
		}, {
			x: x + 11,
			y: y + 24,
		}, random) + buildSketchLine({
			x,
			y: y + 34,
		}, {
			x: x - 8,
			y: y + 40,
		}, random) + buildSketchLine({
			x,
			y: y + 34,
		}, {
			x: x + 8,
			y: y + 40,
		}, random);

		return {
			head,
			body,
		};
	}

	return {
		head: `M${x - ACTOR_HEAD_RADIUS} ${y + ACTOR_HEAD_RADIUS}A${ACTOR_HEAD_RADIUS} ${ACTOR_HEAD_RADIUS} 0 1 0 ${x + ACTOR_HEAD_RADIUS} ${y + ACTOR_HEAD_RADIUS}A${ACTOR_HEAD_RADIUS} ${ACTOR_HEAD_RADIUS} 0 1 0 ${x - ACTOR_HEAD_RADIUS} ${y + ACTOR_HEAD_RADIUS}Z`,
		body: `M${x} ${y + 20}L${x} ${y + 34}M${x - 11} ${y + 24}L${x + 11} ${y + 24}M${x} ${y + 34}L${x - 8} ${y + 40}M${x} ${y + 34}L${x + 8} ${y + 40}`,
	};
}

function buildNotePath(box: DiagramBox, fold: number): string {
	const right = box.x + box.width;
	const bottom = box.y + box.height;

	return `M${box.x} ${box.y}H${right - fold}L${right} ${box.y + fold}V${bottom}H${box.x}Z M${right - fold} ${box.y}L${right - fold} ${box.y + fold}L${right} ${box.y + fold}`;
}

function getFragmentRange(fragment: SequenceFragment, messageIndex: Record<string, number>): { min: number; max: number } {
	let min = Number.POSITIVE_INFINITY;
	let max = Number.NEGATIVE_INFINITY;

	for (const branch of fragment.branches) {
		for (const id of branch.messageIds) {
			const index = messageIndex[id];

			if (index === undefined) {
				continue;
			}

			min = Math.min(min, index);
			max = Math.max(max, index);
		}
	}

	if (!Number.isFinite(min)) {
		return {
			min: 0,
			max: 0,
		};
	}

	return {
		min,
		max,
	};
}

function computeColumns(normalized: NormalizedSequence, rootWidth: number, messageBlocks: DiagramTextBlock[], nameBlocks: DiagramTextBlock[]): { lifelineX: number[]; columnWidths: number[]; worldWidth: number } {
	const columnWidths: number[] = [];
	const hasSelfCall = new Set<string>();

	for (const message of normalized.messages) {
		if (message.from === message.to) {
			hasSelfCall.add(message.from);
		}
	}

	for (const [index, participant] of normalized.participants.entries()) {
		let width = Math.max(MIN_COLUMN_WIDTH, nameBlocks[index].width + PARTICIPANT_PAD_X * HALF);

		if (hasSelfCall.has(participant.id)) {
			width = Math.max(width, SELF_CALL_WIDTH + PARTICIPANT_PAD_X);
		}

		columnWidths.push(width);
	}

	const computeX = (widths: number[]): { lifelineX: number[]; worldWidth: number } => {
		let total = COLUMN_GAP * (widths.length - 1);

		for (const width of widths) {
			total += width;
		}
		const worldWidth = Math.max(rootWidth, total + SIDE_PADDING * HALF);
		const origin = (worldWidth - total) / HALF;
		const positions: number[] = [];
		let cursor = origin;

		for (const width of widths) {
			positions.push(cursor + width / HALF);
			cursor += width + COLUMN_GAP;
		}

		return {
			lifelineX: positions,
			worldWidth,
		};
	};

	const participantIndex: Record<string, number> = {};

	for (const [index, participant] of normalized.participants.entries()) {
		participantIndex[participant.id] = index;
	}

	let computed = computeX(columnWidths);

	for (const [index, message] of normalized.messages.entries()) {
		if (message.from === message.to) {
			continue;
		}

		const from = participantIndex[message.from];
		const to = participantIndex[message.to];

		if (from === undefined || to === undefined) {
			continue;
		}

		const low = Math.min(from, to);
		const high = Math.max(from, to);
		const span = Math.abs(computed.lifelineX[high] - computed.lifelineX[low]);
		const required = messageBlocks[index].width + MESSAGE_ARROW_GAP * HALF;

		if (span >= required) {
			continue;
		}

		const deficit = required - span;
		const middleCount = high - low - 1;

		if (middleCount > 0) {
			for (let column = low + 1; column <= high - 1; column++) {
				columnWidths[column] += deficit / middleCount;
			}
		} else {
			columnWidths[low] += deficit / HALF;
			columnWidths[high] += deficit / HALF;
		}

		computed = computeX(columnWidths);
	}

	return {
		lifelineX: computed.lifelineX,
		columnWidths,
		worldWidth: computed.worldWidth,
	};
}

function buildLayout(normalized: NormalizedSequence, rootWidth: number, look: DiagramLook, seed: number, autoNumber: boolean): SeqLayout {
	const nameBlocks: DiagramTextBlock[] = [];
	const nameLineHeights: number[] = [];

	for (const participant of normalized.participants) {
		const formalSize = getFontSizePx(participant.style.fontSize, "formal");
		const sketchSize = getFontSizePx(participant.style.fontSize, "sketch");
		const lineHeight = Math.round(sketchSize * LINE_HEIGHT_RATIO);

		nameBlocks.push(buildTextBlock(participant.name, {
			maxWidth: PARTICIPANT_MAX_WIDTH,
			formalSize,
			sketchSize,
			lineHeight,
		}));
		nameLineHeights.push(lineHeight);
	}

	const messageBlocks: DiagramTextBlock[] = [];

	for (const [index, message] of normalized.messages.entries()) {
		messageBlocks.push(buildTextBlock(autoNumber ? `${index + 1}. ${message.text}` : message.text, MESSAGE_OPTIONS));
	}

	const { lifelineX, columnWidths, worldWidth } = computeColumns(normalized, rootWidth, messageBlocks, nameBlocks);
	const participantIndex: Record<string, number> = {};

	for (const [index, participant] of normalized.participants.entries()) {
		participantIndex[participant.id] = index;
	}

	const messageIndex: Record<string, number> = {};

	for (const [index, message] of normalized.messages.entries()) {
		messageIndex[message.id] = index;
	}

	let maxActorNameHeight = 0;

	for (const [index, participant] of normalized.participants.entries()) {
		if (participant.kind === "actor") {
			maxActorNameHeight = Math.max(maxActorNameHeight, nameBlocks[index].height);
		}
	}

	const headerHeight = Math.max(PARTICIPANT_BOX_HEIGHT, DATABASE_HEIGHT, ACTOR_ICON_HEIGHT + NAME_GAP + maxActorNameHeight);
	const lifelineTop = HEADER_TOP + headerHeight + LIFELINE_TOP_GAP;
	let maxBlockHeight = 0;

	for (const block of messageBlocks) {
		maxBlockHeight = Math.max(maxBlockHeight, block.height);
	}

	const rowStep = Math.max(MESSAGE_MIN_ROW, maxBlockHeight + MESSAGE_TEXT_GAP + MESSAGE_ARROW_GAP);
	const fragmentRanges = new Map<string, { min: number; max: number }>();

	for (const fragment of normalized.fragments) {
		fragmentRanges.set(fragment.id, getFragmentRange(fragment, messageIndex));
	}

	const messageYs: number[] = [];
	let cursorY = lifelineTop + MESSAGE_TOP_GAP;

	for (let index = 0; index < normalized.messages.length; index++) {
		let isFirst = false;
		let isLast = false;

		for (const fragment of normalized.fragments) {
			const range = fragmentRanges.get(fragment.id);

			if (range && range.min === index) {
				isFirst = true;
			}

			if (range && range.max === index) {
				isLast = true;
			}
		}

		if (isFirst) {
			cursorY += FRAGMENT_TOP_EXTRA;
		}

		messageYs.push(cursorY);
		cursorY += rowStep;

		if (isLast) {
			cursorY += FRAGMENT_BOTTOM_EXTRA;
		}
	}

	const messageViews: SeqMessageView[] = [];

	for (const [index, message] of normalized.messages.entries()) {
		const fromX = lifelineX[participantIndex[message.from]];
		const toX = lifelineX[participantIndex[message.to]];
		const isSelf = message.from === message.to;
		const endArrow = readMessageEndArrow(message);
		const startArrow = readMessageStartArrow(message);
		const strokeStyle = readMessageStrokeStyle(message);
		const strokeWidth = getStrokeWidthPx(message.style.strokeWidth, look);
		const textX = isSelf ? fromX + SELF_CALL_WIDTH / HALF : getMessageTextX(fromX, toX, lifelineX, messageBlocks[index].width);

		messageViews.push({
			message,
			index,
			textBlock: messageBlocks[index],
			text: autoNumber ? `${index + 1}. ${message.text}` : message.text,
			fromX,
			toX,
			y: messageYs[index],
			textX,
			isSelf,
			drawing: buildMessageDrawing(fromX, toX, messageYs[index], look, hashSeed(seed, message.id), strokeWidth, endArrow, startArrow),
			endArrow,
			startArrow,
			strokeStyle,
			strokeWidth,
			style: message.style,
		});
	}

	const activations: SeqActivationView[] = [];
	const stacks = new Map<string, Array<{ y: number; depth: number }>>();

	for (const view of messageViews) {
		const message = view.message;

		if (message.activate) {
			const stack = stacks.get(message.to) || [];

			stacks.set(message.to, stack);
			stack.push({
				y: view.y,
				depth: stack.length,
			});
		}

		if (message.deactivate) {
			const stack = stacks.get(message.from) || [];
			const open = stack.pop();

			if (open) {
				activations.push({
					participantId: message.from,
					x: lifelineX[participantIndex[message.from]] + open.depth * ACTIVATION_STEP,
					y: open.y,
					height: Math.max(ACTIVATION_MIN_HEIGHT, view.y - open.y),
					depth: open.depth,
				});
			}
		}
	}

	const lifelineBottom = messageYs.length ? messageYs[messageYs.length - 1] + LIFELINE_BOTTOM_GAP : lifelineTop + LIFELINE_BOTTOM_GAP;

	for (const [participantId, stack] of stacks) {
		for (const open of stack) {
			activations.push({
				participantId,
				x: lifelineX[participantIndex[participantId]] + open.depth * ACTIVATION_STEP,
				y: open.y,
				height: Math.max(ACTIVATION_MIN_HEIGHT, lifelineBottom - open.y),
				depth: open.depth,
			});
		}
	}

	const leftEdge = lifelineX.length ? Math.min(...lifelineX) - FRAGMENT_PAD_X : SIDE_PADDING;
	const rightEdge = lifelineX.length ? Math.max(...lifelineX) + FRAGMENT_PAD_X : SIDE_PADDING;
	const fragments: SeqFragmentView[] = [];

	for (const fragment of normalized.fragments) {
		const range = fragmentRanges.get(fragment.id);

		if (!range || !normalized.messages.length) {
			continue;
		}

		const topY = messageYs[range.min] - FRAGMENT_PAD_TOP;
		const bottomY = messageYs[range.max] + FRAGMENT_PAD_BOTTOM + MESSAGE_ARROW_GAP;
		const dividers: SeqFragmentView["dividers"] = [];
		const conditions: SeqFragmentView["conditions"] = [];

		for (const [branchIndex, branch] of fragment.branches.entries()) {
			const conditionBlock = buildTextBlock(branch.condition, CONDITION_OPTIONS);

			conditions.push({
				text: branch.condition,
				block: conditionBlock,
				x: leftEdge + FRAGMENT_PAD_X / HALF,
				y: topY + FRAGMENT_LABEL_H + FRAGMENT_COND_GAP,
			});

			if (branchIndex > 0 && branch.messageIds.length) {
				const firstIndex = messageIndex[branch.messageIds[0]];

				if (firstIndex !== undefined) {
					dividers.push({
						y: messageYs[firstIndex] - FRAGMENT_COND_GAP,
						branchIndex,
					});
				}
			}
		}

		fragments.push({
			fragment,
			box: {
				x: leftEdge,
				y: topY,
				width: rightEdge - leftEdge,
				height: bottomY - topY,
			},
			labelText: FRAGMENT_LABELS[fragment.kind],
			labelBox: {
				x: leftEdge,
				y: topY,
				width: FRAGMENT_LABEL_W,
				height: FRAGMENT_LABEL_H,
			},
			dividers,
			conditions,
		});
	}

	const notes: SeqNoteView[] = [];

	for (const note of normalized.notes) {
		const overSource = Array.isArray(note.over) ? note.over : [note.over];
		const overIds: string[] = [];

		for (const id of overSource) {
			if (participantIndex[id] !== undefined) {
				overIds.push(id);
			}
		}
		const anchorId = overIds[overIds.length - 1] || normalized.participants[0]?.id;

		if (!anchorId) {
			continue;
		}

		const afterY = messageIndex[note.after] !== undefined ? messageYs[messageIndex[note.after]] : lifelineTop;
		const anchorX = lifelineX[participantIndex[anchorId]];
		const block = buildTextBlock(note.text, NOTE_OPTIONS);
		const boxHeight = Math.max(NOTE_MIN_HEIGHT, block.height + NOTE_PAD * HALF);
		const box = {
			x: anchorX + NOTE_GAP,
			y: afterY - boxHeight / HALF,
			width: NOTE_WIDTH,
			height: boxHeight,
		};

		notes.push({
			note,
			box,
			fold: NOTE_DOG_EAR,
			connector: [
				{
					x: anchorX,
					y: afterY,
				},

				{
					x: box.x,
					y: afterY,
				},
			],
			block,
		});
	}

	const participants: SeqParticipantView[] = [];

	for (const [index, participant] of normalized.participants.entries()) {
		const kind = participant.kind;
		const nameBlock = nameBlocks[index];
		const lineHeight = nameLineHeights[index];
		const columnWidth = columnWidths[index];
		const x = lifelineX[index];
		let shapeWidth = Math.min(columnWidth - PARTICIPANT_PAD_X, nameBlock.width + PARTICIPANT_PAD_X * HALF);
		let shapeHeight = PARTICIPANT_BOX_HEIGHT;
		let nameY = HEADER_TOP + shapeHeight / HALF;
		let isNameInside = true;

		if (kind === "database") {
			shapeWidth = Math.min(columnWidth - PARTICIPANT_PAD_X, nameBlock.width + DATABASE_WIDTH_PAD);
			shapeHeight = DATABASE_HEIGHT;
			nameY = HEADER_TOP + shapeHeight / HALF;
		} else if (kind === "actor") {
			shapeWidth = columnWidth;
			shapeHeight = ACTOR_ICON_HEIGHT;
			nameY = HEADER_TOP + ACTOR_ICON_HEIGHT + NAME_GAP;
			isNameInside = false;
		}

		participants.push({
			participant,
			index,
			kind,
			nameBlock,
			lineHeight,
			columnWidth,
			lifelineX: x,
			box: {
				x: x - shapeWidth / HALF,
				y: HEADER_TOP,
				width: shapeWidth,
				height: shapeHeight + (isNameInside ? 0 : nameBlock.height + NAME_GAP),
			},
			shapeBox: {
				x: x - shapeWidth / HALF,
				y: HEADER_TOP,
				width: shapeWidth,
				height: shapeHeight,
			},
			nameY,
			isNameInside,
		});
	}

	const contentHeight = lifelineBottom + BOTTOM_HEADER_GAP + headerHeight + BOTTOM_PADDING;
	const lifelines: SeqLifelineView[] = [];

	for (const participant of normalized.participants) {
		lifelines.push({
			participantId: participant.id,
			x: lifelineX[participantIndex[participant.id]],
			top: lifelineTop,
			bottom: lifelineBottom,
		});
	}

	return {
		participants,
		messages: messageViews,
		activations,
		fragments,
		notes,
		lifelines,
		worldWidth,
		contentHeight,
		headerHeight,
		lifelineTop,
	};
}

const props = withDefaults(defineProps<SequenceProps>(), {
	data: undefined,
	look: "formal",
	editable: false,
	seed: DEFAULT_SEED,
	height: undefined,
	autoNumber: false,
});

const emit = defineEmits<{
	change: [data: SequenceData];
	select: [ids: string[]];
}>();

const currentLook = computed<DiagramLook>(() => (props.look === "sketch" ? "sketch" : "formal"));
const svgRef = ref<SVGSVGElement | null>(null);
const connectorRef = ref<SVGPathElement | null>(null);
const layoutRef = ref<SeqLayout | null>(null);
const pendingEditId = ref<string | null>(null);
const dragRef = ref<CustomDrag | null>(null);
const rootWidth = ref(0);
const didFit = ref(false);

const {
	rootRef,
	data,
	selection,
	isShown,
	fontVersion,
	setSelection,
	commit,
	openEditor,
	getController,
} = useDiagram<SequenceData>({
	getData: () => props.data,
	emptyData: EMPTY_DATA,
	isEditable: () => props.editable,
	getLook: () => currentLook.value,
	emitChange: (next: SequenceData) => {
		emit("change", next);
	},
	emitSelect: (ids: string[]) => {
		emit("select", ids);
	},
	getNodeBoxes: () => ({}),
	getElementIds: (next: SequenceData) => {
		const ids: string[] = [];

		for (const participant of next.participants || []) {
			ids.push(participant.id);
		}

		for (const message of next.messages || []) {
			ids.push(message.id);
		}

		for (const note of next.notes || []) {
			ids.push(note.id);
		}

		return ids;
	},
	getAnchorPoint: (id: string) => getAnchorPoint(id),
	buildDeletedData: (current: SequenceData, ids: string[]) => buildDeletedData(current, ids),
	onEditText: (id: string) => {
		editText(id);
	},
	styleSchema: STYLE_SCHEMA,
	getStyleSelection: (current: SequenceData, ids: string[]) => getStyleSelection(current, ids),
	buildStyledData: (current: SequenceData, ids: string[], change: DiagramStyleChange) => buildStyledData(current, ids, change),
});

const normalized = computed(() => normalizeData(data.value));

const layout = computed(() => {
	void fontVersion.value;

	return buildLayout(normalized.value, rootWidth.value, currentLook.value, props.seed, props.autoNumber);
});

const participantDrawings = computed(() => {
	const result: Record<string, { fill: string; stroke: string; hachure: string }> = {};

	for (const view of layout.value.participants) {
		if (view.kind === "actor") {
			result[view.participant.id] = {
				fill: "",
				stroke: "",
				hachure: "",
			};

			continue;
		}

		const kind = view.kind === "database" ? "cylinder" : "round-rect";
		const fillStyle = getSketchFillStyle(view.participant.style, true);
		const drawing = drawShape(kind, view.shapeBox.width, view.shapeBox.height, currentLook.value, hashSeed(props.seed, view.participant.id), {
			radius: 6,
			fillStyle,
		});

		result[view.participant.id] = drawing;
	}

	return result;
});

const actorFigures = computed(() => {
	const result: Record<string, { head: string; body: string }> = {};

	for (const view of layout.value.participants) {
		if (view.kind === "actor") {
			result[view.participant.id] = buildActorFigure(view.lifelineX, view.shapeBox.y, currentLook.value, hashSeed(props.seed, view.participant.id));
		}
	}

	return result;
});

const isEmpty = computed(() => normalized.value.participants.length === 0);

const rootHeight = computed(() => {
	if (props.height !== undefined) {
		return typeof props.height === "number" ? `${props.height}px` : props.height;
	}

	return `${Math.min(Math.max(EMPTY_HEIGHT, layout.value.contentHeight), MAX_HEIGHT)}px`;
});

function getAnchorPoint(id: string): DiagramPoint | null {
	const geometry = layoutRef.value;

	if (!geometry) {
		return null;
	}

	for (const view of geometry.messages) {
		if (view.message.id === id) {
			return {
				x: view.textX,
				y: view.y - MESSAGE_TEXT_GAP - view.textBlock.height,
			};
		}
	}

	for (const view of geometry.participants) {
		if (view.participant.id === id) {
			return {
				x: view.lifelineX,
				y: view.box.y,
			};
		}
	}

	return null;
}

function getStyleSelection(current: SequenceData, ids: string[]): DiagramStyleSelection {
	const result: DiagramStyleSelection = {
		nodes: [],
		edges: [],
	};
	const normalizedCurrent = normalizeData(current);

	for (const participant of normalizedCurrent.participants) {
		if (ids.includes(participant.id)) {
			result.nodes.push({
				style: participant.style,
			});
		}
	}

	for (const message of normalizedCurrent.messages) {
		if (ids.includes(message.id)) {
			result.edges.push({
				stroke: message.style.stroke,
				strokeWidth: message.style.strokeWidth,
				strokeStyle: readMessageStrokeStyle(message),
				startArrow: readMessageStartArrow(message),
				endArrow: readMessageEndArrow(message),
				properties: {
					kind: message.kind,
				},
			});
		}
	}

	return result;
}

function buildStyledData(current: SequenceData, ids: string[], change: DiagramStyleChange): SequenceData | null {
	if (change.property?.key === "kind") {
		const messages: SequenceMessage[] = [];

		for (const message of current.messages || []) {
			messages.push(
				ids.includes(message.id)
					? {
							...message,
							kind: normalizeMessageKind(change.property.value),
						}
					: message,
			);
		}

		return {
			...current,
			messages,
		};
	}

	if (change.target === "node") {
		return {
			...current,
			participants: applyStyleChangeToItems(current.participants || [], ids, change),
		};
	}

	return {
		...current,
		messages: applyStyleChangeToItems(current.messages || [], ids, change),
	};
}

function buildDeletedData(current: SequenceData, ids: string[]): SequenceData | null {
	const participants: SequenceParticipant[] = [];
	const messages: SequenceMessage[] = [];
	const participantRemoved = new Set<string>();

	for (const participant of current.participants || []) {
		if (!ids.includes(participant.id)) {
			participants.push(participant);
		} else {
			participantRemoved.add(participant.id);
		}
	}

	for (const message of current.messages || []) {
		if (!ids.includes(message.id) && !ids.includes(message.from) && !ids.includes(message.to)) {
			messages.push(message);
		}
	}

	const messageIds = new Set<string>();

	for (const message of messages) {
		messageIds.add(message.id);
	}

	const fragments: SequenceFragment[] = [];

	for (const fragment of current.fragments || []) {
		if (ids.includes(fragment.id)) {
			continue;
		}

		const branches: SequenceFragment["branches"] = [];

		for (const branch of fragment.branches || []) {
			const kept: string[] = [];

			for (const id of branch.messageIds || []) {
				if (messageIds.has(id)) {
					kept.push(id);
				}
			}

			if (kept.length) {
				branches.push({
					...branch,
					messageIds: kept,
				});
			}
		}

		if (branches.length) {
			fragments.push({
				...fragment,
				branches,
			});
		}
	}

	const notes: SequenceNote[] = [];

	for (const note of current.notes || []) {
		const over = Array.isArray(note.over) ? note.over : [note.over];
		const isOverRemoved = over.some((id) => participantRemoved.has(id));

		if (!ids.includes(note.id) && messageIds.has(note.after) && !isOverRemoved) {
			notes.push(note);
		}
	}

	const isChanged = participants.length !== (current.participants || []).length || messages.length !== (current.messages || []).length || fragments.length !== (current.fragments || []).length || notes.length !== (current.notes || []).length;

	return isChanged ? {
		...current,
		participants,
		messages,
		fragments,
		notes,
	} : null;
}

function editText(id: string): void {
	const geometry = layoutRef.value;

	if (!geometry) {
		return;
	}

	const isSketch = currentLook.value === "sketch";

	for (const view of geometry.participants) {
		if (view.participant.id !== id) {
			continue;
		}

		const width = Math.max(96, view.nameBlock.width + 16);

		openEditor({
			box: {
				x: view.lifelineX - width / HALF,
				y: view.nameY - view.nameBlock.height / HALF,
				width,
				height: view.nameBlock.height,
			},
			value: view.participant.name,
			fontSize: getFontSizePx(view.participant.style.fontSize, currentLook.value),
			isSketch,
			onCommit: (value: string) => {
				updateParticipantName(id, value.trim());
			},
		});

		return;
	}

	for (const view of geometry.messages) {
		if (view.message.id !== id) {
			continue;
		}

		const width = Math.max(96, view.textBlock.width + 16);

		openEditor({
			box: {
				x: view.textX - width / HALF,
				y: view.y - MESSAGE_TEXT_GAP - view.textBlock.height,
				width,
				height: view.textBlock.height,
			},
			value: view.message.text,
			fontSize: isSketch ? MESSAGE_OPTIONS.sketchSize : MESSAGE_OPTIONS.formalSize,
			isSketch,
			onCommit: (value: string) => {
				updateMessageText(id, value.trim());
			},
		});

		return;
	}

	if (id.startsWith("fragment:")) {
		const parts = id.split(":");
		const fragmentId = parts[1];
		const branchIndex = Number(parts[2]);

		for (const view of geometry.fragments) {
			if (view.fragment.id !== fragmentId) {
				continue;
			}

			const condition = view.conditions[branchIndex];

			if (!condition) {
				return;
			}

			const width = Math.max(96, condition.block.width + 16);

			openEditor({
				box: {
					x: condition.x,
					y: condition.y,
					width,
					height: condition.block.height,
				},
				value: condition.text,
				fontSize: isSketch ? CONDITION_OPTIONS.sketchSize : CONDITION_OPTIONS.formalSize,
				isSketch,
				onCommit: (value: string) => {
					updateFragmentCondition(fragmentId, branchIndex, value.trim());
				},
			});

			return;
		}

		return;
	}

	for (const view of geometry.notes) {
		if (view.note.id !== id) {
			continue;
		}

		openEditor({
			box: {
				x: view.box.x + NOTE_PAD,
				y: view.box.y + NOTE_PAD,
				width: view.box.width - NOTE_PAD * HALF,
				height: view.box.height - NOTE_PAD * HALF,
			},
			value: view.note.text,
			fontSize: isSketch ? NOTE_OPTIONS.sketchSize : NOTE_OPTIONS.formalSize,
			isSketch,
			onCommit: (value: string) => {
				updateNoteText(id, value.trim());
			},
		});

		return;
	}
}

function updateParticipantName(id: string, name: string): void {
	const participants: SequenceParticipant[] = [];
	let isChanged = false;

	for (const participant of data.value.participants || []) {
		if (participant.id === id && participant.name !== name) {
			isChanged = true;
			participants.push({
				...participant,
				name,
			});
			continue;
		}

		participants.push(participant);
	}

	if (isChanged) {
		commit({
			...data.value,
			participants,
		});
	}
}

function updateMessageText(id: string, text: string): void {
	const messages: SequenceMessage[] = [];
	let isChanged = false;

	for (const message of data.value.messages || []) {
		if (message.id === id && message.text !== text) {
			isChanged = true;
			messages.push({
				...message,
				text,
			});
			continue;
		}

		messages.push(message);
	}

	if (isChanged) {
		commit({
			...data.value,
			messages,
		});
	}
}

function updateFragmentCondition(fragmentId: string, branchIndex: number, text: string): void {
	const fragments: SequenceFragment[] = [];
	let isChanged = false;

	for (const fragment of data.value.fragments || []) {
		if (fragment.id !== fragmentId) {
			fragments.push(fragment);
			continue;
		}

		const branches: SequenceFragment["branches"] = [];

		for (const [index, branch] of fragment.branches.entries()) {
			branches.push(index === branchIndex ? {
				...branch,
				condition: text,
			} : branch);
		}

		isChanged = isChanged || (fragment.branches[branchIndex]?.condition || "") !== text;
		fragments.push({
			...fragment,
			branches,
		});
	}

	if (isChanged) {
		commit({
			...data.value,
			fragments,
		});
	}
}

function updateNoteText(id: string, text: string): void {
	const notes: SequenceNote[] = [];
	let isChanged = false;

	for (const note of data.value.notes || []) {
		if (note.id === id && note.text !== text) {
			isChanged = true;
			notes.push({
				...note,
				text,
			});
			continue;
		}

		notes.push(note);
	}

	if (isChanged) {
		commit({
			...data.value,
			notes,
		});
	}
}

function reorderParticipants(fromIndex: number, toIndex: number): void {
	if (fromIndex === toIndex) {
		return;
	}

	const participants = [...(data.value.participants || [])];
	const moved = participants.splice(fromIndex, 1)[0];

	participants.splice(toIndex, 0, moved);
	commit({
		...data.value,
		participants,
	});
}

function reorderMessages(fromIndex: number, toIndex: number): void {
	if (fromIndex === toIndex) {
		return;
	}

	const messages = [...(data.value.messages || [])];
	const moved = messages.splice(fromIndex, 1)[0];

	messages.splice(toIndex, 0, moved);
	const indexOf: Record<string, number> = {};

	for (const [index, message] of messages.entries()) {
		indexOf[message.id] = index;
	}

	const fragments: SequenceFragment[] = [];

	for (const fragment of data.value.fragments || []) {
		let min = Number.POSITIVE_INFINITY;
		let max = Number.NEGATIVE_INFINITY;

		for (const branch of fragment.branches || []) {
			for (const id of branch.messageIds || []) {
				const index = indexOf[id];

				if (index === undefined) {
					continue;
				}

				min = Math.min(min, index);
				max = Math.max(max, index);
			}
		}

		const branches: SequenceFragment["branches"] = [];

		for (const branch of fragment.branches || []) {
			const kept: string[] = [];

			for (const id of branch.messageIds || []) {
				if (indexOf[id] >= min && indexOf[id] <= max) {
					kept.push(id);
				}
			}

			if (kept.length) {
				branches.push({
					...branch,
					messageIds: kept,
				});
			}
		}

		if (branches.length) {
			fragments.push({
				...fragment,
				branches,
			});
		}
	}

	commit({
		...data.value,
		messages,
		fragments,
	});
}

function createMessage(fromId: string, toId: string, targetIndex: number): void {
	const messages = [...(data.value.messages || [])];
	const next: SequenceMessage = {
		id: createDiagramId("msg"),
		from: fromId,
		to: toId,
		text: "",
		kind: "sync",
	};

	messages.splice(targetIndex, 0, next);
	commit({
		...data.value,
		messages,
	});
	setSelection([next.id]);
}

function addParticipant(): void {
	const id = createDiagramId("participant");

	pendingEditId.value = id;
	commit({
		...data.value,
		participants: [...(data.value.participants || []), {
			id,
			name: "新参与者",
			kind: "participant",
		}],
	});
	setSelection([id]);
}

function addNote(): void {
	const id = createDiagramId("note");
	const after = data.value.messages?.length ? data.value.messages[data.value.messages.length - 1].id : "";
	const over = data.value.participants?.length ? [data.value.participants[0].id] : [];

	pendingEditId.value = id;
	commit({
		...data.value,
		notes: [...(data.value.notes || []), {
			id,
			text: "备注",
			after,
			over,
		}],
	});
	setSelection([id]);
}

function addFragment(): void {
	const selected: string[] = [];

	for (const id of selection.value) {
		if (normalized.value.messages.some((message) => message.id === id)) {
			selected.push(id);
		}
	}

	if (!selected.length) {
		return;
	}

	const indices: number[] = [];

	for (const id of selected) {
		const index = normalized.value.messages.findIndex((message) => message.id === id);

		if (index >= 0) {
			indices.push(index);
		}
	}

	const min = Math.min(...indices);
	const max = Math.max(...indices);
	const messageIds: string[] = [];

	for (const message of normalized.value.messages.slice(min, max + 1)) {
		messageIds.push(message.id);
	}

	commit({
		...data.value,
		fragments: [...(data.value.fragments || []), {
			id: createDiagramId("fragment"),
			kind: "loop",
			branches: [
				{
					condition: "",
					messageIds,
				},
			],
		}],
	});
}

watch(layout, (value) => {
	layoutRef.value = value;
}, {
	immediate: true,
});

onMounted(() => {
	const root = rootRef.value;

	if (!root) {
		return;
	}

	const measure = (): void => {
		didFit.value = false;
		rootWidth.value = root.clientWidth;
	};

	measure();

	if (typeof ResizeObserver !== "undefined") {
		const observer = new ResizeObserver(measure);

		observer.observe(root);

		onBeforeUnmount(() => {
			observer.disconnect();
		});
	}

	const svg = svgRef.value;

	if (svg) {
		const toWorld = (clientX: number, clientY: number): DiagramPoint => {
			const controller = getController();
			const rect = root.getBoundingClientRect();
			const viewport = controller ? controller.getViewport() : {
				x: 0,
				y: 0,
				zoom: 1,
			};

			return {
				x: (clientX - rect.left - viewport.x) / viewport.zoom,
				y: (clientY - rect.top - viewport.y) / viewport.zoom,
			};
		};

		const findParticipantIndex = (worldX: number): number => {
			const geometry = layoutRef.value;

			if (!geometry || !geometry.participants.length) {
				return 0;
			}

			let best = 0;
			let distance = Number.POSITIVE_INFINITY;

			for (const view of geometry.participants) {
				const delta = Math.abs(view.lifelineX - worldX);

				if (delta < distance) {
					distance = delta;
					best = view.index;
				}
			}

			return best;
		};

		const findMessageIndex = (worldY: number): number => {
			const geometry = layoutRef.value;

			if (!geometry) {
				return 0;
			}

			let result = 0;

			for (const view of geometry.messages) {
				if (worldY > view.y) {
					result = view.index + 1;
				}
			}

			return result;
		};

		const paintConnector = (from: DiagramPoint, to: DiagramPoint): void => {
			const connector = connectorRef.value;

			if (connector) {
				connector.style.display = "";
				connector.setAttribute("d", `M${from.x} ${from.y}L${to.x} ${to.y}`);
			}
		};

		const hideConnector = (): void => {
			const connector = connectorRef.value;

			if (connector) {
				connector.style.display = "none";
			}
		};

		const handlePointerDown = (event: PointerEvent): void => {
			const target = event.target as Element | null;

			if (!target || event.button !== 0 || !props.editable) {
				return;
			}

			const participantElement = target.closest("[data-seq-participant]");
			const messageElement = target.closest("[data-seq-message]");
			const noteElement = target.closest("[data-seq-note]");
			const portElement = target.closest("[data-seq-port]");

			if (!participantElement && !messageElement && !noteElement && !portElement) {
				return;
			}

			event.stopPropagation();
			event.preventDefault();
			root.focus({
				preventScroll: true,
			});

			if (portElement) {
				dragRef.value = {
					type: "create-message",
					pointerId: event.pointerId,
					startClientX: event.clientX,
					startClientY: event.clientY,
					startWorldX: toWorld(event.clientX, event.clientY).x,
					startWorldY: toWorld(event.clientX, event.clientY).y,
					fromId: portElement.getAttribute("data-seq-port") || "",
					index: 0,
					isMoved: false,
				};

				return;
			}

			if (participantElement) {
				const id = participantElement.getAttribute("data-seq-participant") || "";
				const geometry = layoutRef.value;
				const index = geometry ? geometry.participants.find((view) => view.participant.id === id)?.index ?? 0 : 0;

				dragRef.value = {
					type: "reorder-participant",
					pointerId: event.pointerId,
					startClientX: event.clientX,
					startClientY: event.clientY,
					startWorldX: toWorld(event.clientX, event.clientY).x,
					startWorldY: toWorld(event.clientX, event.clientY).y,
					id,
					index,
					isMoved: false,
				};

				return;
			}

			if (messageElement) {
				const id = messageElement.getAttribute("data-seq-message") || "";
				const geometry = layoutRef.value;
				const index = geometry ? geometry.messages.find((view) => view.message.id === id)?.index ?? 0 : 0;

				dragRef.value = {
					type: "reorder-message",
					pointerId: event.pointerId,
					startClientX: event.clientX,
					startClientY: event.clientY,
					startWorldX: toWorld(event.clientX, event.clientY).x,
					startWorldY: toWorld(event.clientX, event.clientY).y,
					id,
					index,
					isMoved: false,
				};

				return;
			}

			if (noteElement) {
				const id = noteElement.getAttribute("data-seq-note") || "";

				if (selection.value.includes(id)) {
					const kept: string[] = [];

					for (const item of selection.value) {
						if (item !== id) {
							kept.push(item);
						}
					}

					setSelection(kept);
				} else {
					setSelection([...selection.value, id]);
				}
			}
		};

		const handlePointerMove = (event: PointerEvent): void => {
			const drag = dragRef.value;

			if (!drag || drag.pointerId !== event.pointerId) {
				return;
			}

			const deltaX = event.clientX - drag.startClientX;
			const deltaY = event.clientY - drag.startClientY;

			if (!drag.isMoved && Math.hypot(deltaX, deltaY) < 3) {
				return;
			}

			drag.isMoved = true;
			root.classList.add("is-dragging");
			const world = toWorld(event.clientX, event.clientY);

			if (drag.type === "create-message") {
				paintConnector({
					x: drag.startWorldX,
					y: drag.startWorldY,
				}, {
					x: world.x,
					y: world.y,
				});
			}
		};

		const handlePointerUp = (event: PointerEvent): void => {
			const drag = dragRef.value;

			if (!drag || drag.pointerId !== event.pointerId) {
				return;
			}

			dragRef.value = null;
			root.classList.remove("is-dragging");
			hideConnector();
			const world = toWorld(event.clientX, event.clientY);

			if (!drag.isMoved) {
				if (drag.type === "reorder-participant" || drag.type === "reorder-message") {
					const dragId = drag.id || "";

					if (event.shiftKey) {
						if (selection.value.includes(dragId)) {
							const kept: string[] = [];

							for (const item of selection.value) {
								if (item !== dragId) {
									kept.push(item);
								}
							}

							setSelection(kept);
						} else {
							setSelection([...selection.value, dragId]);
						}
					} else {
						setSelection([dragId]);
					}
				}

				return;
			}

			if (drag.type === "reorder-participant") {
				reorderParticipants(drag.index, findParticipantIndex(world.x));

				return;
			}

			if (drag.type === "reorder-message") {
				let target = findMessageIndex(world.y);

				if (target > drag.index) {
					target -= 1;
				}

				reorderMessages(drag.index, target);

				return;
			}

			if (drag.type === "create-message") {
				const geometry = layoutRef.value;
				const toIndex = findParticipantIndex(world.x);
				const toId = geometry && geometry.participants[toIndex] ? geometry.participants[toIndex].participant.id : "";

				createMessage(drag.fromId || "", toId, findMessageIndex(world.y));
			}
		};

		const handlePointerLeave = (): void => {
			dragRef.value = null;
			root.classList.remove("is-dragging");
			hideConnector();
		};

		svg.addEventListener("pointerdown", handlePointerDown);
		root.addEventListener("pointermove", handlePointerMove);
		root.addEventListener("pointerup", handlePointerUp);
		root.addEventListener("pointerleave", handlePointerLeave);

		onBeforeUnmount(() => {
			svg.removeEventListener("pointerdown", handlePointerDown);
			root.removeEventListener("pointermove", handlePointerMove);
			root.removeEventListener("pointerup", handlePointerUp);
			root.removeEventListener("pointerleave", handlePointerLeave);
		});
	}

	fitContent();
});

function fitContent(): void {
	const controller = getController();
	const root = rootRef.value;

	if (!controller || !root || didFit.value || rootWidth.value <= 0) {
		return;
	}

	didFit.value = true;
	const toolbar = root.querySelector<HTMLElement>("[data-diagram-toolbar]");
	const inset = toolbar ? toolbar.offsetTop + toolbar.offsetHeight + 8 : 0;
	const bounds = {
		x: 0,
		y: 0,
		width: layout.value.worldWidth,
		height: layout.value.contentHeight,
	};
	const fitted = fitViewport(bounds, root.clientWidth, root.clientHeight - inset);

	controller.setViewport({
		x: fitted.x,
		y: fitted.y + inset,
		zoom: fitted.zoom,
	});
}

watch([layout, rootWidth], () => {
	fitContent();

	if (pendingEditId.value && (layout.value.participants.some((view) => view.participant.id === pendingEditId.value) || layout.value.notes.some((view) => view.note.id === pendingEditId.value))) {
		const id = pendingEditId.value;

		pendingEditId.value = null;

		if (id) {
			editText(id);
		}
	}
});

defineExpose(useDiagramExport(rootRef, "时序图"));
</script>
