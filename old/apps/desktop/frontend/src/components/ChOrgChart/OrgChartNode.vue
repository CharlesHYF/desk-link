<!--
组织结构图的成员卡片：头像、姓名、职位、部门、色条与折叠按钮
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<g
		:class="nodeClasses"
		:data-node-id="node.id"
		:transform="`translate(${box.x} ${box.y})`"
		:style="nodeStyle"
	>
		<g
			class="ch-diagram__node-body"
		>
			<rect
				v-if="isSelected"
				class="ch-diagram__selection"
				:x="0 - SELECTION_PADDING"
				:y="0 - SELECTION_PADDING"
				:width="box.width + SELECTION_PADDING * HALF"
				:height="box.height + SELECTION_PADDING * HALF"
				:rx="SELECTION_RADIUS"
			>
			</rect>

			<path
				class="ch-diagram__shape-fill"
				:d="drawing.fill"
			>
			</path>

			<path
				v-if="drawing.hachure"
				class="ch-diagram__shape-hachure"
				:d="drawing.hachure"
			>
			</path>

			<path
				class="ch-diagram__shape-stroke"
				:d="drawing.stroke"
			>
			</path>

			<rect
				class="ch-org-chart__color-bar"
				:x="COLOR_BAR_INSET"
				:y="COLOR_BAR_INSET"
				:width="box.width - COLOR_BAR_INSET * HALF"
				:height="COLOR_BAR_HEIGHT"
				:rx="COLOR_BAR_HEIGHT / HALF"
				:fill="colorBarValue"
			>
			</rect>

			<g
				class="ch-org-chart__avatar"
			>
				<circle
					class="ch-org-chart__avatar-bg"
					:cx="measure.avatarCx"
					:cy="measure.avatarCy"
					:r="AVATAR_SIZE / HALF"
					:fill="`var(--dg-fill-${avatarColorName})`"
					:stroke="`var(--dg-stroke-${avatarColorName})`"
					stroke-width="1"
				>
				</circle>

				<text
					class="ch-org-chart__avatar-text"
					:x="measure.avatarCx"
					:y="measure.avatarCy"
					:fill="`var(--dg-stroke-${avatarColorName})`"
				>
					{{ avatarInitial }}
				</text>

				<template
					v-if="node.avatar"
				>
					<defs>
						<clipPath
							:id="clipId"
						>
							<circle
								:cx="measure.avatarCx"
								:cy="measure.avatarCy"
								:r="AVATAR_SIZE / HALF"
							>
							</circle>
						</clipPath>
					</defs>

					<image
						class="ch-org-chart__avatar-img"
						:href="node.avatar"
						:x="measure.avatarCx - AVATAR_SIZE / HALF"
						:y="measure.avatarCy - AVATAR_SIZE / HALF"
						:width="AVATAR_SIZE"
						:height="AVATAR_SIZE"
						preserve-aspect-ratio="xMidYMid slice"
						:clip-path="`url(#${clipId})`"
					>
					</image>
				</template>
			</g>

			<text
				class="ch-org-chart__name"
				:data-text-id="`${node.id}:name`"
				:text-anchor="textAnchor"
			>
				<tspan
					v-for="(line, index) in measure.nameBlock.lines"
					:key="index"
					:x="textX"
					:y="measure.nameBox.y + measure.nameLineHeight * (index + 1 / HALF)"
				>
					{{ line }}
				</tspan>
			</text>

			<text
				class="ch-org-chart__title"
				:data-text-id="`${node.id}:title`"
				:text-anchor="textAnchor"
			>
				<tspan
					v-for="(line, index) in measure.titleBlock.lines"
					:key="index"
					:x="textX"
					:y="measure.titleBox.y + measure.titleLineHeight * (index + 1 / HALF)"
				>
					{{ line }}
				</tspan>
			</text>

			<text
				v-if="measure.deptBlock"
				class="ch-org-chart__department"
				:text-anchor="textAnchor"
			>
				<tspan
					v-for="(line, index) in measure.deptBlock.lines"
					:key="index"
					:x="textX"
					:y="measure.deptBox.y + measure.deptLineHeight * (index + 1 / HALF)"
				>
					{{ line }}
				</tspan>
			</text>

			<g
				v-if="childCount > 0"
				:class="['ch-org-chart__toggle', { 'is-collapsed': !isExpanded }]"
				data-diagram-ui
				role="button"
				:aria-label="isExpanded ? '折叠' : '展开'"
				@click.stop="emit('toggle', node.id)"
			>
				<circle
					class="ch-org-chart__toggle-bg"
					:cx="box.width / HALF"
					:cy="box.height"
					:r="TOGGLE_RADIUS"
				>
				</circle>

				<path
					class="ch-org-chart__toggle-icon"
					:d="isExpanded ? CHEVRON_DOWN : CHEVRON_RIGHT"
					:transform="`translate(${box.width / HALF} ${box.height})`"
				>
				</path>

				<text
					class="ch-org-chart__toggle-count"
					:x="box.width / HALF + TOGGLE_RADIUS + COUNT_GAP"
					:y="box.height"
				>
					{{ childCount }}
				</text>
			</g>
		</g>
	</g>
</template>

