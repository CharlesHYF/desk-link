<!--
带透视的玻璃卡片队列，可横向浏览，点击后取出卡片并转到正面展示详情
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-deck"
		:class="{
			'is-dragging': isDragging,
			'is-moving': isDragging || isWheeling,
		}"
		@pointermove="moveDrag"
		@pointerup="endDrag"
		@pointercancel="endDrag"
		@pointerleave="endDrag"
	>
		<div
			v-if="layout.maxScroll > 0"
			class="ch-deck__arc"
		>
			<svg
				:viewBox="`0 0 ${arcWidth} ${ARC_HEIGHT}`"
				preserveAspectRatio="none"
				aria-hidden="true"
			>
				<path
					:d="arcPath"
				/>
			</svg>

			<button
				type="button"
				class="ch-deck__handle"
				:style="{
					transform: `translate(${handlePoint.x - HANDLE_SIZE / 2}px, ${handlePoint.y - HANDLE_SIZE / 2}px)`,
				}"
				aria-label="拖动浏览卡片"
				@pointerdown.stop="startDrag($event, arcRatio)"
				@keydown="handleHandleKeyDown"
			>
				<span
					:style="{
						display: 'flex',
					}"
					v-html="ICONS.left"
				>
				</span>

				<span
					:style="{
						display: 'flex',
					}"
					v-html="ICONS.right"
				>
				</span>
			</button>
		</div>

		<div
			ref="stageRef"
			class="ch-deck__stage"
			@pointerdown="startDrag($event, -1)"
		>
			<div
				class="ch-deck__track"
			>
				<button
					v-for="(item, index) in items"
					:key="item.id"
					:ref="(element) => setCardRef(item.id, element)"
					type="button"
					class="ch-deck__card"
					:class="{
						'is-active': index === hoverIndex,
						'is-right': cardPositions[index].angle < 0,
						'is-pushed': cardPositions[index].push !== 0,
						'is-out': item.id === activeId,
					}"
					:style="buildCardStyle(item, index)"
					:aria-label="item.title"
					@pointerenter="enterCard(index)"
					@pointerleave="leaveCard(index)"
					@focus="hoverIndex = index"
					@blur="leaveCard(index)"
					@click="openCard(item.id)"
				>
					<span
						v-if="getItemIcon(item)"
						class="ch-deck__icon"
						:style="{
							display: 'flex',
						}"
						v-html="getItemIcon(item)"
					>
					</span>

					<b
						class="ch-deck__title"
					>
						{{ item.title }}
					</b>

					<span
						v-if="item.subtitle"
						class="ch-deck__subtitle"
					>
						{{ item.subtitle }}
					</span>

					<span
						class="ch-deck__lines"
						aria-hidden="true"
					>
					</span>
				</button>
			</div>
		</div>

		<Teleport
			to="body"
		>
			<div
				v-if="activeItem"
				class="ch-deck__layer"
				:class="{
					'is-open': phase === 'open',
					'is-closing': phase === 'closing',
				}"
			>
				<div
					class="ch-deck__mask"
					@click="closeCard"
				>
				</div>

				<div
					ref="sheetRef"
					class="ch-deck__sheet"
					:style="buildColorStyle(activeItem)"
					role="dialog"
					aria-modal="true"
					:aria-label="activeItem.title"
				>
					<div
						class="ch-deck__cover"
					>
						<span
							v-if="getItemIcon(activeItem)"
							class="ch-deck__icon"
							:style="{
								display: 'flex',
							}"
							v-html="getItemIcon(activeItem)"
						>
						</span>

						<b
							class="ch-deck__title"
						>
							{{ activeItem.title }}
						</b>

						<span
							v-if="activeItem.subtitle"
							class="ch-deck__subtitle"
						>
							{{ activeItem.subtitle }}
						</span>

						<button
							ref="closeButtonRef"
							type="button"
							class="ch-deck__close"
							aria-label="收起"
							@click="closeCard"
						>
							<span
								:style="{
									display: 'flex',
								}"
								v-html="ICONS.x"
							>
							</span>
						</button>
					</div>

					<div
						v-if="slots.detail"
						class="ch-deck__detail"
					>
						<slot
							name="detail"
							:item="activeItem"
						>
						</slot>
					</div>
				</div>
			</div>
		</Teleport>
	</div>
