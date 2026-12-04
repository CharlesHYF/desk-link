<!--
AI 输入框，支持自适应高度、附件、长文本与代码自动折叠为片段、工具开关、模型选择与停止生成
创建日期：2026-10-13
修改日期：2026-12-04
-->
<template>
	<div
		class="ch-prompt"
		:class="{
			'is-focused': isFocused,
			'is-drag': isDragging,
		}"
		@dragenter.prevent="enterDrag"
		@dragover.prevent
		@dragleave.prevent="leaveDrag"
		@drop.prevent="dropFiles"
	>
		<TransitionGroup
			v-if="files.length || snippets.length"
			tag="div"
			name="ch-pop"
			class="ch-prompt__files"
		>
			<span
				v-for="snippet in snippets"
				:key="snippet.uid"
				class="ch-chip is-snippet"
				:class="[
					snippet.kind === 'code' ? 'ch-ft--doc' : 'ch-ft--text',
					{
						'is-open': openSnippetUid === snippet.uid,
					},
				]"
				role="button"
				tabindex="0"
				@click="toggleSnippet(snippet)"
				@keydown.enter="toggleSnippet(snippet)"
			>
				<span
					class="ch-file__thumb"
				>
					{{ getSnippetBadge(snippet) }}
				</span>

				<span>
					{{ snippet.kind === "code" ? "代码片段" : "粘贴的文本" }}

					<small>
						{{ snippet.lines }} 行 · {{ snippet.chars }} 字
					</small>
				</span>

				<button
					type="button"
					aria-label="移除"
					@click.stop="removeSnippet(snippet)"
					v-html="ICONS.x"
				>
				</button>
			</span>

			<span
				v-for="file in files"
				:key="file.uid"
				class="ch-chip"
				:class="`ch-ft--${getFileKind(file.name, file.type)}`"
			>
				<span
					class="ch-file__thumb"
				>
					<img
						v-if="file.url"
						:src="file.url"
						alt=""
					/>

					<template
						v-else
					>
						{{ getExtensionLabel(file.name) }}
					</template>
				</span>

				<span>
					{{ file.name }}
				</span>

				<button
					type="button"
					aria-label="移除附件"
					@click="removeFile(file)"
					v-html="ICONS.x"
				>
				</button>
			</span>
		</TransitionGroup>

		<div
			class="ch-prompt__preview"
			:class="{
				'is-open': Boolean(openSnippet),
			}"
		>
			<div>
				<template
					v-if="openSnippet"
				>
					<ChCodeBlock
						v-if="openSnippet.kind === 'code'"
						:code="openSnippet.text"
						:lang="openSnippet.lang || ''"
					/>

					<pre
						v-else
						class="ch-prompt__text"
					>{{ openSnippet.text }}</pre>
				</template>
			</div>
		</div>

		<textarea
			ref="textareaRef"
			class="ch-prompt__input"
			rows="1"
			:value="innerText"
			:placeholder="placeholder"
			:disabled="disabled"
			aria-label="消息内容"
			@input="handleInput"
			@keydown="handleKeydown"
			@paste="handlePaste"
			@focus="isFocused = true"
			@blur="isFocused = false"
			@compositionstart="isComposing = true"
			@compositionend="isComposing = false"
		>
		</textarea>

		<div
			class="ch-prompt__bar"
		>
			<template
				v-if="attachable"
			>
				<input
					ref="fileInputRef"
					type="file"
					class="ch-sr"
					multiple
					:accept="accept"
					tabindex="-1"
					@change="pickFiles"
				/>

				<ChTooltip
					content="添加附件（也可拖入或粘贴）"
				>
					<button
						type="button"
						class="ch-prompt__tool"
						aria-label="添加附件"
						@click="openFilePicker"
						v-html="ICONS.clip"
					>
					</button>
				</ChTooltip>
			</template>

			<button
				v-for="tool in toolOptions"
				:key="String(tool.value)"
				type="button"
				class="ch-prompt__tool"
				:class="{
					'is-on': activeTools.includes(String(tool.value)),
				}"
				:aria-pressed="activeTools.includes(String(tool.value))"
				@click="toggleTool(tool)"
			>
				<span
					v-if="tool.icon"
					class="ch-ai-icon"
					v-html="tool.icon"
				>
				</span>

				<span>
					{{ tool.label }}
				</span>
			</button>

			<ChDropdown
				v-if="models.length"
				:items="modelMenuItems"
				@select="selectModel"
			>
				<template #default="{ open }">
				<button
					type="button"
					class="ch-prompt__tool"
					aria-label="选择模型"
				>
					<span>
						{{ modelLabel }}
					</span>

					<span
						class="ch-ai-icon ch-prompt__model-arrow"
						:class="{ 'is-open': open }"
						v-html="ICONS.chev"
					>
					</span>
				</button>
				</template>
			</ChDropdown>

			<span
				class="ch-prompt__end"
			>
				<span
					class="ch-prompt__hint"
				>
					Enter 发送 · Shift + Enter 换行
				</span>

				<button
					type="button"
					class="ch-prompt__send"
					:class="{
						'is-stop': status === 'streaming',
					}"
					:disabled="!isBusy && !canSend"
					:aria-label="isBusy ? '停止生成' : '发送'"
					@click="submitPrompt"
				>
					<Transition
						name="ch-fade-scale"
						mode="out-in"
					>
						<span
							v-if="status === 'submitted'"
							key="submitted"
							class="ch-spinner"
						>
						</span>

						<span
							v-else-if="status === 'streaming'"
							key="streaming"
							class="ch-ai-icon"
							v-html="ICONS.stop"
						>
						</span>

						<span
							v-else
							key="ready"
							class="ch-ai-icon"
							v-html="ICONS.send"
						>
						</span>
					</Transition>
				</button>
			</span>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue";

