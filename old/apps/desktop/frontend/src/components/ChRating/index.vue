<!--
评分组件，支持半星、只读、悬停预览与点击弹跳
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<span
		class="ch-rating"
		:class="{
			'is-hover': hoverValue !== null,
			'is-readonly': readonly,
		}"
		role="slider"
		:aria-valuenow="innerValue"
		:aria-valuemax="max"
		aria-label="评分"
		@mouseleave="hoverValue = null"
	>
		<span
			v-for="starIndex in max"
			:key="starIndex"
			class="ch-rating__star"
			:class="{
				'is-pop': poppingIndex === starIndex - 1,
			}"
			:style="{
				'--f': getFill(starIndex - 1),
			}"
			@mousemove="previewValue($event, starIndex - 1)"
			@click="pickValue($event, starIndex - 1)"
			@animationend="poppingIndex = -1"
		>
			<span
				class="ch-rating__bg"
			>
				<svg
					viewBox="0 0 24 24"
				>
					<path
						:d="STAR_PATH"
					>
					</path>
				</svg>
			</span>

			<span
				class="ch-rating__fg"
			>
				<svg
					viewBox="0 0 24 24"
				>
					<path
						:d="STAR_PATH"
					>
					</path>
				</svg>
			</span>
		</span>

		<b
			v-if="showText"
			class="ch-rating__text"
		>
			{{ displayText }}
		</b>
	</span>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";

interface RatingProps {
	modelValue?: number;
	max?: number;
	allowHalf?: boolean;
	readonly?: boolean;
	showText?: boolean;
}

const STAR_PATH = "M12 2.8l2.8 5.8 6.3.9-4.6 4.4 1.1 6.3L12 17.2l-5.6 3 1.1-6.3L2.9 9.5l6.3-.9z";

const HALF = 0.5;

const props = withDefaults(defineProps<RatingProps>(), {
	modelValue: 0,
	max: 5,
});

const emit = defineEmits<{
	"update:modelValue": [value: number];
	change: [value: number];
}>();

const innerValue = ref(props.modelValue);
const hoverValue = ref<number | null>(null);
const poppingIndex = ref(-1);

const shownValue = computed(() => hoverValue.value ?? innerValue.value);

const displayText = computed(() => (shownValue.value ? shownValue.value.toFixed(1) : "--"));

watch(() => props.modelValue, (value) => {
	innerValue.value = value;
});

/**
 * 计算第几颗星的填充比例
 * @param starIndex 星星序号
 */
function getFill(starIndex: number): number {
	return Math.max(0, Math.min(1, shownValue.value - starIndex));
}

/**
 * 根据指针在星星上的位置计算分值
 * @param event 鼠标事件
 * @param starIndex 星星序号
 */
function getPointerValue(event: MouseEvent, starIndex: number): number {
	const star = event.currentTarget as HTMLElement;
	const rect = star.getBoundingClientRect();
	const isLeftHalf = props.allowHalf && event.clientX - rect.left < rect.width * HALF;

	return starIndex + (isLeftHalf ? HALF : 1);
}

/**
 * 悬停时预览分值
 * @param event 鼠标事件
 * @param starIndex 星星序号
 */
function previewValue(event: MouseEvent, starIndex: number): void {
	if (props.readonly) {
		return;
	}

	hoverValue.value = getPointerValue(event, starIndex);
}

/**
 * 点击设置分值，再次点击相同分值时清零
 * @param event 鼠标事件
 * @param starIndex 星星序号
 */
function pickValue(event: MouseEvent, starIndex: number): void {
	if (props.readonly) {
		return;
	}

	const value = getPointerValue(event, starIndex);
	innerValue.value = value === innerValue.value ? 0 : value;
	emit("update:modelValue", innerValue.value);
	emit("change", innerValue.value);
	poppingIndex.value = -1;
	requestAnimationFrame(() => {
		poppingIndex.value = starIndex;
	});
}
</script>