</template>

<script setup lang="ts" generic="TItem extends CardDeckItem">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useEscape, useScrollLock } from "@/composables/useOverlay";
import { getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { ComponentPublicInstance } from "vue";
import type { CardDeckItem } from "@/types";
import type { IconName } from "@/utils/icons";

interface CardDeckProps {
	items?: TItem[];
	value?: string | null;
	defaultValue?: string | null;
}

type DeckPhase = "idle" | "opening" | "open" | "closing";

interface DeckLayout {
	stageWidth: number;
	maxScroll: number;
	shift: number;
}

interface CardPosition {
	left: number;
	angle: number;
	push: number;
}

interface DragState {
	pointerId: number;
	startX: number;
	startScroll: number;
	ratio: number;
	isMoved: boolean;
}

const CARD_WIDTH = 150;

const CARD_SPACING = 62;

const TRACK_EDGE = 48;

const ANGLE_NEAR = 80;

const ANGLE_FAR = 38;

const HOVER_DEPTH = 90;

const PUSH_NEAR = 56;

const PUSH_FAR = 24;

const DRAG_THRESHOLD = 6;

const WHEEL_IDLE_MS = 140;

const ARC_HEIGHT = 44;

const ARC_EDGE = 24;

const ARC_RISE = 30;

const HANDLE_SIZE = 28;

const KEY_SCROLL_STEP = CARD_SPACING * 2;

const CARD_MOTION_MS = 920;

const CARD_MOTION_EASING = "cubic-bezier(0.32, 0.72, 0, 1)";

const CARD_CLOSE_MS = 820;

const CARD_CLOSE_LIFT_OFFSET = 0.7;

const CARD_CLOSE_TRAVEL_EASING = "cubic-bezier(0.45, 0, 0.25, 1)";

const CARD_CLOSE_INSERT_EASING = "cubic-bezier(0.4, 0, 0.2, 1)";

const CARD_PULL_OFFSET = 0.22;

const CARD_PULL_SCALE = 1.14;

const CARD_PULL_ANGLE_RATIO = 0.4;

const DETAIL_FADE_MS = 280;

const props = withDefaults(defineProps<CardDeckProps>(), {
	items: () => [],
	value: undefined,
	defaultValue: null,
});

const emit = defineEmits<{
	change: [id: string | null];
}>();

const slots = defineSlots<{
	detail?: (props: { item: TItem }) => unknown;
}>();

const innerValue = ref<string | null>(props.defaultValue);
const activeId = ref<string | null>(null);
const phase = ref<DeckPhase>("idle");
const stageWidth = ref(0);
const scroll = ref(0);
const hoverIndex = ref<number | null>(null);
const isDragging = ref(false);
const isWheeling = ref(false);
const stageRef = ref<HTMLDivElement | null>(null);
const sheetRef = ref<HTMLDivElement | null>(null);
const closeButtonRef = ref<HTMLButtonElement | null>(null);
const cardElements = new Map<string, HTMLButtonElement>();
let dragState: DragState | null = null;
let isClickSuppressed = false;
let resizeObserver: ResizeObserver | null = null;
let wheelTimer: number | undefined;

const current = computed<string | null>(() => (props.value !== undefined ? props.value : innerValue.value));

const targetId = computed<string | null>(() => {
	let matchedId: string | null = null;

	for (const item of props.items) {
		if (item.id === current.value) {
			matchedId = item.id;
		}
	}

	return matchedId;
});

const activeItem = computed<TItem | null>(() => {
	let matchedItem: TItem | null = null;

	for (const item of props.items) {
		if (item.id === activeId.value) {
			matchedItem = item as TItem;
		}
	}

	return matchedItem;
});

const layout = computed<DeckLayout>(() => {
	const trackWidth = props.items.length > 0 ? TRACK_EDGE * 2 + CARD_WIDTH + (props.items.length - 1) * CARD_SPACING : 0;

	return {
		stageWidth: stageWidth.value,
		maxScroll: Math.max(0, trackWidth - stageWidth.value),
		shift: trackWidth < stageWidth.value ? (stageWidth.value - trackWidth) / 2 : 0,
	};
});

const visibleScroll = computed<number>(() => clampScroll(scroll.value, layout.value.maxScroll));

const isBrowsable = computed<boolean>(() => layout.value.maxScroll > 0 && activeId.value === null);

const cardPositions = computed<CardPosition[]>(() => {
	const positions: CardPosition[] = [];
	const halfWidth = layout.value.stageWidth / 2;

	for (const [index] of props.items.entries()) {
		const push = getPushOffset(index, hoverIndex.value);
		const center = TRACK_EDGE + CARD_WIDTH / 2 + index * CARD_SPACING - visibleScroll.value + layout.value.shift + push;
		const angle = index === hoverIndex.value ? 0 : getCardAngle(center - halfWidth, halfWidth);

		positions.push({
			left: center - CARD_WIDTH / 2,
			angle,
			push,
		});
	}

	return positions;
});

const activePosition = computed<CardPosition>(() => {
	let position: CardPosition = {
		left: 0,
		angle: 0,
		push: 0,
	};

	for (const [index, item] of props.items.entries()) {
		if (item.id === activeId.value) {
			position = cardPositions.value[index];
		}
	}

	return position;
});

const arcWidth = computed<number>(() => layout.value.stageWidth);

const handlePoint = computed<{ x: number; y: number }>(() => {
	const progress = layout.value.maxScroll > 0 ? visibleScroll.value / layout.value.maxScroll : 0;

	return getArcPoint(progress, arcWidth.value);
});

const arcRatio = computed<number>(() => (arcWidth.value > ARC_EDGE * 2 ? layout.value.maxScroll / (arcWidth.value - ARC_EDGE * 2) : 0));

const arcPath = computed<string>(() => `M ${ARC_EDGE} ${ARC_HEIGHT} Q ${arcWidth.value / 2} ${ARC_HEIGHT - ARC_RISE * 2} ${arcWidth.value - ARC_EDGE} ${ARC_HEIGHT}`);

watch([activeId, phase], runCardMotion, {
	flush: "post",
});

watch([activeId, phase, targetId, activeItem], syncPhase, {
	immediate: true,
});

useEscape(() => activeId.value !== null && phase.value !== "closing", closeCard);

useScrollLock(() => activeId.value !== null);

onMounted(() => {
	const stage = stageRef.value;

	if (!stage) {
		return;
	}

	measureStage();
	// 横向滚动时需要阻止默认行为，使用原生非被动监听
	stage.addEventListener("wheel", handleWheel, {
		passive: false,
	});

	if (typeof ResizeObserver === "undefined") {
		return;
	}

	resizeObserver = new ResizeObserver(measureStage);
	resizeObserver.observe(stage);
});

onBeforeUnmount(() => {
	stageRef.value?.removeEventListener("wheel", handleWheel);
	resizeObserver?.disconnect();
	resizeObserver = null;
	window.clearTimeout(wheelTimer);
});

/**
 * 把浏览位置限制在可浏览范围内
 * @param value 浏览位置
 * @param maxScroll 最大浏览位置
 */
function clampScroll(value: number, maxScroll: number): number {
	return Math.min(Math.max(value, 0), maxScroll);
}

/**
 * 计算卡片偏转角度：中线左侧朝右为正，右侧朝左为负，离中线越远角度越小
 * @param distance 卡片中心到舞台中线的距离
 * @param halfWidth 舞台宽度的一半
 */
function getCardAngle(distance: number, halfWidth: number): number {
	const ratio = halfWidth > 0 ? Math.min(Math.abs(distance) / halfWidth, 1) : 1;
	const angle = ANGLE_NEAR - (ANGLE_NEAR - ANGLE_FAR) * ratio;

	return distance < 0 ? angle : -angle;
}

/**
 * 计算悬停卡片两侧卡片的让位偏移
 * @param index 卡片序号
 * @param currentHoverIndex 悬停卡片序号，无悬停时为 null
 */
function getPushOffset(index: number, currentHoverIndex: number | null): number {
	if (currentHoverIndex === null || index === currentHoverIndex) {
		return 0;
	}

	const gap = index - currentHoverIndex;
	const distance = Math.abs(gap);
	let push = 0;

	if (distance === 1) {
		push = PUSH_NEAR;
	} else if (distance === 2) {
		push = PUSH_FAR;
	}

	return gap < 0 ? -push : push;
}

/**
 * 计算弧线上指定进度的点，弧线为二次贝塞尔曲线
 * @param progress 浏览进度，0 到 1
 * @param width 弧线宽度
 */
function getArcPoint(progress: number, width: number): { x: number; y: number } {
	const startX = ARC_EDGE;
	const endX = width - ARC_EDGE;
	const controlY = ARC_HEIGHT - ARC_RISE * 2;
	const rest = 1 - progress;

	return {
		x: rest * rest * startX + 2 * rest * progress * (width / 2) + progress * progress * endX,
		y: rest * rest * ARC_HEIGHT + 2 * rest * progress * controlY + progress * progress * ARC_HEIGHT,
	};
}

/**
 * 组装卡片高亮色变量
 * @param item 卡片数据
 */
function buildColorStyle(item: CardDeckItem): Record<string, string> {
	const style: Record<string, string> = {};

	if (item.color) {
		style["--deck-color"] = item.color;
	}

	return style;
}

/**
 * 组装队列卡片的高亮色、位置与层级样式
 * @param item 卡片数据
 * @param index 卡片序号
 */
function buildCardStyle(item: CardDeckItem, index: number): Record<string, string> {
	const position = cardPositions.value[index];
	const depth = index === hoverIndex.value ? HOVER_DEPTH : 0;
	const style = buildColorStyle(item);

	style.transform = `translate3d(${position.left}px, 0, ${depth}px) rotateY(${position.angle}deg)`;

	if (index === hoverIndex.value) {
		style.zIndex = String(props.items.length);
	}

	return style;
}

/**
 * 读取内置图标，未知名称时不显示
 * @param item 卡片数据
 */
function getItemIcon(item: CardDeckItem): string {
	if (!item.icon || !(item.icon in ICONS)) {
		return "";
	}

	return ICONS[item.icon as IconName];
}

/**
 * 记录队列卡片元素，用于计算动画起点与恢复焦点
 * @param id 卡片 id
 * @param element 卡片元素，卸载时为 null
 */
function setCardRef(id: string, element: Element | ComponentPublicInstance | null): void {
	if (element instanceof HTMLButtonElement) {
		cardElements.set(id, element);
	} else {
		cardElements.delete(id);
	}
}

/**
 * 读取舞台宽度
 */
function measureStage(): void {
	if (stageRef.value) {
		stageWidth.value = stageRef.value.clientWidth;
	}
}

/**
 * 按横向滚轮距离更新浏览位置，纵向滚动不拦截
 * @param event 滚轮事件
 */
function handleWheel(event: WheelEvent): void {
	if (!isBrowsable.value || Math.abs(event.deltaX) <= Math.abs(event.deltaY)) {
		return;
	}

	event.preventDefault();
	isWheeling.value = true;
	scroll.value = clampScroll(scroll.value + event.deltaX, layout.value.maxScroll);
	window.clearTimeout(wheelTimer);
	// 滚动停止一段时间后再恢复卡片位置过渡，滚动期间卡片直接跟手
	wheelTimer = window.setTimeout(() => {
		isWheeling.value = false;
	}, WHEEL_IDLE_MS);
}

/**
 * 按目标卡片推进状态：当前卡片已不在数据中时直接清空，空闲时打开目标卡片，已打开且目标变化时先收起
 */
function syncPhase(): void {
	if (activeId.value !== null && activeItem.value === null) {
		activeId.value = null;
		phase.value = "idle";

		return;
	}

	if (phase.value === "idle" && targetId.value !== null) {
		activeId.value = targetId.value;
		phase.value = "opening";
		hoverIndex.value = null;

		return;
	}

	if (phase.value === "open" && activeId.value !== targetId.value) {
		phase.value = "closing";
	}
}

/**
 * 让浮层与队列舞台使用同一透视距离和透视原点，卡片在两处的投影才能完全重合
 * @param layer 浮层
 * @param stage 队列舞台
 */
function alignLayerPerspective(layer: HTMLElement, stage: HTMLElement): void {
	const stageRect = stage.getBoundingClientRect();
	const stageStyle = getComputedStyle(stage);
	const originParts = stageStyle.perspectiveOrigin.split(" ");

	layer.style.perspective = stageStyle.perspective;
	layer.style.perspectiveOrigin = `${stageRect.left + parseFloat(originParts[0])}px ${stageRect.top + parseFloat(originParts[1])}px`;
}

/**
 * 播放卡片从队列抽出、飞到中央并转正的动画，reverse 为真时按两段式收回原位
 * 起止关键帧使用原卡片变换前的布局位置与尺寸，再叠加相同的横移与偏转；缩放用 scale3d，转到纵深方向的部分才会同比缩小
 * @param card 浮层中的卡片
 * @param source 队列中的原卡片
 * @param stage 队列舞台
 * @param position 原卡片的横移与偏转
 * @param isReverse 是否为收起
 * @return 动画结束的 Promise，无需播放动画时返回 null
 */
function playCardMotion(card: HTMLElement, source: HTMLElement | undefined, stage: HTMLElement | null, position: CardPosition, isReverse: boolean): Promise<void> | null {
	const speed = getMotionSpeed();
	const layer = card.parentElement;

	if (!source || !stage || !layer || speed <= 0 || typeof card.animate !== "function") {
		return null;
	}

	const cardRect = card.getBoundingClientRect();

	if (cardRect.height === 0 || card.offsetWidth === 0) {
		return null;
	}

	alignLayerPerspective(layer, stage);

	const stageRect = stage.getBoundingClientRect();
	const sourceAngle = position.angle;
	const scale = source.offsetWidth / card.offsetWidth;
	const offsetX = stageRect.left + source.offsetLeft + position.left + source.offsetWidth / 2 - (cardRect.left + cardRect.width / 2);
	const offsetY = stageRect.top + source.offsetTop + source.offsetHeight / 2 - (cardRect.top + cardRect.height / 2);
	const sourceFrame = {
		transform: `translate(${offsetX}px, ${offsetY}px) scale3d(${scale}, ${scale}, ${scale}) rotateY(${sourceAngle}deg)`,
	};
	const centerFrame = {
		transform: "translate(0px, 0px) scale3d(1, 1, 1) rotateY(0deg)",
	};
	const pullScale = scale * CARD_PULL_SCALE;
	const pullTransform = `translate(${offsetX}px, ${offsetY}px) scale3d(${pullScale}, ${pullScale}, ${pullScale}) rotateY(${sourceAngle * CARD_PULL_ANGLE_RATIO}deg)`;

	// 收起分两段：先回到原位前方停住，再插回原位，每段都从静止开始并停在静止
	const keyframes = isReverse ? [
		{
			...centerFrame,
			easing: CARD_CLOSE_TRAVEL_EASING,
		},

		{
			transform: pullTransform,
			offset: CARD_CLOSE_LIFT_OFFSET,
			easing: CARD_CLOSE_INSERT_EASING,
		},

		sourceFrame,
	] : [
		sourceFrame,

		{
			transform: pullTransform,
			offset: CARD_PULL_OFFSET,
		},

		centerFrame,
	];
	const animation = card.animate(keyframes, {
		duration: (isReverse ? CARD_CLOSE_MS : CARD_MOTION_MS) * speed,
		easing: isReverse ? "linear" : CARD_MOTION_EASING,
		delay: isReverse ? DETAIL_FADE_MS * speed : 0,
		fill: "both",
	});

	return animation.finished.then(() => {
		// 收起动画停在最后一帧直到浮层移除，提前取消会让卡片闪回中央一帧
		if (!isReverse) {
			animation.cancel();
		}
	}, () => undefined);
}

/**
 * 在打开或收起阶段播放卡片动画，结束后切换阶段并移动焦点
 * @param _values 当前卡片 id 与阶段
 * @param _oldValues 变化前的卡片 id 与阶段
 * @param onCleanup 注册阶段再次变化时的取消回调
 */
function runCardMotion(_values: unknown, _oldValues: unknown, onCleanup: (cleanupFn: () => void) => void): void {
	const card = sheetRef.value;
	const currentId = activeId.value;

	if (!card || currentId === null || (phase.value !== "opening" && phase.value !== "closing")) {
		return;
	}

	let isCancelled = false;
	const isClosing = phase.value === "closing";
	const source = cardElements.get(currentId);

	const finishMotion = (): void => {
		if (isCancelled) {
			return;
		}

		if (!isClosing) {
			phase.value = "open";
			closeButtonRef.value?.focus();

			return;
		}

		activeId.value = null;
		phase.value = "idle";
		// 等浮层移除且原卡片去掉 is-out 后再聚焦，隐藏状态下 focus 会失败
		void nextTick(() => {
			source?.focus();
		});
	};
	const motion = playCardMotion(card, source, stageRef.value, activePosition.value, isClosing);

	onCleanup(() => {
		isCancelled = true;
	});

	if (motion) {
		void motion.then(finishMotion);
	} else {
		finishMotion();
	}
}

/**
 * 记录悬停卡片，拖动过程中不切换
 * @param index 卡片序号
 */
function enterCard(index: number): void {
	if (!dragState?.isMoved) {
		hoverIndex.value = index;
	}
}

/**
 * 清除离开卡片的悬停状态
 * @param index 卡片序号
 */
function leaveCard(index: number): void {
	if (hoverIndex.value === index) {
		hoverIndex.value = null;
	}
}

/**
 * 记录拖动起点，仅可浏览且按下主键时生效
 * @param event 指针按下事件
 * @param ratio 指针位移到浏览位置的换算比例
 */
function startDrag(event: PointerEvent, ratio: number): void {
	if (!isBrowsable.value || event.button !== 0) {
		return;
	}

	isClickSuppressed = false;
	dragState = {
		pointerId: event.pointerId,
		startX: event.clientX,
		startScroll: visibleScroll.value,
		ratio,
		isMoved: false,
	};
}

/**
 * 指针移动超过阈值后进入拖动并更新浏览位置，不捕获指针，离开组件根元素即结束拖动
 * @param event 指针移动事件
 */
function moveDrag(event: PointerEvent): void {
	const drag = dragState;

	if (!drag || drag.pointerId !== event.pointerId) {
		return;
	}

	const distance = event.clientX - drag.startX;

	if (!drag.isMoved && Math.abs(distance) <= DRAG_THRESHOLD) {
		return;
	}

	if (!drag.isMoved) {
		drag.isMoved = true;
		isDragging.value = true;
		hoverIndex.value = null;
	}

	scroll.value = clampScroll(drag.startScroll + distance * drag.ratio, layout.value.maxScroll);
}

/**
 * 在指针抬起、取消或离开组件时结束拖动，发生过拖动时屏蔽紧跟的那次点击
 * @param event 指针抬起或取消事件
 */
function endDrag(event: PointerEvent): void {
	const drag = dragState;

	if (!drag || drag.pointerId !== event.pointerId) {
		return;
	}

	dragState = null;

	if (drag.isMoved) {
		isClickSuppressed = true;
		isDragging.value = false;
		// 拖动松手后紧跟的那次点击需要屏蔽，之后的点击与键盘操作恢复正常
		window.setTimeout(() => {
			isClickSuppressed = false;
		}, 0);
	}
}

/**
 * 在手柄上按左右方向键移动浏览位置
 * @param event 键盘事件
 */
function handleHandleKeyDown(event: KeyboardEvent): void {
	if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") {
		return;
	}

	event.preventDefault();
	scroll.value = clampScroll(visibleScroll.value + (event.key === "ArrowLeft" ? -KEY_SCROLL_STEP : KEY_SCROLL_STEP), layout.value.maxScroll);
}

/**
 * 打开指定卡片，拖动刚结束或已是当前卡片时不触发
 * @param id 卡片 id
 */
function openCard(id: string): void {
	if (isClickSuppressed || current.value === id) {
		return;
	}

	innerValue.value = id;
	emit("change", id);
}

/**
 * 收起当前卡片
 */
function closeCard(): void {
	if (current.value === null) {
		return;
	}

	innerValue.value = null;
	emit("change", null);
}
</script>
