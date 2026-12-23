<!--
选中操作组件，选中内容中的文字后浮出操作条，可输入改写要求或选择预设操作
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<div
		ref="contentRef"
		class="ch-selact"
		@mousedown="handleContentMouseDown"
	>
		<slot>
		</slot>

		<Teleport
			to="body"
		>
			<div
				v-if="phase !== 'closed'"
				:key="openKey"
				ref="barRef"
				class="ch-selact__bar"
				:class="{
					'is-up': placement !== null && placement.isUp,
					'is-leaving': phase === 'leaving',
				}"
				:style="barStyle"
				role="toolbar"
				aria-label="选中操作"
			>
				<input
					v-model="prompt"
					class="ch-selact__input"
					type="text"
					:placeholder="placeholder"
					:aria-label="placeholder"
					@keydown="handleInputKeyDown"
				/>

				<span
					class="ch-selact__divider"
					aria-hidden="true"
				>
				</span>

				<button
					v-for="action in actions"
					:key="action.id"
					type="button"
					class="ch-selact__action"
					@mousedown.prevent
					@click="triggerAction(action, '')"
				>
					<span
						v-if="getActionIcon(action)"
						class="ch-selact__icon"
						v-html="getActionIcon(action)"
					>
					</span>

					<span>
						{{ action.label }}
					</span>
				</button>

				<template
					v-if="moreActions.length > 0"
				>
					<span
						class="ch-selact__divider"
						aria-hidden="true"
					>
					</span>

					<button
						type="button"
						class="ch-selact__more"
						:class="{
							'is-open': isMoreOpen,
						}"
						aria-label="更多操作"
						aria-haspopup="menu"
						:aria-expanded="isMoreOpen"
						@mousedown.prevent
						@click="isMoreOpen = !isMoreOpen"
					>
						<span
							class="ch-selact__icon"
							v-html="ICONS.right"
						>
						</span>
					</button>
				</template>

				<div
					v-if="isMoreOpen"
					class="ch-selact__menu"
					role="menu"
					aria-label="更多操作"
				>
					<button
						v-for="action in moreActions"
						:key="action.id"
						type="button"
						class="ch-selact__menu-item"
						role="menuitem"
						@mousedown.prevent
						@click="triggerAction(action, '')"
					>
						<span
							v-if="getActionIcon(action)"
							class="ch-selact__icon"
							v-html="getActionIcon(action)"
						>
						</span>

						<span>
							{{ action.label }}
						</span>
					</button>
				</div>
			</div>
		</Teleport>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useEscape } from "@/composables/useOverlay";
import { getMotionSpeed, getTransitionDuration } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { SelectionAction, SelectionActionPayload } from "@/types";
import type { IconName } from "@/utils/icons";

interface SelectionActionsProps {
	actions?: SelectionAction[];
	moreActions?: SelectionAction[];
	placeholder?: string;
}

type BarPhase = "closed" | "open" | "leaving";

interface BarPlacement {
	left: number;
	top: number;
	isUp: boolean;
}

const BAR_GAP = 10;

const VIEWPORT_MARGIN = 8;

const HIGHLIGHT_NAME = "ch-selection";

defineOptions({
	name: "ChSelectionActions",
});

withDefaults(defineProps<SelectionActionsProps>(), {
	actions: () => [
		{
			id: "explain",
			label: "解释",
			icon: "help",
		},

		{
			id: "improve",
			label: "改进",
			icon: "spark",
		},
	],
	moreActions: () => [
		{
			id: "shorten",
			label: "缩短",
		},

		{
			id: "tone",
			label: "调整语气",
		},
	],
	placeholder: "描述修改要求",
});

const emit = defineEmits<{
	action: [payload: SelectionActionPayload];
}>();

const phase = ref<BarPhase>("closed");
const openKey = ref(0);
const selectedText = ref("");
const placement = ref<BarPlacement | null>(null);
const prompt = ref("");
const isMoreOpen = ref(false);
const contentRef = ref<HTMLDivElement | null>(null);
const barRef = ref<HTMLDivElement | null>(null);
let currentRange: Range | null = null;
let dismissedRange: Range | null = null;
let isPointerSelecting = false;
let leaveTimer: number | undefined;
let mouseUpTimer: number | undefined;
let selectionFrame = 0;

const barStyle = computed<Record<string, string>>(() => {
	const style: Record<string, string> = {
		left: "0px",
		top: "0px",
		visibility: "hidden",
	};

	if (placement.value) {
		style.left = `${placement.value.left}px`;
		style.top = `${placement.value.top}px`;
		style.visibility = "visible";
	}

	return style;
});

