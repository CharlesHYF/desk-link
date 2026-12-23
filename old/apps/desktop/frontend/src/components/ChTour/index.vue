<!--
功能引导，聚光高亮目标元素并在旁边显示步骤说明
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<Teleport
		to="body"
	>
		<div
			v-if="isMounted"
			class="ch-tour"
			:class="{
				'is-in': isShown,
				'is-nomask': !mask,
			}"
		>
			<div
				class="ch-tour__block"
			>
			</div>

			<div
				class="ch-tour__spot"
				:style="spotStyle"
			>
			</div>

			<div
				ref="popRef"
				class="ch-tour__pop"
				role="dialog"
				aria-modal="true"
				:data-place="placement"
				:style="popStyle"
			>
				<div
					v-if="currentStep"
					:key="stepIndex"
					class="ch-tour__in"
				>
					<div
						class="ch-tour__step"
					>
						{{ stepIndex + 1 }} / {{ steps.length }}
					</div>

					<div
						class="ch-tour__title"
					>
						{{ currentStep.title }}
					</div>

					<div
						class="ch-tour__text"
					>
						{{ currentStep.content }}
					</div>

					<div
						class="ch-tour__foot"
					>
						<span
							class="ch-tour__dots"
						>
							<i
								v-for="(step, dotIndex) in steps"
								:key="step.title"
								:class="{
									'is-on': dotIndex === stepIndex,
								}"
							>
							</i>
						</span>

						<button
							type="button"
							class="ch-btn ch-btn--ghost ch-btn--sm"
							@click="closeTour"
						>
							跳过
						</button>

						<button
							v-if="stepIndex > 0"
							type="button"
							class="ch-btn ch-btn--secondary ch-btn--sm"
							@click="goToStep(stepIndex - 1)"
						>
							上一步
						</button>

						<button
							type="button"
							class="ch-btn ch-btn--primary ch-btn--sm"
							@click="goToStep(stepIndex + 1)"
						>
							{{ stepIndex === steps.length - 1 ? "完成" : "下一步" }}
						</button>
					</div>
				</div>
			</div>
		</div>
	</Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";

import { getMotionSpeed } from "@/utils/dom";

import type { TourStep } from "@/types";

interface TourProps {
	open?: boolean;
	steps?: TourStep[];
	mask?: boolean;
	padding?: number;
}

const HALF = 0.5;

const BOTH_SIDES = 2;

const POP_GAP = 12;

const VIEWPORT_MARGIN = 12;

const SCROLL_EDGE = 80;

const LEAVE_MS = 320;

const SETTLE_MS = 420;

const props = withDefaults(defineProps<TourProps>(), {
	open: false,
	steps: () => [],
	mask: true,
	padding: 6,
});

const emit = defineEmits<{
	"update:open": [value: boolean];
	finish: [];
	close: [stepIndex: number];
}>();

const isMounted = ref(false);
const isShown = ref(false);
const stepIndex = ref(0);
const popRef = ref<HTMLElement | null>(null);
const placement = ref<"top" | "bottom" | "right">("bottom");
const spotStyle = ref<Record<string, string>>({});
const popStyle = ref<Record<string, string>>({});
let leaveTimer: ReturnType<typeof setTimeout> | null = null;
let settleTimer: ReturnType<typeof setTimeout> | null = null;

const currentStep = computed<TourStep | null>(() => props.steps[stepIndex.value] ?? null);

watch(() => props.open, (isOpen) => {
	if (isOpen) {
		startTour();

		return;
	}

	hideTour();
}, {
	immediate: true,
});

onBeforeUnmount(() => {
	detachListeners();
	clearTimers();
});

/**
 * 清理延时任务
 */
function clearTimers(): void {
	if (leaveTimer !== null) {
		clearTimeout(leaveTimer);
		leaveTimer = null;
	}

	if (settleTimer !== null) {
		clearTimeout(settleTimer);
		settleTimer = null;
	}
}

/**
 * 绑定键盘、滚动与尺寸变化监听
 */
function attachListeners(): void {
	window.addEventListener("keydown", handleKeydown);
	window.addEventListener("resize", placeStep);
	window.addEventListener("scroll", placeStep, true);
}

/**
 * 解除全部监听
 */
function detachListeners(): void {
	window.removeEventListener("keydown", handleKeydown);
	window.removeEventListener("resize", placeStep);
	window.removeEventListener("scroll", placeStep, true);
}

/**
 * 挂载引导层并定位到第一步
 */
