<!--
图片大图预览，支持缩放、旋转、拖拽、左右切换、Esc 关闭与下滑关闭
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<Teleport
		to="body"
	>
		<Transition
			name="ch-viewer"
		>
			<div
				v-if="modelValue && imageList.length"
				class="ch-viewer"
				role="dialog"
				aria-modal="true"
			>
				<div
					class="ch-viewer__bg"
					:style="backgroundStyle"
				>
				</div>

				<div
					class="ch-viewer__bar"
				>
					<div
						class="ch-viewer__title"
					>
						<span>
							{{ currentImage.title }}
						</span>

						<small>
							{{ currentIndex + 1 }} / {{ imageList.length }}
						</small>
					</div>

					<button
						type="button"
						class="ch-viewer__btn"
						aria-label="缩小"
						:disabled="transform.scale <= MIN_SCALE"
						@click="zoomImage(1 / ZOOM_BUTTON_FACTOR)"
						v-html="ICONS.zoomOut"
					>
					</button>

					<button
						type="button"
						class="ch-viewer__btn"
						aria-label="放大"
						:disabled="transform.scale >= MAX_SCALE"
						@click="zoomImage(ZOOM_BUTTON_FACTOR)"
						v-html="ICONS.zoomIn"
					>
					</button>

					<button
						type="button"
						class="ch-viewer__btn"
						aria-label="旋转"
						@click="rotateImage"
						v-html="ICONS.rotate"
					>
					</button>

					<button
						type="button"
						class="ch-viewer__btn"
						aria-label="关闭"
						@click="closePreview"
						v-html="ICONS.x"
					>
					</button>
				</div>

				<div
					class="ch-viewer__stage"
					@pointerdown="startDrag"
					@wheel.prevent="zoomByWheel"
					@click="closeByStage"
				>
					<Transition
						:name="`ch-slide-${direction}`"
					>
						<div
							:key="currentIndex"
							class="ch-viewer__slide"
						>
							<img
								class="ch-viewer__img"
								:class="{
									'is-dragging': isDragging,
								}"
								:src="currentImage.src"
								:alt="currentImage.title || ''"
								:style="imageStyle"
								draggable="false"
								@dblclick="toggleZoom"
							/>
						</div>
					</Transition>

					<button
						v-if="imageList.length > 1"
						type="button"
						class="ch-viewer__btn ch-viewer__nav is-prev"
						:disabled="currentIndex === 0"
						aria-label="上一张"
						@click.stop="goToImage(currentIndex - 1)"
						v-html="ICONS.prev"
					>
					</button>

					<button
						v-if="imageList.length > 1"
						type="button"
						class="ch-viewer__btn ch-viewer__nav is-next"
						:disabled="currentIndex === imageList.length - 1"
						aria-label="下一张"
						@click.stop="goToImage(currentIndex + 1)"
						v-html="ICONS.next"
					>
					</button>
				</div>

				<div
					v-if="imageList.length > 1"
					ref="thumbsRef"
					class="ch-viewer__thumbs"
				>
					<button
						v-for="(image, imageIndex) in imageList"
						:key="imageIndex"
						type="button"
						class="ch-viewer__thumb"
						:class="{
							'is-active': imageIndex === currentIndex,
						}"
						:aria-label="`第 ${imageIndex + 1} 张`"
						@click="goToImage(imageIndex)"
					>
						<img
							:src="image.thumb || image.src"
							alt=""
						/>
					</button>
				</div>
			</div>
		</Transition>
	</Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";

import { useScrollLock } from "@/composables/useOverlay";
import { ICONS } from "@/utils/icons";

import type { PreviewImage } from "@/types";

interface ImagePreviewProps {
	modelValue?: boolean;
	images?: Array<PreviewImage | string>;
	index?: number;
}

interface DragOrigin {
	x: number;
	y: number;
	translateX: number;
	translateY: number;
}

const MIN_SCALE = 1;

const MAX_SCALE = 5;