import ChCodeBlock from "@/components/ChCodeBlock/index.vue";
import ChDropdown from "@/components/ChDropdown/index.vue";
import ChTooltip from "@/components/ChTooltip/index.vue";
import { getExtensionLabel, getFileKind } from "@/utils/file";
import { ICONS } from "@/utils/icons";
import { detectLanguage } from "@/utils/language";
import { normalizeOptions } from "@/utils/option";
import { createUid } from "@/utils/uid";

import type { AiAttachment, AiSnippet, AiStatus, AiSubmitPayload, MenuItem, OptionItem, OptionSource } from "@/types";

interface PromptInputProps {
	modelValue?: string;
	placeholder?: string;
	status?: AiStatus;
	models?: OptionSource[];
	model?: string;
	tools?: OptionSource[];
	accept?: string;
	attachable?: boolean;
	maxRows?: number;
	pasteLimit?: number;
	disabled?: boolean;
}

const FALLBACK_LINE_HEIGHT = 24;

const TEXTAREA_PADDING = 20;

const PASTE_LINE_LIMIT = 12;

const SNIPPET_BADGE_LENGTH = 4;

const TYPED_FENCE_PATTERN = /```([\w+#.-]*)[^\n]*\n([\s\S]*?)\n?```/;

const TYPED_FENCE_CLOSED_PATTERN = /```[\s\S]*\n```\s*$/;

const EXTRA_BLANK_LINES_PATTERN = /\n{3,}/g;

const LEADING_FENCE_PATTERN = /^\s*```[^\n]*\n?/;

const TRAILING_FENCE_PATTERN = /\n?```\s*$/;

const props = withDefaults(defineProps<PromptInputProps>(), {
	modelValue: "",
	placeholder: "发送消息…",
	status: "ready",
	models: () => [],
	model: "",
	tools: () => [],
	accept: undefined,
	attachable: true,
	maxRows: 8,
	pasteLimit: 500,
});

const emit = defineEmits<{
	"update:modelValue": [value: string];
	"update:model": [value: string];
	submit: [payload: AiSubmitPayload];
	stop: [];
	tool: [values: string[]];
}>();

const innerText = ref(props.modelValue);
const files = ref<AiAttachment[]>([]);
const snippets = ref<AiSnippet[]>([]);
const openSnippetUid = ref<string | null>(null);
const isFocused = ref(false);
const isDragging = ref(false);
const isComposing = ref(false);
const activeTools = ref<string[]>([]);
const textareaRef = ref<HTMLTextAreaElement | null>(null);
const fileInputRef = ref<HTMLInputElement | null>(null);
let dragDepth = 0;

const isBusy = computed(() => props.status === "submitted" || props.status === "streaming");

