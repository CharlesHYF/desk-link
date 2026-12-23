<!--
智能体执行操作前向用户逐题确认的审批卡片
创建日期：2026-10-14
修改日期：2026-12-04
-->
<template>
	<div
		v-if="currentQuestion"
		ref="rootRef"
		class="ch-approval"
	>
		<div
			ref="surfaceRef"
			class="ch-approval__surface"
		>
		</div>

		<button
			type="button"
			class="ch-approval__close"
			aria-label="关闭"
			@click="emit('close')"
		>
			<span
				class="ch-approval__icon"
				v-html="ICONS.x"
			>
			</span>
		</button>

		<div
			:key="currentQuestion.id"
			ref="paneRef"
			class="ch-approval__pane"
		>
			<div
				:id="titleId"
				class="ch-approval__title"
			>
				{{ currentQuestion.title }}
			</div>

			<div
				class="ch-approval__options"
				role="radiogroup"
				:aria-labelledby="titleId"
			>
				<button
					v-for="option in currentQuestion.options"
					:key="option.value"
					type="button"
					class="ch-approval__option"
					:class="{
						'is-checked': currentAnswer?.value === option.value,
					}"
					role="radio"
					:aria-checked="currentAnswer?.value === option.value"
					@click="selectOption(option.value)"
				>
					<span
						class="ch-approval__radio"
					>
					</span>

					<span
						class="ch-approval__label"
					>
						{{ option.label }}
					</span>
				</button>
			</div>

			<input
				v-if="currentQuestion.allowCustom !== false"
				class="ch-approval__custom"
				:class="{
					'is-filled': isFilled && currentAnswer?.value === null,
				}"
				type="text"
				:value="currentAnswer?.custom ?? ''"
				:placeholder="currentQuestion.customPlaceholder || DEFAULT_CUSTOM_PLACEHOLDER"
				aria-label="自定义回答"
				@input="changeCustom"
			>
		</div>

		<div
			ref="footRef"
			class="ch-approval__foot"
		>
			<div
				v-if="questions.length > 1"
				class="ch-approval__pager"
			>
				<button
					type="button"
					class="ch-approval__nav is-prev"
					aria-label="上一题"
					:disabled="index === 0"
					@click="goToStep(index - 1)"
				>
					<span
						class="ch-approval__icon"
						v-html="ICONS.chev"
					>
					</span>
				</button>

				<span
					class="ch-approval__count"
				>
					{{ index + 1 }} / {{ questions.length }}
				</span>

				<button
					type="button"
					class="ch-approval__nav is-next"
					aria-label="下一题"
					:disabled="index >= reachedIndex"
					@click="goToStep(index + 1)"
				>
					<span
						class="ch-approval__icon"
						v-html="ICONS.chev"
					>
					</span>
				</button>
			</div>

			<div
				class="ch-approval__actions"
			>
				<ChButton
					variant="secondary"
					size="sm"
					class="ch-approval__skip"
					@click="skipQuestion"
				>
					跳过
				</ChButton>

				<ChButton
					size="sm"
					class="ch-approval__continue"
					:disabled="!isFilled"
					@click="continueQuestion"
				>
					{{ isLast ? "提交" : "继续" }}
				</ChButton>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";

