<!--
轮播组件，支持自动播放进度指示、拖拽滑动、方向键切换与悬停暂停
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-carousel"
		:class="{
			'is-playing': isPlaying,
		}"
		:style="{
			'--ms': `${autoplay}ms`,
		}"
		tabindex="0"
		role="region"
		aria-roledescription="carousel"
		@keydown="handleKeydown"
		@pointerdown="startDrag"
		@pointermove="moveDrag"
		@pointerup="endDrag"
		@pointercancel="endDrag"
		@mouseenter="stopAutoplay"
		@mouseleave="startAutoplay"
	>
		<div
			class="ch-carousel__track"
			:style="trackStyle"
		>
			<div
				v-for="(item, itemIndex) in items"
				:key="itemIndex"
				class="ch-carousel__slide"
				:class="{
					'is-active': itemIndex === currentIndex,
				}"
			>
				<slot
					:item="item"
					:index="itemIndex"
				>
				</slot>
			</div>
		</div>

		<button
			type="button"
			class="ch-carousel__nav is-prev"
			aria-label="上一张"
			@click="goToSlide(currentIndex - 1)"
			v-html="ICONS.prev"
		>
		</button>

		<button
			type="button"
			class="ch-carousel__nav is-next"
			aria-label="下一张"
			@click="goToSlide(currentIndex + 1)"
			v-html="ICONS.next"
		>
		</button>

		<div
			class="ch-carousel__dots"
		>
			<button
				v-for="dotNumber in items.length"
				:key="`dot-${dotNumber}`"
				type="button"
				:class="{
					'is-on': dotNumber - 1 === currentIndex,
				}"
				:aria-label="`第 ${dotNumber} 张`"
				@click="goToSlide(dotNumber - 1)"
			>
				<i
					:key="`${currentIndex}-${playCycle}`"
				>
				</i>
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";

import { ICONS } from "@/utils/icons";

interface CarouselProps {
	items?: unknown[];
	autoplay?: number;
}

const SWIPE_DISTANCE = 50;

const FULL_PERCENT = 100;

const props = withDefaults(defineProps<CarouselProps>(), {
	items: () => [],
	autoplay: 0,
});

const emit = defineEmits<{
	change: [index: number];
}>();

const currentIndex = ref(0);
const dragOffset = ref(0);
const isDragging = ref(false);
const isPlaying = ref(false);
const playCycle = ref(0);
let dragStartX: number | null = null;
let autoplayTimer: ReturnType<typeof setInterval> | null = null;

const trackStyle = computed(() => {
	const style: Record<string, string> = {
		transform: `translateX(calc(${-currentIndex.value * FULL_PERCENT}% + ${dragOffset.value}px))`,
	};

	if (isDragging.value) {
		style.transition = "none";
	}

	return style;
});

onMounted(() => {
	startAutoplay();
});

onBeforeUnmount(() => {
	stopAutoplay();
});

/**
 * 切换到指定页，超出首尾时循环
 * @param index 目标页序号
 */
function goToSlide(index: number): void {
	const count = props.items.length;

	if (!count) {
		return;
	}

	currentIndex.value = (index + count) % count;
	playCycle.value++;
	emit("change", currentIndex.value);
}

/**
 * 开始自动播放，间隔为 0 时不播放
 */
function startAutoplay(): void {
	stopAutoplay();

	if (!props.autoplay || props.items.length < 1) {
		return;
	}

	isPlaying.value = true;
	playCycle.value++;
	autoplayTimer = setInterval(() => {
		goToSlide(currentIndex.value + 1);
	}, props.autoplay);
}

/**
 * 暂停自动播放
 */
function stopAutoplay(): void {
	if (autoplayTimer !== null) {
		clearInterval(autoplayTimer);
		autoplayTimer = null;
	}

	isPlaying.value = false;
}

/**
 * 左右方向键切换
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	if (event.key === "ArrowLeft") {
		goToSlide(currentIndex.value - 1);

		return;
	}

	if (event.key === "ArrowRight") {
		goToSlide(currentIndex.value + 1);
	}
}

/**
 * 按下指针开始拖拽，按钮上的按下不处理
 * @param event 指针事件
 */
function startDrag(event: PointerEvent): void {
	const target = event.target as HTMLElement;

	if (target.closest("button")) {
		return;
	}

	dragStartX = event.clientX;
	dragOffset.value = 0;
	isDragging.value = true;
	stopAutoplay();
	(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
}

/**
 * 拖拽时跟随指针移动轨道
 * @param event 指针事件
 */
function moveDrag(event: PointerEvent): void {
	if (dragStartX === null) {
		return;
	}

	dragOffset.value = event.clientX - dragStartX;
}

/**
 * 松手后根据拖动距离切换或回弹
 */
function endDrag(): void {
	if (dragStartX === null) {
		return;
	}

	dragStartX = null;
	isDragging.value = false;
	const offset = dragOffset.value;
	dragOffset.value = 0;

	if (Math.abs(offset) > SWIPE_DISTANCE) {
		goToSlide(currentIndex.value + (offset < 0 ? 1 : -1));
	}

	startAutoplay();
}
</script>
