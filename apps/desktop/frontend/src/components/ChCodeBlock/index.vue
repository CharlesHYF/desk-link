<!--
代码块，按语言着色并提供一键复制，可显示文件名、行号与差异视图
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<div
		v-if="!isEnhanced"
		ref="rootRef"
		class="ch-code-block"
		v-html="blockHtml"
	>
	</div>

	<div
		v-else
		ref="rootRef"
		class="ch-code-block"
	>
		<div
			class="ch-code"
			:class="{
				'has-switch': hasDiff,
			}"
		>
			<div
				class="ch-code__head"
			>
				<span
					v-if="filename"
					class="ch-code__name"
				>
					<span
						class="ch-code__name-icon"
						v-html="ICONS.code"
					>
					</span>

					<span
						class="ch-code__name-text"
						:title="filename"
					>
						{{ filename }}
					</span>
				</span>

				<span
					v-else
				>
					{{ resolvedLanguage }}
				</span>

				<span
					v-if="activeView === 'diff' && diff"
					class="ch-code__stat"
				>
					<span
						class="ch-code__stat-add"
					>
						{{ `+${diff.addedCount}` }}
					</span>

					<span
						class="ch-code__stat-del"
					>
						{{ `-${diff.removedCount}` }}
					</span>
				</span>

				<button
					v-else
					type="button"
					class="ch-code__copy"
					data-ch-copy
				>
					<span
						class="ch-code__copy-icon"
						v-html="ICONS.copy"
					>
					</span>

					<span>
						复制
					</span>
				</button>
			</div>

			<div
				ref="bodyRef"
				class="ch-code__body"
			>
				<pre
					class="ch-code__view ch-code__lines"
					:class="{
						'has-numbers': lineNumbers,
						'is-active': activeView === 'code',
					}"
					:style="buildDigitsStyle(codeLineCount)"
					:aria-hidden="activeView !== 'code'"
				><code v-html="linesHtml"></code></pre>

				<pre
					v-if="hasDiff"
					class="ch-code__view ch-code__lines has-numbers"
					:class="{
						'is-active': activeView === 'diff',
					}"
					:style="buildDigitsStyle(diffMaxLineNumber)"
					:aria-hidden="activeView !== 'diff'"
				><code v-html="diffHtml"></code></pre>
			</div>
		</div>

		<div
			v-if="hasDiff"
			class="ch-code__switch"
			:class="{
				'is-diff': activeView === 'diff',
			}"
		>
			<span
				class="ch-code__switch-thumb"
			>
			</span>

			<button
				v-for="option in VIEW_OPTIONS"
				:key="option.value"
				type="button"
				class="ch-code__switch-item"
				:class="{
					'is-active': activeView === option.value,
				}"
				:aria-pressed="activeView === option.value"
				@click="selectView(option.value)"
			>
				{{ option.label }}
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useCopyButtons } from "@/composables/useCopyButtons";
import { getMotionSpeed } from "@/utils/dom";
import { ICONS } from "@/utils/icons";
import { detectLanguage } from "@/utils/language";
import { buildCodeBlockHtml, buildCodeDiff, renderCodeDiffHtml, renderCodeLinesHtml } from "@/utils/markdown";

import type { CSSProperties } from "vue";
import type { ChCodeBlockView } from "@/types";

interface CodeBlockProps {
	code?: string;
	lang?: string;
	filename?: string;
	lineNumbers?: boolean;
	original?: string;
	view?: ChCodeBlockView;
	defaultView?: ChCodeBlockView;
}

const VIEW_OPTIONS: Array<{ value: ChCodeBlockView; label: string }> = [
	{
		value: "code",
		label: "Code",
	},

	{
		value: "diff",
		label: "Diff",
	},
];

const HEIGHT_TRANSITION_MS = 280;

const props = withDefaults(defineProps<CodeBlockProps>(), {
	code: "",
	lang: "",
	filename: "",
	lineNumbers: false,
	original: undefined,
	view: undefined,
	defaultView: "code",
});

const emit = defineEmits<{
	"update:view": [view: ChCodeBlockView];
	"view-change": [view: ChCodeBlockView];
}>();

const rootRef = ref<HTMLElement | null>(null);

const bodyRef = ref<HTMLElement | null>(null);

const innerView = ref<ChCodeBlockView>(props.defaultView);

let bodyHeight = 0;

let resizeTimer: ReturnType<typeof setTimeout> | null = null;

const hasDiff = computed(() => props.original !== undefined);

const isEnhanced = computed(() => Boolean(props.filename) || props.lineNumbers || hasDiff.value);

const resolvedLanguage = computed(() => props.lang || detectLanguage(props.code) || "text");

const activeView = computed<ChCodeBlockView>(() => {
	if (!hasDiff.value) {
		return "code";
	}

	return props.view !== undefined ? props.view : innerView.value;
});

const blockHtml = computed(() => (isEnhanced.value ? "" : buildCodeBlockHtml(props.code, props.lang || null)));

const linesHtml = computed(() => (isEnhanced.value ? renderCodeLinesHtml(props.code, resolvedLanguage.value) : ""));

const diff = computed(() => (props.original !== undefined ? buildCodeDiff(props.original, props.code) : null));

const diffHtml = computed(() => {
	if (!diff.value || props.original === undefined) {
		return "";
	}

	return renderCodeDiffHtml(props.original, props.code, diff.value, resolvedLanguage.value);
});

const codeLineCount = computed(() => props.code.split("\n").length);

const diffMaxLineNumber = computed(() => {
	if (props.original === undefined) {
		return codeLineCount.value;
	}

	return Math.max(codeLineCount.value, props.original.split("\n").length);
});

useCopyButtons(rootRef);

onMounted(() => {
	bodyHeight = bodyRef.value ? bodyRef.value.offsetHeight : 0;
});

onBeforeUnmount(() => {
	clearResizeTimer();
});

watch([activeView, linesHtml, diffHtml], () => {
	void nextTick(animateBodyHeight);
});

/**
 * 组装行号列宽度变量，按最大行号的位数计算
 * @param maxLineNumber 最大行号
 */
function buildDigitsStyle(maxLineNumber: number): CSSProperties {
	return {
		"--ch-code-digits": String(maxLineNumber).length,
	} as CSSProperties;
}

/**
 * 清除高度过渡的计时器并还原内容高度
 */
function clearResizeTimer(): void {
	if (resizeTimer !== null) {
		clearTimeout(resizeTimer);
		resizeTimer = null;
	}

	if (bodyRef.value) {
		bodyRef.value.style.height = "";
		bodyRef.value.classList.remove("is-resizing");
	}
}

/**
 * 视图或内容变化后让内容区高度从旧值平滑过渡到新值
 */
function animateBodyHeight(): void {
	clearResizeTimer();
	const body = bodyRef.value;

	if (!body) {
		return;
	}

	const fromHeight = bodyHeight;
	const toHeight = body.offsetHeight;
	const speed = getMotionSpeed();
	bodyHeight = toHeight;

	if (!fromHeight || fromHeight === toHeight || speed <= 0) {
		return;
	}

	body.style.height = `${fromHeight}px`;
	body.classList.add("is-resizing");
	void body.offsetHeight;
	body.style.height = `${toHeight}px`;
	resizeTimer = setTimeout(clearResizeTimer, HEIGHT_TRANSITION_MS * speed);
}

/**
 * 切换代码与差异视图
 * @param nextView 目标视图
 */
function selectView(nextView: ChCodeBlockView): void {
	if (nextView === activeView.value) {
		return;
	}

	innerView.value = nextView;
	emit("update:view", nextView);
	emit("view-change", nextView);
}
</script>