function startTour(): void {
	if (typeof window === "undefined" || !props.steps.length) {
		return;
	}

	clearTimers();
	isMounted.value = true;
	attachListeners();
	goToStep(0);
	requestAnimationFrame(() => {
		isShown.value = true;
	});
}

/**
 * 播放淡出后卸载引导层
 */
function hideTour(): void {
	if (!isMounted.value) {
		return;
	}

	detachListeners();
	isShown.value = false;
	leaveTimer = setTimeout(() => {
		isMounted.value = false;
	}, LEAVE_MS * getMotionSpeed());
}

/**
 * 查找当前步骤的目标元素
 * @param step 步骤
 */
function findTarget(step: TourStep): HTMLElement | null {
	if (!step.target) {
		return null;
	}

	return document.querySelector<HTMLElement>(step.target);
}

/**
 * 计算聚光区域与气泡位置，目标不存在时居中显示
 */
function placeStep(): void {
	const step = currentStep.value;
	const pop = popRef.value;

	if (!step || !pop) {
		return;
	}

	const popWidth = pop.offsetWidth;
	const popHeight = pop.offsetHeight;
	const viewportWidth = window.innerWidth;
	const viewportHeight = window.innerHeight;
	const target = findTarget(step);

	if (!target) {
		spotStyle.value = {
			top: `${viewportHeight * HALF}px`,
			left: `${viewportWidth * HALF}px`,
			width: "0px",
			height: "0px",
		};
		popStyle.value = {
			top: `${(viewportHeight - popHeight) * HALF}px`,
			left: `${(viewportWidth - popWidth) * HALF}px`,
		};

		return;
	}

	const rect = target.getBoundingClientRect();
	const padding = props.padding;
	spotStyle.value = {
		top: `${rect.top - padding}px`,
		left: `${rect.left - padding}px`,
		width: `${rect.width + padding * BOTH_SIDES}px`,
		height: `${rect.height + padding * BOTH_SIDES}px`,
	};
	let side = step.placement ?? "bottom";

	if (side === "bottom" && rect.bottom + padding + POP_GAP + popHeight > viewportHeight) {
		side = "top";
	}

	if (side === "top" && rect.top - padding - POP_GAP - popHeight < 0) {
		side = "bottom";
	}

	let top = rect.bottom + padding + POP_GAP;
	let left = rect.left + rect.width * HALF - popWidth * HALF;

	if (side === "top") {
		top = rect.top - padding - POP_GAP - popHeight;
	}

	if (side === "right") {
		top = rect.top + rect.height * HALF - popHeight * HALF;
		left = rect.right + padding + POP_GAP;
	}

	left = Math.min(viewportWidth - popWidth - VIEWPORT_MARGIN, Math.max(VIEWPORT_MARGIN, left));
	top = Math.min(viewportHeight - popHeight - VIEWPORT_MARGIN, Math.max(VIEWPORT_MARGIN, top));
	placement.value = side;
	popStyle.value = {
		top: `${top}px`,
		left: `${left}px`,
	};
}

/**
 * 切换到指定步骤，越过最后一步时结束引导
 * @param targetIndex 目标步骤序号
 */
function goToStep(targetIndex: number): void {
	if (targetIndex < 0) {
		return;
	}

	if (targetIndex >= props.steps.length) {
		finishTour();

		return;
	}

	stepIndex.value = targetIndex;
	const target = findTarget(props.steps[targetIndex]);

	if (target) {
		const rect = target.getBoundingClientRect();
		const isOutside = rect.top < SCROLL_EDGE || rect.bottom > window.innerHeight - SCROLL_EDGE;

		if (isOutside) {
			window.scrollTo({
				top: window.scrollY + rect.top - window.innerHeight * HALF + rect.height * HALF,
				behavior: getMotionSpeed() ? "smooth" : "auto",
			});
		}
	}

	void nextTick(() => {
		requestAnimationFrame(placeStep);
	});

	if (settleTimer !== null) {
		clearTimeout(settleTimer);
	}

	settleTimer = setTimeout(placeStep, SETTLE_MS);
}

/**
 * 键盘 Esc 关闭，左右方向键切换步骤
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	if (event.key === "Escape") {
		closeTour();

		return;
	}

	if (event.key === "ArrowRight") {
		goToStep(stepIndex.value + 1);

		return;
	}

	if (event.key === "ArrowLeft") {
		goToStep(stepIndex.value - 1);
	}
}

/**
 * 中途关闭引导
 */
function closeTour(): void {
	emit("update:open", false);
	emit("close", stepIndex.value);
}

/**
 * 完成全部步骤
 */
function finishTour(): void {
	emit("update:open", false);
	emit("finish");
}
</script>