const ZOOM_BUTTON_FACTOR = 1.4;

const ZOOM_WHEEL_FACTOR = 1.15;

const DOUBLE_CLICK_SCALE = 2.2;

const SCALE_PRECISION = 3;

const DRAG_THRESHOLD = 5;

const SWIPE_DISTANCE = 60;

const CLOSE_DISTANCE = 110;

const MAX_PULL = 300;

const PULL_SHRINK_BASE = 1000;

const PULL_FADE_BASE = 420;

const QUARTER_TURN = 90;

const HALF = 0.5;

const props = withDefaults(defineProps<ImagePreviewProps>(), {
	images: () => [],
	index: 0,
});

const emit = defineEmits<{
	"update:modelValue": [value: boolean];
	change: [index: number];
}>();

const currentIndex = ref(props.index);
const direction = ref<"next" | "prev">("next");
const isDragging = ref(false);
const thumbsRef = ref<HTMLElement | null>(null);
const transform = reactive({
	scale: 1,
	rotate: 0,
	x: 0,
	y: 0,
});
const swipe = reactive({
	x: 0,
	y: 0,
});
let dragOrigin: DragOrigin | null = null;
let hasMoved = false;

const imageList = computed<PreviewImage[]>(() => {
	const list: PreviewImage[] = [];

	for (const image of props.images) {
		if (typeof image === "string") {
			list.push({
				src: image,
			});
			continue;
		}

		list.push(image);
	}

	return list;
});

const currentImage = computed<PreviewImage>(() => imageList.value[currentIndex.value] ?? {
	src: "",
});

const imageStyle = computed(() => {
	const pull = Math.min(swipe.y, MAX_PULL);
	const scale = transform.scale * (1 - pull / PULL_SHRINK_BASE);

	return {
		transform: `translate(${transform.x + swipe.x}px, ${transform.y + swipe.y}px) scale(${scale}) rotate(${transform.rotate}deg)`,
	};
});

const backgroundStyle = computed(() => {
	if (!swipe.y) {
		return undefined;
	}

	return {
		opacity: String(1 - Math.min(swipe.y, MAX_PULL) / PULL_FADE_BASE),
	};
});

useScrollLock(() => props.modelValue);

watch(() => props.modelValue, (isOpen) => {
	if (isOpen) {
		currentIndex.value = props.index;
		resetTransform();
	}
});

watch(currentIndex, () => {
	void nextTick(scrollThumbIntoView);
});

onMounted(() => {
	window.addEventListener("keydown", handleKeydown);
});

onBeforeUnmount(() => {
	window.removeEventListener("keydown", handleKeydown);
	stopDrag();
});

/**
 * 重置缩放、旋转与位移
 */
function resetTransform(): void {
	transform.scale = 1;
	transform.rotate = 0;
	transform.x = 0;
	transform.y = 0;
}

/**
 * 把当前缩略图滚动到缩略图条中央
 */
function scrollThumbIntoView(): void {
	const strip = thumbsRef.value;
	const thumb = strip ? strip.children[currentIndex.value] as HTMLElement | undefined : undefined;

	if (!strip || !thumb) {
		return;
	}

	strip.scrollTo({
		left: thumb.offsetLeft - (strip.clientWidth - thumb.offsetWidth) * HALF,
		behavior: "smooth",
	});
}

/**
 * 关闭预览
 */
function closePreview(): void {
	emit("update:modelValue", false);
}

/**
 * 切换到指定图片
 * @param targetIndex 目标序号
 */
function goToImage(targetIndex: number): void {
	if (targetIndex < 0 || targetIndex >= imageList.value.length || targetIndex === currentIndex.value) {
		return;
	}

	direction.value = targetIndex > currentIndex.value ? "next" : "prev";
	currentIndex.value = targetIndex;
	resetTransform();
	emit("change", targetIndex);
}

/**
 * 按倍率缩放，缩回原尺寸时复位位移
 * @param factor 缩放倍率
 */