<script setup lang="ts">
import { computed } from "vue";

import { buildNodeStyleVars, buildStrokeClassNames, drawShape, getColorValue, getSketchFillStyle, hashSeed, isValidColor } from "@/utils/diagram";

import type { DiagramBox, DiagramLook, DiagramNodeStyle, DiagramPoint, DiagramTextBlock } from "@/types";

interface OrgNodeCardProps {
	node: {
		id: string;
		name: string;
		title: string;
		avatar: string;
		department: string;
		color: string;
		collapsed: boolean;
		position: DiagramPoint | null;
		style: DiagramNodeStyle;
	};
	box: DiagramBox;
	measure: {
		nameBlock: DiagramTextBlock;
		titleBlock: DiagramTextBlock;
		deptBlock: DiagramTextBlock | null;
		nameLineHeight: number;
		titleLineHeight: number;
		deptLineHeight: number;
		nameBox: DiagramBox;
		titleBox: DiagramBox;
		deptBox: DiagramBox;
		avatarCx: number;
		avatarCy: number;
		textColumnX: number;
		textColumnWidth: number;
	};
	clipPrefix: string;
	look: DiagramLook;
	seed: number;
	depth: number;
	isSelected: boolean;
	childCount: number;
	isCollapsed: boolean;
}

const props = defineProps<OrgNodeCardProps>();

const emit = defineEmits<{
	toggle: [id: string];
}>();

const HALF = 2;

const AVATAR_SIZE = 36;

const COLOR_BAR_HEIGHT = 4;

const COLOR_BAR_INSET = 1;

const SELECTION_PADDING = 5;

const SELECTION_RADIUS = 8;

const TOGGLE_RADIUS = 9;

const COUNT_GAP = 5;

const AVATAR_COLOR_NAMES = ["gray", "red", "orange", "yellow", "green", "blue", "violet"];

const CHEVRON_DOWN = "M-3.5 -1.5L0 2L3.5 -1.5";

const CHEVRON_RIGHT = "M-1.5 -3.5L2 0L-1.5 3.5";

/**
 * 按姓名生成头像底色名
 * @param name 姓名
 */
function getAvatarColorName(name: string): string {
	let hash = 0;

	for (const char of name) {
		hash = (hash * 31 + (char.codePointAt(0) || 0)) >>> 0;
	}

	return AVATAR_COLOR_NAMES[hash % AVATAR_COLOR_NAMES.length];
}

/**
 * 读取姓名首字
 * @param name 姓名
 */
function getAvatarInitial(name: string): string {
	const trimmed = name.trim();

	return trimmed ? trimmed.charAt(0).toUpperCase() : "?";
}

/**
 * 读取部门色条的 CSS 颜色值
 * @param color 部门色
 */
function getColorBarValue(color: string): string {
	if (isValidColor(color, false)) {
		return getColorValue(color, "stroke");
	}

	return "var(--dg-stroke-default)";
}

/**
 * 生成可作 SVG id 的片段
 * @param value 原始 id
 */
function sanitizeId(value: string): string {
	let result = "";

	for (const char of value) {
		result += /[a-zA-Z0-9_-]/.test(char) ? char : "-";
	}

	return result;
}

/**
 * 读取文字对齐对应的锚点
 * @param align 对齐方式
 */
function getTextAnchor(align: string): "start" | "middle" | "end" {
	if (align === "left") {
		return "start";
	}

	if (align === "right") {
		return "end";
	}

	return "middle";
}

/**
 * 读取文字对齐对应的横坐标
 * @param align 对齐方式
 * @param columnX 文字列起点
 * @param columnWidth 文字列宽度
 */
function getTextX(align: string, columnX: number, columnWidth: number): number {
	if (align === "left") {
		return columnX;
	}

	if (align === "right") {
		return columnX + columnWidth;
	}

	return columnX + columnWidth / HALF;
}

const fillStyle = computed(() => getSketchFillStyle(props.node.style, false));

const drawing = computed(() => drawShape("round-rect", props.box.width, props.box.height, props.look, hashSeed(props.seed, props.node.id), {
	fillStyle: fillStyle.value,
}));

const align = computed(() => {
	const value = props.node.style.textAlign;

	return typeof value === "string" ? value : "center";
});

const textAnchor = computed(() => getTextAnchor(align.value));

const textX = computed(() => getTextX(align.value, props.measure.textColumnX, props.measure.textColumnWidth));

const avatarColorName = computed(() => getAvatarColorName(props.node.name));

const avatarInitial = computed(() => getAvatarInitial(props.node.name));

const colorBarValue = computed(() => getColorBarValue(props.node.color));

const clipId = computed(() => `${props.clipPrefix}${sanitizeId(props.node.id)}`);

const isExpanded = computed(() => !props.isCollapsed);

const nodeClasses = computed(() => [
	"ch-diagram__node",
	"ch-org-chart__node",
	buildStrokeClassNames(props.node.style.strokeWidth, props.node.style.strokeStyle),
	{
		"is-selected": props.isSelected,
	},
]);

const nodeStyle = computed(() => ({
	"--dg-order": String(props.depth),
	...buildNodeStyleVars(props.node.style, props.look),
}));
</script>
