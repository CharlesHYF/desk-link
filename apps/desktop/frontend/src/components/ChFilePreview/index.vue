<!--
附件预览弹层，按类型展示图片、PDF、视频、音频与文本，其他类型提供下载
创建日期：2026-10-13
修改日期：2026-10-13
-->
<template>
	<Teleport
		to="body"
	>
		<Transition
			name="ch-viewer"
		>
			<div
				v-if="modelValue && files.length"
				class="ch-viewer"
				role="dialog"
				aria-modal="true"
			>
				<div
					class="ch-viewer__bg"
					@click="closePreview"
				>
				</div>

				<div
					class="ch-viewer__bar"
				>
					<div
						class="ch-viewer__title"
					>
						<span
							class="ch-file__thumb"
							:class="`ch-ft--${fileKind}`"
						>
							{{ getExtensionLabel(currentFile.name) }}
						</span>

						<span>
							{{ currentFile.name }}
						</span>

						<small>
							{{ metaText }}
						</small>
					</div>

					<a
						v-if="currentFile.url"
						class="ch-viewer__btn"
						:href="currentFile.url"
						:download="currentFile.name"
						aria-label="下载"
						v-html="ICONS.download"
					>
					</a>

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
				>
					<Transition
						:name="`ch-slide-${direction}`"
					>
						<div
							:key="currentIndex"
							class="ch-viewer__slide"
							@click="closeBySlide"
						>
							<img
								v-if="fileKind === 'image'"
								class="ch-viewer__img is-static"
								:src="currentFile.url || ''"
								:alt="currentFile.name"
								draggable="false"
							/>

							<iframe
								v-else-if="fileKind === 'pdf'"
								class="ch-viewer__doc"
								:src="currentFile.url || ''"
								:title="currentFile.name"
							>
							</iframe>

							<video
								v-else-if="fileKind === 'video'"
								class="ch-viewer__media"
								:src="currentFile.url || ''"
								controls
								playsinline
							>
							</video>

							<div
								v-else-if="fileKind === 'audio'"
								class="ch-viewer__center"
							>
								<span
									class="ch-file__thumb"
									:class="`ch-ft--${fileKind}`"
								>
									{{ getExtensionLabel(currentFile.name) }}
								</span>

								<audio
									:src="currentFile.url || ''"
									controls
								>
								</audio>
							</div>

							<pre
								v-else-if="fileKind === 'text'"
								class="ch-viewer__text"
							>{{ textContent === null ? "加载中…" : textContent }}</pre>

							<div
								v-else
								class="ch-viewer__center"
							>
								<span
									class="ch-file__thumb"
									:class="`ch-ft--${fileKind}`"
								>
									{{ getExtensionLabel(currentFile.name) }}
								</span>

								<div>
									{{ FILE_KIND_LABELS[fileKind] }}暂不支持在线预览
								</div>

								<a
									v-if="currentFile.url"
									class="ch-btn ch-btn--primary"
									:href="currentFile.url"
									:download="currentFile.name"
								>
									下载文件
								</a>
							</div>
						</div>
					</Transition>

					<button
						v-if="files.length > 1"
						type="button"
						class="ch-viewer__btn ch-viewer__nav is-prev"
						:disabled="currentIndex === 0"
						aria-label="上一个"
						@click="goToFile(currentIndex - 1)"
						v-html="ICONS.prev"
					>
					</button>

					<button
						v-if="files.length > 1"
						type="button"
						class="ch-viewer__btn ch-viewer__nav is-next"
						:disabled="currentIndex === files.length - 1"
						aria-label="下一个"
						@click="goToFile(currentIndex + 1)"
						v-html="ICONS.next"
					>
					</button>
				</div>
			</div>
		</Transition>
	</Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

import { useScrollLock } from "@/composables/useOverlay";
import { FILE_KIND_LABELS, formatFileSize, getExtensionLabel, getFileKind } from "@/utils/file";
import { ICONS } from "@/utils/icons";

import type { FileKind, PreviewFile } from "@/types";

interface FilePreviewProps {
	modelValue?: boolean;
	files?: PreviewFile[];
	index?: number;
}

const props = withDefaults(defineProps<FilePreviewProps>(), {
	files: () => [],
	index: 0,
});

const emit = defineEmits<{
	"update:modelValue": [value: boolean];
	"update:index": [index: number];
}>();

const currentIndex = ref(props.index);
const direction = ref<"next" | "prev">("next");
const textContent = ref<string | null>(null);

const currentFile = computed<PreviewFile>(() => props.files[currentIndex.value] ?? {
	name: "",
});

const fileKind = computed<FileKind>(() => getFileKind(currentFile.value.name, currentFile.value.type || ""));

const metaText = computed(() => {
	const sizeText = formatFileSize(currentFile.value.size);

	if (props.files.length > 1) {
		return `${sizeText} · ${currentIndex.value + 1}/${props.files.length}`;
	}

	return sizeText;
});

useScrollLock(() => props.modelValue);

watch(() => props.modelValue, (isOpen) => {
	if (isOpen) {
		currentIndex.value = props.index;
	}
});

watch(() => props.index, (index) => {
	currentIndex.value = index;
});

watch([() => props.modelValue, currentFile], () => {
	void loadTextContent();
}, {
	immediate: true,
});

onMounted(() => {
	window.addEventListener("keydown", handleKeydown);
});

onBeforeUnmount(() => {
	window.removeEventListener("keydown", handleKeydown);
});

/**
 * 读取文本类附件的内容，失败时显示提示
 */
async function loadTextContent(): Promise<void> {
	textContent.value = null;
	const file = currentFile.value;

	if (!props.modelValue || fileKind.value !== "text" || !file.url) {
		return;
	}

	try {
		const response = await fetch(file.url);
		const text = await response.text();

		if (currentFile.value === file) {
			textContent.value = text;
		}
	} catch {
		textContent.value = "无法加载文本内容";
	}
}

/**
 * 关闭预览
 */
function closePreview(): void {
	emit("update:modelValue", false);
}

/**
 * 点击内容外的空白处关闭
 * @param event 鼠标事件
 */
function closeBySlide(event: MouseEvent): void {
	if (event.target === event.currentTarget) {
		closePreview();
	}
}

/**
 * 切换到指定附件
 * @param targetIndex 目标序号
 */
function goToFile(targetIndex: number): void {
	if (targetIndex < 0 || targetIndex >= props.files.length || targetIndex === currentIndex.value) {
		return;
	}

	direction.value = targetIndex > currentIndex.value ? "next" : "prev";
	currentIndex.value = targetIndex;
	emit("update:index", targetIndex);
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
		goToFile(currentIndex.value + 1);
	} else if (event.key === "ArrowLeft") {
		goToFile(currentIndex.value - 1);
	} else if (event.key === "Escape") {
		closePreview();
	}
}
</script>