import ChButton from "@/components/ChButton/index.vue";
import { getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";
import { createUid } from "@/utils/uid";

import type { ApprovalAnswer, ApprovalQuestion } from "@/types";

interface ApprovalProps {
	questions?: ApprovalQuestion[];
}

const SLIDE_OFFSET_PX = 14;

const SLIDE_MS = 320;

const RESIZE_MS = 320;

const MOTION_EASING = "cubic-bezier(0.16, 1, 0.3, 1)";

const DEFAULT_CUSTOM_PLACEHOLDER = "输入其他回答…";

defineOptions({
	name: "ChApproval",
});

const props = withDefaults(defineProps<ApprovalProps>(), {
	questions: () => [],
});

const emit = defineEmits<{
	submit: [answers: ApprovalAnswer[]];
	close: [];
	stepChange: [index: number];
}>();

const titleId = createUid("ch-approval-title");
const index = ref(0);
const reachedIndex = ref(0);
const answers = ref<ApprovalAnswer[]>(buildEmptyAnswers(props.questions));
const rootRef = ref<HTMLDivElement | null>(null);
const surfaceRef = ref<HTMLDivElement | null>(null);
const paneRef = ref<HTMLDivElement | null>(null);
const footRef = ref<HTMLDivElement | null>(null);

const currentQuestion = computed<ApprovalQuestion | undefined>(() => props.questions[index.value]);

const currentAnswer = computed<ApprovalAnswer | undefined>(() => answers.value[index.value]);

const isLast = computed<boolean>(() => index.value === props.questions.length - 1);

const isFilled = computed<boolean>(() => isAnswerFilled(currentAnswer.value));

watch(() => props.questions, (questions) => {
	index.value = 0;
	reachedIndex.value = 0;
	answers.value = buildEmptyAnswers(questions);
});

/**
 * 组装与问题一一对应的空答案
 */
function buildEmptyAnswers(questions: ApprovalQuestion[]): ApprovalAnswer[] {
	const emptyAnswers: ApprovalAnswer[] = [];

	for (const question of questions) {
		emptyAnswers.push({
			id: question.id,
			value: null,
			custom: "",
			skipped: false,
		});
	}

	return emptyAnswers;
}

/**
 * 检查答案是否已选择选项或填写了非空白的自定义回答
 */
function isAnswerFilled(answer: ApprovalAnswer | undefined): boolean {
	if (!answer) {
		return false;
	}

	return answer.value !== null || answer.custom.trim() !== "";
}

/**
 * 播放新题目从切换方向滑入并淡入的动画
 */
function playPaneEnter(pane: HTMLElement, direction: number): void {
	const speed = getMotionSpeed();

	if (speed <= 0 || typeof pane.animate !== "function") {
		return;
	}

	pane.animate([
		{
			opacity: 0,
			transform: `translateY(${direction * SLIDE_OFFSET_PX}px)`,
		},

		{
			opacity: 1,
			transform: "translateY(0px)",
		},
	], {
		duration: SLIDE_MS * speed,
		easing: MOTION_EASING,
	});
}

/**
 * 卡片高度变化时让背景层从旧高度缩放到新高度，底栏同步从旧位置移入
 */
function playResize(surface: HTMLElement, foot: HTMLElement, fromHeight: number, toHeight: number): void {
	const speed = getMotionSpeed();

	if (speed <= 0 || fromHeight <= 0 || toHeight <= 0 || fromHeight === toHeight || typeof surface.animate !== "function") {
		return;
	}

	const options: KeyframeAnimationOptions = {
		duration: RESIZE_MS * speed,
		easing: MOTION_EASING,
	};

	surface.animate([
		{
			transform: `scaleY(${fromHeight / toHeight})`,
		},

		{
			transform: "scaleY(1)",
		},
	], options);
	foot.animate([
		{
			transform: `translateY(${fromHeight - toHeight}px)`,
		},

		{
			transform: "translateY(0px)",
		},
	], options);
}

/**
 * 切换到指定题目，渲染完成后播放滑入与高度过渡
 */
async function goToStep(nextIndex: number): Promise<void> {
	if (nextIndex === index.value || nextIndex < 0 || nextIndex >= props.questions.length) {
		return;
	}

	const direction = nextIndex > index.value ? 1 : -1;
	const fromHeight = rootRef.value ? rootRef.value.offsetHeight : 0;

	index.value = nextIndex;
	reachedIndex.value = Math.max(reachedIndex.value, nextIndex);
	emit("stepChange", nextIndex);
	await nextTick();

	if (paneRef.value) {
		playPaneEnter(paneRef.value, direction);
	}

	if (rootRef.value && surfaceRef.value && footRef.value) {
		playResize(surfaceRef.value, footRef.value, fromHeight, rootRef.value.offsetHeight);
	}
}

/**
 * 更新当前题目的答案并返回新的答案数组
 */
function updateAnswer(nextAnswer: ApprovalAnswer): ApprovalAnswer[] {
	const nextAnswers = answers.value.slice();

	nextAnswers[index.value] = nextAnswer;
	answers.value = nextAnswers;

	return nextAnswers;
}

/**
 * 选择选项并清空自定义回答
 */
function selectOption(value: string): void {
	if (!currentQuestion.value) {
		return;
	}

	updateAnswer({
		id: currentQuestion.value.id,
		value,
		custom: "",
		skipped: false,
	});
}

/**
 * 输入自定义回答，内容非空白时取消已选选项
 */
function changeCustom(event: Event): void {
	if (!currentQuestion.value) {
		return;
	}

	const text = (event.target as HTMLInputElement).value;

	updateAnswer({
		id: currentQuestion.value.id,
		value: text.trim() ? null : currentAnswer.value?.value ?? null,
		custom: text,
		skipped: false,
	});
}

/**
 * 最后一题时提交全部答案，否则进入下一题
 */
function finishStep(nextAnswers: ApprovalAnswer[]): void {
	if (isLast.value) {
		emit("submit", nextAnswers);

		return;
	}

	goToStep(index.value + 1);
}

/**
 * 记录当前题目为跳过
 */
function skipQuestion(): void {
	if (!currentQuestion.value) {
		return;
	}

	finishStep(updateAnswer({
		id: currentQuestion.value.id,
		value: null,
		custom: "",
		skipped: true,
	}));
}

/**
 * 保存当前答案并继续
 */
function continueQuestion(): void {
	if (!isFilled.value || !currentAnswer.value) {
		return;
	}

	finishStep(updateAnswer({
		...currentAnswer.value,
		skipped: false,
	}));
}
</script>
