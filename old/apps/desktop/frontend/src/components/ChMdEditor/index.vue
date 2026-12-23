<!--
Markdown 编辑器，提供格式工具栏、Tab 缩进与编辑、分栏、预览三种视图
创建日期：2026-10-13
修改日期：2026-10-14
-->
<template>
	<div
		class="ch-mde"
		:class="{
			'is-split': viewMode === 'split',
			'is-focused': isFocused,
		}"
	>
		<div
			class="ch-mde__bar"
		>
			<div
				class="ch-mde__tools"
			>
				<button
					v-for="tool in TOOLS"
					:key="tool.key"
					type="button"
					:title="tool.label"
					:aria-label="tool.label"
					:disabled="viewMode === 'preview'"
					@mousedown.prevent
					@click="applyTool(tool.key)"
					v-html="tool.icon"
				>
				</button>
			</div>

			<ChTabs
				v-model="viewMode"
				variant="pill"
				:items="VIEW_ITEMS"
			/>
		</div>

		<div
			class="ch-mde__body"
		>
			<textarea
				v-if="viewMode !== 'preview'"
				ref="textareaRef"
				class="ch-mde__src"
				:value="innerValue"
				:placeholder="placeholder"
				spellcheck="false"
				aria-label="Markdown 源文本"
				@input="handleInput"
				@focus="isFocused = true"
				@blur="isFocused = false"
				@keydown.tab.prevent="insertIndent"
			>
			</textarea>

			<ChMarkdown
				v-if="viewMode !== 'edit'"
				class="ch-mde__view"
				:content="innerValue || EMPTY_PREVIEW"
			/>
		</div>

		<div
			class="ch-mde__foot"
		>
			<span>
				Markdown · GFM 表格 / 任务列表 / 代码高亮
			</span>

			<span>
				{{ innerValue.length }} 字 · {{ lineCount }} 行
			</span>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue";

import ChMarkdown from "@/components/ChMarkdown/index.vue";
import ChTabs from "@/components/ChTabs/index.vue";
import { ICONS } from "@/utils/icons";

import type { OptionValue } from "@/types";

type ViewMode = "edit" | "split" | "preview";

type ToolKey = "heading" | "bold" | "italic" | "code" | "link" | "list" | "quote" | "block";

interface MdEditorProps {
	modelValue?: string;
	mode?: ViewMode;
	placeholder?: string;
}

interface EditorTool {
	key: ToolKey;
	label: string;
	icon: string;
}

const TOOLS: EditorTool[] = [
	{
		key: "heading",
		label: "标题",
		icon: ICONS.heading,
	},

	{
		key: "bold",
		label: "粗体",
		icon: ICONS.bold,
	},

	{
		key: "italic",
		label: "斜体",
		icon: ICONS.italic,
	},

	{
		key: "code",
		label: "行内代码",
		icon: ICONS.code,
	},

	{
		key: "link",
		label: "链接",
		icon: ICONS.link,
	},

	{
		key: "list",
		label: "列表",
		icon: ICONS.list,
	},

	{
		key: "quote",
		label: "引用",
		icon: ICONS.quote,
	},

	{
		key: "block",
		label: "代码块",
		icon: ICONS.copy,
	},
];

const VIEW_ITEMS = [
	{
		label: "编辑",
		value: "edit",
	},

	{
		label: "分栏",
		value: "split",
	},

	{
		label: "预览",
		value: "preview",
	},
];

const EMPTY_PREVIEW = "*暂无内容*";

const INDENT = "  ";

const FENCE = "```";

const props = withDefaults(defineProps<MdEditorProps>(), {
	modelValue: "",
	mode: "split",
	placeholder: "使用 Markdown 书写…",
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	"update:mode": [mode: ViewMode];
}>();

const innerValue = ref(props.modelValue);
const viewMode = ref<OptionValue>(props.mode);
const isFocused = ref(false);
const textareaRef = ref<HTMLTextAreaElement | null>(null);

const lineCount = computed(() => (innerValue.value ? innerValue.value.split("\n").length : 0));

watch(() => props.modelValue, (value) => {
	if (value !== innerValue.value) {
		innerValue.value = value;
	}
});

watch(() => props.mode, (mode) => {
	viewMode.value = mode;
});

watch(viewMode, (mode) => {
	emit("update:mode", mode as ViewMode);
});

/**
 * 更新内容并派发
 * @param value 新内容
 */
function updateValue(value: string): void {
	innerValue.value = value;
	emit("update:modelValue", value);
}

/**
 * 同步文本域输入
 * @param event 输入事件
 */
function handleInput(event: Event): void {
	updateValue((event.target as HTMLTextAreaElement).value);
}

/**
 * 用前后缀包裹选中文本，没有选中时插入占位文字并选中
 * @param before 前缀
 * @param after 后缀
 * @param placeholder 占位文字
 */
function wrapSelection(before: string, after: string, placeholder: string): void {
	const textarea = textareaRef.value;

	if (!textarea) {
		return;
	}

	const start = textarea.selectionStart;
	const end = textarea.selectionEnd;
	const selected = innerValue.value.slice(start, end) || placeholder;
	updateValue(innerValue.value.slice(0, start) + before + selected + after + innerValue.value.slice(end));
	void nextTick(() => {
		textarea.focus();
		textarea.setSelectionRange(start + before.length, start + before.length + selected.length);
	});
}

/**
 * 在光标所在行首插入前缀
 * @param prefix 行首前缀
 */
function prefixLine(prefix: string): void {
	const textarea = textareaRef.value;

	if (!textarea) {
		return;
	}

	const cursor = textarea.selectionStart;
	const lineStart = innerValue.value.lastIndexOf("\n", cursor - 1) + 1;
	updateValue(innerValue.value.slice(0, lineStart) + prefix + innerValue.value.slice(lineStart));
	void nextTick(() => {
		textarea.focus();
		textarea.setSelectionRange(cursor + prefix.length, cursor + prefix.length);
	});
}

/**
 * 执行工具栏动作
 * @param key 工具标识
 */
function applyTool(key: ToolKey): void {
	if (key === "heading") {
		prefixLine("## ");
	} else if (key === "bold") {
		wrapSelection("**", "**", "粗体");
	} else if (key === "italic") {
		wrapSelection("*", "*", "斜体");
	} else if (key === "code") {
		wrapSelection("`", "`", "code");
	} else if (key === "link") {
		wrapSelection("[", "](https://)", "链接文字");
	} else if (key === "list") {
		prefixLine("- ");
	} else if (key === "quote") {
		prefixLine("> ");
	} else {
		wrapSelection(`\n${FENCE}js\n`, `\n${FENCE}\n`, "console.log(\"hi\")");
	}
}

/**
 * Tab 键插入两个空格缩进
 */
function insertIndent(): void {
	wrapSelection(INDENT, "", "");
}
</script>