onMounted(() => {
	window.addEventListener("mouseup", handleWindowMouseUp);
	document.addEventListener("selectionchange", handleSelectionChange);
	document.addEventListener("pointerdown", handleOutsidePointerDown);
});

onBeforeUnmount(() => {
	window.removeEventListener("mouseup", handleWindowMouseUp);
	document.removeEventListener("selectionchange", handleSelectionChange);
	document.removeEventListener("pointerdown", handleOutsidePointerDown);
	window.removeEventListener("scroll", handleViewportChange, true);
	window.removeEventListener("resize", handleViewportChange);
	window.clearTimeout(leaveTimer);
	window.clearTimeout(mouseUpTimer);
	cancelAnimationFrame(selectionFrame);
	clearRange();
});

watch(phase, (value) => {
	if (value === "open") {
		window.addEventListener("scroll", handleViewportChange, true);
		window.addEventListener("resize", handleViewportChange);

		return;
	}

	window.removeEventListener("scroll", handleViewportChange, true);
	window.removeEventListener("resize", handleViewportChange);
});

useEscape(() => phase.value === "open", closeBar);

/**
 * 获取浏览器的自定义高亮注册表，不支持时返回 null
 */
function getHighlightRegistry(): HighlightRegistry | null {
	if (typeof CSS === "undefined" || typeof Highlight === "undefined" || !("highlights" in CSS)) {
		return null;
	}

	return CSS.highlights;
}

/**
 * 用自定义高亮标出选区，输入框获得焦点后原生选区消失时仍保留标记
 * @param range 选区
 */
function paintHighlight(range: Range): void {
	const registry = getHighlightRegistry();

	if (!registry) {
		return;
	}

	let highlight = registry.get(HIGHLIGHT_NAME);

	if (!highlight) {
		highlight = new Highlight();
		registry.set(HIGHLIGHT_NAME, highlight);
	}

	highlight.add(range);
}

/**
 * 清除当前选区的高亮记录
 */
function clearRange(): void {
	if (!currentRange) {
		return;
	}

	const registry = getHighlightRegistry();
	const highlight = registry ? registry.get(HIGHLIGHT_NAME) : undefined;

	if (highlight) {
		highlight.delete(currentRange);
	}

	currentRange = null;
}

/**
 * 判断两个选区的起止位置是否相同
 * @param first 已记录的选区
 * @param second 当前选区
 */
function isSameRange(first: Range | null, second: Range): boolean {
	if (!first) {
		return false;
	}

	return first.startContainer === second.startContainer && first.startOffset === second.startOffset && first.endContainer === second.endContainer && first.endOffset === second.endOffset;
}

/**
 * 获取操作项的内置图标源码，未配置或名称无效时返回空串
 * @param action 操作项
 */
function getActionIcon(action: SelectionAction): string {
	if (!action.icon || !(action.icon in ICONS)) {
		return "";
	}

	return ICONS[action.icon as IconName];
}

/**
 * 计算操作条位置：默认在选区下方居中，下方空间不足时改到上方
 */
async function updatePlacement(): Promise<void> {
	await nextTick();

	const bar = barRef.value;
	const content = contentRef.value;

	if (phase.value !== "open" || !bar || !currentRange || !content) {
		return;
	}

	const rect = typeof currentRange.getBoundingClientRect === "function" ? currentRange.getBoundingClientRect() : content.getBoundingClientRect();
	const barWidth = bar.offsetWidth;
	const barHeight = bar.offsetHeight;
	const centerX = rect.left + rect.width / 2;
	const maxLeft = window.innerWidth - barWidth - VIEWPORT_MARGIN;
	const isBelowBlocked = rect.bottom + BAR_GAP + barHeight > window.innerHeight - VIEWPORT_MARGIN;
	const isUp = isBelowBlocked && rect.top - BAR_GAP - barHeight >= VIEWPORT_MARGIN;

	placement.value = {
		left: Math.max(VIEWPORT_MARGIN, Math.min(maxLeft, centerX - barWidth / 2)),
		top: isUp ? rect.top - BAR_GAP - barHeight : rect.bottom + BAR_GAP,
		isUp,
	};
}

/**
 * 页面滚动或窗口尺寸变化时重新定位
 */
function handleViewportChange(): void {
	void updatePlacement();
}

/**
 * 收起操作条，播放淡出后再移除；当前选区记为已处理，避免选区事件再次打开
 */