function zoomImage(factor: number): void {
	const nextScale = Math.min(MAX_SCALE, Math.max(MIN_SCALE, transform.scale * factor));
	transform.scale = Number(nextScale.toFixed(SCALE_PRECISION));

	if (transform.scale === MIN_SCALE) {
		transform.x = 0;
		transform.y = 0;
	}
}

/**
 * 逆时针旋转 90 度
 */
function rotateImage(): void {
	transform.rotate -= QUARTER_TURN;
}

/**
 * 滚轮缩放
 * @param event 滚轮事件
 */
function zoomByWheel(event: WheelEvent): void {
	zoomImage(event.deltaY < 0 ? ZOOM_WHEEL_FACTOR : 1 / ZOOM_WHEEL_FACTOR);
}

/**
 * 双击在原尺寸与放大之间切换
 */
function toggleZoom(): void {
	if (transform.scale > MIN_SCALE) {
		resetTransform();

		return;
	}

	transform.scale = DOUBLE_CLICK_SCALE;
}

/**
 * 开始拖拽或滑动
 * @param event 指针事件
 */
function startDrag(event: PointerEvent): void {
	const target = event.target as HTMLElement;

	if (event.button > 0 || target.closest("button")) {
		return;
	}

	dragOrigin = {
		x: event.clientX,
		y: event.clientY,
		translateX: transform.x,
		translateY: transform.y,
	};
	hasMoved = false;
	isDragging.value = true;
	window.addEventListener("pointermove", moveDrag);
	window.addEventListener("pointerup", endDrag);
}

/**
 * 放大时拖动图片，原尺寸时记录横向切换或下滑关闭的位移
 * @param event 指针事件
 */
function moveDrag(event: PointerEvent): void {
	if (!dragOrigin) {
		return;
	}

	const deltaX = event.clientX - dragOrigin.x;
	const deltaY = event.clientY - dragOrigin.y;

	if (Math.abs(deltaX) + Math.abs(deltaY) > DRAG_THRESHOLD) {
		hasMoved = true;
	}

	if (transform.scale > MIN_SCALE) {
		transform.x = dragOrigin.translateX + deltaX;
		transform.y = dragOrigin.translateY + deltaY;

		return;
	}

	if (Math.abs(deltaX) > Math.abs(deltaY)) {
		swipe.x = deltaX;
		swipe.y = 0;

		return;
	}

	swipe.x = 0;
	swipe.y = Math.max(0, deltaY);
}

/**
 * 移除拖拽监听
 */
function stopDrag(): void {
	window.removeEventListener("pointermove", moveDrag);
	window.removeEventListener("pointerup", endDrag);
}

/**
 * 松手时根据位移切换图片或关闭
 */
function endDrag(): void {
	stopDrag();

	if (!dragOrigin) {
		return;
	}

	dragOrigin = null;
	isDragging.value = false;

	if (transform.scale === MIN_SCALE) {
		if (swipe.x < -SWIPE_DISTANCE) {
			goToImage(currentIndex.value + 1);
		} else if (swipe.x > SWIPE_DISTANCE) {
			goToImage(currentIndex.value - 1);
		} else if (swipe.y > CLOSE_DISTANCE) {
			closePreview();
		}
	}

	swipe.x = 0;
	swipe.y = 0;
}

/**
 * 点击图片外的空白区域关闭
 * @param event 鼠标事件
 */
function closeByStage(event: MouseEvent): void {
	const target = event.target as HTMLElement;

	if (!hasMoved && !target.closest("img,button")) {
		closePreview();
	}
}

/**
 * 方向键切换、Esc 关闭
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	if (!props.modelValue) {
		return;
	}

	if (event.key === "ArrowRight") {
		goToImage(currentIndex.value + 1);
	} else if (event.key === "ArrowLeft") {
		goToImage(currentIndex.value - 1);
	} else if (event.key === "Escape") {
		closePreview();
	}
}
</script>
