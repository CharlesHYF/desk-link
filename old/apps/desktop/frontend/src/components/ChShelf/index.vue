<!--
卡片侧立排列的书架，点击后取出卡片并转到正面展示详情
创建日期：2026-10-14
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-shelf"
	>
		<div
			class="ch-shelf__row"
		>
			<button
				v-for="item in items"
				:key="item.id"
				:ref="(element) => setSpineRef(item.id, element)"
				type="button"
				class="ch-shelf__spine"
				:class="{
					'is-out': item.id === activeId,
				}"
				:style="buildShelfStyle(item)"
				:aria-label="item.title"
				@click="openCard(item.id)"
			>
				<span
					class="ch-shelf__spine-face"
					:style="buildShelfStyle(item)"
				>
					<span
						class="ch-shelf__spine-title"
					>
						{{ item.title }}
					</span>
				</span>
			</button>
		</div>

		<div
			class="ch-shelf__board"
		>
		</div>

		<Teleport
			to="body"
		>
			<div
				v-if="activeItem"
				class="ch-shelf__layer"
				:class="{
					'is-open': phase === 'open',
					'is-closing': phase === 'closing',
				}"
			>
				<div
					class="ch-shelf__mask"
					@click="closeCard"
				>
				</div>

				<div
					ref="cardRef"
					class="ch-shelf__card"
					role="dialog"
					aria-modal="true"
					:aria-label="activeItem.title"
				>
					<div
						class="ch-shelf__back"
					>
						<span
							class="ch-shelf__spine-face"
							:style="buildShelfStyle(activeItem)"
						>
							<span
								class="ch-shelf__spine-title"
							>
								{{ activeItem.title }}
							</span>
						</span>
					</div>

					<div
						class="ch-shelf__front"
					>
						<div
							class="ch-shelf__cover"
							:style="buildShelfStyle(activeItem)"
						>
							<b>
								{{ activeItem.title }}
							</b>

							<span
								v-if="activeItem.subtitle"
							>
								{{ activeItem.subtitle }}
							</span>

							<button
								ref="closeButtonRef"
								type="button"
								class="ch-shelf__close"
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
							class="ch-shelf__detail"
						>
							<slot
								name="detail"
								:item="activeItem"
							>
							</slot>
						</div>
					</div>
				</div>
			</div>
		</Teleport>
	</div>
</template>

<script setup lang="ts" generic="TItem extends ShelfItem">
import { computed, nextTick, ref, watch } from "vue";

import { useEscape, useScrollLock } from "@/composables/useOverlay";
import { getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";

import type { ComponentPublicInstance } from "vue";
import type { ShelfItem } from "@/types";

interface ShelfProps {
	items?: TItem[];
	value?: string | null;
	defaultValue?: string | null;
}

type ShelfPhase = "idle" | "opening" | "open" | "closing";

const CARD_MOTION_MS = 920;

const CARD_LIFT_PX = 56;

const CARD_LIFT_OFFSET = 0.22;

const CARD_MOTION_EASING = "cubic-bezier(0.32, 0.72, 0, 1)";

const CARD_CLOSE_MS = 820;

const CARD_CLOSE_LIFT_OFFSET = 0.7;

const CARD_CLOSE_TRAVEL_EASING = "cubic-bezier(0.45, 0, 0.25, 1)";

const CARD_CLOSE_INSERT_EASING = "cubic-bezier(0.4, 0, 0.2, 1)";

const DETAIL_FADE_MS = 280;

const props = withDefaults(defineProps<ShelfProps>(), {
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
const phase = ref<ShelfPhase>("idle");
const cardRef = ref<HTMLDivElement | null>(null);
const closeButtonRef = ref<HTMLButtonElement | null>(null);
const spineElements = new Map<string, HTMLButtonElement>();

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

watch([activeId, phase], runCardMotion, {
	flush: "post",
});

watch([activeId, phase, targetId, activeItem], syncPhase, {
	immediate: true,
});

useEscape(() => activeId.value !== null && phase.value !== "closing", closeCard);

useScrollLock(() => activeId.value !== null);

/**
 * 组装窄边与卡片封面使用的颜色和封面图变量
 * @param item 卡片数据
 */
function buildShelfStyle(item: ShelfItem): Record<string, string> {
	const style: Record<string, string> = {};

	if (item.color) {
		style["--shelf-color"] = item.color;
	}

	if (item.cover) {
		style["--shelf-cover"] = `url("${item.cover}")`;
	}

	return style;
}

/**
 * 记录窄边元素，收起后用于计算动画起点与恢复焦点
 * @param id 卡片 id
 * @param element 窄边元素，卸载时为 null
 */
function setSpineRef(id: string, element: Element | ComponentPublicInstance | null): void {
	if (element instanceof HTMLButtonElement) {
		spineElements.set(id, element);
	} else {
		spineElements.delete(id);
	}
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

		return;
	}

	if (phase.value === "open" && activeId.value !== targetId.value) {
		phase.value = "closing";
	}
}

/**
 * 播放卡片从窄边位置抽出、飞到中央并转到正面的动画，reverse 为真时倒放
 * @return 动画结束的 Promise，无需播放动画时返回 null
 */
function playCardMotion(card: HTMLElement, spine: HTMLElement | undefined, isReverse: boolean): Promise<void> | null {
	const speed = getMotionSpeed();

	if (!spine || speed <= 0 || typeof card.animate !== "function") {
		return null;
	}

	const cardRect = card.getBoundingClientRect();
	const spineRect = spine.getBoundingClientRect();

	if (cardRect.height === 0) {
		return null;
	}

	const scale = spineRect.height / cardRect.height;
	const offsetX = spineRect.left + spineRect.width / 2 - (cardRect.left + cardRect.width / 2);
	const offsetY = spineRect.top + spineRect.height / 2 - (cardRect.top + cardRect.height / 2);
	const spineFrame = {
		transform: `translate(${offsetX}px, ${offsetY}px) scale(${scale}) rotateY(0deg)`,
	};
	const centerFrame = {
		transform: "translate(0px, 0px) scale(1) rotateY(180deg)",
	};
	const liftTransform = `translate(${offsetX}px, ${offsetY - CARD_LIFT_PX}px) scale(${scale}) rotateY(0deg)`;

	// 收起分两段：先飞到窄边上方停住，再插回原位，每段都从静止开始并停在静止，避免急停与顿挫
	const keyframes = isReverse ? [
		{
			...centerFrame,
			easing: CARD_CLOSE_TRAVEL_EASING,
		},

		{
			transform: liftTransform,
			offset: CARD_CLOSE_LIFT_OFFSET,
			easing: CARD_CLOSE_INSERT_EASING,
		},

		spineFrame,
	] : [
		spineFrame,

		{
			transform: liftTransform,
			offset: CARD_LIFT_OFFSET,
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
	const card = cardRef.value;
	const currentId = activeId.value;

	if (!card || currentId === null || (phase.value !== "opening" && phase.value !== "closing")) {
		return;
	}

	let isCancelled = false;
	const isClosing = phase.value === "closing";
	const spine = spineElements.get(currentId);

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
		// 等浮层移除且窄边去掉 is-out 后再聚焦，隐藏状态下 focus 会失败
		void nextTick(() => {
			spine?.focus();
		});
	};
	const motion = playCardMotion(card, spine, isClosing);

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
 * 打开指定卡片，已是当前卡片时不重复触发
 * @param id 卡片 id
 */
function openCard(id: string): void {
	if (current.value === id) {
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