function closeBar(): void {
	if (phase.value !== "open") {
		return;
	}

	dismissedRange = currentRange;
	phase.value = "leaving";
	isMoreOpen.value = false;

	void nextTick(() => {
		const duration = getMotionSpeed() > 0 ? getTransitionDuration(barRef.value) : 0;

		leaveTimer = window.setTimeout(() => {
			if (phase.value === "leaving") {
				phase.value = "closed";
			}
		}, duration);
	});
}

/**
 * 按选区打开操作条，已打开时只更新文字与位置
 * @param range 选区副本
 * @param text 选中文字
 */
function openBar(range: Range, text: string): void {
	clearRange();
	currentRange = range;
	paintHighlight(range);
	selectedText.value = text;

	if (phase.value !== "open") {
		window.clearTimeout(leaveTimer);
		prompt.value = "";
		isMoreOpen.value = false;
		placement.value = null;
		openKey.value += 1;
		phase.value = "open";
	}

	void updatePlacement();
}

/**
 * 读取当前选区：落在内容内且包含非空白文字时打开操作条，否则收起
 * @param isFromPointer 是否由指针抬起触发，选区变化触发时不重新打开已处理过的同一选区
 */
function evaluateSelection(isFromPointer: boolean): void {
	const selection = window.getSelection();
	const content = contentRef.value;

	if (!selection || !content) {
		return;
	}

	const range = selection.rangeCount > 0 ? selection.getRangeAt(0) : null;
	const text = selection.toString().trim();
	const isInside = range !== null && content.contains(range.commonAncestorContainer);

	if (!range || selection.isCollapsed || !isInside || !text) {
		if (phase.value === "open") {
			clearRange();
			closeBar();
		}

		return;
	}

	if (!isFromPointer && isSameRange(dismissedRange, range)) {
		return;
	}

	dismissedRange = null;
	openBar(range.cloneRange(), text);
}

/**
 * 指针抬起后读取选区，点击已有选区内部时浏览器在 mouseup 之后才折叠选区，因此延后读取
 * @param event 鼠标事件
 */
function handleWindowMouseUp(event: MouseEvent): void {
	const content = contentRef.value;
	const isFromContent = content !== null && event.target instanceof Node && content.contains(event.target);

	if (!isPointerSelecting && !isFromContent) {
		return;
	}

	isPointerSelecting = false;
	window.clearTimeout(mouseUpTimer);
	mouseUpTimer = window.setTimeout(() => {
		evaluateSelection(true);
	}, 0);
}

/**
 * 键盘等方式改变选区时读取选区，拖选过程中与焦点在操作条内时跳过
 */
function handleSelectionChange(): void {
	const bar = barRef.value;

	if (isPointerSelecting || (bar && bar.contains(document.activeElement))) {
		return;
	}

	cancelAnimationFrame(selectionFrame);
	selectionFrame = requestAnimationFrame(() => {
		evaluateSelection(false);
	});
}

/**
 * 点击组件与操作条之外的区域时收起操作条并清除高亮
 * @param event 指针事件
 */
function handleOutsidePointerDown(event: PointerEvent): void {
	if (phase.value !== "open" && !currentRange) {
		return;
	}

	const target = event.target as Node | null;
	const content = contentRef.value;
	const bar = barRef.value;

	if (target && ((content && content.contains(target)) || (bar && bar.contains(target)))) {
		return;
	}

	clearRange();
	closeBar();
}

/**
 * 在内容中按下指针时开始新的拖选，先收起旧的操作条与高亮
 * @param event 鼠标事件
 */
function handleContentMouseDown(event: MouseEvent): void {
	if (event.button !== 0) {
		return;
	}

	isPointerSelecting = true;
	clearRange();
	closeBar();
}

/**
 * 派发操作事件并收起操作条，选区高亮保留
 * @param action 预设操作，输入改写要求时为 null
 * @param promptText 改写要求
 */
function triggerAction(action: SelectionAction | null, promptText: string): void {
	emit("action", {
		text: selectedText.value,
		action,
		prompt: promptText,
	});
	closeBar();
}

/**
 * 输入框回车时按改写要求触发，内容为空或输入法组字中时跳过
 * @param event 键盘事件
 */
function handleInputKeyDown(event: KeyboardEvent): void {
	if (event.key !== "Enter" || event.isComposing) {
		return;
	}

	event.preventDefault();

	const promptText = prompt.value.trim();

	if (!promptText) {
		return;
	}

	triggerAction(null, promptText);
}
</script>