const canSend = computed(() => {
	if (props.disabled || isBusy.value) {
		return false;
	}

	return Boolean(innerText.value.trim() || files.value.length || snippets.value.length);
});

const toolOptions = computed<OptionItem[]>(() => normalizeOptions(props.tools));

const modelOptions = computed<OptionItem[]>(() => normalizeOptions(props.models));

const modelLabel = computed(() => {
	const current = modelOptions.value.find((option) => option.value === props.model);

	return current ? current.label : "选择模型";
});

const modelMenuItems = computed<MenuItem[]>(() => {
	const items: MenuItem[] = [];

	for (const option of modelOptions.value) {
		items.push({
			label: option.label,
			value: String(option.value),
			kbd: option.value === props.model ? "当前" : option.desc,
		});
	}

	return items;
});

const openSnippet = computed<AiSnippet | null>(() => {
	return snippets.value.find((snippet) => snippet.uid === openSnippetUid.value) ?? null;
});

watch(() => props.modelValue, (value) => {
	if (value !== innerText.value) {
		innerText.value = value;
	}
});

watch(innerText, () => {
	void nextTick(fitHeight);
});

onMounted(() => {
	fitHeight();
});

/**
 * 按内容调整输入框高度，超过最大行数后内部滚动
 */
function fitHeight(): void {
	const textarea = textareaRef.value;

	if (!textarea) {
		return;
	}

	textarea.style.height = "auto";
	const lineHeight = Number.parseFloat(getComputedStyle(textarea).lineHeight) || FALLBACK_LINE_HEIGHT;
	const maxHeight = lineHeight * props.maxRows + TEXTAREA_PADDING;
	textarea.style.height = `${Math.min(textarea.scrollHeight, maxHeight)}px`;
}

/**
 * 更新输入文本并同步给外部
 * @param value 新文本
 */
function setText(value: string): void {
	innerText.value = value;
	emit("update:modelValue", value);
}

/**
 * 统计文本行数
 * @param text 文本
 */
function countLines(text: string): number {
	return text.split("\n").length;
}

/**
 * 将输入框中已闭合的代码围栏折叠为代码片段附件
 */
function packFencedCode(): void {
	let text = innerText.value;
	let match = TYPED_FENCE_PATTERN.exec(text);
	let hasPacked = false;

	while (match) {
		hasPacked = true;
		const code = match[2];
		snippets.value.push({
			uid: createUid("snippet"),
			kind: "code",
			lang: (match[1] || detectLanguage(code) || "text").toLowerCase(),
			text: code,
			lines: countLines(code),
			chars: code.length,
		});
		text = text.replace(match[0], "").replace(EXTRA_BLANK_LINES_PATTERN, "\n\n");
		match = TYPED_FENCE_PATTERN.exec(text);
	}

	if (hasPacked) {
		setText(text.trim() ? text : "");
	}
}

/**
 * 输入时同步文本，输入完一段闭合的代码围栏后自动折叠
 * @param event 输入事件
 */
function handleInput(event: Event): void {
	setText((event.target as HTMLTextAreaElement).value);

	if (TYPED_FENCE_CLOSED_PATTERN.test(innerText.value)) {
		packFencedCode();
	}
}

/**
 * Enter 发送，Shift + Enter 换行，输入法组字期间不发送
 * @param event 键盘事件
 */
function handleKeydown(event: KeyboardEvent): void {
	if (event.key !== "Enter" || event.shiftKey || isComposing.value || event.isComposing) {
		return;
	}

	event.preventDefault();
	submitPrompt();
}

/**
 * 记录附件，图片生成本地预览地址
 * @param fileList 选择或粘贴的文件
 */
function addFiles(fileList: Iterable<File>): void {
	for (const file of fileList) {
		const isImage = getFileKind(file.name, file.type) === "image";
		files.value.push({
			uid: createUid("file"),
			name: file.name,
			size: file.size,
			type: file.type,
			url: isImage ? URL.createObjectURL(file) : null,
			raw: file,
		});
	}
}

/**
 * 粘贴文件时作为附件，粘贴长文本或代码时折叠为片段
 * @param event 粘贴事件
 */
function handlePaste(event: ClipboardEvent): void {
	const clipboard = event.clipboardData;

	if (!clipboard) {
		return;
	}

	if (clipboard.files && clipboard.files.length && props.attachable) {
		event.preventDefault();
		addFiles(Array.from(clipboard.files));

		return;
	}

	const pasted = clipboard.getData("text/plain") || "";

	if (pasted.length <= props.pasteLimit && countLines(pasted) <= PASTE_LINE_LIMIT) {
		return;
	}

	event.preventDefault();
	const language = detectLanguage(pasted);
	const isCode = Boolean(language);
	const text = isCode ? pasted.replace(LEADING_FENCE_PATTERN, "").replace(TRAILING_FENCE_PATTERN, "") : pasted;
	snippets.value.push({
		uid: createUid("snippet"),
		kind: isCode ? "code" : "text",
		lang: language,
		text,
		lines: countLines(pasted),
		chars: pasted.length,
	});
}

/**
 * 获取片段徽标文字
 * @param snippet 片段
 */
function getSnippetBadge(snippet: AiSnippet): string {
	if (snippet.kind !== "code") {
		return "TXT";
	}

	return (snippet.lang || "CODE").slice(0, SNIPPET_BADGE_LENGTH).toUpperCase();
}

/**
 * 展开或收起片段预览
 * @param snippet 片段
 */
function toggleSnippet(snippet: AiSnippet): void {
	openSnippetUid.value = openSnippetUid.value === snippet.uid ? null : snippet.uid;
}

/**
 * 移除片段
 * @param snippet 片段
 */
function removeSnippet(snippet: AiSnippet): void {
	const remaining: AiSnippet[] = [];

	for (const item of snippets.value) {
		if (item.uid !== snippet.uid) {
			remaining.push(item);
		}
	}

	snippets.value = remaining;

	if (openSnippetUid.value === snippet.uid) {
		openSnippetUid.value = null;
	}
}

/**
 * 移除附件
 * @param file 附件
 */
function removeFile(file: AiAttachment): void {
	const remaining: AiAttachment[] = [];

	for (const item of files.value) {
		if (item.uid !== file.uid) {
			remaining.push(item);
		}
	}

	files.value = remaining;
}

/**
 * 打开系统文件选择框
 */
function openFilePicker(): void {
	fileInputRef.value?.click();
}

/**
 * 读取选择的文件并清空选择框
 * @param event 变更事件
 */
function pickFiles(event: Event): void {
	const input = event.target as HTMLInputElement;

	if (input.files) {
		addFiles(Array.from(input.files));
	}

	input.value = "";
}

/**
 * 拖入时显示高亮
 */
function enterDrag(): void {
	dragDepth++;
	isDragging.value = true;
}

/**
 * 拖离时取消高亮，嵌套元素间移动不闪烁
 */
function leaveDrag(): void {
	dragDepth--;

	if (dragDepth <= 0) {
		dragDepth = 0;
		isDragging.value = false;
	}
}

/**
 * 放下文件时作为附件
 * @param event 拖放事件
 */
function dropFiles(event: DragEvent): void {
	dragDepth = 0;
	isDragging.value = false;

	if (props.attachable && event.dataTransfer && event.dataTransfer.files) {
		addFiles(Array.from(event.dataTransfer.files));
	}
}

/**
 * 开关工具并派发当前启用的工具
 * @param tool 工具选项
 */
function toggleTool(tool: OptionItem): void {
	const value = String(tool.value);
	const nextTools: string[] = [];
	let isRemoved = false;

	for (const item of activeTools.value) {
		if (item === value) {
			isRemoved = true;
			continue;
		}

		nextTools.push(item);
	}

	if (!isRemoved) {
		nextTools.push(value);
	}

	activeTools.value = nextTools;
	emit("tool", nextTools);
}

/**
 * 选择模型
 * @param item 菜单项
 */
function selectModel(item: MenuItem): void {
	if (item.value) {
		emit("update:model", item.value);
	}
}

/**
 * 发送消息，生成中再次点击为停止
 */
function submitPrompt(): void {
	if (isBusy.value) {
		emit("stop");

		return;
	}

	packFencedCode();

	if (!canSend.value) {
		return;
	}

	emit("submit", {
		text: innerText.value.trim(),
		files: files.value.slice(),
		snippets: snippets.value.slice(),
		tools: activeTools.value.slice(),
	});
	setText("");
	files.value = [];
	snippets.value = [];
	openSnippetUid.value = null;
}
</script>
